package errs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ProblemContentType is the media type of RFC 9457 problem details.
const ProblemContentType = "application/problem+json"

// ProblemTypePrefix prefixes the code in the "type" member. The reference is
// relative to the origin, so it holds for every base URL.
const ProblemTypePrefix = "/api/v1/problems/"

// AboutBlank is the type of a problem that says no more than its status (RFC 9457 section 4.2.1). Every problem a Bastion answers
// and every problem the main installation renders for a forward of a Bastion has it: the relative type of [ProblemTypePrefix] is a
// path of the management API, which a Bastion does not serve and which names the installation behind it (bastion.md R-BAS-099,
// Q-BAS-321).
const AboutBlank = "about:blank"

// reader is who reads the problems of a request, when that is not a caller of this installation itself.
type reader uint8

const (
	// readerBastion: the request is answered by a Bastion.
	readerBastion reader = iota + 1
	// readerForward: the request is a forward of a Bastion that the main installation recognized; its answer reaches a caller of
	// the Bastion, who learns nothing of the installation behind it.
	readerForward
)

type readerKey struct{}

// WithBastionAnswer marks the context of a request a Bastion answers: [ProblemFor] gives every problem of it the type
// [AboutBlank] and the status phrase as its title (bastion.md R-BAS-029, Q-BAS-321).
func WithBastionAnswer(ctx context.Context) context.Context {
	return context.WithValue(ctx, readerKey{}, readerBastion)
}

// WithBastionForward marks the context of a forward of a Bastion that the main installation recognized (bastion.md R-BAS-099):
// [ProblemFor] gives every problem of it the type [AboutBlank] and the status phrase as its title, leaves out the main
// installation's requestId and the members of [WithInstallationExtension], and gives it the detail [forwardDetail] chooses: the
// error's [WithForwardDetail], the neutral detail of a failure of the remote engine ([neutralDetail]) or of a status of 500 or more
// ([statusDetail]), else its own (R-BAS-114).
func WithBastionForward(ctx context.Context) context.Context {
	return context.WithValue(ctx, readerKey{}, readerForward)
}

// BastionForward reports whether ctx is the context of a recognized forward of a Bastion ([WithBastionForward]). A component that
// writes a member or a sentence about this installation into a problem leaves it out then: the place and the link to the usage
// overview of a limit's refusal (usage-and-limits.md R-LIM-020, bastion.md R-BAS-099 row 7).
func BastionForward(ctx context.Context) bool {
	return readerOf(ctx) == readerForward
}

// RefusalObserver learns of a 401 or 403 that is rendered for a request: the request's context, the status and why, the error's reason
// ([WithReason]) or else the problem's code.
type RefusalObserver func(ctx context.Context, status int, reason string)

type refusalObserverKey struct{}

// WithRefusalObserver puts the observer of the refusals of a request into its context: [ProblemFor] calls it for every problem of the
// status 401 or 403 it renders, also for one that is no answer of its own, such as an entry of a batch. The chain installs it for the
// request record (R-OPS-010).
func WithRefusalObserver(ctx context.Context, o RefusalObserver) context.Context {
	return context.WithValue(ctx, refusalObserverKey{}, o)
}

// observeRefusal tells the observer of ctx, if it has one, of e rendered with status.
func observeRefusal(ctx context.Context, status int, e *Error) {
	if ctx == nil || status != http.StatusUnauthorized && status != http.StatusForbidden {
		return
	}
	o, _ := ctx.Value(refusalObserverKey{}).(RefusalObserver)
	if o == nil {
		return
	}
	reason := e.reason
	if reason == "" {
		reason = e.Code
	}
	o(ctx, status, reason)
}

func readerOf(ctx context.Context) reader {
	if ctx == nil {
		return 0
	}
	r, _ := ctx.Value(readerKey{}).(reader)
	return r
}

