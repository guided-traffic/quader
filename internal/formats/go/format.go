// Package gomod is the format of Go modules (formats/go.md R-GO-001 to R-GO-023): the module proxy protocol the go command speaks to a
// GOPROXY, and the publish of a module zip by PUT, which a pipeline sends with curl (Q-GO-4). Its directory is go, a keyword: the
// package clause is gomod (Q-GO-1).
//
//	curl -T lib.zip ─▶ PUT <repo><emodule>/@v/<version>.zip                     ─▶ the zip and its .mod stored (R-GO-006)
//	curl -T         ─▶ PUT /files/<p>/<r>/<emodule>/@v/<version>.zip            ─▶ the same publish
//	go get          ─▶ GET <repo><emodule>/@v/list, @latest, @v/<version>.info  ─▶ computed from the version rows (R-GO-008)
//	                   GET <repo><emodule>/@v/<version>.mod, .zip               ─▶ the stored items
//	items API, /files/ ─▶ DELETE of a zip or a module's folder                  ─▶ the .mod with it, the row a tombstone (R-GO-009)
//
// The leaves modpath, version, gomodfile and modzip read a module path, a version, a go.mod and a module zip as the go command does.
// This package holds the routes, the publish, the documents, the storage hooks (hooks.go, delete.go) over the data port (store.go) that
// internal/formatdata/go implements, and the signature adapter (signatures.go).
package gomod

import (
	"context"
	"net/http"
	"reflect"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/modzip"
)

// ID is the format name.
const ID formats.ID = "go"

// Layout is the name of the format's one layout: `<emodule>/@v/<version>.zip` and `.mod`, the paths the protocol derives (R-GO-005).
const Layout = "go"

// Format implements formats.Format for Go modules.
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

// Descriptor returns the catalog entry of R-GO-001: the class local here, the class remote and its rows from remoteFacts (remote.go),
// the class virtual once the format has its virtual adapter.
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "Go",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/go/{project}/{key}/",
			// Patterns, claims and rules act on the module path as written (R-GO-003).
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			PinsAndClaims:  true,
			// A module version's zip and go.mod never change, and the version list is the members' union (R-REPO-048).
			VersionsFixed: true,
			// The README kept from a module's zip is wiki content (R-GO-005, R-AUTHZ-034); no route of the module proxy serves it apart
			// from the zip.
			Wiki: true,
			// A local module keeps remotes away from its path: a write passes the ownership check with the module as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
			// A remote's checksum database and its private paths (R-GO-012, R-GO-014); a remote binds its fills to the database's
			// h1: hashes itself, so require is its own (Q-GO-32).
			SettingsSchema:        settingsSchema,
			ChecksumFormatChecked: true,
			Bastion:               bastionFacts(),
		},
		ContractVersion: formats.ContractVersion,
		Names:           moduleNames{},
		Fold:            &catalog.NameFold{Key: modpath.Fold}, // one spelling ignoring case (Q-GO-2)
		PropertyPrefix:  "go.",
		Clients:         clients(), // the go command, and its setup with the publish by git archive and curl (setup.go, R-GO-018)
		// The zip is the version; a read of its .mod, which the module graph reads of many versions, is no fetch (R-GO-001).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	if f.Virtual() != nil {
		// A mirror remote may be a priority member, so that public modules never reach a later member (R-GO-010, R-REPO-022).
		d.Classes = append(d.Classes, formats.Virtual)
		d.PriorityMembers = true
	}
	return d
}

// Routes returns the endpoint map of R-GO-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// WriteError renders every error of the format's routes as one line of text (Q-GO-8), with the Basic challenge on a 401 (R-GO-002).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) { writeText(w, r, err) }

// Inspect reads the identity of a module zip that reached the repository by a path of its layout (R-GO-005): the path names the module
// and the version, and the zip must hold that module's files below `<module>@<version>/` with a go.mod that names it. A .mod is named
// by its path alone. A rule of the zip is 422 content_refused; the publish answers the same refusals with 400 invalid_module.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	c, ok := parse(in.Path.Path)
	if !ok || !c.canonical() || (c.kind != kindZip && c.kind != kindMod) {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+in.Path.Path+" is no module zip of the layout <module>/@v/<version>.zip.")
	}
	if c.kind == kindMod {
		return &formats.Inspection{Package: c.module, Version: c.version}, nil
	}
	ctx, cancel := in.Limits.Context(ctx)
	defer cancel()
	m, err := readZip(ctx, in.Body, c.module, c.version, in.Limits)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Invalid {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	defer m.Close()
	return &formats.Inspection{Package: c.module, Version: c.version, Properties: properties(m)}, nil
}

// moduleNames is the format's name rule (R-GO-003): the module path as written is the identity, case and all, so nothing is folded; a
// string that is no module path is refused unless it holds a pattern character, which passes through as it stands.
type moduleNames struct{}

func (moduleNames) Normalize(name string) (string, bool) {
	if modpath.Check(name) == nil || hasPattern(name) {
		return name, true
	}
	return "", false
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

// properties are the read-only properties of a module zip (R-GO-005): the module path, the version and the go line of its go.mod, so
// the property search and the package search find it.
func properties(m *modzip.Module) map[string]string {
	p := map[string]string{"go.module": m.Path, "go.version": m.Version}
	if m.GoMod != nil && m.GoMod.Go != "" {
		p["go.goVersion"] = m.GoMod.Go
	}
	return p
}
