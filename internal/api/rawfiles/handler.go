// Package rawfiles serves /files/{repoKey}/{path} (R-API-025, R-STOR-007,
// R-STOR-012, R-STOR-013, R-STOR-017, R-STOR-018): the raw transfer of a repository
// without a format protocol. The handler is thin: it parses the request, calls
// internal/files, which decides and does, and turns the result into the headers
// and the status of the specification. The management API's items operations are
// in internal/api/v1.
//
// Errors are problem details; a response whose body is stored content, or a page
// rendered from it, is written through httpserver.ContentWriter, which sets the
// content headers of R-ARCH-007 and checks them again at the status line. The
// content response itself (validators, conditional requests, ranges, digests) is
// internal/api/edge's, which the format routes share. The package imports no
// entry point of the management API.
package rawfiles

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/downloadlinks"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// Prefix is the path every route of the handler lies below.
const Prefix = "/files/"

// Options configure [New].
type Options struct {
	Service *files.Service
	// Decider is the decision point a request begins its index on (R-AUTHZ-015).
	Decider authz.Decider
	// Credentials authenticates a deploy's credential again once its body arrived, before the deploy is decided again (R-AUTHZ-015,
	// Q-AUTH-612); nil asks nothing again (a test's handler).
	Credentials authz.Reauthenticator
	// Download is storage.download: the copy buffer of a body.
	Download config.StorageDownload
	// Paging holds the cursor keys of a directory index; its page sizes are replaced by
	// the 1,000 and 10,000 of R-STOR-017.
	Paging edge.Paging
	// Links is the replica's side of the signed links of the object store, which decides a handover per blob to a Bastion
	// (storage.md R-STOR-095); nil hands nothing over. A file of /files/ never gets a client's link (R-STOR-070).
	Links *downloadlinks.Links
	// LinkUses counts a download through a link of a file for its publisher and marks a link that opened its file (storage.md
	// R-STOR-113); nil counts and marks none.
	LinkUses LinkUses
	// Deploys serves a deploy into a repository whose format turns it into its own publish (formats/npm.md R-NPM-036); nil hands
	// none over, and the files service refuses such a deploy as for every format with a protocol of its own (Q-ARCH-223).
	Deploys FormatDeploys
	// Reads serves a file's GET or HEAD of a remote or virtual repository whose format's protocol is /files/ itself with that
	// format's route (architecture.md Q-ARCH-1172); nil hands none over, and /files/ answers from what such a repository stored.
	Reads FormatReads
	// ContentTypes is the table of content types (operations-and-observability.md R-OPS-034): a deploy without a type stores the
	// table's type for the file's name, and a stored file whose type says nothing is served and described with it. Nil is Quader's
	// own part alone.
	ContentTypes *items.ContentTypes
}

// FormatReads serves a file's GET or HEAD through /files/ of a remote or virtual repository whose format's protocol is /files/
// (catalog.Facts.ServedAtFiles) with that format's route; it reports false, having written nothing, for any other request. marked is
// the route the request was marked as for a Bastion; folder answers a read the route found nothing for whose path names a folder.
// *dispatch.Dispatcher implements it.
type FormatReads interface {
	ServeFiles(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, cleaned repository.Cleaned, marked bastionmain.RouteMatch,
		folder func(http.ResponseWriter, *http.Request) bool) bool
}

// FormatDeploys serves a PUT through /files/ into a repository whose format publishes the file itself (formats.RawDeployer); it reports
// false, having written nothing, for any other repository. *dispatch.Dispatcher implements it.
type FormatDeploys interface {
	ServeDeploy(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, cleaned repository.Cleaned, declared formats.Digests,
		matrix properties.Set, answer func(w http.ResponseWriter, r *http.Request, repo qname.Repo, d formats.Deployed) error) bool
}

// LinkUses counts the downloads of links and marks a link that opened its file; *filelinks.Service implements it.
type LinkUses interface {
	NoteUse(id string)
	// Opened marks the link of the secret as one that opened its file, which then passes a throttled address (R-AUTH-038, Q-STOR-542).
	Opened(ctx context.Context, secret string)
}

