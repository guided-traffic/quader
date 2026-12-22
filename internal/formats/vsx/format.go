// Package vsx is the format of VS Code extension registries (formats/vsx.md R-VSX-001 to R-VSX-034): a repository is an Open VSX
// registry that VSCodium, code-server, Theia and the other editors of R-VSX-004 install extensions from, through the gallery API VS Code
// speaks and through Open VSX's REST API. The classes are local, remote and virtual.
//
//	editor ─▶ POST <repo>vscode/gallery/extensionquery          ─▶ the gallery's answer, rendered from rows (gallery.go)
//	       ─▶ GET  <repo>vscode/asset/<ns>/<ext>/<v>/<type>      ─▶ a file of the version (assets.go)
//	ovsx   ─▶ GET  <repo>api/<ns>/<ext>[/<tp>]/<v>/file/<name>   ─▶ the .vsix, fetched and checked once (remote.go, fill.go)
//	       ─▶ POST <repo>api/-/publish                           ─▶ the .vsix, checked and stored by a local (publish.go, checks.go)
//	Theia  ─▶ GET  <repo>api/<ns>/<ext>, api/v2/-/query, …       ─▶ Open VSX's documents, rendered from rows (restquery.go, restsearch.go)
//
// The leaves names, version, platform, query, vsix and sigzip hold Open VSX's rules and readers; rows holds the values that cross the data
// port. This package holds the routes (routes.go) and the stored layout (paths.go), the errors (errors.go) and the Bastion's facts
// (bastion.go), the class remote (remote.go) with its documents (documents.go), its checked files (fill.go) and its catalogue
// (catalogue.go), the class local's publish (publish.go, checks.go), reads (local.go, localsearch.go), removal and restore (delete.go),
// copy (copy.go) and namespaces (namespace.go), the commit of a stored .vsix (hooks.go), what a caller is shown (filter.go), the handlers
// (gallery.go, assets.go, restapi.go, restquery.go, restsearch.go, control.go), the class virtual's merge, search and control manifest
// (virtual.go, virtualsearch.go, virtualcontrol.go) with what every class's reads render from (listing.go), and the shapes they render
// (render.go, restrender.go), the signatures (signatures.go), the settings (settings.go) and the data port (store.go) that
// internal/formatdata/vsx implements.
package vsx

import (
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
)

// ID is the format name (Q-VSX-1).
const ID formats.ID = "vsx"

// Layout is the name of the format's one layout (R-VSX-012).
const Layout = "vsx"

// queryToken is the query parameter ovsx 1.5.0 adds its token in, beside the Authorization header, to a registry whose api/version it
// could not read or that names a release below 1.3.0 [V-doc] registry.ts tokenQuery (Q-VSX-112).
const queryToken = "token"

// The media types of the stored files and the answers.
const (
	mediaJSON = "application/json"
	mediaVSIX = "application/octet-stream"
	mediaZip  = "application/zip"
	mediaPEM  = "application/x-pem-file"
)

// Format implements formats.Format for VS Code extension repositories.
type Format struct {
	formats.Base
	routes []formats.Route
}

var (
	_ formats.Format         = (*Format)(nil)
	_ formats.StoredPather   = (*Format)(nil)
	_ formats.DownloadPather = (*Format)(nil)
)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-VSX-001: a local's facts, a remote's (remoteFacts) and a virtual's (virtualFacts). A read route
// names no class, so it serves every class the descriptor lists; writeRoutes says which class serves a publisher's routes.
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "VS Code extensions",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/vsx/{project}/{key}/",
			// Patterns, claims and rules act on the extension's ID, <namespace>.<name>, folded (R-VSX-003).
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			// An extension's namespace has a page of its own (R-UI-220).
			Namespaces: &catalog.NamespaceRule{Kind: catalog.NamespaceNamespace, Separator: "."},
			// A local ID keeps remotes away from it, and a publish passes the ownership check with the ID as the package.
			PinsAndClaims:    true,
			OwnershipDefault: catalog.OwnershipEnforce,
			// The readme is the repository's wiki, which has a level of its own (Q-VSX-73, R-AUTHZ-034).
			Wiki:           true,
			SettingsSchema: settingsSchema,
			// A publisher marks a version for the editors' pre-release channel in its .vsix, whatever its number (Q-VSX-114).
			PrereleaseFlag: prereleaseFlag,
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(),
		Names:           vsxNames{},
		PropertyPrefix:  "vsx.",
		FileProperties:  []string{propPlatform},
		// A download of any platform's .vsix is a fetch of the version: each is the whole version for its platform (R-VSX-001).
		VersionFetch: formats.FetchAnyFile,
		DataPort:     reflect.TypeFor[Store](),
		// ovsx adds its token to the query beside the header where it could not read api/version (Q-VSX-112): refused, never read.
		QueryCredential: queryToken,
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// propPlatform is the property of a stored .vsix that names its target platform.
const propPlatform = "vsx.targetPlatform"

// Routes returns the endpoint map of R-VSX-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-VSX-002): a path outside the table is 404, a method a
// path does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// limits are the bounds of an untrusted input of the format (R-ARCH-028).
func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

// vsxNames is the format's name rule (R-VSX-003): an extension ID folded, as Open VSX compares IDs without case; a string that is no ID
// is refused unless it holds a pattern character, which passes through folded.
type vsxNames struct{}

func (vsxNames) Normalize(name string) (string, bool) {
	if id, err := names.ParseID(name); err == nil {
		return id.Fold(), true
	}
	if strings.ContainsAny(name, `*?[]{},!\`) {
		return names.Fold(name), true
	}
	return "", false
}
