package nuget

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
)

// The count of a forwarded search for a caller whose read is decided per package or version
// (R-NUGET-034, Q-NUGET-163): what the pages seen support, never the upstream's totalHits, for a
// remote addressed directly and for a remote member of a virtual repository, the requests that ask
// for no results included. The upstream is in memory and pages over fifty one-version packages.

// upstreamHits is the totalHits of countingUpstream: no count a row-level caller sees may equal it,
// or equal it less a page's removals.
const upstreamHits = 50

// countingUpstream is an upstream search of Up.P00 to Up.P49 that answers the skip and take it is
// sent, and records them.
type countingUpstream struct {
	mu    sync.Mutex
	pages []string
}

func (u *countingUpstream) query(_ context.Context, _ *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	skip, _ := strconv.Atoi(q.Params.Get("skip"))
	take, _ := strconv.Atoi(q.Params.Get("take"))
	u.mu.Lock()
	u.pages = append(u.pages, fmt.Sprintf("%d+%d", skip, take))
	u.mu.Unlock()
	var data []string
	for i := skip; i < min(skip+take, upstreamHits); i++ {
		data = append(data, fmt.Sprintf(`{"id":"Up.P%02d","version":"1.0.0","versions":[{"version":"1.0.0","downloads":1}]}`, i))
	}
	body := fmt.Sprintf(`{"totalHits":%d,"data":[%s]}`, upstreamHits, strings.Join(data, ","))
	return &formats.QueryResult{ContentType: "application/json", Body: []byte(body), FetchedAt: time.Now()}, nil
}

func (u *countingUpstream) asked() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := slices.Clone(u.pages)
	u.pages = nil
	return out
}

// evenOnly is a row-level read of the even packages Up.P00, Up.P02, …: half of every page is
// removed.
func evenOnly() formats.ReadScope {
	return scopeFake{shape: formats.ReadRows, may: func(pkg, _ string) bool {
		n, err := strconv.Atoi(strings.TrimPrefix(pkg, "up.p"))
		return err == nil && n%2 == 0
	}}
}

func searchConfig(window int) *config.Config {
	return &config.Config{NuGet: config.NuGet{Search: config.NuGetSearch{
		DefaultTake: 20, MaxTake: 1000, MaxSkip: 3000, VirtualMergeWindow: window, RemoteResultTTL: time.Minute,
	}}}
}

// countedRemote is the remote nuget-org addressed directly, forwarding to up, read by a caller of
// the scope given.
func countedRemote(t *testing.T, up *countingUpstream, scope formats.ReadScope) *formattest.Host {
	t.Helper()
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, RepoKey: "nuget-org", Remote: &formattest.MemRemote{Queries: up.query}, Data: listOf(),
		Resolver: &remoteResolver{scope: scope},
	})
	h.Format().(*Format).Bind(h, searchConfig(1000), nil)
	return h
}

// TestR_NUGET_034_ARowLevelCallersForwardedCountRestsOnThePagesSeen: a page counts the results
// before it, the results it keeps and one page more while the upstream reports more; take=0 asks
// for one page of the default take and counts from it; a skip past the upstream's results asks for
// the last page before the end and counts from it. Neither returns results, and no count is the
// upstream's.
func TestR_NUGET_034_ARowLevelCallersForwardedCountRestsOnThePagesSeen(t *testing.T) {
	up := &countingUpstream{}
	h := countedRemote(t, up, evenOnly())
	for _, c := range []struct {
		query   string
		total   int
		results int
		asked   []string
	}{
		{"q=up&skip=10&take=10", 10 + 5 + 10, 5, []string{"10+10"}},
		{"q=up&take=0", 0 + 10 + 20, 0, []string{"0+20"}},
		{"q=up&skip=5&take=0", 5 + 10 + 20, 0, []string{"5+20"}},
		{"q=up&skip=60&take=10", 40 + 5, 0, []string{"60+10", "40+10"}},
		{"q=up&skip=50&take=0", 30 + 10, 0, []string{"50+20", "30+20"}},
		{"q=up&skip=40&take=10", 40 + 5, 5, []string{"40+10"}},
	} {
		d := forwardedOf(t, doSearch(t, h, c.query))
		if d.TotalHits == upstreamHits {
			t.Errorf("%s: the upstream's count reached the caller", c.query)
		}
		if d.TotalHits != c.total || len(d.Data) != c.results {
			t.Errorf("%s: totalHits %d and %d results, want %d and %d", c.query, d.TotalHits, len(d.Data), c.total, c.results)
		}
		if got := up.asked(); !slices.Equal(got, c.asked) {
			t.Errorf("%s: the upstream was asked for %v, want %v", c.query, got, c.asked)
		}
	}
}