// Handler serves /files/.
type Handler struct {
	svc     *files.Service
	decider authz.Decider
	creds   authz.Reauthenticator
	buf     int
	paging  edge.Paging
	dlinks  *downloadlinks.Links
	uses    LinkUses
	deploys FormatDeploys
	reads   FormatReads
	types   *items.ContentTypes
}

// New creates the handler.
func New(o Options) *Handler {
	return &Handler{svc: o.Service, decider: o.Decider, creds: o.Credentials, buf: max(int(o.Download.BufferSize), 4096), paging: o.Paging.WithSizes(1000, 10_000), dlinks: o.Links, uses: o.LinkUses, deploys: o.Deploys, reads: o.Reads, types: o.ContentTypes}
}

// Register mounts the routes of the files family on the router: the four methods
// of R-API-025, and the whole subtree for the paths ServeMux would redirect, which
// are answered 400 invalid_path (R-GENERIC-002).
func (h *Handler) Register(r *httpserver.Router) {
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete} {
		r.Handle(m+" "+Prefix+"{projectKey}/{repoKey}/{path...}", h)
	}
	r.HandleUncleaned(Prefix, h)
}

// ServeHTTP parses the request path once, from the escaped form (R-ARCH-005: the
// path is decoded exactly once, after it was split), and dispatches on the method.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.EscapedPath(), LinkPrefix) {
		// "-" is no project key, so no repository address starts so: the link route (R-STOR-113).
		h.serveLink(w, r)
		return
	}
	escaped := r.URL.EscapedPath()
	var matrix properties.Set
	if r.Method == http.MethodPut {
		// Matrix parameters in the repository-key segment of a deploy (R-STOR-009); every other method keeps the answer of a
		// key with ";", which is no key (404), so neither a read nor a Bastion's classification changes.
		var err error
		if escaped, matrix, err = cutMatrix(escaped); err != nil {
			httpserver.Problem(w, r, err)
			return
		}
	}
	key, rest, ok := splitPath(escaped)
	if !ok {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path."))
		return
	}
	h.serve(w, r, key, rest, 0, matrix, false)
}

// cutMatrix removes the matrix parameters from the repository-key segment of an escaped /files/ path and returns them
// (properties.CutPathMatrix): "/files/web/generic-local;build.number=17/a/b.bin" is "/files/web/generic-local/a/b.bin" with one property.
// A path without them is returned as it is.
func cutMatrix(escaped string) (string, properties.Set, error) {
	if !strings.HasPrefix(escaped, Prefix) {
		return escaped, nil, nil
	}
	out, set, err := properties.CutPathMatrix(escaped, 2)
	if err != nil {
		return escaped, nil, err
	}
	return out, set, nil
}

