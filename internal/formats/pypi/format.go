// Package pypi is the format of Python package indexes (formats/pypi.md R-PYPI-001 to R-PYPI-025): the simple repository API below
// simple/ that pip, uv and Poetry read, the files below packages/ with a wheel's core metadata beside it, and the upload API that Twine,
// uv and Poetry post a distribution file to at the repository URL itself (Q-PYPI-1).
//
//	twine upload ─▶ POST <repo>  multipart: :action=file_upload, name, version, digests, content ─▶ packages/<project>/<file>
//	                                                                                             and <file>.metadata of a wheel
//	pip install  ─▶ GET  <repo>/simple/<project>/                                              ─▶ the project page (R-PYPI-006)
//	                GET  <repo>/packages/<project>/<file>[.metadata]                           ─▶ the stored file
//
// The leaves names, pep440 and dist read a project's name, a version and a distribution file as the packaging standards define them;
// this package holds the routes, the upload, the pages (handlers_local.go over the leaf index), the yank and the storage hooks over the
// data port (store.go) that internal/formatdata/pypi implements. The remote asks an upstream index for a project's page (JSON first,
// PEP 691), serves it rewritten to its own addresses and stores the files the page names (remote.go, handlers_remote.go); the virtual
// merges its members' pages by file name and takes uploads into its deploy target (virtual.go, handlers_virtual.go).
package pypi

import (
	"context"
	"net/http"
	"reflect"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
)

// ID is the format name.
const ID formats.ID = "pypi"

// Layout is the name of the format's one layout: `packages/<project>/<file>` (R-PYPI-002).
const Layout = "pypi"

// Format implements formats.Format for PyPI.
type Format struct {
	formats.Base
	routes []formats.Route
	// closureFetch bounds the requests a copy out of a remote asks its upstream; zero is closureFetchTimeout (copy.go).
	closureFetch time.Duration
	// formBytes bounds an upload's form without its file, maxFormBytes; a test lowers it (upload.go).
	formBytes int64
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{formBytes: maxFormBytes}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-PYPI-001 with the classes local, remote and virtual.
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "PyPI",
			Classes:          []formats.Class{formats.Local, formats.Remote},
			Layout:           Layout,
			ProtocolBasePath: "/api/pypi/{project}/{key}/",
			// Patterns, claims and rules act on the normalized project name (R-PYPI-003).
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			PinsAndClaims:  true,
			// A release's long description is wiki content (R-PYPI-021, R-AUTHZ-034); the one inside a file and its .metadata is the
			// artifact's.
			Wiki: true,
			// A local project's name keeps remotes away from it: a write passes the ownership check with the project as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
			Bastion:          bastionFacts(),
			// A distribution file is answered from the remote engine's answer and never read back from the store, so the remote can pass it
			// through (R-REPO-044, Q-REPO-595).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(), // pip with Twine, uv and Poetry, and their setup (setup.go, R-PYPI-020)
		Names:           projectNames{},
		PropertyPrefix:  "pypi.",
		MarksUnread:     true,
		// Each wheel and the sdist is the whole version for its platform; the .metadata beside a wheel is no fetch (R-PYPI-008).
		VersionFetch: formats.FetchAnyFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	// The virtual class (R-PYPI-017, R-PYPI-018; virtual.go).
	virtualFacts(&d)
	return d
}

// remoteFacts are the descriptor's facts of the class remote (R-PYPI-013, R-PYPI-014; remote.go, catalogue.go).
func remoteFacts(d *formats.Descriptor) {
	metadataTTL, notFoundTTL := 600, 1800 // pypi.org's own max-age of a page; an unknown project (Q-PYPI-12)
	d.UpstreamPresets = []catalog.UpstreamPreset{{
		ID: "pypi", DisplayName: "PyPI", URL: pypiURL, Default: true,
		// pypi.org's files live on files.pythonhosted.org, which never receives the repository's account (R-PYPI-015).
		ExtraHosts: []catalog.PresetHost{{Pattern: "files.pythonhosted.org"}},
	}}
	// The upstream test asks the upstream URL itself, the project list (R-PYPI-014).
	d.DefaultMetadataTTLSeconds, d.DefaultNotFoundTTLSeconds = &metadataTTL, &notFoundTTL
	// A page's SHA-256 binds its file: a fill that disagrees answers 502 and stores nothing (R-PYPI-013).
	d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests = true, true
	d.MaxDocumentBytes = MaxDocumentBytes
	d.NotifyAreas = []string{catalog.MetadataChangedArea}
	// A HEAD of a distribution file names one version; a page and a .metadata are no probe (Q-PYPI-15).
	d.Probes = []formats.ProbeRoute{{Route: routeFileGet, Method: http.MethodHead, What: "a HEAD of a distribution file"}}
	// The upstream catalogue: the lookup by exact name, no search and no levels (Q-PYPI-16).
	d.Catalogue = formats.CatalogueDeclaration{Lookup: true, NoSearch: noSearch, NoLevels: noLevels}
	d.VersionCanon = versionCanon{}              // PEP 440's normal form (R-PYPI-004): delivery rules and the catalogue
	d.DownloadUnit = formats.DownloadUnitVersion // the wheel and its .metadata one caller fetches for one version (R-OPS-049)
}

// Routes returns the endpoint map of R-PYPI-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// WriteError renders every error of the format's routes as one line "<code>: <detail>" of text/plain (Q-PYPI-19), with the Basic
// challenge on a 401 (R-PYPI-002).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	writeText(w, r, err)
}

// Inspect reads the identity of a distribution file that reached the repository by a path of its layout (R-PYPI-005): the file name
// says the project and the version, and the archive must carry metadata that agrees. A rule of the archive is 422 content_refused, a
// bound 413 (R-ARCH-028); the upload answers the same refusals with 400 invalid_distribution (upload.go).
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	file, ok := fileOf(in.Path.Path)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+in.Path.Path+" is no distribution file of the layout packages/<project>/<file>.")
	}
	if in.Limits.Deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, in.Limits.Deadline)
		defer cancel()
	}
	m, err := readDistribution(ctx, in.Body, file, in.Limits)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Invalid {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	return &formats.Inspection{Package: file.Project, Version: file.Version.Canonical(), Properties: properties(m)}, nil
}

// projectNames is the format's name rule (R-PYPI-003): PEP 503's normalization of a name PEP 508 admits. The pattern characters pass
// through, so a pattern is folded as a name is.
type projectNames struct{}

func (projectNames) Normalize(name string) (string, bool) {
	if names.Valid(name) {
		return names.Normalize(name), true
	}
	if !hasPattern(name) {
		return "", false
	}
	return names.Normalize(name), true
}

// hasPattern reports whether s holds one of the pattern characters of R-AUTHZ-005.
func hasPattern(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?', '[', ']', '{', '}', ',', '!', '\\':
			return true
		}
	}
	return false
}
