package formattest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/observability"
)

// CheckBastion is check 19 (bastion.md R-BAS-058, Q-BAS-179): a format keeps what a Bastion needs of it, so that every
// Bastion serves it through its route kinds and its declared facts (catalog.Facts.Bastion) without a decision of its own.
const CheckBastion Check = 19

// keptByABastion reports whether a Bastion keeps an answer of this status of a Download, Metadata or Computed route as an entry
// whose headers it replays: a 200, a ranged 206 and a 304 to its own conditional (R-BAS-021 to R-BAS-023). A refusal and an error are
// passed on through the allowlist of R-BAS-099 row 5 (Q-BAS-425), which downloadRefusals judges for the refusals of a download's
// checks; the header duty of the content routes does not judge them.
func keptByABastion(status int) bool {
	return status == http.StatusOK || status == http.StatusPartialContent || status == http.StatusNotModified
}

// redirect reports whether a status sends the client to another address: 301, 302, 303, 307 and 308.
func redirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// keptKind reports whether a Bastion keeps answers of the route kind: a Download route's are artifacts, a Metadata or Computed
// route's are documents; a Volatile route's are passed on per request and never kept (R-BAS-013).
func keptKind(k formats.RouteKind) bool {
	return k == formats.Download || k == formats.Metadata || k == formats.Computed
}

