package nuget

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
)

// The names of the routes (R-NUGET-028): the handler name of the metrics and the request
// log, "nuget.<resource>" and, after a dot, the operation.
const (
	routeIndex             = "nuget.index"
	routeFlatIndex         = "nuget.flatcontainer.index"
	routeNupkg             = "nuget.flatcontainer.nupkg"
	routeNuspec            = "nuget.flatcontainer.nuspec"
	routeEmbedded          = "nuget.flatcontainer.embedded"
	routeReadme            = "nuget.flatcontainer.readme"
	routeRegistrationIndex = "nuget.registration.index"
	routeRegistrationPage  = "nuget.registration.page"
	routeRegistrationLeaf  = "nuget.registration.leaf"
	routeSearch            = "nuget.search"
	routeAutocomplete      = "nuget.autocomplete"
	routePush              = "nuget.push"
	routeDelete            = "nuget.delete"
	routeRelist            = "nuget.relist"
	routeSymbolPush        = "nuget.symbolpush"
	routeSymbols           = "nuget.symbols"

	// The v2 feed (R-NUGET-040): the handler name nuget.v2, the resource after a dot.
	routeV2Service  = "nuget.v2.service"
	routeV2Metadata = "nuget.v2.metadata"
	routeV2Entry    = "nuget.v2.entry"
	routeV2FindByID = "nuget.v2.findpackagesbyid"
	routeV2Search   = "nuget.v2.search"
	routeV2Packages = "nuget.v2.packages"
	routeV2Download = "nuget.v2.download"
	routeV2Push     = "nuget.v2.push"
	routeV2Delete   = "nuget.v2.delete"
)

