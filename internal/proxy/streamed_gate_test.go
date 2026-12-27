package proxy

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_MAL_013_AStreamedFillPassesTheGateOfItsDigestBeforeItsTail: the first answer of a miss, which streams to the client that
// leads the fetch, passes the gate of its digest's row before its withheld tail leaves, also where the address fixes no digest and the
// tail waits for the commit (Q-REPO-726): a digest the gate refuses (one already known infected) is stored, so every later request meets
// the gate of the stored item, and the leader's client is left without its last 64 KiB; one the gate passes completes. The gate is asked
// once per fill. The engine of the large-file tests; bodies of 80 KiB; about 0.1 s.
func TestR_MAL_013_AStreamedFillPassesTheGateOfItsDigestBeforeItsTail(t *testing.T) {
	const size = 80 << 10
	body := bodyOf(size)
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		_, _ = rw.Write(body)
	})
	refusal := errs.E(errs.Forbidden, errs.CodeMalwareFound, "The digest is known infected.")
	for i, c := range []struct {
		name   string
		answer error
		want   int
	}{
		{"refused", refusal, size - withheldTail},
		{"passed", nil, size},
	} {
		t.Run("R-MAL-013 "+c.name, func(t *testing.T) {
			var asked atomic.Int32
			rq := w.artifact("pkg/" + strconv.Itoa(i) + ".tgz")
			rq.BodyGate = func(_ context.Context, d [32]byte) error {
				asked.Add(1)
				if d != sha256.Sum256(body) {
					t.Errorf("the gate is asked about another digest")
				}
				return c.answer
			}
			commits := w.items.commits.Load()
			cw, results := w.client(rq)
			res := within(t, "the client's end", 2*time.Second, results)
			if errors.Is(res.err, errCut) != (c.answer != nil) || w.items.commits.Load() != commits+1 {
				t.Fatalf("the client ended %+v, %d commits; want a refused one cut and the body stored once", res, w.items.commits.Load()-commits)
			}
			if n, _ := cw.got(); n != c.want {
				t.Fatalf("the client has %d bytes, want %d", n, c.want)
			}
			if n := asked.Load(); n != 1 {
				t.Fatalf("the gate was asked %d times, want once", n)
			}
		})
	}
}