// The texts of a status that name no party (bastion.md R-BAS-029, Q-BAS-321): a Bastion's own answers of these statuses read
// them, and so does a forward's problem of the status whose own text is not read through a Bastion (R-BAS-114, Q-BAS-386).
const (
	DetailUnavailable    = "This service is not available right now; try again later."
	DetailBadGateway     = "This service could not answer; try again later."
	DetailGatewayTimeout = "This service did not answer in time; try again later."
	DetailNotServedHere  = "This operation is not served at this address."
	// DetailInternal is the one detail of an internal error, for every caller (R-ARCH-023).
	DetailInternal = "The server failed to process the request."
	// DetailNotFetched is what a forward reads for a failure of the remote engine (R-BAS-099 row 15, Q-BAS-426).
	DetailNotFetched = "The package could not be fetched right now."
	// DetailNotFound is the sentence of the one 404 of a missing resource and of one the caller may not read (R-AUTHZ-016).
	DetailNotFound = "The resource does not exist."
)

// neutralDetail is the detail a forward of a Bastion reads for a failure of the remote engine and its upstream clients
// (R-REPO-029; bastion.md R-BAS-099 row 15, Q-BAS-426). Their own details name the remote repository that failed, which for a
// caller of a virtual repository is a member it did not address, and some name an upstream's host. The code stays, and so does
// every other member and header of the answer.
func neutralDetail(code string) (string, bool) {
	switch code {
	case CodeUpstreamFailed, CodeUpstreamTimeout, CodeEgressDenied, CodeUpstreamSecretUnavailable, CodeSourceNetworkUnavailable,
		CodeForeignHostDenied, CodeNotCachedOffline, CodeUpstreamAssumedOffline, CodeUpstreamPause, CodeUpstreamRateLimited, CodeUpstreamAuthFailed,
		CodeUpstreamError, CodeUpstreamUnreachable, CodeUpstreamUnexpectedStatus, CodeUpstreamItemTooLarge,
		CodeUpstreamIntegrityMismatch, CodeUpstreamDigestMissing, CodeUpstreamContentTypeBlocked, CodeTLSUntrusted,
		CodeTooManyRedirects, CodeInsecureRedirect, CodeContentUnavailable, CodeUpstreamLoop:
		return DetailNotFetched, true
	case CodePopulateNotPermitted:
		return "The caller may not bring new content into the cache of this repository.", true
	}
	return "", false
}

// statusDetail is the detail a forward reads for a problem of a status of 500 or more whose error does not vouch for its own text
// ([WithForwardDetail]) and whose code has no neutral detail (bastion.md R-BAS-114, Q-BAS-386): such a text tells what failed inside
// the installation (a replica, its database, its object store, an upstream's document), which a caller of a Bastion cannot act on.
func statusDetail(status int) string {
	switch status {
	case http.StatusNotImplemented:
		return DetailNotServedHere
	case http.StatusBadGateway:
		return DetailBadGateway
	case http.StatusServiceUnavailable:
		return DetailUnavailable
	case http.StatusGatewayTimeout:
		return DetailGatewayTimeout
	}
	return DetailInternal
}

// forwardDetail is the detail of e's problem for a forward of a Bastion (bastion.md R-BAS-099 rows 7 and 15, R-BAS-114): the
// error's own forward detail where it was made, else the neutral detail of its code, else for a status of 500 or more that is no
// rate limit the neutral detail of the status. An internal error reads DetailInternal, also one whose detail its own callers read
// ([WithShownDetail]): that sentence is about this installation. neutral says that the detail was replaced by a text of no party,
// whose field errors go with it.
func forwardDetail(e *Error, status int, detail string) (text string, neutral bool) {
	switch {
	case e.Kind == Internal:
		return DetailInternal, e.shown
	case e.ForwardDetail != "":
		return e.ForwardDetail, false
	}
	if d, ok := neutralDetail(e.Code); ok {
		return d, true
	}
	if status >= 500 && e.Kind != RateLimited {
		return statusDetail(status), true
	}
	return detail, false
}

