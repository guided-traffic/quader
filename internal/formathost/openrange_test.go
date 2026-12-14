package formathost

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_HF_034_AXorbMeetsTheDownloadLimits: a ranged read of a stored item, the bytes of a Hugging Face xorb, is a transfer of the
// request (R-LIM-007): it names the repository that served and is admitted as a download, and a caller whose cachedBytesPerHour is used
// up gets the limits' refusal before any byte is opened (R-LIM-021). Unit tier, milliseconds; an item of a few bytes in memory.
func TestR_HF_034_AXorbMeetsTheDownloadLimits(t *testing.T) {
	for _, used := range []bool{false, true} {
		c := newLinkServe(t)
		c.figs[limits.CachedBytesPerHour] = 1_000
		h, err := New(Options{Runner: nopRunner{}, Decider: &fakeDecider{}, Items: c.items, Packages: mustPackages(t), Repos: c.repos, Links: c.links})
		if err != nil {
			t.Fatal(err)
		}
		x := limits.NewIndex(limits.Snapshot{
			Profiles: []limits.Profile{{ID: "p1", Key: "p", Name: "p", Figures: c.figs}},
			Rules:    []limits.Rule{{ID: "r1", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "p"}},
			Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
		})
		eng := limits.NewEngine(limits.Options{Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute, Share: func() int { return 1 }})
		who := limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr("198.51.100.31")}
		ctx := context.Background()
		if used {
			pre := eng.Begin(who, linkHolder)
			_ = eng.Admit(ctx, pre)
			pre.AddCached(1_000)
			eng.Finish(pre)
			eng.Flush(ctx)
		}
		charge := eng.Begin(who, linkHolder)
		ctx, _ = observability.WithRequestInfo(limits.WithCharge(ctx, charge))
		route := formats.Route{Name: "probe.xorb", Kind: formats.Volatile}
		rq := &formats.Request{
			Request: httptest.NewRequest(http.MethodGet, "/api/probe/web/probe-local/xorbs/0", nil).WithContext(ctx),
			Repo:    &repository.Repository{ID: "3", Name: linkHolder, Class: repository.Local, Format: "probe"},
			Route:   &route, Subject: authz.Subject{Name: "anonymous", Endpoint: "default"},
		}
		finish := h.Begin(rq)
		ref := formats.ItemRef{ID: c.row.ID, Repo: formats.RepoRef{ID: 3, Name: linkHolder, Class: formats.Local, Format: "probe"}, Path: c.row.Path}
		it := formats.Item{Ref: ref, Handle: handle{it: c.row}, Size: c.row.Size}
		body, err := h.Items().OpenRange(ctx, it, 1, 3)
		switch {
		case used:
			if e, _ := errs.As(err); err == nil || e.Code != limits.CodeDownloadLimitReached || c.items.opened != 0 {
				t.Errorf("used up: %v, opened %d", err, c.items.opened)
			}
		case err != nil:
			t.Errorf("admitted: %v", err)
		default:
			_, _ = io.Copy(io.Discard, body)
			_ = body.Close()
			if !charge.Download() || charge.ServedRepo() != c.row.RepoID || c.items.opened != 1 {
				t.Errorf("admitted: download %v, served by %d, opened %d", charge.Download(), charge.ServedRepo(), c.items.opened)
			}
		}
		finish()
		eng.Finish(charge)
	}
}
