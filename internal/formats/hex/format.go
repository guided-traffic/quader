// Package hex is the format of Hex repositories (formats/hex.md R-HEX-001 to R-HEX-027): the package manager of Elixir, Erlang and
// Gleam. A repository is a Hex repository a client sets up as its hexpm (Q-HEX-6): Mix with the Hex client and rebar3 read its signed
// registry resources and tarballs, and `mix hex.publish` posts a tarball to its API.
//
//	mix deps.get     ─▶ GET <repo>/packages/<name>                    ─▶ the Package rendered from rows, signed with the primary key (R-HEX-012)
//	                    GET <repo>/tarballs/<name>-<version>.tar       ─▶ the stored tarball (R-HEX-005)
//	mix hex.publish  ─▶ POST <repo>/api/packages/<name>/releases       ─▶ the tarball read, stored, its release row written (R-HEX-010)
//	curl -T x.tar    ─▶ PUT /files/<p>/<r>/tarballs/<name>-<v>.tar      ─▶ the same publish (RawDeployer, R-HEX-011)
//	mix hex.publish docs ─▶ POST <repo>/api/packages/<name>/releases/<v>/docs ─▶ the documentation, an item beside the tarball (R-HEX-013)
//	mix hex.retire   ─▶ POST <repo>/api/packages/<name>/releases/<v>/retire   ─▶ the release's retirement, the next Package's (R-HEX-014)
//	mix hex.info     ─▶ GET <repo>/api/packages/<name>                ─▶ the package's information as a term (R-HEX-015)
//	a virtual        ─▶ packages/<name> merged by version from its members, signed with its own key; a write to its deploy target (R-HEX-019)
//	a remote         ─▶ packages/<name> of the upstream, verified, kept as rows and signed anew; its tarballs fetched once (R-HEX-016)
//	mix (daily)      ─▶ GET <repo>/installs/hex-1.x.csv                ─▶ an empty list (R-HEX-009)
//
// The leaves erlterm, etf, hexver, registry and tarball read Hex's terms, names, versions, registry messages and tarballs; rows holds the
// values of the data port (store.go) that internal/formatdata/hex implements. This package holds the grammar of the paths (paths.go),
// the routes, the publish and the deploy, the rendering of the registry (render.go), the documentation (docs.go), the retirement
// (retire.go), the revert (revert.go), the package's information and the caller (info.go), the storage hook (hooks.go), the copy
// (copy.go) and the errors in the API's term format (errors.go). The class remote is remote.go, verify.go, fill.go, remote_serve.go and
// catalogue.go; the class virtual is virtual.go.
package hex

import (
	"context"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-HEX-1).
const ID formats.ID = "hex"

// Layout is the name of the format's one layout: a Hex repository below its URL (R-HEX-002).
const Layout = "hex"

// Format implements formats.Format for Hex repositories.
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

// Descriptor returns the catalog entry of R-HEX-001: the class local here, remote in remoteFacts (remote.go), virtual in virtualFacts
// (virtual.go).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "Hex",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/hex/{project}/{key}/",
			// Patterns, claims and rules act on the package name, compared as written (R-HEX-003, R-HEX-025).
			PatternSubject: formats.SubjectName,
			// A release's README on its page is wiki content; its documentation tarball is a file of the release (Q-HEX-66, Q-HEX-121).
			Wiki:            true,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local package keeps remotes away from its name: a publish passes the ownership check with the name as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(), // Mix and rebar3 (setup.go, R-HEX-021, R-HEX-022)
		Names:           names{},
		PropertyPrefix:  "hex.",
		// The tarball is the version; a resolution reads packages/<name>, and such a read is no fetch (R-API-079).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
		// Every resource is signed with the repository's own RSA key; a client holds one key, so the next key is announced and the
		// promotion switches at once (R-HEX-006, Q-HEX-3, Q-HEX-5). A remote re-signs what it renders with its own (Q-HEX-4).
		SigningKeys: &formats.SigningKeys{Kind: formats.KeyKindRSA, Rotation: formats.RotationAnnounce, Remotes: true},
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-HEX-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-HEX-002): a path outside the grammar is 404, a
// method a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// Classify says how a path behaves (R-HEX-002): a tarball and a documentation tarball are content of their release, the tarball never
// changed (Q-HEX-12), the documentation only by its next publish (Q-HEX-61); packages/<name> is the package's document; names and versions are documents of many names, each caller's filtered
// to what it reads; public_key and the installs file are computed; every path below api/ is a request, not a stored thing.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	l := parsePath(p.Path)
	switch l.kind {
	case kindTarball, kindDocs:
		return formats.PathInfo{Kind: formats.Content, Package: l.name, Version: l.version}
	case kindPackage:
		return formats.PathInfo{Kind: formats.PathMetadata, Package: l.name}
	case kindNames, kindVersions:
		return formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}
	case kindPublicKey, kindInstalls:
		return formats.PathInfo{Kind: formats.PathComputed}
	case kindAPIReleases, kindAPIRelease, kindAPIRetire, kindAPIReleaseDocs, kindAPIPackage:
		return formats.PathInfo{Kind: formats.PathVolatile, Package: l.name, Version: l.version}
	case kindAPIMe:
		return formats.PathInfo{Kind: formats.PathVolatile}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath is packages/<name>, the Package that lists every release of the name (R-HEX-004).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	if !validName(name) {
		return formats.Path{}, false
	}
	return formats.Path{Path: PackagePath(name)}, true
}

// IngestOptions gives a stored tarball its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: MediaTarball}
}

// limits are R-HEX-005's bounds, tightened by the request's own where they are smaller.
func limits(lim untrusted.Limits) tarball.Limits {
	l := tarball.DefaultLimits()
	if lim.StreamBytes > 0 && lim.StreamBytes < l.Bytes {
		l.Bytes = lim.StreamBytes
	}
	if lim.UncompressedBytes > 0 && lim.UncompressedBytes < l.ContentsBytes {
		l.ContentsBytes = lim.UncompressedBytes
	}
	if lim.Entries > 0 && lim.Entries < l.ContentsEntries {
		l.ContentsEntries = lim.Entries
	}
	if lim.Ratio > 0 && lim.Ratio < l.Ratio {
		l.Ratio = lim.Ratio
	}
	l.Deadline = untrusted.DefaultLimits().Tighten(lim).Deadline
	return l
}

// Inspect reads the identity of a tarball that reached the repository by a path of its layout (R-HEX-005, R-HEX-011): the tarball is
// read as R-HEX-005 says and must be the release its path names. A refusal is 422 or 413, as the publish answers it.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	l := parsePath(in.Path.Path)
	if l.kind != kindTarball {
		return nil, wrongPath(in.Path.Path)
	}
	r, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	tb, err := tarball.Read(ctx, r, limits(in.Limits))
	if err != nil {
		return nil, invalidPackage(err)
	}
	if err := checkRelease(tb, l.name, l.version, true); err != nil {
		return nil, err
	}
	return &formats.Inspection{Package: l.name, Version: l.version}, nil
}

// names is the format's name rule (R-HEX-003): Hex's names are compared as written and nothing is folded; a string that is no name of
// hex.pm's older rule is refused unless it holds a pattern character, which passes through as it stands.
type names struct{}

func (names) Normalize(name string) (string, bool) {
	if validName(name) || strings.ContainsAny(name, `*?[]{},!\`) {
		return name, true
	}
	return "", false
}

// errNoPort is the failure of a handler on a host that bound no data port.
func errNoPort() error {
	return errs.E(errs.Internal, errs.CodeInternal, "hex: the data port is not bound")
}
