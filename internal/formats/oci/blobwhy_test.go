package oci

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/items"
)

// TestR_STOR_055_ALayerWithoutAReadableCopyIsTheRegistrysError: a layer whose every stored copy is damaged is answered in the
// distribution specification's shape (R-OCI-008): 500 UNKNOWN, whose message is the sentence of Q-STOR-847 with the request ID, which
// docker prints; no Retry-After, since no retry helps (Q-STOR-846). A missing one is 503 UNAVAILABLE with Retry-After and its own sentence.
func TestR_STOR_055_ALayerWithoutAReadableCopyIsTheRegistrysError(t *testing.T) {
	tid, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	sid, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	r := httptest.NewRequest(http.MethodGet, "/v2/web/oci-local/library/alpine/blobs/sha256:"+strings.Repeat("ab", 32), nil)
	ctx := trace.ContextWithSpanContext(r.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid}))
	for _, c := range []struct {
		name, code, prefix string
		err                error
		status             int
		retry              bool
	}{
		{"every copy damaged", codeUnknown, "Every stored copy of this file is damaged in Quader's storage", items.Unreadable(ctx, nil), 500, false},
		{"every copy missing", codeUnavailable, "No stored copy of this file is in Quader's storage just now", items.Missing(ctx, nil), 503, true},
	} {
		t.Run("R-OCI-008 "+c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			New().WriteError(w, r.WithContext(ctx), c.err)
			var b struct {
				Errors []registryErrorBody `json:"errors"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil || w.Code != c.status || len(b.Errors) != 1 {
				t.Fatalf("status %d body %s: %v", w.Code, w.Body.String(), err)
			}
			if e := b.Errors[0]; e.Code != c.code || !strings.HasPrefix(e.Message, c.prefix) ||
				!strings.HasSuffix(e.Message, "(request ID 4bf92f3577b34da6a3ce929d0e0e4736).") {
				t.Fatalf("error = %+v", e)
			}
			if got := w.Header().Get("Retry-After") != ""; got != c.retry {
				t.Fatalf("Retry-After %q", w.Header().Get("Retry-After"))
			}
		})
	}
}
