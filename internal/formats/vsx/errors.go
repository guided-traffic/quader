package vsx

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of a 401 whose stage named none (R-VSX-006, R-AUTH-002): code-server sends a Bearer token.
const challenge = `Bearer realm="quader"`

// errorBody is Open VSX's ResultJson, which ovsx prints, with the platform's code beside it (R-VSX-011).
type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code,omitempty"`
}

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214), as {"error": <text>, "code": <code>}
// of application/json (R-VSX-011, catalog.ShapeNPM). The editors print words of their own for a failed request and never the body; ovsx
// prints the error. A 401 carries the stage's challenge, or Bearer; a 405 its Allow; a 429 and a 503 a Retry-After.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", mediaJSON)
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		c := e.Challenge
		if c == "" {
			c = challenge
		}
		h.Set("WWW-Authenticate", c)
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
		// A publish to a virtual repository without a deployment target (R-VSX-032, R-REPO-021).
		if rf, ok := formats.RefusalFrom(r); ok && e.Code == errs.CodeNoDeployTarget {
			text = rf.Name.String() + " has no deployment target; publish to a local repository."
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((e.RetryAfter+time.Second-1)/time.Second)), 10))
	}
	body, mErr := json.Marshal(errorBody{Error: text, Code: p.Code})
	if mErr != nil { // cannot happen: strings only
		body = []byte(`{"error":"internal error","code":"internal"}`)
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	// A refusal of an operation the format does not serve is the client's, however it is numbered.
	if p.Status >= 500 && e.Kind != errs.NotImplemented {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Error("vsx request failed", attrs...)
	}
}

// notFound is the 404 of what the repository does not hold, or that the caller may not read.
func notFound(what string) error { return errs.NotFoundBecause("the repository holds no " + what) }

// upstreamMismatch is the 502 of a .vsix whose members name another extension, version or platform than the one asked for, or that do
// not read (R-VSX-014): nothing is stored.
func upstreamMismatch(detail string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageMismatch, detail, opts...)
}

// signatureInvalid is the 502 of a .vsix whose listed signature does not verify it (R-VSX-015, Q-VSX-40): nothing is stored.
func signatureInvalid(detail string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeVSXUpstreamSignatureInvalid, detail, opts...)
}

// keyUntrusted is the 502 of a signed .vsix that no key of vsx.upstreamKeys verifies (R-VSX-015, Q-VSX-9660): nothing is stored.
func keyUntrusted(what string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeVSXUpstreamKeyUntrusted, "The upstream signs "+what+" with a key that is not one of the "+
		"repository's upstream keys (vsx.upstreamKeys); it is not stored.")
}

// short cuts a client's text for a sentence.
func short(s string) string {
	const most = 200
	if len(s) > most {
		return strings.ToValidUTF8(s[:most], "") + "…"
	}
	return s
}