// Problem is the wire form: the RFC 9457 members plus the quader extensions
// code, requestId and errors.
type Problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail,omitempty"`
	Instance  string       `json:"instance,omitempty"`
	Code      string       `json:"code"`
	RequestID string       `json:"requestId,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
	// Extensions are the further members of the body (Error.Extensions).
	Extensions map[string]any `json:"-"`
}

// MarshalJSON writes the standard members and then the extensions, which never
// replace a standard member.
func (p Problem) MarshalJSON() ([]byte, error) {
	type plain Problem
	base, err := json.Marshal(plain(p))
	if err != nil || len(p.Extensions) == 0 {
		return base, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	for k, v := range p.Extensions {
		if _, standard := m[k]; standard || reservedMember(k) {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		m[k] = raw
	}
	return json.Marshal(m)
}

func reservedMember(name string) bool {
	switch name {
	case "type", "title", "status", "detail", "instance", "code", "requestId", "errors":
		return true
	}
	return false
}

// Problem converts err into its wire form. An error that is not an *Error
// becomes Internal with the generic detail; its cause is not part of the result.
func ProblemOf(err error, requestID, instance string) (Problem, *Error) {
	e, ok := As(err)
	if !ok {
		e = E(Internal, CodeInternal, "", WithCause(err))
	}
	title := http.StatusText(e.Status())
	if info, found := Lookup(e.Code); found {
		title = info.Title
	}
	detail := e.Detail
	if e.Kind == Internal && !e.shown {
		detail = DetailInternal
	}
	return Problem{
		Type:       ProblemTypePrefix + e.Code,
		Title:      title,
		Status:     e.Status(),
		Detail:     detail,
		Instance:   instance,
		Code:       e.Code,
		RequestID:  requestID,
		Errors:     e.Fields,
		Extensions: e.Extensions,
	}, e
}

// ProblemFor is [ProblemOf] for the answer to r: the instance is the request's path, and the reader the request's context names
// applies ([WithBastionAnswer], [WithBastionForward]). Every writer of an error answer to a request renders through it, a format's
// own error shape included (kit check 19). It tells the request's observer why a 401 or 403 was refused ([WithRefusalObserver]).
func ProblemFor(r *http.Request, err error, requestID string) (Problem, *Error) {
	instance := ""
	var ctx context.Context
	if r != nil {
		ctx = r.Context()
		if r.URL != nil {
			instance = r.URL.Path
		}
	}
	p, e := ProblemOf(err, requestID, instance)
	observeRefusal(ctx, p.Status, e)
	switch readerOf(ctx) {
	case readerForward:
		p.RequestID = ""
		var neutral bool
		if p.Detail, neutral = forwardDetail(e, p.Status, p.Detail); neutral {
			p.Errors = nil
		}
		p.Extensions = e.sharedExtensions()
		p.Type, p.Title = AboutBlank, http.StatusText(p.Status)
	case readerBastion:
		p.Type, p.Title = AboutBlank, http.StatusText(p.Status)
	}
	return p, e
}

// sharedExtensions are the extension members of e without those of [WithInstallationExtension]: what a caller reads who learns nothing of
// the installation, through a Bastion or on an endpoint with exposure rules ([AsAddressed]). The map is a copy.
func (e *Error) sharedExtensions() map[string]any {
	out := maps.Clone(e.Extensions)
	maps.DeleteFunc(out, func(name string, _ any) bool { return e.installationOnly[name] })
	return out
}

// retryAfterSeconds rounds a duration up to whole seconds, at least one.
func retryAfterSeconds(d time.Duration) string {
	s := int64((d + time.Second - 1) / time.Second)
	if s < 1 {
		s = 1
	}
	return strconv.FormatInt(s, 10)
}

// Write renders err as problem+json ([ProblemFor]). It sets WWW-Authenticate, Allow and
// Retry-After where the kind requires them, and logs it with [LogAnswer]. instance is the request path.
func Write(w http.ResponseWriter, r *http.Request, err error, requestID string, log *slog.Logger) {
	p, e := PrepareAnswer(w, r, err, requestID)
	w.Header().Set("Content-Type", ProblemContentType)
	body, mErr := json.Marshal(p)
	if mErr != nil { // cannot happen: Problem holds only strings and ints
		body = []byte(`{"type":"` + ProblemTypePrefix + CodeInternal + `","title":"Internal error","status":500,"code":"internal"}`)
		p.Status = http.StatusInternalServerError
	}
	w.WriteHeader(p.Status)
	_, _ = w.Write(body)
	LogAnswer(log, r, requestID, p, e)
}

// PrepareAnswer is the part of [Write] that every answer to an error has, whatever its body: it converts err ([ProblemFor]) and
// sets nosniff, WWW-Authenticate, Allow and Retry-After where the kind requires them, the error's own headers and its cookies. It
// writes neither the status nor a body: an error shape that answers with a page of its own (the documentation's, R-API-054) writes
// them, and then logs with [LogAnswer].
func PrepareAnswer(w http.ResponseWriter, r *http.Request, err error, requestID string) (Problem, *Error) {
	p, e := ProblemFor(r, err, requestID)
	h := w.Header()
	// A problem body echoes request data (the path in instance, field names);
	// nosniff keeps a browser from reading it as anything but JSON. The chain
	// sets it for every answer; a problem written outside the chain has it too.
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case Unauthenticated:
		if e.Challenge != "" {
			h.Set("WWW-Authenticate", e.Challenge)
		}
	case MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	case RateLimited, Unavailable:
		h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
	default:
		// A conflict that tells the client when to try again, such as an
		// idempotent request still in progress (R-API-014).
		if e.RetryAfter > 0 {
			h.Set("Retry-After", retryAfterSeconds(e.RetryAfter))
		}
	}
	for k, v := range e.Headers {
		switch http.CanonicalHeaderKey(k) {
		case "Content-Type", "X-Content-Type-Options":
		default:
			h.Set(k, v)
		}
	}
	for _, c := range e.Cookies {
		http.SetCookie(w, c)
	}
	return p, e
}

// FailureLevel is the level of the line that names the cause of an answered error, and false for an answer that is the client's and gets
// no such line (R-ARCH-023): a status below 500 and an operation the protocol defines and the server does not implement. A failure is an
// error; one that is only the end of a request whose client has left (the cancelled context is its cause) is debug, since nothing of
// Quader's failed. A failure of another cause stays an error, whoever still waits for the answer. A format's WriteError and [LogAnswer]
// ask it.
func FailureLevel(r *http.Request, status int, e *Error) (slog.Level, bool) {
	switch {
	case status < http.StatusInternalServerError || e.Kind == NotImplemented:
		return slog.LevelDebug, false
	case r != nil && errors.Is(e.Err, context.Canceled) && ClientLeft(r.Context()):
		return slog.LevelDebug, true
	}
	return slog.LevelError, true
}

// LogAnswer logs an answered error: a failure at the level of [FailureLevel] with the cause, a refusal at debug level (R-ARCH-023), each
// with the error's Cache-Status where it carries one. A nil log logs nothing.
func LogAnswer(log *slog.Logger, r *http.Request, requestID string, p Problem, e *Error) {
	level, failed := FailureLevel(r, p.Status, e)
	msg := "request rejected"
	if failed {
		msg = "request failed"
	}
	logError(log, r, requestID, p, e, level, msg)
}

// LogDropped logs at debug level, with the message msg, an error whose request was answered without it, with the members a failure's
// line has. A nil log logs nothing.
func LogDropped(log *slog.Logger, r *http.Request, requestID string, err error, msg string) {
	p, e := ProblemFor(r, err, requestID)
	logError(log, r, requestID, p, e, slog.LevelDebug, msg)
}

func logError(log *slog.Logger, r *http.Request, requestID string, p Problem, e *Error, level slog.Level, msg string) {
	if log == nil {
		return
	}
	attrs := []any{"request_id", requestID, "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
	if e.Op != "" {
		attrs = append(attrs, "op", e.Op)
	}
	// An internal error's own sentence is never answered (the client reads the generic one), so the log is the only place that holds
	// it: an errs.E(Internal, …) built without a cause says there what failed.
	if e.Kind == Internal && e.Detail != "" {
		attrs = append(attrs, "detail", e.Detail)
	}
	if e.Err != nil {
		attrs = append(attrs, "cause", e.Err.Error())
	}
	// A 404 goes out without its Cache-Status (formats.ServeRoute), so the log is where an operator reads how the remote engine came
	// to it: a fetch's fwd-status=404 or a negative entry's hit (repositories-and-proxy.md R-REPO-047).
	if cs := e.Headers["Cache-Status"]; cs != "" {
		attrs = append(attrs, "cache_status", cs)
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	log.Log(ctx, level, msg, attrs...)
}