// buildRoutes is the whole endpoint map of R-NUGET-001 and R-NUGET-040, written once with the
// name of every handler, each in a file of its own (handlers_<topic>.go).
//
// A route name is the handler name of R-NUGET-028 ("nuget.index", "nuget.flatcontainer", …)
// and, after a dot, the operation: "nuget.flatcontainer.nupkg". The request log and the
// metrics name the handler of a request by it.
//
// The writes are Classes local, so that a remote repository answers 405 and the dispatcher
// routes a write addressed to a virtual repository to its deployment target (R-NUGET-019).
// The reads stay open to every class the format supports. Every write is an API-key route:
// the authentication stage examines X-NuGet-ApiKey on it, and on no other (R-NUGET-012).
//
// Every route is wrapped by [Format.op], which records the access-log fields of R-NUGET-002.
func (f *Format) buildRoutes() []formats.Route {
	const (
		read   = formats.ActionRead
		deploy = formats.ActionDeploy
		del    = formats.ActionDelete
	)
	// wiki declares a route that serves wiki content only (R-AUTHZ-034).
	wiki := func(r formats.Route) formats.Route { r.Wiki = true; return r }
	route := func(name, method, tmpl string, kind formats.RouteKind, action formats.Action,
		match func(string) (formats.Params, bool), examples []string, h formats.HandlerFunc,
	) formats.Route {
		r := formats.Route{
			Name: name, Method: method, Template: tmpl, Examples: examples, Action: action, Kind: kind,
			Match: match, Handler: f.op(h),
		}
		if action != read {
			r.Classes = []formats.Class{formats.Local}
			r.APIKey = true
		}
		return r
	}
	const (
		pkg  = "acme.widgets"
		ver  = "1.2.3"
		leaf = "v3/flatcontainer/" + pkg + "/" + ver + "/"
	)
	hiveExamples := func(suffix string) []string {
		out := make([]string, 0, len(hives()))
		for _, h := range hives() {
			out = append(out, "v3/"+h+"/"+pkg+"/"+suffix)
		}
		return out
	}
	return []formats.Route{
		// The service index at its three spellings (R-NUGET-001, R-NUGET-002).
		route(routeIndex, http.MethodGet, "/v3[/[index.json]]", formats.Computed, read,
			matchIndex, []string{"v3", "v3/", "v3/index.json"}, f.handleIndex),

		// The flat container (R-NUGET-008).
		route(routeFlatIndex, http.MethodGet, "/v3/flatcontainer/{id}/index.json", formats.Metadata, read,
			matchFlatIndex, []string{"v3/flatcontainer/" + pkg + "/index.json", "v3/flatcontainer/Acme.Widgets/index.json"}, f.handleFlatIndex),
		route(routeNupkg, http.MethodGet, "/v3/flatcontainer/{id}/{version}/{id}.{version}.nupkg", formats.Download, read,
			flatFile(hasSuffixFold(nupkgSuffix)), []string{leaf + pkg + "." + ver + ".nupkg", "v3/flatcontainer/ACME.Widgets/1.2.3.0/acme.widgets.1.2.3.nupkg"}, f.handleNupkg),
		route(routeNuspec, http.MethodGet, "/v3/flatcontainer/{id}/{version}/{id}.nuspec", formats.Download, read,
			flatFile(hasSuffixFold(nuspecSuffix)), []string{leaf + pkg + ".nuspec"}, f.handleNuspec),
		// The icon and the license are artifacts metadata, read out of the stored package (R-NUGET-024, Q-NUGET-136): a Metadata route,
		// no download of the package.
		route(routeEmbedded, http.MethodGet, "/v3/flatcontainer/{id}/{version}/{icon|license}", formats.Metadata, read,
			flatFile(isEmbeddedArtifact), []string{leaf + "icon", leaf + "license"}, f.handleEmbedded),
		// The README is wiki content (R-NUGET-024, R-AUTHZ-034): the dispatcher refuses a caller who may read nothing of the repository's
		// wiki, and the handler asks the wiki of the package (embeddedIn).
		wiki(route(routeReadme, http.MethodGet, "/v3/flatcontainer/{id}/{version}/readme", formats.Metadata, read,
			flatFile(isReadme), []string{leaf + "readme"}, f.handleEmbedded)),

		// The registrations, in the three hives (R-NUGET-009).
		route(routeRegistrationIndex, http.MethodGet, "/v3/{hive}/{id}/index.json", formats.Metadata, read,
			matchRegistrationIndex, hiveExamples("index.json"), f.handleRegistrationIndex),
		route(routeRegistrationPage, http.MethodGet, "/v3/{hive}/{id}/page/{lower}/{upper}.json", formats.Metadata, read,
			matchRegistrationPage, hiveExamples("page/1.0.0/2.0.0.json"), f.handleRegistrationPage),
		route(routeRegistrationLeaf, http.MethodGet, "/v3/{hive}/{id}/{version}.json", formats.Metadata, read,
			matchRegistrationLeaf, hiveExamples("1.2.3.json"), f.handleRegistrationLeaf),

		// Search and autocomplete (R-NUGET-010, R-NUGET-011): volatile, never cached.
		route(routeSearch, http.MethodGet, "/v3/search", formats.Volatile, read,
			matchResource(resSearch), []string{"v3/search"}, f.handleSearch),
		route(routeAutocomplete, http.MethodGet, "/v3/autocomplete", formats.Volatile, read,
			matchResource(resAutocomplete), []string{"v3/autocomplete"}, f.handleAutocomplete),

		// Push, unlist, relist and the symbol push (R-NUGET-006, R-NUGET-007, R-NUGET-020).
		route(routePush, http.MethodPut, "/v3/package[/]", formats.Upload, deploy,
			matchPublish(resPackage), []string{"v3/package", "v3/package/"}, f.handlePush),
		route(routeDelete, http.MethodDelete, "/v3/package/{id}/{version}", formats.Delete, del,
			matchPackageVersion, []string{"v3/package/" + pkg + "/" + ver, "v3/package/Acme.Widgets/1.2.3.0"}, f.handleDelete),
		route(routeRelist, http.MethodPost, "/v3/package/{id}/{version}", formats.Admin, deploy,
			matchPackageVersion, []string{"v3/package/" + pkg + "/" + ver, "v3/package/Acme.Widgets/1.2.3.0"}, f.handleRelist),
		route(routeSymbolPush, http.MethodPut, "/v3/symbolpackage[/]", formats.Upload, deploy,
			matchPublish(resSymbolPackage), []string{"v3/symbolpackage", "v3/symbolpackage/"}, f.handleSymbolPush),

		// The vulnerability information (R-VULN-018, R-NUGET-023): the page differs between callers in the copies of claimed names alone.
		route(routeVulnIndex, http.MethodGet, "/v3/vulnerabilities/index.json", formats.Computed, read,
			matchVulnIndex, []string{"v3/vulnerabilities/index.json"}, f.handleVulnIndex),
		// The page is quader.json in mode local, an upstream's in mode upstream (R-NUGET-023).
		route(routeVulnPage, http.MethodGet, "/v3/vulnerabilities/{name}.json", formats.Computed, read,
			matchVulnPage, []string{"v3/vulnerabilities/quader.json", "v3/vulnerabilities/base.json"}, f.handleVulnPage),

		// The symbol server (R-NUGET-021, P1): the key is <file>/<index>/<file>.
		route(routeSymbols, http.MethodGet, "/v3/symbols/{key...}", formats.Download, read,
			matchSymbolKey, []string{"v3/symbols/acme.widgets.pdb/0123456789abcdef0123456789abcdefFFFFFFFF/acme.widgets.pdb"}, f.handleSymbols),

		// The v2 feed of the same packages (R-NUGET-040, P2): its two documents are the same for every caller, its queries volatile
		// (handlers_v2.go); the download, the push and the delete are the handlers of v3.
		route(routeV2Service, http.MethodGet, "/v2[/]", formats.Computed, read,
			matchV2Root, []string{"v2", "v2/"}, f.handleV2Service),
		route(routeV2Metadata, http.MethodGet, "/v2/$metadata", formats.Computed, read,
			matchV2Resource("$metadata"), []string{"v2/$metadata"}, f.handleV2Metadata),
		route(routeV2Entry, http.MethodGet, "/v2/Packages(Id='{id}',Version='{version}')", formats.Volatile, read,
			matchV2Key, []string{"v2/Packages(Id='" + pkg + "',Version='" + ver + "')", "v2/Packages(Id='Acme.Widgets',Version='1.2.3.0')"},
			f.handleV2(odata.PackageByKey)),
		route(routeV2FindByID, http.MethodGet, "/v2/FindPackagesById[()]", formats.Volatile, read,
			matchV2Resource("FindPackagesById()", "FindPackagesById"), []string{"v2/FindPackagesById()", "v2/FindPackagesById"},
			f.handleV2(odata.FindPackagesByID)),
		route(routeV2Search, http.MethodGet, "/v2/Search()", formats.Volatile, read,
			matchV2Resource("Search()"), []string{"v2/Search()"}, f.handleV2(odata.Search)),
		route(routeV2Packages, http.MethodGet, "/v2/Packages[()]", formats.Volatile, read,
			matchV2Resource("Packages()", "Packages"), []string{"v2/Packages()", "v2/Packages"}, f.handleV2(odata.Packages)),
		route(routeV2Download, http.MethodGet, "/v2/package/{id}/{version}", formats.Download, read,
			matchV2Download, []string{"v2/package/" + pkg + "/" + ver, "v2/package/Acme.Widgets/1.2.3.0"}, f.handleNupkg),
		route(routeV2Push, http.MethodPut, "/v2[/][package[/]]", formats.Upload, deploy,
			matchV2Push, []string{"v2", "v2/", "v2/package", "v2/package/"}, f.handlePush),
		route(routeV2Delete, http.MethodDelete, "/v2/{id}/{version}", formats.Delete, del,
			matchV2Delete, []string{"v2/" + pkg + "/" + ver, "v2/Acme.Widgets/1.2.3.0"}, f.handleDelete),
	}
}

// op wraps a handler: it records the access-log fields of the request (R-NUGET-002). The
// counters of R-NUGET-028 are added where the handlers that feed them are written.
func (f *Format) op(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		recordClientFacts(rq.Request)
		return h(ctx, rq, w)
	}
}
