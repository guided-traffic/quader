package proxy

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_REPO_029_ARefusedPathReachesTheFormatMarked: the error of a metadata document the upstream answers with 403 keeps the mark a
// format reads, with its code, status and Cache-Status, and stores no negative entry: the next request asks again. A 401 is not marked.
// Unit tier, a loopback stub, milliseconds, no data.
func TestR_REPO_029_ARefusedPathReachesTheFormatMarked(t *testing.T) {
	for status, marked := range map[int]bool{http.StatusForbidden: true, http.StatusUnauthorized: false} {
		asked := 0
		w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
			asked++
			rw.WriteHeader(status)
		})
		for range 2 {
			rq := w.artifact("noarch/index")
			rq.Kind = Metadata
			_, err := w.e.Metadata(t.Context(), rq)
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeUpstreamAuthFailed || e.Status() != http.StatusBadGateway || e.Headers["Cache-Status"] == "" {
				t.Fatalf("%d: %v, want 502 %s with Cache-Status", status, err, errs.CodeUpstreamAuthFailed)
			}
			if errs.IsUpstreamForbidden(err) != marked {
				t.Errorf("%d: marked %t, want %t", status, !marked, marked)
			}
		}
		if asked != 2 {
			t.Errorf("%d: the upstream was asked %d times, want 2", status, asked)
		}
	}
}
