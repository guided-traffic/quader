package iface

import "net/http"

// The routes of the interface on the main installation's default endpoint
// (R-BAS-008, Q-BAS-25). The Bastion token is the Authorization: Bearer
// credential on these routes.
const (
	// PathPrefix starts every interface route. A request below it is an interface
	// request; it is part of /api/v1/, so the Bastion itself never serves it
	// (R-BAS-003).
	PathPrefix = "/api/v1/bastion/"
	// PathHandshake is GET: interface version, identity and token expiry, the main
	// installation's state (R-BAS-010).
	PathHandshake = "/api/v1/bastion/handshake"
	// PathCheck is POST: a caller's credential and its read shape on repositories
	// (R-BAS-011).
	PathCheck = "/api/v1/bastion/check"
	// PathFeed is GET with the query parameters [QueryAfter] and [QueryLimit]: the
	// revocation feed (R-BAS-015).
	PathFeed = "/api/v1/bastion/feed"
	// PathDownloads is POST: download events served from the Bastion's cache
	// (R-BAS-016).
	PathDownloads = "/api/v1/bastion/downloads"
	// PathCatalogue is GET with [QueryAfter] (a [CatalogueChange.Seq], 0 for the start) and [QueryLimit]: the change
	// list of the registration's public catalogue, a [CatalogueChanges] (R-BAS-101).
	PathCatalogue = "/api/v1/bastion/catalogue"
	// PathCatalogueDocument is GET with [QueryPath], a [CataloguePath] in its text form: one document of the catalogue,
	// gzip-compressed, as [CatalogueDocumentMediaType], with the raw bytes' SHA-256 as its ETag (R-BAS-101).
	PathCatalogueDocument = "/api/v1/bastion/catalogue/document"
	// PathCatalogueDocuments is POST with a [CatalogueBatch]: several documents in one answer of frames
	// ([CatalogueBatchMediaType], [ReadCatalogueFrame]), the round trip the sync of a whole catalogue saves (R-BAS-101).
	PathCatalogueDocuments = "/api/v1/bastion/catalogue/documents"
	// PathCataloguePublic is GET: the public set of the registration's catalogue, a [CataloguePublic] (R-BAS-101).
	PathCataloguePublic = "/api/v1/bastion/catalogue/public"
)

// The query parameters of [PathFeed], [PathCatalogue] and [PathCatalogueDocument].
const (
	QueryAfter = "after"
	QueryLimit = "limit"
	QueryPath  = "path"
)

// The operation names of the interface: the operation label of
// quader_bastion_interface_requests_total on the main installation (R-BAS-008) and
// the kind of quader_bastion_main_requests_total on the Bastion for the
// non-forwarded ones (R-BAS-040).
const (
	OperationHandshake = "handshake"
	OperationCheck     = "check"
	OperationFeed      = "feed"
	OperationDownloads = "downloads"
	// OperationCatalogue names the catalogue's routes together: one kind of request of the web interface's sync.
	OperationCatalogue = "catalogue"
)

// Route is one route of the interface: its path as a Bastion spells it, its one method and its operation.
type Route struct {
	Path, Method, Operation string
}

// Routes returns the routes of the interface. The main installation answers a request of a Bastion below [PathPrefix] on these alone, as
// spelled here (R-BAS-008).
func Routes() []Route {
	return []Route{
		{PathHandshake, http.MethodGet, OperationHandshake},
		{PathCheck, http.MethodPost, OperationCheck},
		{PathFeed, http.MethodGet, OperationFeed},
		{PathDownloads, http.MethodPost, OperationDownloads},
		{PathCatalogue, http.MethodGet, OperationCatalogue},
		{PathCataloguePublic, http.MethodGet, OperationCatalogue},
		{PathCatalogueDocument, http.MethodGet, OperationCatalogue},
		{PathCatalogueDocuments, http.MethodPost, OperationCatalogue},
	}
}

// RouteAt returns the route of an escaped path, false for a path that is none as spelled.
func RouteAt(escaped string) (Route, bool) {
	for _, r := range Routes() {
		if r.Path == escaped {
			return r, true
		}
	}
	return Route{}, false
}

// The families of the mirrored URL space (R-BAS-003, R-BAS-018). The Bastion
// serves a path only below one of them: /api/<format>/<projectKey>/<repoKey>/…
// (every path below /api/ except /api/v1/…) and /files/<projectKey>/<repoKey>/….
const (
	// FilesPrefix is the raw transfer family of INV-6.
	FilesPrefix = "/files/"
	// LinkPrefix is the link route below it, /files/-/<link>/<name> (storage.md R-STOR-113, R-BAS-139): the link in the path is the
	// request's one credential, and "-" is no project key, so no repository address starts so.
	LinkPrefix = "/files/-/"
	// APIPrefix is the family of the package protocols; its management API
	// sub-tree is [APIv1Prefix].
	APIPrefix = "/api/"
	// APIv1Prefix is the management API, which the Bastion never serves.
	APIv1Prefix = "/api/v1/"
)
