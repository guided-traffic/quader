package limits

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
)

// slowUpstream is an upstream body that arrives in chunks of 1 KiB, a millisecond apart.
type slowUpstream struct{ r *bytes.Reader }

func (s slowUpstream) Read(p []byte) (int, error) {
	time.Sleep(time.Millisecond)
	if len(p) > 1<<10 {
		p = p[:1<<10]
	}
	return s.r.Read(p)
}

// TestR_LIM_006_AFetchThatGoesOnAfterItsClientLeftIsChargedInFullToTheLeader: the leader's client leaves while the body of its fetch
// still arrives. The fetch goes on detached (R-REPO-026) and holds the leader's charge as the remote engine's fetch does
// (fetcher.run in internal/proxy): the leader is charged the one upstream request step 9a counted and every byte the engine read,
// also those after the client left, in its budget windows and in the usage store, and the charge leaves the buffer only when the
// fetch released it (R-LIM-006, Q-LIM-5). In-memory counters, a slow fake upstream of 16 KiB; milliseconds.
func TestR_LIM_006_AFetchThatGoesOnAfterItsClientLeftIsChargedInFullToTheLeader(t *testing.T) {
	ctx := context.Background()
	f := BuiltinProfiles()[ProfileAnonymous]
	f[UncachedBytesPerSecond] = 0 // no pace: the rig's clock stands still
	r := newRig(t, ModeEnforce, f)
	leader := r.e.Begin(anonCaller("198.51.100.40"), qname.Repo{Project: "it", Key: "npm-remote"})
	if st := r.e.Check(ctx, leader, time.Time{}, nil); st.Err != nil {
		t.Fatal(st.Err)
	}
	if err := r.e.MayFetch(ctx, leader, 21, true); err != nil {
		t.Fatalf("step 9a: %v", err)
	}
	leader.Hold()
	body := bytes.Repeat([]byte{'x'}, 16<<10)
	rd := leader.Reader(ctx, slowUpstream{bytes.NewReader(body)})
	if _, err := io.ReadFull(rd, make([]byte, 6<<10)); err != nil {
		t.Fatal(err)
	}

	r.e.Finish(leader) // the client left
	r.e.Flush(ctx)
	if n := r.e.activeCharges(); n != 1 {
		t.Fatalf("%d charges in the buffer after the client left, want the leader's, which its fetch holds", n)
	}
	if req, _, cached, uncached, upstream, _ := r.usage.sum(); req != 1 || cached != 0 || uncached != 6<<10 || upstream != 1 {
		t.Fatalf("after the client left: %d requests, %d cached, %d uncached bytes, %d upstream requests; want 1, 0, %d, 1",
			req, cached, uncached, upstream, 6<<10)
	}

	if _, err := io.Copy(io.Discard, rd); err != nil {
		t.Fatal(err)
	}
	leader.Release()
	r.e.Flush(ctx)
	if req, _, cached, uncached, upstream, _ := r.usage.sum(); req != 1 || cached != 0 || uncached != int64(len(body)) || upstream != 1 {
		t.Fatalf("after the fetch ended: %d requests, %d cached, %d uncached bytes, %d upstream requests; want 1, 0, %d, 1",
			req, cached, uncached, upstream, len(body))
	}
	if n := r.e.activeCharges(); n != 0 {
		t.Fatalf("%d charges left in the buffer after the fetch released the leader's", n)
	}
	if res, err := r.store.mem.Run(ctx, readUncached(r, leader.Key)); err != nil || res[0].Cur != int64(len(body)) {
		t.Fatalf("the leader's uncached window holds %v (%v), want %d", res, err, len(body))
	}
	if res, err := r.store.mem.Run(ctx, readUpstream(r, leader.Key)); err != nil || res[0].Cur != 1 {
		t.Fatalf("the leader's upstream window holds %v (%v), want 1", res, err)
	}
}
