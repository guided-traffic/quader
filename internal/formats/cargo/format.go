// Package cargo is the format of Cargo registries (formats/cargo.md R-CARGO-001 to R-CARGO-027): a repository is one registry, the sparse
// index Cargo reads (config.json and one index file per crate), the .crate files it downloads, and the web API it publishes, yanks and
// searches through.
//
//	cargo build      ─▶ GET  <repo>/config.json                         ─▶ dl, api and auth-required, rendered (R-CARGO-003)
//	                    GET  <repo>/<dir>/<lname>                        ─▶ the crate's lines in publish order, rendered (R-CARGO-006)
//	                    GET  <repo>/crates/<name>/<name>-<version>.crate ─▶ the stored item
//	cargo publish    ─▶ PUT  <repo>/api/v1/crates/new                    ─▶ the frame read, the .crate checked, its line written (R-CARGO-010)
//	cargo yank       ─▶ DELETE / PUT <repo>/api/v1/crates/<n>/<v>/(un)yank ─▶ the line's yanked (R-CARGO-012)
//	cargo search     ─▶ GET  <repo>/api/v1/crates?q=                     ─▶ the crates of the rows, a remote's upstream's (R-CARGO-014)
//	cargo owner      ─▶ <repo>/api/v1/crates/<name>/owners               ─▶ 403: the members decide (R-CARGO-014)
//	cargo login      ─▶ <repo>/me                                        ─▶ 303 to the token page (R-CARGO-014)
//
// The leaves names, semver, index and crate hold the rules of a name, a version, the publish and its line, and the .crate. This package
// holds the routes, the publish, the storage hooks (hooks.go, delete.go) and the copier (copy.go) over the data port (store.go) that
// internal/formatdata/cargo implements, the documents of a local repository and the caller's filter (filter.go). A remote reads a sparse
// index (remote.go, discovery.go, remote_index.go, hooks_remote.go); a virtual merges its members' index files and writes to its deploy
// target (virtual.go, search_virtual.go).
package cargo

import (
	"context"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/crate"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-CARGO-1).
const ID formats.ID = "cargo"

// Layout is the name of the format's one layout: the sparse index and `crates/<name>/<name>-<version>.crate` (R-CARGO-002).
const Layout = "cargo"

// mediaCrate is the media type of a stored .crate (R-CARGO-007).
const mediaCrate = "application/gzip"

// Format implements formats.Format for Cargo registries.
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

// Descriptor returns the catalog entry of R-CARGO-001 for the classes local, remote (remoteFacts) and virtual (virtualFacts).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "Cargo",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/cargo/{project}/{key}/",
			// Patterns, claims and rules act on the canonical name (R-CARGO-004).
			PatternSubject:  formats.SubjectName,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A published version is never replaced, and an index entry is merged version by version (R-REPO-048).
			VersionsFixed: true,
			// A local crate keeps remotes away from its name: a publish passes the ownership check with the canonical name as the
			// package (R-CARGO-019).
			OwnershipDefault: catalog.OwnershipEnforce,
		},
		ContractVersion: formats.ContractVersion,
		Names:           crateNames{},
		PropertyPrefix:  "cargo.",
		Clients:         clients(), // Cargo reads, publishes and yanks through one registry (setup.go, R-CARGO-022)
		// The .crate is the version; a resolution reads many index files and no .crate, and such a read is no fetch (R-CARGO-001).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-CARGO-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-CARGO-002): a path outside the layout is 404, a
// method a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// IngestOptions gives a stored .crate its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: mediaCrate}
}

// limits are the bounds of an untrusted input of the format (R-ARCH-028).
func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

// Inspect reads the identity of a .crate that reached the repository by its path (R-CARGO-007): the path names the crate and the version,
// and the .crate must hold that folder with a Cargo.toml that names them. The path says nothing of links and rust-version, so a Cargo.toml
// that sets either is refused here; no route of the format reaches Inspect: the publish reads its .crate against its JSON (publish.go), and
// a /files/ deploy answers 409 (R-CARGO-010). A refusal is 422 content_refused; the publish answers the same refusals with 400
// cargo_invalid_crate and cargo_manifest_mismatch.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	name, v, ok := names.ParseCratePath(in.Path.Path)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused,
			"The path "+in.Path.Path+" is no .crate of the layout crates/<name>/<name>-<version>.crate.")
	}
	body, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	c, err := crate.Read(ctx, body, in.Limits, crate.Want{Name: name, Version: v})
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Invalid {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	return &formats.Inspection{Package: names.Canonical(name), Version: v, Properties: properties(c.Manifest)}, nil
}

// properties are a .crate's properties (R-CARGO-007) as its Cargo.toml names them.
func properties(m crate.Manifest) map[string]string {
	p := map[string]string{"cargo.name": m.Name, "cargo.version": m.Version}
	if m.RustVersion != "" {
		p["cargo.rustVersion"] = m.RustVersion
	}
	if m.Links != "" {
		p["cargo.links"] = m.Links
	}
	return p
}

// crateNames is the format's name rule (R-CARGO-004): a name is folded to its canonical name, in lower case with every - read as _; a
// string that is no crate name is refused unless it holds a pattern character, which passes through and is folded around it.
type crateNames struct{}

func (crateNames) Normalize(name string) (string, bool) {
	if names.Valid(name) == nil || strings.ContainsAny(name, `*?[]{},!\`) {
		return names.Canonical(name), true
	}
	return "", false
}
