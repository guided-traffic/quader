// Package composer is the format of Composer repositories (formats/composer.md R-COMPOSER-001 to R-COMPOSER-029): a repository is one
// Composer repository of Composer 2's metadata, the archives Composer installs, and the advisories it asks for.
//
//	composer update   ─▶ GET  <repo>/packages.json              ─▶ metadata-url and api-url, rendered (R-COMPOSER-002)
//	                     GET  <repo>/p2/<name>.json, ~dev.json  ─▶ a package's versions, minified, from the rows (R-COMPOSER-005)
//	composer install  ─▶ GET  <repo>/<name>/<version>.zip       ─▶ the stored archive (R-COMPOSER-006)
//	composer audit    ─▶ POST <repo>/api/security-advisories    ─▶ the advisories (R-COMPOSER-021)
//	curl --upload-file ─▶ PUT <repo>/<name>/<version>.zip       ─▶ composer.json read and checked, the version stored (R-COMPOSER-009)
//
// The leaves names, semver, minify, archive and entry hold the rules of a name, a version, the minified list, an archive's composer.json
// and a version's entry. This package holds the routes, the upload, the storage hook (hooks.go) over the data port (store.go) that
// internal/formatdata/composer implements, the documents of a local repository, their dates and the caller's filter (filter.go), the
// remote's reads (remote.go and its neighbours), the virtual's merge and its writes to the deploy target (virtual.go), and the advisories'
// answer from Quader's advisory data (vulnerability.go, advisories.go).
package composer

import (
	"context"
	"reflect"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-COMPOSER-1).
const ID formats.ID = "composer"

// Layout is the name of the format's one layout: `<name>/<version>.zip` and the documents below p2/ (R-COMPOSER-002).
const Layout = "composer"

// mediaZip is the media type of a stored archive (R-COMPOSER-006).
const mediaZip = "application/zip"

// Format implements formats.Format for Composer repositories.
type Format struct {
	formats.Base
	routes []formats.Route
	// ports maps each bound data port to the metrics of its replica (Bind).
	ports sync.Map
	// documentBytes is maxDocumentBytes; a test lowers it.
	documentBytes int
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{documentBytes: maxDocumentBytes}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-COMPOSER-001 for the classes local, remote (remoteFacts: the presets, the probe path, the
// periods, the checksum policy, the probe, the catalogue, the download unit) and virtual (virtualFacts) with the advisories' setting. A
// copy into a local repository writes the version's row (copy.go, R-COMPOSER-013).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "Composer",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/composer/{project}/{key}/",
			// Patterns, claims and rules act on the name in lower case (R-COMPOSER-003).
			PatternSubject:  formats.SubjectName,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local package keeps remotes away from its name: an upload passes the ownership check with the name as the package
			// (R-COMPOSER-009, R-REPO-048).
			OwnershipDefault: catalog.OwnershipEnforce,
			// composer.securityAdvisories, the mode of the advisories' answer (R-COMPOSER-021).
			SettingsSchema: settingsSchema,
			// The README read from a version's archive is wiki content (R-COMPOSER-025, R-AUTHZ-034); the documents carry the description
			// alone.
			Wiki: true,
		},
		ContractVersion: formats.ContractVersion,
		Names:           packageNames{},
		PropertyPrefix:  "composer.",
		Clients:         clients(), // Composer reads; an upload is curl's PUT, a publish snippet of Composer's (setup.go, R-COMPOSER-024)
		// The archive is the version; a resolution reads the documents and no archive, and such a read is no fetch (R-COMPOSER-001).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-COMPOSER-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-COMPOSER-002): a path outside the layout is 404, a
// method a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// IngestOptions gives a stored archive its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: mediaZip}
}

// limits are the bounds of an untrusted input of the format (R-ARCH-028).
func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

// Inspect reads the identity of an archive that reached the repository by its path (R-COMPOSER-010): the path names the package and the
// version, and the archive's composer.json must name the same. No route of the format reaches Inspect: the upload reads its archive
// itself (upload.go) and commits it with what it read. A refusal is 422.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	name, v, ok := parseArchivePath(in.Path.Path)
	if !ok || in.Path.Folder {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+in.Path.Path+" is no archive of the layout <vendor>/<package>/<version>.zip.")
	}
	a, err := readArchive(ctx, in.Body, name, v, in.Limits)
	if err != nil {
		return nil, err
	}
	return &formats.Inspection{Package: name, Version: v, Properties: properties(name, a)}, nil
}

// properties are an archive's properties (R-COMPOSER-009): the package and the version as the upload named them.
func properties(name string, a *archived) map[string]string {
	return map[string]string{"composer.name": name, "composer.version": a.version, "composer.versionNormalized": a.normalized}
}

// packageNames is the format's name rule (R-COMPOSER-003): the name in lower case is the package, so a name's ASCII letters are folded to
// lower case; a string that is no package name in any case is refused unless it holds a pattern character, which passes through and is
// folded around it. Only ASCII is folded: Unicode's lower case of the Kelvin sign is "k", and a name with it is no name.
type packageNames struct{}

func (packageNames) Normalize(name string) (string, bool) {
	lower := lowerASCII(name)
	if names.Valid(lower) == nil || strings.ContainsAny(name, `*?[]{},!\`) {
		return lower, true
	}
	return "", false
}

// lowerASCII folds the ASCII letters of s to lower case and leaves every other byte as it is.
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