// bastion is check 19. It needs no PostgreSQL and serves every content case once more, on a fresh Host seeded as the fixture says:
//
//   - every header of an answer a Bastion keeps (a 200, 206 or 304 of a Download, Metadata or Computed route) is a representation
//     header of the core (catalog.RepresentationHeaders), a per-request header of the core (catalog.PerRequestHeaders) or one the
//     format declares (catalog.Facts.Bastion.ReplayHeaders): a cached answer replays the first and the third and drops every
//     other, so an undeclared header would be on a miss and missing on a hit;
//   - every header such an answer names in Vary is one a Bastion forwards (ForwardedHeaders): the main installation never sees
//     another, so an answer that varies by one is rendered the same for every caller of a Bastion and wrong for some;
//   - a Download answer carries Content-Length and a strong ETag that is a content address, "<sha256 hex>" or
//     "sha256:<sha256 hex>", equal to the SHA-256 of its body: the Bastion keeps an artifact under its content address and
//     verifies it, and passes one without it through on every request;
//   - a document a Metadata or Computed route serves carries an ETag and answers the same request with that ETag in
//     If-None-Match 304: the Bastion revalidates the documents it keeps with conditional requests. It answers so after
//     config_version alone rose as well, as a changed description raises it (R-ARCH-012);
//   - every header of the refusal of a download's checks (the malware gate, the vulnerability block) that WriteError renders for a
//     forward is a representation header of the core, one a Bastion passes on of every answer (PassedHeaders) or a declared one: a
//     Bastion passes the answer on with those alone (R-BAS-099 row 5);
//   - the format's WriteError answers a rate limit with catalog.Facts.Bastion.RateLimited(): a Bastion's own rate-limit refusals
//     on the format's family take that status;
//   - WriteError logs a failure at the level errs.FailureLevel gives it (R-ARCH-023): an error, or debug where the client has left and the
//     cancelled context is the cause, on a Bastion's forward and on every other request alike;
//   - the format declares catalog.Facts.Bastion.ErrorShape, and its WriteError renders the refusal of a write in that shape
//     (R-BAS-095): a Bastion refuses a write itself in the declared shape, and the main installation's backstop refuses one that
//     reaches it anyway through WriteError, so a client reads both alike;
//   - catalog.Facts.Bastion.ReadWithBody lists exactly the format's routes of a method other than GET and HEAD whose kind is a
//     read (R-BAS-095): every example of such a route matches an entry of its method, and every entry matches an example of
//     such a route. A Bastion refuses every other request of such a method as a write, so an undeclared read route would be
//     refused at a Bastion, and a stale entry would forward a write's body. Such a route is a POST: the main installation takes any
//     other method of a Bastion as a sign (R-BAS-9350);
//   - every name of catalog.Facts.Bastion.PairedDocuments is the end of the example of a GET route of the kind Metadata (R-BAS-023,
//     Q-BAS-45060): a Bastion fetches a document's other half at that path before it answers.
//
// A route whose answers cannot meet the content-address or the conditional duty by design is listed in Fixture.NoBastion with the
// reason; the header duty has no exemption, since a header is either declared or left out. A route whose content case answers a redirect
// needs no case a Bastion keeps: the redirect is no document, and its address has a route of its own.
func (r *run) bastion() {
	routes := r.f.Routes()
	if len(routes) == 0 {
		r.failf("%s: the format has no routes and the check is not skipped (Skip[%d] needs a reason)", CheckBastion, CheckBastion)
		return
	}
	r.rateLimitStatus()
	r.forwardError()
	r.failureLines()
	r.downloadRefusals()
	r.readWithBody(routes)
	r.pairedDocuments(routes)
	if r.d.Bastion.ErrorShape == "" {
		r.failf("catalog.Facts.Bastion.ErrorShape is not declared: declare the shape of a Bastion's own refusals the format's clients print a reason from, one of problem, npm, text, distribution, galaxy, pub and erlang-term (R-BAS-095, Q-BAS-337)")
	} else {
		r.errorShape()
	}
	allowed := map[string]bool{}
	for _, h := range slices.Concat(catalog.RepresentationHeaders(), catalog.PerRequestHeaders(), r.d.Bastion.ReplayHeaders) {
		allowed[http.CanonicalHeaderKey(h)] = true
	}
	judged := map[string]bool{}
	// redirected are the routes a case answered with a redirect: such an answer is no document a Bastion keeps, and the address it
	// leads to has its own route (a model's URL to its page of the screens, formats/huggingface.md R-HF-037).
	redirected := map[string]bool{}
	exemptFailed := map[string]bool{}
	for _, c := range r.fx.Content {
		method := c.Method
		if method == "" {
			method = http.MethodGet
		}
		if (method != http.MethodGet && method != http.MethodHead) || (c.Status != 0 && c.Status >= http.StatusBadRequest) {
			continue
		}
		h := r.contentHost(c, false, nil)
		if c.Seed != nil {
			if err := c.Seed(h); err != nil {
				r.failf("content case %q: the seed fails: %v", c.Name, err)
				continue
			}
		}
		rq, err := h.NewRequest(context.Background(), method, c.Path, bytes.NewReader(c.Body))
		if err != nil || !keptKind(rq.Route.Kind) {
			continue // a case that matches no route is check 7's finding; a Volatile answer is never kept
		}
		resp := h.ServeRequest(rq, false)
		if redirect(resp.Code) {
			redirected[rq.Route.Name] = true
		}
		if !keptByABastion(resp.Code) {
			continue // a case that does not serve is check 7's finding
		}
		judged[rq.Route.Name] = true
		r.replayHeaders(c, rq.Route, resp, allowed)
		r.varyForwarded(c, rq.Route, resp)
		var duty []string
		if rq.Route.Kind == formats.Download {
			duty = contentAddressed(method, resp)
		} else if method == http.MethodGet && resp.Code == http.StatusOK {
			duty = revalidates(h, c, resp)
		}
		if _, exempt := r.fx.NoBastion[rq.Route.Name]; exempt {
			exemptFailed[rq.Route.Name] = exemptFailed[rq.Route.Name] || len(duty) > 0
			continue
		}
		for _, d := range duty {
			r.failf("content case %q (route %q, %s): %s", c.Name, rq.Route.Name, rq.Route.Kind, d)
		}
	}
	for _, rt := range routes {
		if !keptKind(rt.Kind) || judged[rt.Name] || redirected[rt.Name] || rt.Identity {
			continue
		}
		if _, listed := r.fx.NoContent[rt.Name]; listed {
			continue
		}
		r.failf("route %q (%s) has no content case a Bastion keeps (a GET or HEAD answered 200, 206 or 304), so check 19 judged none of its answers: give it one, or list it in NoContent with the reason", rt.Name, rt.Kind)
	}
	r.noBastionEntries(routes, judged, exemptFailed)
}

