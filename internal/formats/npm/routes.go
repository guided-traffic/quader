package npm

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// buildRoutes is the whole endpoint map of R-NPM-001, written once with the name of
// every handler, so that a work package that adds a handler adds a handler file and
// never edits this table (handlers_*.go).
//
// The classes of the table are all classes of the format, except for the writes: they
// are Classes local, so that a remote repository answers 405 npm_class_not_writable
// and the dispatcher routes a write addressed to a virtual repository to its
// deployment target (R-NPM-029). The reads stay open to every class.
//
// Every route is wrapped by [Format.op], which records the access-log fields of
// R-NPM-005 and counts the request (R-NPM-044).
func (f *Format) buildRoutes() []formats.Route {
	const (
		read   = formats.ActionRead
		deploy = formats.ActionDeploy
		del    = formats.ActionDelete
	)
	route := func(id, method, tmpl string, kind formats.RouteKind, action formats.Action,
		match func(string) (formats.Params, bool), examples []string, h formats.HandlerFunc,
	) formats.Route {
		r := formats.Route{
			Name: "npm." + id, Method: method, Template: tmpl, Examples: examples, Action: action, Kind: kind,
			Match: match, Handler: f.op(id, h),
		}
		if action != read {
			r.Classes = []formats.Class{formats.Local}
		}
		return r
	}
	names := []string{"lodash", "@acme%2fui", "@acme/ui", "%40acme%2Fui"}
	with := func(suffix string) []string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = n + suffix
		}
		return out
	}
	// The tarball route declares no ClientDigest, so it never hands a download to a signed link of the object store: Yarn 4 installs a
	// tarball without comparing it with dist.integrity of the package document (its npm fetcher checks nothing, and its lockfile's
	// checksum is only the one it wrote at an earlier install), shown by the case of 2026-11-22 with a link whose object was altered in
	// the bucket, which npm 12, pnpm 12 and Yarn 1 refused (storage.md R-STOR-071, the format's row there; Q-STOR-354).
	tarball := route("tarball.get", http.MethodGet, "/{name}/-/{file}", formats.Download, read,
		matchName(tailTarball), with("/-/ui-1.2.0.tgz"), f.handleTarball)
	return []formats.Route{
		// The registry URL itself answers 200 {} (R-NPM-001).
		route("root", http.MethodGet, "/", formats.Computed, read, matchRoot, []string{""}, f.handleRoot),

		// Documents, versions and tarballs (R-NPM-010, R-NPM-011, R-NPM-014, R-NPM-015).
		route("document.get", http.MethodGet, "/{name}", formats.Metadata, read,
			matchName(tailDocument), names, f.handleDocument),
		route("version.get", http.MethodGet, "/{name}/{version-or-tag}", formats.Metadata, read,
			matchName(tailVersion), with("/1.2.0"), f.handleVersion),
		tarball,

		// Publish and the metadata update that shares its path (R-NPM-007, R-NPM-018).
		route("publish", http.MethodPut, "/{name}", formats.Upload, deploy,
			matchName(tailDocument), names, f.handlePublish),

		// Unpublish (R-NPM-017): the revisioned writes need delete and the current rev.
		route("unpublish.put", http.MethodPut, "/{name}/-rev/{rev}", formats.Delete, del,
			matchName(tailRev), with("/-rev/3-abc"), f.handleUnpublishPut),
		route("unpublish.delete", http.MethodDelete, "/{name}/-rev/{rev}", formats.Delete, del,
			matchName(tailRev), with("/-rev/3-abc"), f.handleUnpublishPackage),
		route("unpublish.tarball", http.MethodDelete, "/{name}/-/{file}/-rev/{rev}", formats.Delete, del,
			matchName(tailTarballRev), with("/-/ui-1.2.0.tgz/-rev/3-abc"), f.handleUnpublishTarball),

		// Dist-tags (R-NPM-016): the read is a document, the writes change what clients install.
		route("disttags.get", http.MethodGet, "/-/package/{name}/dist-tags", formats.Metadata, read,
			packageOp(tailDistTags), []string{"-/package/lodash/dist-tags", "-/package/@acme%2fui/dist-tags", "-/package/@acme/ui/dist-tags"}, f.handleDistTags),
		route("disttag.put", http.MethodPut, "/-/package/{name}/dist-tags/{tag}", formats.Admin, deploy,
			packageOp(tailDistTag), []string{"-/package/lodash/dist-tags/next", "-/package/@acme%2fui/dist-tags/next"}, f.handleDistTagSet),
		route("disttag.delete", http.MethodDelete, "/-/package/{name}/dist-tags/{tag}", formats.Admin, deploy,
			packageOp(tailDistTag), []string{"-/package/lodash/dist-tags/next", "-/package/@acme%2fui/dist-tags/next"}, f.handleDistTagDelete),

		// Identity (R-NPM-019). Both answer by who asks (a 401 for the anonymous caller, the caller's name), so
		// they are Volatile: a Computed route is the same for every caller that may read everything, which a
		// Bastion relies on (R-BAS-013, kit check 12).
		route("ping", http.MethodGet, "/-/ping", formats.Volatile, read, matchOp("ping"), []string{"-/ping"}, f.handlePing),
		route("whoami", http.MethodGet, "/-/whoami", formats.Volatile, read, matchOp("whoami"), []string{"-/whoami"}, f.handleWhoami),

		// The security audit (R-NPM-038): forwarded and never cached, and a read of every
		// class, so the dispatcher sends a virtual repository's audit to no deployment
		// target; npm 6's endpoints answer 501.
		route("audit.bulk", http.MethodPost, "/-/npm/v1/security/advisories/bulk", formats.Volatile, read,
			matchOp(auditBulkOp()...), []string{auditBulkPath}, f.handleAudit),
		route("audit.legacy", http.MethodPost, "/-/npm/v1/security/audits[/quick]", formats.Volatile, read,
			matchAuditLegacy, []string{"-/npm/v1/security/audits", "-/npm/v1/security/audits/quick"}, f.handleAuditLegacy),

		// The keys of the registry and the attestations of a version (signatures.md R-SIG-028): documents of every class, the same for
		// every caller who may read them, so a Bastion keeps them as shared (R-SIG-033).
		route("keys.get", http.MethodGet, "/-/npm/v1/keys", formats.Metadata, read, matchKeys, []string{KeysPath}, f.handleKeys),
		// The bundle is a stored file, read as a document of its version (Q-ARCH-140600).
		readsAsDocument(route("attestations.get", http.MethodGet, "/-/npm/v1/attestations/{name}@{version}", formats.Metadata, read, matchAttestations,
			[]string{"-/npm/v1/attestations/lodash@1.0.0", "-/npm/v1/attestations/@acme%2fui@1.2.0", "-/npm/v1/attestations/@acme/ui@1.2.0"},
			f.handleAttestations), "the attestations of a version, its stored Sigstore bundle", "R-SIG-028"),

		// npm login and logout (R-NPM-020, R-NPM-021): identity routes, whose caller logs in and may hold no right on the
		// repository yet; the host's command-line login answers them (ADR-334).
		identity(route("login.web", http.MethodPost, "/-/v1/login", formats.Volatile, read, matchOp("v1", "login"),
			[]string{"-/v1/login"}, f.handleLoginWeb)),
		identity(route("login.legacy", http.MethodPut, "/-/user/org.couchdb.user:{name}", formats.Volatile, read, matchLegacyLogin,
			[]string{"-/user/org.couchdb.user:alice", "-/user/org.couchdb.user:alice%40example.com"}, f.handleLegacyLogin)),
		identity(route("user.get", http.MethodGet, "/-/user/org.couchdb.user:{name}", formats.Volatile, read, matchLegacyLogin,
			[]string{"-/user/org.couchdb.user:alice"}, f.handleUser)),
		identity(route("logout", http.MethodDelete, "/-/user/token/{token}", formats.Volatile, read, matchLogout,
			[]string{"-/user/token/abc"}, f.handleLogout)),

		// The search (R-NPM-037): an answer per caller, never cached, of every class.
		route("search", http.MethodGet, "/-/v1/search", formats.Volatile, read, matchOp("v1", "search"), []string{"-/v1/search"}, f.handleSearch),

		// The external dependencies of a virtual repository (R-NPM-034): a file a generic remote of its project serves, handed to that
		// remote's route at /files/ and decided for the caller there (ADR-525); 404 on a local or remote repository.
		route("external.get", http.MethodGet, "/-/external/{remote}/{path...}", formats.Download, read, matchExternal,
			[]string{"-/external/ext-tarballs/widget-1.0.0.tgz", "-/external/ext-tarballs/releases/v1/widget.tgz"}, f.handleExternal),

		// What npm defines and quader does not implement (R-NPM-043): 404 for a GET, PUT
		// and DELETE, 501 for a POST, so that npm's fetch layer, which retries a GET
		// and a PUT on a 5xx but never a POST, fails at once. The four routes share one
		// matcher, less the paths of the login routes of their method; their names carry the method.
		route("deferred.get", http.MethodGet, "/-/{deferred...}", formats.Computed, read, deferredBut(matchLegacyLogin, matchOp("v1", "search"), matchExternal),
			deferredExamples("-/user/org.couchdb.user:alice", "-/v1/search", "-/external/npm-remote/lodash"), f.handleDeferred),
		route("deferred.put", http.MethodPut, "/-/{deferred...}", formats.Admin, read, deferredBut(matchLegacyLogin),
			deferredExamples("-/user/org.couchdb.user:alice"), f.handleDeferred),
		route("deferred.delete", http.MethodDelete, "/-/{deferred...}", formats.Admin, read, deferredBut(matchLogout),
			deferredExamples("-/user/token/abc"), f.handleDeferred),
		route("deferred.post", http.MethodPost, "/-/{deferred...}", formats.Admin, read, deferredBut(matchOp("v1", "login")),
			deferredExamples("-/v1/login"), f.handleDeferred),
	}
}

