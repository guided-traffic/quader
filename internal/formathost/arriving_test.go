package formathost

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_LIM_006_AFileItsReadersOwnFetchPaidForIsNotAdmittedAgain: the first client of a file, whose fetch step 9a admitted and charged,
// reads the arriving file without the check of a download from the cache, which a caller without room in cachedBytesPerHour would fail;
// any other reader passes the check. Unit tier, milliseconds; a file of a few bytes in memory.
func TestR_LIM_006_AFileItsReadersOwnFetchPaidForIsNotAdmittedAgain(t *testing.T) {
	figs := limits.Figures{}
	figs[limits.CachedBytesPerHour] = 1
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p1", Key: "p", Name: "p", Figures: figs}},
		Rules:    []limits.Rule{{ID: "r1", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "p"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	eng := limits.NewEngine(limits.Options{Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", LeaseTTL: time.Minute, Share: func() int { return 1 }})
	who, repo := limits.Caller{Kind: limits.CallerUser, PrincipalID: "u", TokenID: "t"}, qname.Repo{Project: "it", Key: "r"}
	pre := eng.Begin(who, repo)
	pre.AddCached(1)
	eng.Finish(pre)
	eng.Flush(context.Background())

	for _, counted := range []bool{true, false} {
		ctx := limits.WithCharge(context.Background(), eng.Begin(who, repo))
		rq := &formats.Request{
			Request: httptest.NewRequest(http.MethodGet, "/x", nil).WithContext(ctx), Route: &formats.Route{Kind: formats.Download},
			Repo: &repository.Repository{Name: repo, Format: "generic"},
		}
		rec := httptest.NewRecorder()
		err := (&Host{}).arriving(rq, "pkg/a.tgz", 7).Serve(ctx, rec, proxy.ArrivingFile{
			Size: 5, Counted: counted, Open: func(int64, int64) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("bytes")), nil },
		})
		if admitted := err == nil && rec.Body.String() == "bytes"; admitted != counted {
			t.Errorf("paid for by its own fetch %v: %v with %q", counted, err, rec.Body)
		}
	}
}
