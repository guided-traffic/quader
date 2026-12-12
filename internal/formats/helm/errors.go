package helm

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of every 401 on a Helm endpoint (R-HELM-002): Helm and the push plugin answer Basic, with any user
// name and a token as the password (R-AUTH-001).
const challenge = `Basic realm="quader"`

// errorBody is ChartMuseum's error body, which the push plugin prints (Q-HELM-22).
type errorBody struct {
	Error string `json:"error"`
}

// writeError writes an error as `{"error": "<detail>"}` of application/json (catalog.ShapeNPM, Q-HELM-22), with the Basic challenge on a
// 401 and the error's headers (Allow, Retry-After). Helm prints a failed index or archive request by its status; the push plugin prints
// the member error.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		// The stage's own challenge (Bearer for a browser-shaped request) is not used: a Helm endpoint offers Basic alone.
		h.Set("WWW-Authenticate", challenge)
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.Unavailable || e.Kind == errs.RateLimited {
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((e.RetryAfter+time.Second-1)/time.Second)), 10))
	}
	body, mErr := json.Marshal(errorBody{Error: text})
	if mErr != nil { // cannot happen: a string only
		body = []byte(`{"error":"internal error"}`)
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	// A refusal of an operation the format does not serve yet is the client's, however it is numbered.
	if p.Status >= 500 && e.Kind != errs.NotImplemented {
		attrs := []any{"request_id", h.Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Error("helm request failed", attrs...)
	}
}

// later is the answer of a route of the format that a later build serves (formats/helm.md R-HELM-002): 501, in the error shape.
func later(what string) error {
	return errs.E(errs.NotImplemented, errs.CodeNotImplemented, what+" is not served by this build of Quader yet.")
}