// identity marks a route of npm's own login command (ADR-334).
func identity(r formats.Route) formats.Route {
	r.Identity = true
	return r
}

func readsAsDocument(r formats.Route, what, decided string) formats.Route {
	r.ContentAsDocument = formats.ContentAsDocument{What: what, Decided: decided}
	return r
}

// deferredBut is matchDeferred without the paths other routes of the method serve.
func deferredBut(served ...func(string) (formats.Params, bool)) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		for _, s := range served {
			if _, ok := s(escaped); ok {
				return nil, false
			}
		}
		return matchDeferred(escaped)
	}
}

// deferredExamples are paths of the endpoints of R-NPM-043: the login, user and token paths of the methods the login routes do not
// serve, the search endpoint for the methods but GET, the OIDC endpoints, the organization, team and package-access endpoints, the external-dependency path (but for GET),
// staged publishing and the listing of all packages. served are the paths another route of the method answers instead.
func deferredExamples(served ...string) []string {
	all := []string{
		"-/v1/login", "-/v1/search", "-/user/org.couchdb.user:alice", "-/user/token/abc",
		"-/npm/v1/security/advisories",
		"-/npm/v1/oidc/token/exchange/package/lodash", "-/npm/v1/tokens", "-/npm/v1/user",
		"-/org/acme/user", "-/team/acme/dev", "-/all", "-/external/npm-remote/lodash", "-/stage/package/lodash",
		"-/package/lodash/access", "-/package/@acme%2fui/visibility", "-/package/@acme/ui/collaborators",
	}
	return slices.DeleteFunc(all, func(p string) bool { return slices.Contains(served, p) })
}

// op wraps a handler: it records the access-log fields of the request and counts
// it with its repository class, operation and status (R-NPM-044).
func (f *Format) op(operation string, h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		recordClientFacts(rq.Request)
		met := f.replicaOf(rq.Host).met
		if met == nil {
			return h(ctx, rq, w)
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		err := h(ctx, rq, sw)
		status := sw.status
		switch {
		case err != nil && !sw.wrote:
			status = errs.Wrap(err, "").Status()
		case status == 0:
			status = http.StatusOK
		}
		met.observe(string(rq.Repo.Class), operation, status, time.Since(start))
		return err
	}
}

// statusWriter remembers the status of the response.
type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if code >= 200 && !w.wrote {
		w.status, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.status, w.wrote = http.StatusOK, true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// handleRoot answers a GET on the registry URL with 200 {} (R-NPM-001).
func (f *Format) handleRoot(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	return writeTaggedJSON(w, rq, struct{}{})
}

// handleDeferred answers the endpoints npm defines and quader does not implement.
func (f *Format) handleDeferred(_ context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	return notImplemented(rq.Method)
}