// serve answers a request of repository key whose escaped path below the repository is rest: the transfer of /files/
// and, with maxUpload set by the content routes (content.go), the same transfer behind the limit of the UI's uploads.
// maxUpload is the largest PUT the route takes; 0 is no limit of its own.
// matrix are the matrix parameters of a deploy's address (R-STOR-009), nil for none. literal is the content routes': a PUT
// stores its body as a file at its path even where the path names a checksum file (storage.md R-STOR-010), because a person
// who uploads a file in the UI means the file.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, maxUpload int64, matrix properties.Set, literal bool) {
	if strings.HasPrefix(rest, "/") {
		// "/files/<projectKey>/<repoKey>//x": CleanPath ignores one leading slash, which here is an
		// empty first segment (R-GENERIC-002).
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeInvalidPath, "the path has an empty segment"))
		return
	}
	p, err := repository.CleanPath(rest)
	if err != nil { // before authorization (R-GENERIC-002)
		httpserver.Problem(w, r, err)
		return
	}
	// A deploy through /files/ into a repository whose format publishes the file itself is that format's request from here on
	// (formats/npm.md R-NPM-036); the dispatcher marks, decides and answers it. The UI's content routes are not handed over.
	if r.Method == http.MethodPut && !literal && h.formatDeploy(w, r, key, rest, p, matrix) {
		return
	}
	// The marking stage of a Bastion request learns the route here, before the caller is decided or a body
	// is read, and may refuse a write or answer a probe (R-BAS-013, R-BAS-014, Q-BAS-52).
	obs := bastionmain.ObserverFrom(r.Context())
	match, routed := routeOf(r, key, p)
	if obs != nil && routed {
		handled, err := obs.Matched(w, r, match)
		if err != nil {
			httpserver.Problem(w, r, err)
			return
		}
		if handled {
			return
		}
	}
	// A file's read of a remote or virtual repository whose format's protocol is /files/ is that format's request from here on
	// (Q-ARCH-1172): the dispatcher decides it and its route fills or resolves it, marked as above. The UI's content routes are not
	// handed over.
	if routed && !literal && h.reads != nil && h.reads.ServeFiles(w, r, key, rest, p, match, h.folder(key, p)) {
		return
	}
	if h.svc == nil { // a replica without PostgreSQL or the object store
		httpserver.Problem(w, r, errs.E(errs.Unavailable, errs.CodeUnavailable, "The files service is not available on this replica.", errs.WithRetryAfter(time.Second)))
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete:
		caller, err := h.caller(r, key)
		if err != nil {
			httpserver.Problem(w, r, err)
			return
		}
		if obs != nil && routed {
			caller = decided(obs, r, caller, match)
		}
		if charge := limits.FromContext(r.Context()); charge != nil {
			caller.Access = &refusedAccess{Access: caller.Access, charge: charge}
			caller.Refused = charge.MarkRefused // a path of an unlisted repository that is no file (R-GENERIC-018)
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			h.get(w, r, caller, key, p)
		case http.MethodPut:
			h.put(w, r, caller, key, p, maxUpload, matrix, literal)
		default:
			h.delete(w, r, caller, key, p)
		}
	default:
		httpserver.Problem(w, r, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "The resource does not support this method.",
			errs.WithAllow(http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete)))
	}
}

// folder is the answer of a file's read handed to a format's route that found nothing at the path: the 301 to the listing when the
// path, asked without its slash, names a folder the caller may list, as get answers it for a local repository (R-STOR-017); a virtual
// repository's folder is its members' (formats/generic.md R-GENERIC-029). It writes nothing otherwise, and the route's 404 stands.
func (h *Handler) folder(key qname.Repo, p repository.Cleaned) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if h.svc == nil {
			return false
		}
		caller, err := h.caller(r, key)
		if err != nil {
			return false
		}
		if ok, err := h.svc.Folder(r.Context(), caller, key, p.Path); err != nil || !ok {
			return false
		}
		http.Redirect(w, r, r.URL.EscapedPath()+"/"+queryOf(r), http.StatusMovedPermanently) //nolint:gosec // the request's own path below /files/
		return true
	}
}

// routeOf is the route a request on /files/ is, as the marking stage sees it (R-BAS-013): a GET or HEAD of a
// file is a download, of a folder (a path with a trailing slash, or the root) a listing that is like a
// document, a PUT an upload and a DELETE a delete. It reports false for a method the handler refuses.
func routeOf(r *http.Request, key qname.Repo, p repository.Cleaned) (bastionmain.RouteMatch, bool) {
	m := bastionmain.RouteMatch{Format: bastionmain.FormatFiles, Repo: key, Method: r.Method}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		m.Name, m.Kind, m.Action = "files.get", bastionmain.KindDownload, authz.Read
		if p.Folder || p.Path == "" {
			m.Name, m.Kind = "files.list", bastionmain.KindMetadata
		}
	case http.MethodPut:
		m.Name, m.Kind, m.Action = "files.put", bastionmain.KindUpload, authz.Deploy
	case http.MethodDelete:
		m.Name, m.Kind, m.Action = "files.delete", bastionmain.KindDelete, authz.Delete
	default:
		return m, false
	}
	return m, true
}

// decided returns the caller whose first allowed decision tells the observer the subject and the index the
// request decides on. The decision itself is the service's, made while it resolves the path, so the observer
// learns it from the service's question: after the read was allowed and before the item is looked up, and never
// for a refused read, whose marking carries no Quader-Bastion-Read (R-BAS-013, Q-BAS-71).
func decided(obs bastionmain.RouteObserver, r *http.Request, caller files.Caller, m bastionmain.RouteMatch) files.Caller {
	var idx *authz.Index
	if acc, ok := caller.Access.(*edge.Access); ok {
		idx = acc.Index()
	}
	d := bastionmain.RouteDecision{Match: m, Subject: caller.Subject, Index: idx}
	caller.Access = &observedAccess{Access: caller.Access, allowed: func() { obs.Decided(r, d) }}
	return caller
}

