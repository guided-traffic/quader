package composer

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

// challenge is the WWW-Authenticate of every 401 on a Composer route (R-COMPOSER-007): Composer answers it with the user name and the
// token of its http-basic, or asks for them, and the authentication stage reads a token as the Basic password or as Bearer.
const challenge = `Basic realm="quader"`

// errorBody is the body of an error (R-COMPOSER-008, Q-COMPOSER-9): the shape npm of a Bastion, whose first 200 bytes Composer prints
// after its status line, so the detail goes first.
type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// WriteError renders an error in the shape of R-COMPOSER-008: the status, Content-Type application/json and the members error and code;
// a 401 with the Basic challenge, a 405 with Allow, a rate limit and an unavailable answer with Retry-After. A 404 of a package's
// document carries no body (R-COMPOSER-005): Composer reads it as an absent package, and a hidden package answers the same. The chain's
// refusals on this format's paths are rendered here too (Q-ARCH-214), which is why it must not call back into the chain's problem writer.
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
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		// The stage's own challenge (Bearer for a browser-shaped request) is not used: Composer asks for Basic credentials.
		h.Set("WWW-Authenticate", challenge)
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited {
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((e.RetryAfter+time.Second-1)/time.Second)), 10))
	}
	if rt, ok := formats.RouteOf(r); ok && rt.Name == routeMetadata && p.Status == http.StatusNotFound {
		h.Set("Content-Length", "0")
		w.WriteHeader(p.Status)
		return
	}
	body, mErr := json.Marshal(errorBody{Error: text, Code: p.Code})
	if mErr != nil { // cannot happen: strings only
		body = []byte(`{"error":"internal error","code":"internal"}`)
	}
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	// A refusal of an operation the format does not implement is the client's, however it is numbered.
	if p.Status >= 500 && e.Kind != errs.NotImplemented {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Error("composer request failed", attrs...)
	}
}
