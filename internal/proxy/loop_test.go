package proxy

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// R-REPO-025: a fetch whose client request came back from a remote's upstream (it carries the installation's own loop mark) is
// refused with upstream_loop before it joins a flight, so it never waits for the outer request's flight of the same entry, which
// waits for it; a request with another installation's mark joins as any request does. The outer flight is held open by the test.
// Unit tier, milliseconds, no upstream, no data.
func TestR_REPO_025_AFetchThatCameBackIsRefusedBeforeItJoinsAFlight(t *testing.T) {
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	own := hopmark.Of("this")
	var self hopmark.Self
	self.Set(own)
	e, err := newEngine(Options{Runner: noRunner{}, Items: noItems{}, Caches: reg, Config: hsProxyConfig(t), HopMark: &self}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	rem := Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote}, id: 7}
	rq := Request{Remote: rem, Path: "pkg/doc", Kind: Metadata}
	key := kv.NewFlightKey(rem.id, rq.Path, rq.Variant).String()
	outer, leader := e.joinOrLead(key, nil, "") // the outer request's flight: it waits for the inner request's answer and never ends here
	if !leader {
		t.Fatal("the outer flight is not the first")
	}

	back := hopmark.WithReceived(context.Background(), []hopmark.Mark{hopmark.Of("before"), own})
	res, end := e.collapse(back, rq, &reqState{role: roleLeader})
	if ee, ok := errs.As(res.err); !ok || ee.Code != errs.CodeUpstreamLoop || end != endDone {
		t.Fatalf("the inner request: %v, end %d", res.err, end)
	}
	if n := outer.joined.Load(); n != 0 {
		t.Fatalf("the inner request joined the outer flight (%d joined)", n)
	}

	ctx, cancel := context.WithCancel(hopmark.WithReceived(context.Background(), []hopmark.Mark{hopmark.Of("another")}))
	cancel() // it joins and leaves at once: its client has gone
	if _, end := e.collapse(ctx, rq, &reqState{role: roleLeader}); end != endGone || outer.joined.Load() != 1 {
		t.Fatalf("a request with another installation's mark: end %d, %d joined", end, outer.joined.Load())
	}
}