// observedAccess calls allowed once, at the first decision that allows its request.
type observedAccess struct {
	files.Access
	once    sync.Once
	allowed func()
}

// Decide implements files.Access.
func (a *observedAccess) Decide(ctx context.Context, c authz.Coordinate) authz.Decision {
	d := a.Access.Decide(ctx, c)
	if d.Allowed() {
		a.once.Do(a.allowed)
	}
	return d
}

// refusedAccess marks the request refused at the decision point's refusal (a 403, or a 404 that hides existence), which the
// download limits count as a refused request of the subject (R-LIM-008); the challenge of a caller without a credential is
// none.
type refusedAccess struct {
	files.Access
	charge *limits.Charge
}

// Decide implements files.Access.
func (a *refusedAccess) Decide(ctx context.Context, c authz.Coordinate) authz.Decision {
	d := a.Access.Decide(ctx, c)
	if d.Outcome == authz.DenyHidden || d.Outcome == authz.DenyVisible {
		a.charge.MarkRefused()
	}
	return d
}

// splitPath cuts "/files/<project>/<key>/<rest>" with qname.ParseAddress, the one parser of these paths. rest
// stays escaped.
func splitPath(escaped string) (key qname.Repo, rest string, ok bool) {
	a, ok := qname.ParseAddress(escaped)
	if !ok || a.Family != qname.FamilyFiles || a.CacheView {
		return qname.Repo{}, "", false
	}
	return a.Repo, a.Rest, true
}

// caller takes the index the request decides on, with the key made known, and
// builds the caller of the generic layer (R-AUTHZ-015): one holder for every
// decision of the request. The subject carries the endpoint whose listener
// accepted it (R-EP-013). An index that cannot be confirmed is 503 authz_stale,
// an unreached Quader-Authz-Min-Epoch 412.
func (h *Handler) caller(r *http.Request, key qname.Repo) (files.Caller, error) {
	ctx := r.Context()
	if _, ok := edge.AccessFrom(ctx); !ok && h.decider == nil { // a replica without the authz area
		return files.Caller{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The files service is not available on this replica.", errs.WithRetryAfter(time.Second))
	}
	acc, err := edge.Resolve(ctx, h.decider, edge.SubjectFrom(r), key)
	if err != nil {
		return files.Caller{}, err
	}
	return files.Caller{
		Access: acc, Subject: acc.Subject,
		Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx),
		Received: httpserver.InfoFrom(ctx).Received, Page: httpserver.InfoFrom(ctx).Page, Rules: exposureRules(r),
		// A write that waited for its body authenticates its credential again and decides again on a new index, for the subject
		// with the groups its principal holds now (R-AUTHZ-015, Q-AUTH-612).
		Recheck: func(ctx context.Context, key qname.Repo) (files.Access, error) {
			sub := acc.Subject
			if h.creds != nil {
				var err error
				if sub, err = h.creds.Reauthenticate(ctx, sub); err != nil {
					return nil, err
				}
			}
			fresh, err := edge.Begin(ctx, acc.D, sub, key)
			if err != nil {
				return nil, err
			}
			return fresh, nil
		},
	}, nil
}

func (h *Handler) links(r *http.Request) edge.Links {
	return edge.Links{Base: httpserver.InfoFrom(r.Context()).BaseURL}
}

// get serves GET and HEAD: a file with the semantics of R-STOR-012, a folder as
// the directory index of R-STOR-017.
func (h *Handler) get(w http.ResponseWriter, r *http.Request, caller files.Caller, key qname.Repo, p repository.Cleaned) {
	res, err := h.svc.Stat(r.Context(), caller, key, p)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if res.IsFolder {
		if !p.Folder { // /files/repo/folder is the folder: the relative links need the slash
			// The target is the request's own path below /files/ with a slash.
			http.Redirect(w, r, r.URL.EscapedPath()+"/"+queryOf(r), http.StatusMovedPermanently) //nolint:gosec // see above
			return
		}
		h.index(w, r, caller, key, p)
		return
	}
	if res.Sidecar != "" {
		serveSidecar(w, r, res)
		return
	}
	if err := h.serveFile(w, r, caller, res, nil); err != nil {
		httpserver.Problem(w, r, err)
	}
}