// noBastionEntries holds the exemptions of the fixture to what they claim: a reason, a route a Bastion keeps answers of, a case
// that served it, and a duty its answers do not meet.
func (r *run) noBastionEntries(routes []formats.Route, judged, failed map[string]bool) {
	for _, name := range slices.Sorted(maps.Keys(r.fx.NoBastion)) {
		reason := r.fx.NoBastion[name]
		i := slices.IndexFunc(routes, func(rt formats.Route) bool { return rt.Name == name })
		switch {
		case reason == "":
			r.failf("NoBastion lists route %q without a reason", name)
		case i < 0 || !keptKind(routes[i].Kind):
			r.failf("NoBastion lists %q, which is no Download, Metadata or Computed route of the format", name)
		case !judged[name]:
			r.failf("NoBastion lists route %q, which no content case served, so nothing shows that its answers need the exemption", name)
		case !failed[name]:
			r.failf("NoBastion lists route %q (%s), whose answers meet the content-address and the conditional duty: remove the entry", name, reason)
		}
	}
}

// replayHeaders is the header duty: every header of an answer a Bastion keeps is the core's or declared.
func (r *run) replayHeaders(c ContentCase, rt *formats.Route, resp *Response, allowed map[string]bool) {
	names := make([]string, 0, len(resp.Result().Header))
	for k := range resp.Result().Header {
		names = append(names, http.CanonicalHeaderKey(k))
	}
	slices.Sort(names)
	for _, h := range names {
		if allowed[h] {
			continue
		}
		if strings.HasPrefix(h, "Quader-") {
			r.failf("content case %q (route %q, %s): the %d answer carries %s, a header with Quader's prefix that a format cannot declare and a Bastion's cached answer drops: leave it out of what a Bastion keeps, or make it a per-request header of the core (catalog.PerRequestHeaders)",
				c.Name, rt.Name, rt.Kind, resp.Code, h)
			continue
		}
		r.failf("content case %q (route %q, %s): the %d answer carries %s, which is neither a representation nor a per-request header of the core nor declared in catalog.Facts.Bastion.ReplayHeaders, so a Bastion's cached answer drops it: declare it if every reader of the answer may receive it, or leave it out",
			c.Name, rt.Name, rt.Kind, resp.Code, h)
	}
}

// varyForwarded is the Vary duty: a header an answer varies by reaches the main installation through a Bastion.
func (r *run) varyForwarded(c ContentCase, rt *formats.Route, resp *Response) {
	named, _ := varyNames(resp.Result().Header)
	for _, h := range slices.Sorted(maps.Keys(named)) {
		if !slices.Contains(ForwardedHeaders(), h) {
			r.failf("content case %q (route %q, %s): the answer names %s in Vary, which a Bastion does not forward, so every caller of a Bastion gets the answer to none: do not read the header, or add it to the list of internal/bastion/mainclient and to ForwardedHeaders",
				c.Name, rt.Name, rt.Kind, h)
		}
	}
}

// contentAddressed is the duty of a Download answer: Content-Length, and a strong ETag that is the SHA-256 of the body.
func contentAddressed(method string, resp *Response) []string {
	hd := resp.Result().Header
	etag := hd.Get("Etag")
	sum, form := contentAddressOf(etag)
	var out []string
	if !form {
		out = append(out, fmt.Sprintf("the %d answer has the ETag %q, which is no content address (\"<sha256 hex>\" or \"sha256:<sha256 hex>\"), so a Bastion passes its bytes through on every request: serve stored items through Host.Items().Serve, which sets it", resp.Code, etag))
	}
	if resp.Code != http.StatusOK {
		return out // a 206 or 304 carries no whole body to compare
	}
	n, err := strconv.ParseInt(hd.Get("Content-Length"), 10, 64)
	switch {
	case err != nil || n < 0:
		out = append(out, fmt.Sprintf("the 200 answer has no Content-Length (%q), so a Bastion passes its bytes through on every request", hd.Get("Content-Length")))
	case method == http.MethodGet && n != int64(resp.Body.Len()):
		out = append(out, fmt.Sprintf("the 200 answer says Content-Length %d and carries %d bytes", n, resp.Body.Len()))
	}
	if form && method == http.MethodGet {
		if got := sha256.Sum256(resp.Body.Bytes()); hex.EncodeToString(got[:]) != sum {
			out = append(out, fmt.Sprintf("the ETag %s names another SHA-256 than the body's (%x): a Bastion verifies the bytes against it and keeps nothing", etag, got))
		}
	}
	return out
}

