package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/httplimit"
	"github.com/guided-traffic/quader/internal/qname"
)

// slowBody is an upstream body that arrives in chunks of 4 KiB, a millisecond apart.
type slowBody struct{ r *bytes.Reader }

func (s slowBody) Read(p []byte) (int, error) {
	time.Sleep(time.Millisecond)
	if len(p) > 4<<10 {
		p = p[:4<<10]
	}
	return s.r.Read(p)
}

type usageSum struct {
	mu                         sync.Mutex
	requests, cached, uncached int64
}

func (u *usageSum) Add(d limits.UsageDelta) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.requests += d.Requests
	u.cached += d.Cached
	u.uncached += d.Uncached
}

// TestR_LIM_006_TheBodyStreamedToTheLeaderOfAFillIsCountedOnceAsUncachedBytes: the leader's client of a staged fill receives the body
// while it arrives from the upstream (a spooled one: TestR_LIM_006_AReaderOfAnArrivingFilePaysItsOwnBytes). Every byte is counted where the engine reads it, as an uncached byte of the leader's charge, and
// the counting writer around the response passes the stream's writes uncounted, so the leader is charged the body once, as uncached
// bytes, and no cached byte (R-LIM-006). The pieces of the fill: the fetch's body reader, the stream with its withheld tail and the
// counting writer of the protocol paths, with the replica's limits engine on in-memory counters. A slow fake upstream of 96 KiB;
// milliseconds.
func TestR_LIM_006_TheBodyStreamedToTheLeaderOfAFillIsCountedOnceAsUncachedBytes(t *testing.T) {
	ctx := context.Background()
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p-open", Key: "open", Name: "open"}},
		Rules:    []limits.Rule{{ID: "r-users", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "open"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	usage := &usageSum{}
	le := limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 }, Usage: usage,
	})
	c := le.Begin(limits.Caller{Kind: limits.CallerUser, PrincipalID: "u-leader", TokenID: "tok-l"}, qname.Repo{Project: "it", Key: "npm-remote"})
	ctx = limits.WithCharge(ctx, c)

	body := bytes.Repeat([]byte("0123456789abcdef"), (withheldTail+32<<10)/16)
	resp := &http.Response{StatusCode: http.StatusOK, ContentLength: int64(len(body)), Body: io.NopCloser(slowBody{bytes.NewReader(body)})}
	rec := httptest.NewRecorder()
	w := httplimit.Wrap(ctx, rec, le, c, nil)
	s := newStream(w, time.Now)
	s.charge = c
	s.begin("application/octet-stream", resp.ContentLength, CacheStatus{Forwarded: "uri-miss", FwdStatus: http.StatusOK, Stored: true}.Header(), nil)

	f := &fetcher{e: &Engine{o: Options{Config: hsProxyConfig(t)}}, rq: Request{Kind: Artifact}, charge: c}
	r, done := f.bodyReader(ctx, resp, bodySink(nil, s))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	done()
	if rec.Body.Len() != len(body)-withheldTail {
		t.Fatalf("the client received %d bytes while the body arrived, want all but the withheld tail of %d", rec.Body.Len(), withheldTail)
	}
	if !s.finish() || !bytes.Equal(rec.Body.Bytes(), body) {
		t.Fatalf("the leader's client did not receive the whole body (%d of %d bytes)", rec.Body.Len(), len(body))
	}

	if cached, uncached := c.Totals(); cached != 0 || uncached != int64(len(body)) {
		t.Fatalf("the leader's charge holds %d cached and %d uncached bytes, want 0 and %d", cached, uncached, len(body))
	}
	le.Finish(c)
	le.Flush(ctx)
	usage.mu.Lock()
	defer usage.mu.Unlock()
	if usage.requests != 1 || usage.cached != 0 || usage.uncached != int64(len(body)) {
		t.Fatalf("the usage store learnt %d requests, %d cached and %d uncached bytes, want 1, 0 and %d",
			usage.requests, usage.cached, usage.uncached, len(body))
	}
}
