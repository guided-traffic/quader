// Package cran is the format of CRAN-like repositories (formats/cran.md R-CRAN-001 to R-CRAN-028): a repository is a root R names in
// `repos`, with the contrib directory of the sources and those of R's binary trees below it, each with its index, and the upload of a
// package file by a PUT at the path R reads it from, which a pipeline sends with curl (Q-CRAN-13).
//
//	curl -T f.tar.gz   ─▶ PUT <repo>/src/contrib/<pkg>_<ver>.tar.gz                ─▶ the file read, held to its path, its row written (R-CRAN-010)
//	curl -T f.zip      ─▶ PUT <repo>/bin/windows/contrib/<x.y>/<pkg>_<ver>.zip      ─▶ the same, Built held to the directory (R-CRAN-011)
//	curl -T f.tar.gz   ─▶ PUT /files/<p>/<r>/src/contrib/<file>                     ─▶ the same upload (RawDeployer)
//	install.packages   ─▶ GET <repo>/<dir>/PACKAGES[.gz|.rds]                       ─▶ the index, rendered from rows (R-CRAN-005, R-CRAN-008)
//	                      GET <repo>/<dir>/<file>                                   ─▶ the stored item
//	install_version    ─▶ GET <repo>/src/contrib/Meta/archive.rds                   ─▶ the archived versions, rendered from rows (R-CRAN-009)
//	                      GET <repo>/src/contrib/Archive/<pkg>/<file>               ─▶ the stored item of an older version
//
// The leaves dcf, version and pkgfile read R's DCF, order R's versions and read a package file. This package holds the grammar of the
// paths (paths.go), the routes, the upload and its placement (upload.go, place.go), the storage hook (hooks.go) over the data port
// (store.go) that internal/formatdata/cran implements, the indexes and the archive rendered from rows (index.go, render.go, archive.go)
// for the caller's view (filter.go). A remote reads its upstream's indexes, archive.rds and files (remote.go, upstream.go, served.go,
// fill.go, catalogue.go); a virtual merges its members' lists by name and serves a file from the member that lists it (virtual.go,
// virtual_serve.go, virtual_file.go).
package cran

import (
	"context"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// ID is the format name (Q-CRAN-1).
const ID formats.ID = "cran"

// Layout is the name of the format's one layout: R's contrib directories below a root (R-CRAN-002).
const Layout = "cran"

// Format implements formats.Format for CRAN-like repositories.
type Format struct {
	formats.Base
	routes []formats.Route
	// pending hands what a remote's gate read to the fetch it lets through (remote.go).
	pending *pendingFetches
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{pending: &pendingFetches{}}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-CRAN-001 for the classes local, remote (remoteFacts) and virtual (virtualFacts). The OSV
// ecosystem `CRAN` is the VulnerabilityAdapter's (advisories.go, R-CRAN-025).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "CRAN",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/cran/{project}/{key}/",
			PatternSubject:   formats.SubjectName,
			PackageNames:     true,
			// PackageDocumentPath reports ok false for every name, so a path pattern narrows no package (Q-AUTHZ-343).
			NoPackageDocument: "a CRAN repository has no document per package at a path of its name: a contrib directory's index lists every package of it",
			PriorityMembers:   true,
			PinsAndClaims:     true,
			// A local package name keeps remotes away from it: an upload passes the ownership check with the name as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(), // R, renv and pak read; an upload is curl's PUT (setup.go, R-CRAN-023)
		Names:           names{},
		Fold:            &catalog.NameFold{Key: version.FoldName}, // one spelling ignoring case (Q-CRAN-50)
		PropertyPrefix:  "cran.",
		// The contrib directory and the Built of a binary are the file's: one version has a source package and a binary per directory.
		FileProperties: []string{"cran.dir", "cran.built"},
		// Any package file of a version: each is the whole version for its directory.
		VersionFetch: formats.FetchAnyFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-CRAN-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// IngestOptions gives a stored package file its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: MediaType}
}

// Inspect reads the identity of a package file that reached the repository by a path of its layout (R-CRAN-004): the file is read as
// R-CRAN-004 says and must be the file its path names, in its directory (R-CRAN-010, R-CRAN-011). A refusal is 422 or 413, as the
// upload answers it.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	loc, ok := parsePath(in.Path.Path)
	if !ok || loc.kind != kindFile {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+short(in.Path.Path)+" is no package file of a contrib directory.")
	}
	_, _, archive, ok := splitExt(loc.file)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, short(loc.file)+" is no file name of an R package.")
	}
	p, err := readSpool(ctx, in.Body, archive, in.Limits)
	if err != nil {
		return nil, invalidPackage(loc.file, err)
	}
	if err := placed(loc, p); err != nil {
		return nil, err
	}
	return &formats.Inspection{Package: p.Name, Version: p.Version.String(), Properties: propertiesOf(loc, p)}, nil
}

// names is the format's name rule (R-CRAN-003): R's names are case-sensitive, so a name is compared as written and nothing is folded; a
// string that is no package name is refused unless it holds a pattern character, which passes through as it stands. One spelling per
// name ignoring case is the upload's rule (TakeName), not the name rule's.
type names struct{}

func (names) Normalize(name string) (string, bool) {
	if version.ValidName(name) || strings.ContainsAny(name, `*?[]{},!\`) {
		return name, true
	}
	return "", false
}