// contentAddressOf reads the SHA-256 a strong ETag names: "<64 hex>" (R-STOR-012) or "sha256:<64 hex>" (the registry's spelling,
// R-OCI-008), lower case. ok is false for a weak tag and any other value.
func contentAddressOf(etag string) (sum string, ok bool) {
	if len(etag) < 2 || etag[0] != '"' || etag[len(etag)-1] != '"' {
		return "", false
	}
	v := strings.TrimPrefix(etag[1:len(etag)-1], "sha256:")
	if len(v) != sha256.Size*2 || strings.ToLower(v) != v {
		return "", false
	}
	if _, err := hex.DecodeString(v); err != nil {
		return "", false
	}
	return v, true
}

// revalidates is the duty of a document: an ETag, and 304 to the same request with that ETag in If-None-Match, on the Host that
// served it, at once and after config_version alone rose for the repository and its members.
func revalidates(h *Host, c ContentCase, resp *Response) []string {
	etag := resp.Result().Header.Get("Etag")
	if etag == "" {
		return []string{"the document carries no ETag, so a Bastion cannot revalidate the copy it keeps and fetches it whole every period: give it a validator and answer If-None-Match with 304"}
	}
	conditional := func() (int, error) {
		rq, err := h.NewRequest(context.Background(), http.MethodGet, c.Path, bytes.NewReader(c.Body))
		if err != nil {
			return 0, err
		}
		rq.Header.Set("If-None-Match", etag)
		return h.ServeRequest(rq, false).Code, nil
	}
	code, err := conditional()
	if err != nil {
		return []string{fmt.Sprintf("the conditional request cannot be built: %v", err)}
	}
	if code != http.StatusNotModified {
		return []string{fmt.Sprintf("the document answered %d to If-None-Match %s, its own ETag, want 304: a Bastion revalidates the documents it keeps with conditional requests, and each one costs a whole transfer", code, etag)}
	}
	h.repo.Version++
	for i := range h.repo.Members() {
		h.repo.Members()[i].Version++
	}
	if code, err = conditional(); err != nil || code != http.StatusNotModified {
		return []string{fmt.Sprintf("the document answered %d (%v) to If-None-Match %s, its own ETag, after config_version alone rose, want 304: a changed description raises it and alters no document, so key the document by Repository.Serving (serving_version)", code, err, etag)}
	}
	return nil
}

// hiddenMember is the member repository a failure of the remote engine names in its own detail: a forward of a Bastion reads
// none of it (bastion.md R-BAS-099 row 15).
const hiddenMember = "kit/hidden-remote"

// forwardError is the duty of WriteError towards a forward of a Bastion (R-BAS-099 rows 3, 7 and 15): the format renders its
// error through errs.ProblemFor, so that the answer to a recognized forward (errs.WithBastionForward) names no member repository
// the caller did not address, carries no request ID of the main installation, and, where its shape is problem details, has the
// type about:blank.
func (r *run) forwardError() {
	rec := httptest.NewRecorder()
	ctx := errs.WithBastionForward(context.Background())
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, DefaultBaseURL+"/", nil)
	req.Header.Set("X-Request-Id", "kit-request-1")
	rec.Header().Set("X-Request-Id", "kit-request-1")
	r.f.WriteError(rec, req, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of "+hiddenMember+" answered 503."))
	var all strings.Builder
	for k, vs := range rec.Header() {
		if k != "X-Request-Id" { // the chain's own header, which a Bastion does not pass on
			all.WriteString(k + ": " + strings.Join(vs, ", ") + "\n")
		}
	}
	all.Write(rec.Body.Bytes())
	switch {
	case strings.Contains(all.String(), hiddenMember):
		r.failf("WriteError names the member repository of a remote's failure in the answer to a forward of a Bastion (%q): render the error through errs.ProblemFor, which gives a forward the neutral detail (R-BAS-099)", all.String())
	case strings.Contains(all.String(), "kit-request-1"):
		r.failf("WriteError names the main installation's request ID in the answer to a forward of a Bastion: render the error through errs.ProblemFor (R-BAS-099)")
	case strings.Contains(all.String(), errs.ProblemTypePrefix):
		r.failf("WriteError gives the answer to a forward of a Bastion the problem type %s…, a path of the management API: render the error through errs.ProblemFor, which gives it about:blank (R-BAS-099)", errs.ProblemTypePrefix)
	}
	r.refusalReason()
}

