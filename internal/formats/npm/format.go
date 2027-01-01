// Package npm is the npm registry format (R-NPM-001 to R-NPM-048): the routes
// below /api/npm/<projectKey>/<repoKey>/, the classification of paths, the storage hooks, the
// publish of a version and the native error shape, for the three classes. The local
// repository's protocol and its publish, the documents, the tarball downloads, the
// dist-tags, unpublish and the identity endpoints are in the handler files that
// render them (routes.go lists every handler); the remote class is the adapter of
// remote.go with the handlers of handlers_remote.go, the virtual class the adapter
// of virtual.go with handlers_virtual.go.
//
// Like every format it imports the format contract and almost nothing else
// (R-ARCH-008): its tables are reached through the [Store] port, its generic
// package rows through the PackageWriter of the hook, and the core through
// Host. The leaf packages hold the parts that need no host: name (R-NPM-002),
// semver, manifest and tarball (R-NPM-007), publish (the streaming reader of the
// request body) and rows (the values of the data port).
package npm

import (
	"net/http"
	"reflect"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name.
const ID formats.ID = "npm"

// Layout is the name of the one layout of the format (R-NPM-006): a tarball lives
// on its canonical path and nowhere else.
const Layout = "npm"

// MaxDocumentBytes bounds a package document held in memory: four times the 31.5 MB
// document of the largest package measured in Q-NPM-5 (plan D-8).
const MaxDocumentBytes = 128 << 20

// Format implements formats.Format for npm.
type Format struct {
	formats.Base
	routes   []formats.Route
	replicas replicas
	ports    replicas
	exposure *exposure
	// skippedExternal holds the keys of npm.externalDependencies whose loss this process has logged (externalSkipped).
	skippedExternal sync.Map
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	f.exposure = newExposure()
	return f
}

// Descriptor returns the catalog entry of R-REPO-003 and the contract facts.
func (f *Format) Descriptor() formats.Descriptor {
	metadataTTL, notFoundTTL := 7200, 1800
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "npm",
			Wiki:             true, // the README is wiki content (R-AUTHZ-034, R-NPM-010)
			Classes:          []formats.Class{formats.Local, formats.Remote, formats.Virtual},
			Layout:           Layout,
			ProtocolBasePath: "/api/npm/{project}/{key}/",
			// The public registry is the one preset of the remote class (R-NPM-023, R-REPO-062); the probe of
			// the upstream test is its ping endpoint (R-REPO-024).
			UpstreamPresets: []catalog.UpstreamPreset{
				{ID: "npmjs", DisplayName: "npm public registry", URL: "https://registry.npmjs.org/", Default: true},
			},
			ProbePath: "-/ping",
			// The notice of an audit that left names out (R-NPM-005, R-NPM-038), which npm prints as "npm notice": a Bastion passes
			// an answer of the main installation on with the headers of an allowlist, the format's replay headers among them
			// (bastion.md R-BAS-099 row 5). npm prints the member error of a refusal's body (measured 2026-11-26, Q-BAS-337), and
			// its audits are read routes that take a body (R-NPM-038): the bulk advisories of npm 7 on, and the legacy audit,
			// quick and full, that npm falls back to (bastion.md R-BAS-095).
			Bastion: catalog.BastionFacts{
				ReplayHeaders: []string{"Npm-Notice"},
				ErrorShape:    catalog.ShapeNPM,
				ReadWithBody: []catalog.BodyRoute{
					{Method: http.MethodPost, Template: "/-/npm/v1/security/advisories/bulk"},
					{Method: http.MethodPost, Template: "/-/npm/v1/security/audits"},
					{Method: http.MethodPost, Template: "/-/npm/v1/security/audits/quick"},
				},
			},
			DefaultMetadataTTLSeconds: &metadataTTL,
			DefaultNotFoundTTLSeconds: &notFoundTTL,
			PatternSubject:            formats.SubjectName,
			PackageNames:              true,
			// A scope, "@acme" of "@acme/ui", has a page of its own; an unscoped name has none (R-UI-220, Q-UI-1290).
			Namespaces:      &catalog.NamespaceRule{Kind: catalog.NamespaceScope, Separator: "/", Marker: "@"},
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A published version is never replaced, and a packument lists the versions of every member (R-REPO-048).
			VersionsFixed: true,
			// A local repository of npm holds package ownership enforced until its
			// document says otherwise (R-AUTHZ-018, Q-AUTHZ-2).
			OwnershipDefault: catalog.OwnershipEnforce,
			SettingsSchema:   settingsSchema,
			// npm always compares the announced digest (R-REPO-041, R-NPM-025).
			ChecksumAlwaysVerified: true,
			// A tarball is answered from the remote engine's answer and never read back from the store, so the remote can pass it through
			// (R-REPO-044, Q-REPO-595).
			PassThrough: true,
		},
		ContractVersion: formats.ContractVersion,
		VersionFetch:    formats.FetchLeadFile, // the tarball; the provenance bundle beside it is none (R-API-079)
		// The requests that name one version without fetching its tarball (R-REPO-065, Q-NPM-89). The package document lists every
		// version and is none; the clients read it and then fetch the tarball themselves.
		Probes: []formats.ProbeRoute{
			{Route: "npm.version.get", Method: http.MethodGet, What: "the version document of a package, by its number or a dist-tag"},
			{Route: "npm.version.get", Method: http.MethodHead, What: "a HEAD of the version document"},
			{Route: "npm.tarball.get", Method: http.MethodHead, What: "a HEAD of the tarball"},
		},
		// The upstream catalogue (remote-curation.md R-CUR-007, formats/npm.md R-NPM-049): the registry's search, the scopes of the
		// public registry through its replication host, the full package document (catalogue.go).
		Catalogue:    formats.CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{"scope"}},
		VersionCanon: versionCanon{},
		DownloadUnit: formats.DownloadUnitVersion, // a version's files one caller fetches at once (R-OPS-049)
		Names:        names{},
		// One name of its look-alikes, which differ by case, -, _ and . alone (R-NPM-002).
		Fold:             &catalog.NameFold{Key: name.Fold, Exact: true},
		Clients:          clients(),
		PropertyPrefix:   "npm.",
		MaxDocumentBytes: MaxDocumentBytes,
		// npm always compares the announced digest (R-REPO-041, R-NPM-025).
		VerifyAnnouncedDigests: true,
		// The bounds R-NPM-007 and R-ARCH-028 give a package.json: 1 MiB, nesting depth
		// 64, compression ratio 100:1. The entry count and the unpacked size of a
		// publish are npm.publish.max_tar_entries and max_unpacked_size, which are above
		// the defaults of an inspection, so they are not tightened here.
		Limits:   untrusted.Limits{ManifestEntryBytes: 1 << 20, JSONDepth: 64, Ratio: 100},
		DataPort: reflect.TypeFor[Store](),
		// A remote fill replaces a stored document without raising a package row, so it
		// signals the early eviction of merged documents itself (R-REPO-020); every other
		// change of a package is signalled by the writer (Q-ARCH-259).
		NotifyAreas: []string{catalog.MetadataChangedArea},
		// A remote's fill records each package document's versions and search columns; the cache cleanup takes them with the document
		// (storage.md R-STOR-045, remote.go DropDocumentRows).
		DocumentRows: true,
	}
}