// serveFile answers a GET or HEAD of the stored file Stat resolved, for /files/ and for the link route: the download limits, the
// handover per blob to a Bastion and the content response. served runs besides the recording of a download, nil for none. An error is
// what nothing was written for; the caller answers it.
func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, caller files.Caller, res files.Resolved, served func()) error {
	// A file of /files/ is a download of the generic format's protocol (R-LIM-007): admitted before its status line. Through
	// a Bastion the status line of an answer Served counts carries Quader-Bastion-Counted (R-BAS-059, Q-BAS-186).
	charge := limits.FromContext(r.Context())
	charge.Served(res.Item.RepoID)
	stats := r.URL.Query().Get("stats") != "false"
	o := edge.ServeOptions{
		Admit:  func() error { return charge.Admit(r.Context()) },
		Buffer: h.buf,
		Served: func() {
			h.svc.Served(r.Context(), caller, res, stats)
			if served != nil {
				served()
			}
		},
	}
	if h.dlinks != nil && r.Method == http.MethodGet {
		// A Bastion's forward that offered to take a handover per blob may get one (storage.md R-STOR-095): every file of /files/
		// is an artifact (step 2), and Stat decided the gates (step 3).
		o.Handover, o.HandedOver = h.dlinks.HandoverOptions(r.Context(), downloadlinks.HandoverDownload{
			Item: res.Item, Artifact: true, Decided: res.Decided, Actor: caller.Actor, Source: caller.Source, Endpoint: caller.Subject.Endpoint,
			Record: func(e items.ServedEvent) { h.svc.HandedOver(r.Context(), caller, e, stats) },
		})
	}
	// The Content-Type of the file: its stored type, or the table's for its name where the stored one says nothing (R-OPS-034).
	res.Item.MediaType = h.types.Served(res.Item.Path, res.Item.MediaType)
	// An object that cannot be opened is the error: 503 content_unavailable when it is missing, 500 when it failed verification,
	// 503 object_store_unavailable during an outage (R-STOR-012, R-STOR-036). The files service never contacts an upstream, so an item
	// of a remote repository answers the same here; its own route fills it again (R-STOR-027), which a format whose protocol is /files/
	// is handed in serve.
	if res.ResolvedFrom != "" && !exposureRules(r) {
		// The member of the virtual repository that serves the file, as a format's virtual repository names it (R-REPO-019); an
		// endpoint with exposure rules names no member (R-EP-018). An error's answer names none.
		w.Header().Set(resolvedFromHeader, res.ResolvedFrom)
	}
	err := edge.ServeItem(bastionmain.CountingWriter(r, w), r, res.Item,
		func(rng *items.Range) (io.ReadCloser, error) { return h.svc.Open(r.Context(), res.Item, rng) }, o)
	if err != nil {
		w.Header().Del(resolvedFromHeader)
	}
	return err
}

// resolvedFromHeader names the member of a virtual repository that served a file (R-REPO-019).
const resolvedFromHeader = "Quader-Resolved-From"

// exposureRules reports whether the request came through an endpoint whose exposure is a list of rules (R-EP-018).
func exposureRules(r *http.Request) bool {
	ep := httpserver.EndpointFrom(r.Context())
	return ep != nil && ep.ExposureMode() == config.ExposureRules
}

func queryOf(r *http.Request) string {
	if r.URL.RawQuery == "" {
		return ""
	}
	return "?" + r.URL.RawQuery
}