// refusalReason is the duty of WriteError towards the request record (R-OPS-010): the reason of a 401 and of a 403 reaches the request's
// observer (errs.WithRefusalObserver) and no answer. A format that answers a refusal with another status (the ClamAV definitions' 404 for a
// 403, R-CLAMAV-005) owes the record nothing for it.
func (r *run) refusalReason() {
	const reason = "deny.kit"
	for _, err := range []*errs.Error{
		errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "This endpoint requires an authenticated caller.", errs.WithChallenge("Bearer"), errs.WithReason(reason)),
		errs.E(errs.Forbidden, errs.CodeForbidden, "The action read is not permitted.", errs.WithReason(reason)),
	} {
		var got []string
		ctx := errs.WithRefusalObserver(context.Background(), func(_ context.Context, _ int, why string) { got = append(got, why) })
		rec := httptest.NewRecorder()
		r.f.WriteError(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, DefaultBaseURL+"/", nil), err)
		if (rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden) && !slices.Contains(got, reason) {
			r.failf("WriteError answers %d and its reason does not reach the request record (%q, want %q): render the error it is given through errs.ProblemFor (R-OPS-010)", rec.Code, got, reason)
		}
		if strings.Contains(fmt.Sprint(rec.Header())+rec.Body.String(), reason) {
			r.failf("WriteError tells the client the reason of a %d, which is for the request record alone (R-OPS-010)", rec.Code)
		}
	}
}

// failureLines is the duty of WriteError towards the log (R-ARCH-023): one line with the cause for a failure, an error, and debug where the
// client has left and the cancelled context is the cause; a failure of another cause stays an error when nobody waits for the answer.
func (r *run) failureLines() {
	gone, leave := context.WithCancel(context.Background())
	leave()
	cancelled := fmt.Errorf("the read of the kit: %w", context.Canceled)
	for _, c := range []struct {
		what  string
		ctx   context.Context //nolint:containedctx // the request's
		cause error
		want  slog.Level
	}{
		{"a failure a client waits for", context.Background(), errors.New("the kit's database is gone"), slog.LevelError},
		{"a failure that is the end of a request whose client left", gone, cancelled, slog.LevelDebug},
		{"another failure of a request whose client left", gone, errors.New("the kit's database is gone"), slog.LevelError},
	} {
		var lines levels
		req := httptest.NewRequestWithContext(observability.ContextWithLogger(c.ctx, slog.New(&lines)), http.MethodGet, DefaultBaseURL+"/", nil)
		r.f.WriteError(httptest.NewRecorder(), req, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(c.cause)))
		if len(lines) != 1 || lines[0] != c.want {
			r.failf("WriteError logs %s at %v, want one line at %s: ask errs.FailureLevel for the level (R-ARCH-023)", c.what, lines, c.want)
		}
	}
}

// levels is a log handler that keeps the level of each line.
type levels []slog.Level

func (*levels) Enabled(context.Context, slog.Level) bool { return true }
func (l *levels) Handle(_ context.Context, r slog.Record) error {
	*l = append(*l, r.Level)
	return nil
}
func (l *levels) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *levels) WithGroup(string) slog.Handler      { return l }

// PassedHeaders are the headers a Bastion passes on of every answer of the main installation besides the core's representation
// headers and the format's declared ones (R-BAS-099 row 5), as passedHeaders of internal/bastion/engine lists them: the framing,
// the wait, the challenge of a 401, the methods of a 405, the links of a page, the distribution's API version and a Location on the
// Bastion's host. TestR_BAS_099_TheKitKnowsTheHeadersABastionPasses of the engine holds the two lists equal.
func PassedHeaders() []string {
	return []string{
		"Content-Length", "Content-Range", "Accept-Ranges", "Retry-After", "Www-Authenticate", "Allow", "Link",
		"Docker-Distribution-Api-Version", "Location",
	}
}

