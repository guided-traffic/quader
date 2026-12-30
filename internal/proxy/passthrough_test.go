package proxy

import (
	"context"
	"crypto/sha256"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// Pass-through (R-REPO-044) at the unit tier: the engine of the large-file tests (a loopback upstream, a real spool, an item store that
// counts) on a remote whose cache.storeArtifacts is false. Bodies of 80 KiB, just past the withheld tail, and of 5 bytes; about 0.1 s.

// countedSpools counts the bodies the engine spools.
type countedSpools struct {
	*spoolingItems
	spools atomic.Int64
}

func (c *countedSpools) Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error) {
	c.spools.Add(1)
	return c.spoolingItems.Spool(ctx, body, o)
}

// stagedHook is a fill hook that reads the size and the digests of a large body alone, which its client reads while it arrives.
type stagedHook struct{ countingHook }

func (stagedHook) StreamsFill(string) bool { return true }

func (stagedHook) InspectsStagedFill(string) bool { return true }

// TestR_REPO_044_AnArtifactPassedThroughStreamsToItsClientAndIsStoredNowhere: each client's request is its own upstream request, the
// body reaches the client whole with the Cache-Status detail pass-through, and nothing is committed. A body past the withheld tail
// streams through a hash and is never spooled; one that fits in the tail is spooled and answered whole. A body that fails its digest
// or the gate of an unstored body never completes. A background request and a request for metadata never pass through, and Fill
// refuses a remote that passes through with 422 not_applicable.
func TestR_REPO_044_AnArtifactPassedThroughStreamsToItsClientAndIsStoredNowhere(t *testing.T) {
	const size = 80 << 10
	body := bodyOf(size)
	sum := sha256.Sum256(body)
	var gets atomic.Int64
	w := newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		b := body
		if strings.HasPrefix(r.URL.Path, "/tiny") {
			b = []byte("bytes")
		}
		rw.Header().Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = rw.Write(b)
	})
	w.rem.Settings.Cache.StoreArtifacts = false
	counted := &countedSpools{spoolingItems: w.items}
	w.e.o.Items = counted
	pass := func(rq Request) (*clientWriter, flightResult) {
		cw := &clientWriter{header: http.Header{}}
		st := &reqState{role: roleLeader, get: true}
		st.stream = newStream(cw, w.e.now)
		res, _ := w.e.passArtifact(context.Background(), rq, st)
		st.stream.detach()
		return cw, res
	}

	t.Run("R-REPO-044 two downloads of one file are two upstream requests, both streamed, neither spooled nor stored", func(t *testing.T) {
		before := gets.Load()
		for i := range 2 {
			cw, res := pass(w.artifact("pkg/a.tgz"))
			if !res.passed || res.stored || res.err != nil {
				t.Fatalf("download %d: %+v", i+1, res)
			}
			if n, _ := cw.got(); n != size {
				t.Fatalf("download %d: the client got %d bytes, want %d", i+1, n, size)
			}
			if got := cw.header.Get("Cache-Status"); got != "quader; fwd=uri-miss; fwd-status=200; detail=pass-through" {
				t.Fatalf("download %d: Cache-Status %q", i+1, got)
			}
		}
		if n := gets.Load() - before; n != 2 {
			t.Fatalf("the upstream saw %d requests, want 2", n)
		}
		if counted.spools.Load() != 0 || w.items.commits.Load() != 0 {
			t.Fatalf("%d spools and %d commits, want none", counted.spools.Load(), w.items.commits.Load())
		}
	})

	t.Run("R-REPO-044 a body that fits in the withheld tail is spooled, answered whole and not stored", func(t *testing.T) {
		before := counted.spools.Load()
		cw, res := pass(w.artifact("tiny/b.txt"))
		if !res.passed || string(cw.body) != "bytes" || cw.header.Get("Content-Length") != "5" {
			t.Fatalf("%+v, the client got %q with length %q", res, cw.body, cw.header.Get("Content-Length"))
		}
		if counted.spools.Load()-before != 1 || w.items.commits.Load() != 0 {
			t.Fatalf("%d spools and %d commits, want one spool and no commit", counted.spools.Load()-before, w.items.commits.Load())
		}
	})

	t.Run("R-REPO-044 a hook that reads the digests alone holds no body passed through", func(t *testing.T) {
		before, inspected := counted.spools.Load(), 0
		rq := w.artifact("pkg/e.tar")
		rq.Adapter = stagedHook{countingHook{inspected: &inspected}}
		rq.Expected, rq.AlwaysVerify = Digests{SHA256: sum[:]}, true
		cw, res := pass(rq)
		if n, _ := cw.got(); !res.passed || res.err != nil || n != size {
			t.Fatalf("%+v, the client got %d bytes, want %d", res, n, size)
		}
		if n := counted.spools.Load() - before; n != 0 || inspected != 0 {
			t.Fatalf("%d spools and %d inspections, want neither: nothing is stored that the hook reads for", n, inspected)
		}
	})

	t.Run("R-REPO-044 nor is it asked about a body spooled for another reason", func(t *testing.T) {
		before, inspected := counted.spools.Load(), 0
		tiny := sha256.Sum256([]byte("bytes"))
		rq := w.artifact("tiny/e.tar")
		rq.Adapter = stagedHook{countingHook{inspected: &inspected}}
		rq.Expected, rq.AlwaysVerify = Digests{SHA256: tiny[:]}, true
		cw, res := pass(rq)
		if !res.passed || res.err != nil || string(cw.body) != "bytes" {
			t.Fatalf("%+v, the client got %q", res, cw.body)
		}
		if n := counted.spools.Load() - before; n != 1 || inspected != 0 {
			t.Fatalf("%d spools and %d inspections, want one spool and no inspection: the announced digest binds the body", n, inspected)
		}
	})

	t.Run("R-REPO-044 the hook still judges a body passed through that no announced digest binds", func(t *testing.T) {
		for name, change := range map[string]func(*Request){
			"no digest announced": func(*Request) {},
			"the policy compares none": func(rq *Request) {
				rq.Expected = Digests{SHA256: sum[:]}
				rq.Remote.Settings.Integrity.ChecksumPolicy = repository.ChecksumIgnore
			},
		} {
			rq, inspected := w.artifact("pkg/f.bin"), 0
			rq.Adapter = stagedHook{countingHook{inspected: &inspected, refuse: func(int) error {
				return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The hook refuses the body.")
			}}}
			change(&rq)
			cw, res := pass(rq)
			if n, _ := cw.got(); res.passed || res.err == nil || inspected != 1 || n != 0 {
				t.Fatalf("%s: %+v after %d inspections, the client got %d bytes, want a refusal and none", name, res, inspected, n)
			}
		}
	})

	t.Run("R-REPO-044 a body whose digest does not match never completes", func(t *testing.T) {
		rq := w.artifact("pkg/c.tgz")
		other := sha256.Sum256([]byte("other"))
		rq.Expected, rq.AlwaysVerify = Digests{SHA256: other[:]}, true
		cw, res := pass(rq)
		if res.passed || res.err == nil {
			t.Fatalf("a mismatching body passed: %+v", res)
		}
		if n, _ := cw.got(); n >= size {
			t.Fatalf("the client got all %d bytes of a mismatching body", n)
		}
	})

	t.Run("R-REPO-044 the gate of an unstored body refuses it before its withheld tail leaves", func(t *testing.T) {
		rq := w.artifact("pkg/d.tgz")
		var judged [32]byte
		rq.BodyGate = func(_ context.Context, d [32]byte) error {
			judged = d
			return errs.E(errs.Forbidden, errs.CodeForbidden, "The gate refuses the body.")
		}
		cw, res := pass(rq)
		if res.passed || res.err == nil || judged != sum {
			t.Fatalf("a refused body: %+v, judged %x", res, judged)
		}
		if n, _ := cw.got(); n != size-withheldTail {
			t.Fatalf("the client got %d bytes, want all but the withheld tail (%d)", n, size-withheldTail)
		}
	})

	t.Run("R-REPO-044 only a client's request for an artifact passes through", func(t *testing.T) {
		rq := w.artifact("pkg/a.tgz")
		meta, bg, stored := rq, rq, rq
		meta.Kind = Metadata
		bg.Priority = PriorityBackground
		stored.Remote.Settings.Cache.StoreArtifacts = true
		if !passesThrough(rq) || passesThrough(meta) || passesThrough(bg) || passesThrough(stored) {
			t.Fatalf("artifact %v, metadata %v, background %v, storing remote %v; want only the artifact",
				passesThrough(rq), passesThrough(meta), passesThrough(bg), passesThrough(stored))
		}
		bg.Ceiling = 1
		_, err := w.e.Fill(context.Background(), bg)
		if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeNotApplicable {
			t.Fatalf("Fill on a remote that passes through: %v, want not_applicable", err)
		}
	})
}