// put deploys a file or creates a folder (R-STOR-007).
func (h *Handler) put(w http.ResponseWriter, r *http.Request, caller files.Caller, key qname.Repo, p repository.Cleaned, maxUpload int64, matrix properties.Set, literal bool) {
	expect, err := edge.ParseReprDigest(r.Header)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The properties of the deploy, from the header and the matrix parameters (R-STOR-009); the service decides annotate for them.
	header, err := properties.ParseHeader(r.Header.Values(properties.HeaderName))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	mode, err := checksumMode(r, expect, literal)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	mt, err := mediaType(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if mt == "" && !p.Folder {
		mt = h.types.Lookup(p.Path) // a deployed type wins (R-GENERIC-017, R-OPS-034)
	}
	ctx := r.Context()
	var body io.Reader = r.Body
	if maxUpload > 0 {
		body = &limitBody{r: r.Body, limit: maxUpload, declared: r.ContentLength}
	}
	res, err := h.svc.Deploy(ctx, caller, files.DeployRequest{
		Repo: key, Path: p, Body: body, ContentLength: r.ContentLength, MediaType: mt, Expect: expect,
		CreateOnly: strings.TrimSpace(r.Header.Get("If-None-Match")) == "*", Literal: literal, ByChecksum: mode,
		BeginCommit: func() { httpserver.BeginCommit(ctx) },
		Properties:  properties.Merge(header, matrix),
	})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// Location names the file where the deploy wrote it: the addressed repository, or a virtual repository's deploy target
	// (R-REPO-021, Q-REPO-544).
	l := h.links(r)
	if res.Sidecar != nil {
		writeSidecar(w, r, l, h.types, res.Repo, p, res)
		return
	}
	status := http.StatusOK
	if res.Created {
		status = http.StatusCreated
	}
	w.Header().Set("Location", l.File(res.Repo, res.Item.Path, res.Item.Kind == items.KindFolder))
	if res.Item.Kind == items.KindFile {
		w.Header().Set("ETag", res.Item.ETag())
	}
	edge.WriteJSON(w, r, status, edge.DescribeItem(res.Item, l, h.types, edge.ItemAudience{Names: edge.InternalCaller(r.Context())}))
}

// formatDeploy hands a PUT through /files/ to the format dispatcher when the repository's format publishes the file itself
// (formats.RawDeployer, formats/npm.md R-NPM-036), and reports whether it did. A Repr-Digest that does not parse is answered by the
// files service, as for every deploy; the matrix parameters travel with the request, and the host writes them with the header's
// (R-STOR-009).
func (h *Handler) formatDeploy(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, p repository.Cleaned, matrix properties.Set) bool {
	if h.deploys == nil {
		return false
	}
	expect, err := edge.ParseReprDigest(r.Header)
	if err != nil {
		return false
	}
	if _, named := r.Header[DeployByChecksumHeader]; named {
		// A format that publishes the file itself builds its rows from the body: the files service refuses the deploy by checksum as
		// every deploy into such a repository without the handover (storage.md R-STOR-008).
		return false
	}
	declared := formats.Digests{SHA256: expect.SHA256, SHA512: expect.SHA512, SHA1: expect.SHA1, MD5: expect.MD5}
	return h.deploys.ServeDeploy(w, r, key, rest, p, declared, matrix, h.deployed)
}

// deployed answers a deploy a format published (formats/npm.md R-NPM-036) as every deploy is answered (R-STOR-007): 201 when it
// stored the file, 200 when it changed nothing, Location and ETag of the file, the description of the item, and the headers the format
// adds. A checksum file is answered as the files service answers one (R-STOR-010, writeSidecar); a body the format discarded is 201
// without a body or a Location, since nothing is stored at the path (formats/maven.md Q-MVN-52).
func (h *Handler) deployed(w http.ResponseWriter, r *http.Request, repo qname.Repo, d formats.Deployed) error {
	for k, v := range d.Header {
		w.Header()[k] = v
	}
	if d.Discarded {
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusCreated)
		return nil
	}
	var it items.Item
	if d.Checksum == nil || !d.Checksum.Pending {
		var err error
		if it, err = h.svc.Deployed(r.Context(), repo, d.Path); err != nil {
			return err
		}
	}
	l := h.links(r)
	if c := d.Checksum; c != nil {
		res := files.DeployResult{Created: true, Item: it, Sidecar: &files.SidecarOutcome{
			File: d.Path, Algorithm: sidecar.Algorithm(c.Algorithm), Pending: c.Pending, TTL: h.svc.SidecarTTL(),
		}}
		writeSidecar(w, r, l, h.types, repo, repository.Cleaned{Path: d.Path + "." + c.Algorithm}, res)
		return nil
	}
	status := http.StatusOK
	if d.Created {
		status = http.StatusCreated
	}
	w.Header().Set("Location", l.File(repo, it.Path, false))
	w.Header().Set("ETag", it.ETag())
	edge.WriteJSON(w, r, status, edge.DescribeItem(it, l, h.types, edge.ItemAudience{Names: edge.InternalCaller(r.Context())}))
	return nil
}