// ForwardedHeaders are the request headers of a caller a Bastion forwards on a read without a body (R-BAS-021), as
// mainclient.ForwardedHeaders of internal/bastion/mainclient lists them: what a read route may answer by. The engine's
// TestR_BAS_021_TheKitKnowsTheHeadersABastionForwards holds the two lists equal.
func ForwardedHeaders() []string {
	return []string{
		"Accept", "Accept-Encoding", "Authorization", "Npm-Command", "Npm-Session", "Sec-Fetch-Dest", "Sec-Fetch-Mode",
		"Symbolchecksum", "X-Nuget-Session-Id",
	}
}

// downloadRefusals is the duty of WriteError towards a refusal of a download's checks forwarded from a Bastion (R-BAS-058,
// R-BAS-099 row 5): every header of the refusal of the malware gate and of the vulnerability block is a representation header
// of the core, one a Bastion passes on of every answer, or one the format declares (catalog.Facts.Bastion.ReplayHeaders). A
// Bastion passes the main installation's answer on with those alone, so an undeclared header that the format's clients print
// (NuGet's X-NuGet-Warning) would never reach a caller of a Bastion.
func (r *run) downloadRefusals() {
	allowed := map[string]bool{}
	for _, h := range slices.Concat(catalog.RepresentationHeaders(), PassedHeaders(), r.d.Bastion.ReplayHeaders) {
		allowed[http.CanonicalHeaderKey(h)] = true
	}
	for _, e := range []*errs.Error{
		errs.E(errs.Forbidden, errs.CodeMalwareFound, "The malware scan found a threat in this file."),
		errs.E(errs.Forbidden, errs.CodeVulnerabilityBlocked, "A vulnerability blocks this version."),
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(errs.WithBastionForward(context.Background()), http.MethodGet, DefaultBaseURL+"/", nil)
		r.f.WriteError(rec, req, e)
		for _, h := range slices.Sorted(maps.Keys(rec.Header())) {
			if !allowed[http.CanonicalHeaderKey(h)] {
				r.failf("WriteError answers the refusal %s with the header %s, which a Bastion does not pass on: declare it in catalog.Facts.Bastion.ReplayHeaders if every reader of the answer may receive it, or leave it out (R-BAS-058)",
					e.Code, h)
			}
		}
	}
}

// errorShape is the duty of WriteError towards the declared error shape (R-BAS-095, Q-BAS-337): the backstop's refusal of a write
// that reaches the main installation from a Bastion, rendered by the format, reads as the shape the format declares, with the
// backstop's detail and, where the shape carries one, its code. A Bastion renders its own refusal of the same write in the declared
// shape, so a client of the format reads the two alike.
func (r *run) errorShape() {
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(errs.WithBastionForward(context.Background()), http.MethodPut, DefaultBaseURL+"/", nil)
	r.f.WriteError(rec, req, errs.E(errs.Forbidden, errs.CodeReadOnly, errs.ReadOnlyDetail))
	shape := r.d.Bastion.Shape()
	got, err := errs.ReadShape(shape, rec.Header().Get("Content-Type"), rec.Body.Bytes())
	switch {
	case err != nil:
		r.failf("WriteError renders the refusal of a write %q, which is not the declared error shape %s: %v; a Bastion refuses a write in the declared shape and the main installation's backstop through WriteError, so declare the shape WriteError renders (catalog.Facts.Bastion.ErrorShape, R-BAS-095)",
			rec.Body.String(), shape, err)
	case got.Detail != errs.ReadOnlyDetail || (got.Code != "" && got.Code != errs.CodeReadOnly):
		r.failf("WriteError renders the refusal of a write with the code %q and the detail %q in the shape %s, want %q and %q: a client reads the Bastion's refusal and the backstop's alike (R-BAS-095)",
			got.Code, got.Detail, shape, errs.CodeReadOnly, errs.ReadOnlyDetail)
	}
}

// longestBastionWait is the longest wait a Bastion's own refusal names: a block at its default max_duration (R-BAS-037).
const longestBastionWait = 24 * time.Hour

