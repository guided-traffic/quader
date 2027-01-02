// Package conan is the format of Conan 2 recipe and binary repositories (formats/conan.md R-CONAN-001 to R-CONAN-030): a repository is a
// Conan remote that speaks the server API v2 with revisions. This package holds the class local, its uploads, reads, removals and copies,
// the class remote and the class virtual.
//
//	conan remote login ─▶ GET  <repo>v1/ping                            ─▶ X-Conan-Server-Capabilities: revisions (R-CONAN-007)
//	                      GET  <repo>v2/users/authenticate              ─▶ the token it was sent as a password (R-CONAN-008)
//	conan upload       ─▶ GET  <repo>v2/conans/<ref>/revisions          ─▶ 404: the client uploads
//	                      GET  <repo>v2/users/check_credentials         ─▶ the caller's name
//	                      PUT  …/revisions/<rrev>/files/<file>          ─▶ a pending file of the revision (R-CONAN-014)
//	                      PUT  …/revisions/<rrev>/files/conanmanifest.txt ─▶ the revision checked and complete (R-CONAN-012)
//	conan install      ─▶ GET  <repo>v2/conans/search?q=<name>/*        ─▶ the references, for a version range (R-CONAN-006)
//	                      GET  …/latest, or …/revisions for a lockfile  ─▶ the revision and its time (R-CONAN-024)
//	                      GET  …/files, …/files/<file>                  ─▶ the revision's files (R-CONAN-005)
//
// The leaves refs, version, manifest, conaninfo, archive and recipe hold Conan's rules and readers. This package holds the routes
// (routes.go) and the stored layout (paths.go), the errors (errors.go), the ping and the login (login.go), the upload of a file
// (upload.go), the completion of a revision (complete.go), the commit hook (hooks.go), the JSON answers (answers.go), the recipe search
// (search.go), what a caller may read of them (filter.go), the downloads (download.go) and the data port (store.go) that
// internal/formatdata/conan implements. The class remote is remote.go's, with its documents (documents.go), its checked files (fill.go),
// its search (query.go), the lookup of its upstream (catalogue.go) and what its cache loses (remove.go). The class virtual is virtual.go's,
// the merge of its members' answers, with its reads (virtual_read.go). The package screens are view.go's, the client setup setup.go's and
// its guide guide.go's (R-CONAN-025, R-CONAN-026).
package conan

import (
	"context"
	"io"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/conan/archive"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-CONAN-1).
const ID formats.ID = "conan"

// Layout is the name of the format's one layout (R-CONAN-005).
const Layout = "conan"

// The media types of the stored files: what a Conan remote answers them with.
const (
	mediaArchive = "application/octet-stream"
	mediaText    = "text/plain; charset=utf-8"
)

// Format implements formats.Format for Conan repositories.
type Format struct {
	formats.Base
	routes []formats.Route
	// passing counts the manifests held for files that are passed through (passed_manifest.go).
	passing *pendingManifests
}

var (
	_ formats.Format         = (*Format)(nil)
	_ formats.StoredPather   = (*Format)(nil)
	_ formats.DownloadPather = (*Format)(nil)
)

// New creates the format.
func New() *Format {
	f := &Format{passing: newPendingManifests()}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-CONAN-001 for the classes local, remote (remoteFacts) and virtual (virtualFacts). The read
// routes name no class, so they serve every class the descriptor lists.
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "Conan",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/conan/{project}/{key}/",
			// Patterns, claims and rules act on the name; a pattern never names a user or a channel (R-CONAN-003, Q-CONAN-8).
			PatternSubject:  formats.SubjectName,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local package keeps remotes away from its name: an upload passes the ownership check with the name as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(),
		Names:           conanNames{},
		PropertyPrefix:  "conan.",
		// conanfile.py of every recipe revision, which every install of the version reads first: the version's downloads are those of
		// all its revisions (Q-CONAN-42, Q-ARCH-1407).
		VersionFetch: formats.FetchLeadName,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-CONAN-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-CONAN-002): a path outside the API, Conan 1's
// v1/conans/… among them, is 404, a method a path does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// IngestOptions gives an uploaded file its media type.
func (f *Format) IngestOptions(rq *formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: mediaType(rq.Params.Get(paramFile))}
}

// mediaType is the media type a file of a revision is stored with: a text for the recipe, the manifest and conaninfo.txt, bytes for an
// archive and for a metadata file, whose name is the client's.
func mediaType(file string) string {
	if _, ok := archive.ParseName(file); ok || strings.HasPrefix(file, metadataDir) {
		return mediaArchive
	}
	return mediaText
}

// limits are the bounds of an untrusted input of the format (R-ARCH-028); the archive pass has its own beside them (Q-CONAN-39).
func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

// Inspect reads a file of a revision by its stored path alone: the package and the version are the path's; conaninfo.txt must have the
// path's package ID, the manifest the path's revision, an archive must read. No route of the format reaches it: an upload is checked when
// its revision completes (complete.go). A refusal is 422 content_refused.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	l, ok := parseStored(in.Path.Path)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+in.Path.Path+" is no file of a Conan revision.")
	}
	if err := inspectFile(ctx, l, in.Body, in.Limits); err != nil {
		if e, ok := errs.As(err); ok && (e.Kind == errs.Invalid || e.Kind == errs.Unprocessable) {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	return &formats.Inspection{Package: l.ref.Name, Version: l.ref.VersionText()}, nil
}

func inspectFile(ctx context.Context, l location, sp formats.Spooled, lim untrusted.Limits) error {
	switch l.kind() {
	case fileManifest:
		_, err := readManifest(l, sp)
		return err
	case fileNamed:
		if l.isRecipe() {
			return nil
		}
		_, err := readConaninfo(l, sp.Open)
		return err
	case fileArchive:
		a, _ := archive.ParseName(l.file) // kind has read the name
		r, err := sp.Open()
		if err != nil {
			return err
		}
		defer func() { _ = r.Close() }()
		_, err = archive.Read(ctx, r, a, lim)
		return err
	}
	return nil
}

// readAtMost reads a file of a revision up to one byte past its bound, so that the reader of its content refuses a longer one itself.
func readAtMost(open func() (io.ReadCloser, error), bound int64) ([]byte, error) {
	r, err := open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(io.LimitReader(r, bound+1))
}

// conanNames is the format's name rule (R-CONAN-003): a name is its own identity as written, since Conan's names are lower case; a string
// that is no name is refused unless it holds a pattern character, which passes through.
type conanNames struct{}

func (conanNames) Normalize(name string) (string, bool) {
	if validName(name) || strings.ContainsAny(name, `*?[]{},!\`) {
		return name, true
	}
	return "", false
}

// validName reports a package name of a reference (R-CONAN-003).
func validName(name string) bool {
	_, err := refs.New(name, "1.0", "", "")
	return err == nil
}