// names is the package-name rule of R-AUTHZ-005 for npm: a name is exact and case
// sensitive, so normalizing is validating (name.Parse); a pattern that holds
// characters no name has stays as it was written.
type names struct{}

func (names) Normalize(s string) (string, bool) {
	n, err := name.Parse(s)
	if err != nil {
		return "", false
	}
	return n.String(), true
}

// versionCanon is the canonical form of an npm version (R-CUR-006, R-NPM-049): the SemVer text as the package document writes it,
// which semver.Parse accepts; a range, a dist-tag or a "v" prefix is no version.
type versionCanon struct{}

func (versionCanon) Canonical(v string) (string, bool) {
	if _, err := semver.Parse(v); err != nil {
		return "", false
	}
	return v, true
}

// Routes returns the endpoint map of R-NPM-001.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves the escaped path to a route. The package name the matchers found
// is decoded here, exactly once, and validated as a name to look up (R-NPM-002):
// a malformed name never reaches a handler, whichever route it is for.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	r, p, err := formats.MatchRoutes(f.routes, method, escapedPath)
	if err != nil {
		return nil, nil, err
	}
	if raw, ok := p["name"]; ok {
		n, err := name.ParseEscaped(raw)
		if err != nil {
			return nil, nil, err
		}
		p["name"] = n.String()
	}
	return r, p, nil
}

