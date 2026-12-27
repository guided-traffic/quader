package proxy

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/quota"
)

// TestR_REPO_054_AnAnswersQuotaReachesThePassThatAsked fetches a document in the background, whose download runs apart from the caller's
// context, and expects what the answer said of the upstream's limit at the caller. Unit, a loopback upstream, a document of two bytes,
// milliseconds.
func TestR_REPO_054_AnAnswersQuotaReachesThePassThatAsked(t *testing.T) {
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("RateLimit-Limit", "100;w=60")
		rw.Header().Set("RateLimit-Remaining", "3")
		rw.Header().Set("RateLimit-Reset", "20")
		_, _ = rw.Write([]byte("{}"))
	})
	var quotas quota.Notes
	read := errors.New("the document was read") // the test ends where the answer has been read: nothing is stored
	_, err := w.e.Metadata(quota.With(context.Background(), &quotas), Request{
		Remote: w.rem, Path: "index", Kind: Metadata, Priority: PriorityBackground, Ceiling: 1, Populate: mayPopulate{},
		Adapter: chargingAdapter{prepare: func(context.Context) error { return read }},
	})
	if err == nil {
		t.Fatal("the document's reader was not asked")
	}
	q, ok := quotas.Tightest()
	if want := (quota.Quota{Limit: 100, Remaining: 3, Reset: 20 * time.Second, Window: time.Minute}); !ok || q != want {
		t.Fatalf("the pass learnt %+v, %v, want %+v", q, ok, want)
	}
}
