package bastionmark

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface"
)

// TestR_BAS_013_TheSourceOfAVolatileRouteIsAnArtifact: the stored file a Bastion asked for as the source of a volatile route's answer
// (Q-BAS-570), a 200 or 304 with a validator, is marked artifact and never counted, whatever the serve noted, so the Bastion keeps it and
// reports no download of it; the route's own answer, without a validator, and an answer with one to a forward that asked for no source
// stay pass. A download route's answer to the ask is the artifact it always is, counted as noted. Headers only.
func TestR_BAS_013_TheSourceOfAVolatileRouteIsAnArtifact(t *testing.T) {
	counted := func(ctx context.Context) { bastionmain.NoteCounted(ctx) }
	etag := func(w http.ResponseWriter) { w.Header().Set("Etag", `"0123"`) }
	for _, c := range []struct {
		name, recognize, path string
		status                int
		respond               func(http.ResponseWriter)
		class                 iface.Class
		counted               bool
	}{
		{"the source", "forward-source", "/api/mk/web/mk-local/s/left-pad", 200, etag, iface.ClassArtifact, false},
		{"the source validated", "forward-source", "/api/mk/web/mk-local/s/left-pad", 304, etag, iface.ClassArtifact, false},
		{"the route's own answer", "forward-source", "/api/mk/web/mk-local/s/left-pad", 200, nil, iface.ClassPass, false},
		{"no ask", "forward", "/api/mk/web/mk-local/s/left-pad", 200, etag, iface.ClassPass, false},
		{"a download asked", "forward-source", "/api/mk/web/mk-local/f/x.bin", 200, etag, iface.ClassArtifact, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			r.status, r.respond, r.notes = c.status, c.respond, counted
			rec := r.do(http.MethodGet, c.path, hRecognize, c.recognize, hCred, "token")
			if m := markingOf(t, rec); m.Class != c.class || m.Counted != c.counted {
				t.Fatalf("class %s counted %v, want %s %v", m.Class, m.Counted, c.class, c.counted)
			}
		})
	}
}

// TestR_BAS_095_AGetOfAWritingRouteIsRefused: a forwarded GET of a route that writes, an upload's session and the Hugging Face client's
// request for a Xet write token among them, is refused read_only before any decision or handler (Q-BAS-571), so an upload through a
// Bastion ends at its first request with the refusal of every write; an ordinary caller's GET of the route is served. Headers only.
func TestR_BAS_095_AGetOfAWritingRouteIsRefused(t *testing.T) {
	r := newRig(t)
	rec := r.do(http.MethodGet, "/api/mk/web/mk-local/u/left-pad", hRecognize, "forward", hCred, "token")
	if rec.Code != http.StatusForbidden || rec.Header().Get("X-Mk-Error") != iface.CodeReadOnly || len(r.reached) != 0 {
		t.Fatalf("a forwarded GET of an upload route: %d %v, handlers %v", rec.Code, rec.Header(), r.reached)
	}
	if rec := r.do(http.MethodGet, "/api/mk/web/mk-local/u/left-pad", hCred, "token"); rec.Code != http.StatusOK || len(r.reached) != 1 {
		t.Fatalf("an ordinary caller's GET of an upload route: %d", rec.Code)
	}

	hf := newRig(t, huggingface.New())
	var writing int
	for _, rt := range huggingface.New().Routes() {
		if rt.Method != http.MethodGet || (rt.Kind != formats.Upload && rt.Kind != formats.Delete && rt.Kind != formats.Admin) {
			continue
		}
		for _, ex := range rt.Examples {
			writing++
			rec := hf.do(http.MethodGet, "/api/huggingface/web/hf-local/"+ex, hRecognize, "forward", hCred, "token")
			if rec.Code != http.StatusForbidden || rec.Header().Get("X-Error-Message") != errs.ReadOnlyDetail {
				t.Errorf("GET %s: %d %v %s", ex, rec.Code, rec.Header(), rec.Body)
			}
		}
	}
	if writing < 2 {
		t.Fatalf("%d GET examples of writing routes: the route table looks empty", writing)
	}
}