// TestR_NUGET_016_AnUnrestrictedCallerKeepsTheUpstreamsCount: a caller who may read every package
// of the remote sees the upstream's totalHits less the page's removals, and take=0 asks the
// upstream for no results.
func TestR_NUGET_016_AnUnrestrictedCallerKeepsTheUpstreamsCount(t *testing.T) {
	up := &countingUpstream{}
	h := countedRemote(t, up, allScope())
	for query, asked := range map[string]string{"q=up&take=0": "0+0", "q=up&skip=10&take=10": "10+10"} {
		if d := forwardedOf(t, doSearch(t, h, query)); d.TotalHits != upstreamHits {
			t.Errorf("%s: totalHits %d, want the upstream's %d", query, d.TotalHits, upstreamHits)
		}
		if got := up.asked(); !slices.Equal(got, []string{asked}) {
			t.Errorf("%s: the upstream was asked for %v, want %s", query, got, asked)
		}
	}
}

// TestR_NUGET_018_ARowLevelCallersCountThroughAVirtualRepositoryRestsOnThePagesSeen: a remote
// member asked for the merge window counts what its page supports and one client page more; a skip
// at or beyond the window, where the members are asked to count only, and take=0 have the member
// ask for one client page and count from it. A local member of two packages counts exactly.
func TestR_NUGET_018_ARowLevelCallersCountThroughAVirtualRepositoryRestsOnThePagesSeen(t *testing.T) {
	up := &countingUpstream{}
	res := &mergeResolver{scope: evenOnly()}
	f := New()
	res.f = f
	members := []formats.PlannedMember{memberAt(11, "local", formats.TierLocal, 0), memberAt(20, "remote", formats.TierRemote, 1)}
	res.plan = &formats.VirtualPlan{Admitted: true, Members: members}
	st := &perRepoSearch{Store: nugettest.New(), repos: map[int64]*searchFake{11: listOf(pkg("Up.P00", "2.0.0"), pkg("Up.P98", "1.0.0"))}}
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Virtual, RepoKey: "all", Data: st, Resolver: res, Remote: &formattest.MemRemote{Queries: up.query}})
	withMembers(h, members)
	f.Bind(h, searchConfig(6), nil)

	for _, c := range []struct {
		query string
		// total is the local member's 2 and the remote member's count, less the one package both
		// hold.
		total int
		ids   []string
		asked []string
	}{
		{"q=up&skip=0&take=4", 2 + (0 + 2 + 4) - 1, []string{"Up.P00", "Up.P98", "Up.P02"}, []string{"0+4"}},
		{"q=up&skip=6&take=3", 2 + (0 + 2 + 3) - 0, nil, []string{"0+3"}},
		{"q=up&skip=40&take=10", 2 + (0 + 5 + 10) - 0, nil, []string{"0+10"}},
		{"q=up&take=0", 2 + (0 + 10 + 20) - 0, nil, []string{"0+20"}},
	} {
		d := decodeSearch(t, doSearch(t, h, c.query))
		if d.TotalHits != c.total || !slices.Equal(idsOf(d), c.ids) {
			t.Errorf("%s: totalHits %d, results %v; want %d and %v", c.query, d.TotalHits, idsOf(d), c.total, c.ids)
		}
		if got := up.asked(); !slices.Equal(got, c.asked) {
			t.Errorf("%s: the upstream was asked for %v, want %v", c.query, got, c.asked)
		}
	}
}