// DeployByChecksumHeader names the stored content a deploy links to instead of a body (storage.md R-STOR-008), in canonical form.
const DeployByChecksumHeader = "Quader-Deploy-By-Checksum"

// checksumMode reads the form of a deploy by checksum (storage.md R-STOR-008): Quader-Deploy-By-Checksum, a structured-field boolean
// (RFC 9651 section 3.3.6, parameters ignored), `?1` the explicit form and `?0` none; else an upload with `Expect: 100-continue` and a
// SHA-256 in Repr-Digest the transparent form. Any other value of the header is 400 invalid_header. The UI's content routes (literal)
// upload what the person chose and take neither form.
func checksumMode(r *http.Request, expect items.Expected, literal bool) (files.ChecksumMode, error) {
	if literal {
		return files.ChecksumNone, nil
	}
	if vals, named := r.Header[DeployByChecksumHeader]; named {
		v, _, _ := strings.Cut(strings.Join(vals, ","), ";")
		switch strings.TrimSpace(v) {
		case "?1":
			return files.ChecksumExplicit, nil
		case "?0":
			return files.ChecksumNone, nil
		}
		return files.ChecksumNone, errs.E(errs.Invalid, errs.CodeInvalidHeader, DeployByChecksumHeader+" must be the boolean ?1 or ?0.")
	}
	if len(expect.SHA256) == 32 && strings.EqualFold(strings.TrimSpace(r.Header.Get("Expect")), "100-continue") {
		return files.ChecksumTransparent, nil
	}
	return files.ChecksumNone, nil
}

// formEncoded is the type of an HTML form's body, which wget and PowerShell's Invoke-WebRequest put on a request body they were not
// given a type for. A file uploaded with them is no form, so a deploy that carries it stores no type (formats/generic.md
// R-GENERIC-017, Q-GENERIC-12).
const formEncoded = "application/x-www-form-urlencoded"

// octetStream is the type of bytes nobody named: a deploy that sends it stores no type, and the table of content types names one at read
// (items.ContentTypes, Q-OPS-487).
const octetStream = "application/octet-stream"

// mediaType reads the Content-Type to store with the item: a well-formed media
// type, kept as sent, at most 255 bytes. An absent header, the type of a form's
// body and application/octet-stream, which name no type, store none; the caller then
// takes the table's type for the name (ContentTypes.Lookup, Q-OPS-487).
func mediaType(r *http.Request) (string, error) {
	v := strings.TrimSpace(r.Header.Get("Content-Type"))
	if v == "" {
		return "", nil
	}
	bad := errs.E(errs.Invalid, errs.CodeInvalidHeader, "Content-Type is not a media type.")
	if len(v) > 255 || strings.ContainsAny(v, "\r\n\x00") {
		return "", bad
	}
	// The value is served back as the file's Content-Type, so only a media type
	// that parses is stored, and in its normalised form (lower-case type and
	// parameter names, quoted where RFC 2045 needs it).
	mt, params, err := mime.ParseMediaType(v)
	if err != nil {
		return "", bad
	}
	if mt == formEncoded || mt == octetStream {
		// wget and PowerShell send the form's type for a body they were not told the type of; a file is never a form
		// (R-GENERIC-017). application/octet-stream says only that the bytes are bytes (Q-OPS-487).
		return "", nil
	}
	out := mime.FormatMediaType(mt, params)
	if out == "" || len(out) > 255 {
		return "", bad
	}
	return out, nil
}

// delete removes a file, or a folder with its subtree (R-STOR-018).
func (h *Handler) delete(w http.ResponseWriter, r *http.Request, caller files.Caller, key qname.Repo, p repository.Cleaned) {
	res, err := h.svc.Delete(r.Context(), caller, files.DeleteRequest{Repo: key, Path: p.Path, Strict: true, ByMethod: true})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if res.Done {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	edge.WriteJob(w, r, res.JobID, items.DeleteJobKind, res.JobState)
}
