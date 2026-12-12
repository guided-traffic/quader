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
// this package holds the routes, the upload and the storage hooks over the data port (store.go) that internal/formatdata/pypi
// implements. The local class is built; the pages, the remote and the virtual class are not built yet.
package pypi

import (
	"context"
	"net/http"
	"reflect"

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
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-PYPI-001 with the class local; the remote and the virtual class (R-PYPI-013, R-PYPI-017) are not built yet.
func (f *Format) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "PyPI",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/pypi/{project}/{key}/",
			// Patterns, claims and rules act on the normalized project name (R-PYPI-003).
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			PinsAndClaims:  true,
			// A local project's name keeps remotes away from it: a write passes the ownership check with the project as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
			// Twine, uv and Poetry print an index's error as text (Q-PYPI-19); a Bastion answers in the same shape.
			Bastion: catalog.BastionFacts{ErrorShape: catalog.ShapeText},
		},
		ContractVersion: formats.ContractVersion,
		Names:           projectNames{},
		PropertyPrefix:  "pypi.",
		// Each wheel and the sdist is the whole version for its platform; the .metadata beside a wheel is no fetch (R-PYPI-008).
		VersionFetch: formats.FetchAnyFile,
		// No VersionCanon yet: it serves the delivery rules and the catalogue of a remote (R-CUR-006), and joins with the class remote.
		DataPort: reflect.TypeFor[Store](),
	}
}

// Routes returns the endpoint map of R-PYPI-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// Signatures declares that the format has none yet: PEP 740 attestations are neither kept nor served (H-3251), and a page names each
// file by its SHA-256.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"Quader keeps no PEP 740 attestation of a distribution file (H-3251); a page names each file by its SHA-256.",
		"A distribution file is the uploader's content as its name and metadata say; Quader attests none of it.",
	)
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