// rateLimitStatus is the duty of WriteError: a rate limit answers the status the format's facts declare, and tells the client
// the wait capped by the longest wait they declare (RetryAfterMax, R-BAS-058): a second as a second, a day as the cap, or as a
// day when the format declares none. A Bastion's own refusals on the format's family apply the declared cap, so a cap
// WriteError applies and the facts do not declare would reach the format's clients from a Bastion uncapped.
func (r *run) rateLimitStatus() {
	want := r.d.Bastion.RateLimited()
	for _, wait := range []time.Duration{time.Second, longestBastionWait} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, DefaultBaseURL+"/", nil)
		r.f.WriteError(rec, req, errs.E(errs.RateLimited, errs.CodeRateLimited, "Too many requests from this address.",
			errs.WithRetryAfter(wait)))
		if rec.Code != want {
			r.failf("WriteError answers a rate limit %d and catalog.Facts.Bastion says %d: a Bastion's own rate-limit refusals on the format's family take the declared status, so declare the status WriteError renders (RateLimitedStatus, 429 or 503)",
				rec.Code, want)
			return
		}
		told := strconv.FormatInt(int64(r.d.Bastion.CapRetryAfter(wait)/time.Second), 10)
		if got := rec.Header().Get("Retry-After"); got != told {
			r.failf("WriteError tells a rate limit of %s to wait Retry-After %q and catalog.Facts.Bastion says %s (RetryAfterMax %s): a Bastion's own refusals on the format's family tell the declared wait, so declare the cap WriteError applies, or 0 when it tells the true wait",
				wait, got, told, r.d.Bastion.RetryAfterMax)
		}
	}
}

// readsWithBody reports whether a route of a writing method reads: a kind that serves content or documents with the action
// read, the rule the main installation's backstop refuses every other write of a Bastion by (R-BAS-014).
//
// An identity route is none: a login never reaches a Bastion, which refuses it as a write and so takes no password and starts no
// login (ADR-334, R-BAS-005).
func readsWithBody(rt formats.Route) bool {
	if rt.Method == http.MethodGet || rt.Method == http.MethodHead || rt.Action != formats.ActionRead || rt.Identity {
		return false
	}
	switch rt.Kind {
	case formats.Download, formats.Metadata, formats.Computed, formats.Volatile:
		return true
	}
	return false
}

// readWithBody is the duty of the declared read routes that take a body (R-BAS-095).
func (r *run) readWithBody(routes []formats.Route) {
	declared := r.d.Bastion.ReadWithBody
	used := make([]bool, len(declared))
	for _, rt := range routes {
		if !readsWithBody(rt) {
			continue
		}
		if rt.Method != http.MethodPost {
			r.failf("route %s (%s %s) reads with a body by another method than POST: the main installation takes any other method of a Bastion as a sign that it no longer behaves like one (R-BAS-9350)",
				rt.Name, rt.Method, rt.Template)
		}
		for _, ex := range rt.Examples {
			path := "/" + strings.TrimPrefix(ex, "/")
			found := false
			for i, b := range declared {
				if b.Method == rt.Method && b.Matches(path) {
					used[i], found = true, true
				}
			}
			if !found {
				r.failf("route %s (%s %s) reads with a body and catalog.Facts.Bastion.ReadWithBody lists no entry of %s that matches its example %q: a Bastion refuses it as a write; declare it (R-BAS-095)",
					rt.Name, rt.Method, rt.Template, rt.Method, ex)
			}
		}
	}
	for i, b := range declared {
		if !used[i] {
			r.failf("catalog.Facts.Bastion.ReadWithBody lists %s %q, which matches the example of no route of a writing method that reads: a Bastion would forward a write's body; remove it (R-BAS-095)", b.Method, b.Template)
		}
	}
}

// pairedDocuments is the duty of the declared pairs of a document and its signature (R-BAS-023).
func (r *run) pairedDocuments(routes []formats.Route) {
	served := func(name string) bool {
		return slices.ContainsFunc(routes, func(rt formats.Route) bool {
			return rt.Method == http.MethodGet && rt.Kind == formats.Metadata && slices.ContainsFunc(rt.Examples, func(ex string) bool {
				return strings.HasSuffix("/"+strings.TrimPrefix(ex, "/"), "/"+name)
			})
		})
	}
	for _, p := range r.d.Bastion.PairedDocuments {
		for _, name := range []string{p.Document, p.Signature} {
			if !served(name) {
				r.failf("catalog.Facts.Bastion.PairedDocuments names %q, which ends the example of no GET route of the kind Metadata: a Bastion would ask for it in vain with every read of the other half; declare the names the format serves, or add the example (R-BAS-023)", name)
			}
		}
	}
}
