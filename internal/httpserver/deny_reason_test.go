package httpserver_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_OPS_010_ARefusalSaysWhyInTheRequestLog: the record of a 401 and a 403 has the reason of the permission decision, else the
// code of the answer's problem, else one word for the status, which is the code of a plain refusal of that status; no handler sets
// it, and no text of an error reaches it. Every other status has none: a hidden resource's record is that of a missing one, and an
// entry of a batch leaves nothing on the batch's 200. Unit, bytes.
func TestR_OPS_010_ARefusalSaysWhyInTheRequestLog(t *testing.T) {
	const marker = "cause-of-the-refusal"
	answer := func(err error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { httpserver.Problem(w, r, err) }
	}
	byHand := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
	}
	noGrant := authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}.Err()
	for _, c := range []struct {
		name   string
		h      http.HandlerFunc
		status int
		want   any
	}{
		{"no grant", answer(noGrant), 403, "deny.no-grant"},
		{"a scope", answer(authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonScope}.Err()), 403, "deny.scope"},
		{"no credential", answer(authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}.Err()), 401, "deny.unauthenticated"},
		{"a problem without a decision", answer(errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid.")), 401, "invalid_token"},
		{"a 403 written by hand", byHand(http.StatusForbidden), 403, errs.CodeForbidden},
		{"a 401 written by hand", byHand(http.StatusUnauthorized), 401, errs.CodeUnauthenticated},
		{"a hidden resource", answer(authz.Decision{Outcome: authz.DenyHidden, Reason: authz.ReasonNoGrant}.Err()), 404, nil},
		{"a missing resource", answer(authz.NotFound()), 404, nil},
		{"a refused entry of a batch", func(w http.ResponseWriter, r *http.Request) {
			_, _ = errs.ProblemFor(r, noGrant, "")
			w.WriteHeader(http.StatusOK)
		}, 200, nil},
		{"the answer after a refused entry of another status", func(w http.ResponseWriter, r *http.Request) {
			httpserver.Problem(w, r, errs.E(errs.Unauthenticated, errs.CodeInvalidToken, ""))
			_, _ = errs.ProblemFor(r, noGrant, "")
		}, 401, "invalid_token"},
		{"a cause", answer(errs.E(errs.Forbidden, errs.CodeForbidden, "", errs.WithCause(errors.New(marker)), errs.WithOp(marker))), 403, "forbidden"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var log bytes.Buffer
			router := httpserver.NewClientRouter()
			router.HandleFunc("GET /x", c.h)
			chain := httpserver.Chain{
				Router:    router,
				AccessLog: observability.RequestLog(slog.New(slog.NewJSONHandler(&log, nil)), observability.NewMetrics("web")),
			}.Handler()
			w := httptest.NewRecorder()
			chain.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
			var rec map[string]any
			if err := json.Unmarshal(log.Bytes(), &rec); err != nil {
				t.Fatalf("the record: %v: %s", err, log.String())
			}
			if w.Code != c.status || rec["deny_reason"] != c.want {
				t.Errorf("%d, deny_reason %v; want %d, %v", w.Code, rec["deny_reason"], c.status, c.want)
			}
			if strings.Contains(log.String(), marker) {
				t.Errorf("the record holds the cause: %s", log.String())
			}
			if c.want != nil && strings.HasPrefix(c.want.(string), "deny.") && strings.Contains(w.Body.String()+headerText(w.Header()), "deny.") {
				t.Errorf("the answer holds the reason: %v %s", w.Header(), w.Body.String())
			}
		})
	}
}

// headerText is a header as text.
func headerText(h http.Header) string {
	var b strings.Builder
	_ = h.Write(&b)
	return b.String()
}