// Classify is the request descriptor of R-NPM-003 for a canonical path. A path it
// cannot classify is metadata, which costs a refetch and never freezes a package
// list (R-REPO-003).
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Path == "" {
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	segs := strings.Split(p.Path, "/")
	if segs[0] == "-" { // a protocol operation
		if isAudit(p.Path) || isIdentity(p.Path) { // forwarded and never cached (R-NPM-038, R-NPM-019)
			return formats.PathInfo{Kind: formats.PathVolatile}
		}
		if _, search := matchOp("v1", "search")(p.Path); search { // an answer per caller, never cached (R-NPM-037)
			return formats.PathInfo{Kind: formats.PathVolatile}
		}
		// The keys and a version's attestations are documents a remote stores (R-SIG-028); the attestations belong to their version.
		if _, external := matchExternal(p.Path); external { // a file a generic remote serves (R-NPM-034)
			return formats.PathInfo{Kind: formats.Content}
		}
		if n, version, keys, ok := signaturePath(p.Path); ok {
			if keys {
				return formats.PathInfo{Kind: formats.PathMetadata}
			}
			return formats.PathInfo{Kind: formats.PathMetadata, Package: n.String(), Version: version}
		}
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	text, rest := segs[0], segs[1:]
	if strings.HasPrefix(text, "@") && len(segs) > 1 {
		text, rest = segs[0]+"/"+segs[1], segs[2:]
	}
	n, err := name.Parse(text)
	if err != nil {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	info := formats.PathInfo{Kind: formats.PathMetadata, Package: n.String()}
	switch {
	case len(rest) == 1: // a version or a dist-tag
		if _, ok := semver.ParseCanonical(rest[0]); ok {
			info.Version = rest[0]
		}
	case len(rest) == 2 && rest[0] == "-": // a tarball or a provenance bundle
		info.Kind = formats.Content
		for _, suffix := range []string{tarballSuffix, sigstoreSuffix} {
			if v, ok := VersionOfFile(n, rest[1], suffix); ok {
				info.Version = v
				break
			}
		}
	case len(rest) > 1:
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	return info
}

// PackageDocumentPath is the package document "n" of R-NPM-003: its canonical path
// is the normalized package name.
func (f *Format) PackageDocumentPath(pkg string) (formats.Path, bool) {
	n, err := name.Parse(pkg)
	if err != nil {
		return formats.Path{}, false
	}
	return formats.Path{Path: n.String()}, true
}

// PackageDocumentRewrite implements formats.DocumentRewriter: the document of a normalized name is the name itself.
func (f *Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{{Pattern: `(?s)^(.+)$`, Replacement: `\1`}}
}

// clients are the native clients of the acceptance matrix (R-NPM-045).
func clients() []formats.Client {
	return []formats.Client{
		{ID: "npm", DisplayName: "npm"},
		{ID: "pnpm", DisplayName: "pnpm"},
		{ID: "yarn", DisplayName: "Yarn Berry (2 and later)"},
		{ID: "yarn-classic", DisplayName: "Yarn Classic (1.x)"},
	}
}
