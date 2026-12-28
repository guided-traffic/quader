package nuget

import (
	"context"
	"errors"
	"math"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/qname"
)

// The v2 search of a remote and of a virtual repository (R-NUGET-045, R-NUGET-047): Search() and a Packages() query that fixes no ID.
//
// A remote of a v2 upstream passes the search through to the upstream's Search() as R-NUGET-016 passes a v3 search: the engine's
// pass-through (Host.Remote().Query) owns the request and the cache of the answer, the query is the one Quader's parser read, written
// by Quader's own writer, and what a caller sees of the answer is decided here: an entry is removed when the remote's patterns, its
// delivery rules, a claim or a pin rule, the endpoint's exposure or the caller's read keep it away, and the kept ones are written anew
// with the repository's addresses. The upstream's paging stays hidden: the remote asks at its own $skip, and asks again from where the
// upstream's page ended until the client's page is full, within maxV2SearchAsks requests; an upstream's next link or $skiptoken is
// never followed and never reaches a client. The search is answered from what the remote holds (its rows, as a local repository's
// search) for a v3 upstream (Q-NUGET-232), and when forwardSearch is off, on the cache view, on an endpoint that fills no caches, for a
// protected term, and when the upstream cannot be asked or fails.
//
//	Search()  ─► v2 upstream, may forward? ─► Search() at $skip, $top … ─► keep for caller ─► entries written anew
//	          └► otherwise ─► the remote's rows (v2FromRows)
//
// A virtual repository asks every member the plan leaves for the first $skip+$top entries within 6,000, a local member from its rows
// and a remote member as above, merges them member by member in resolution order with the entries of an ID taken from the first
// member that answered it and an exact ID of the searchTerm first, and cuts its own page.

// v2SearchPath is the repository path of a v2 upstream's search, which UpstreamQuery maps to the upstream's Search().
const v2SearchPath = V2FeedSegment + "/Search()"

// maxV2SearchAsks bounds the requests one page of a v2 search sends to the upstream (Q-NUGET-240): an upstream may answer fewer
// entries than $top asks (the galleries' FindPackagesById answers 40 and 100 a page), so a page is asked again from where the
// upstream's answer ended, and the bound keeps one client's page within the requests an upstream's limits allow (R-NUGET-045).
const maxV2SearchAsks = 8

// maxV2SearchBytes bounds what one page of a v2 search reads of its upstream's answers together, inflated (Q-NUGET-3840): PSResourceGet's
// page of 6,000 entries is about 41 MB at the PowerShell Gallery's 6.9 KB an entry [V-live 2026-12-19]. An answer above
// proxy.query_cache_bytes is asked for anew by the next request.
const maxV2SearchBytes = 64 << 20

// v2RemoteSearch answers a search of a remote repository addressed directly.
func (f *Format) v2RemoteSearch(ctx context.Context, rq *formats.Request, q odata.Query) (v2Answer, error) {
	s := searchSource{rq: rq, call: rq, ref: rq.RepoRef(), admits: patternsOf(rq.Repo), budget: newScanBudget(), page: q.Limit()}
	return f.v2SearchOf(ctx, s, q)
}

// v2SearchOf answers a search of one remote: forwarded when it may be, else, and when the upstream cannot be asked, from what the
// remote holds.
func (f *Format) v2SearchOf(ctx context.Context, s searchSource, q odata.Query) (v2Answer, error) {
	scope, err := s.rq.Host.Resolver().ReadScope(ctx, s.rq, []qname.Repo{s.ref.Name})
	if err != nil {
		return v2Answer{}, err
	}
	forward, err := f.mayForwardV2(ctx, s, q)
	if err != nil {
		return v2Answer{}, err
	}
	if forward {
		a, answered, err := f.forwardV2(ctx, s, scope, q)
		if err != nil || answered {
			return a, err
		}
	}
	t := searchTarget{key: s.ref.Name, id: s.ref.ID, admits: s.admits}
	if set := formats.Delivery(s.call); set != nil {
		t.delivers = func(lowerID, lowerVersion string) bool { return set.Decide(lowerID, lowerVersion).Delivered }
	}
	return f.v2FromRows(ctx, s.rq, q, scope, t, s.budget)
}

// mayForwardV2 decides whether a v2 search goes to the upstream: only to a v2 upstream (Q-NUGET-232), and under the rules of the v3
// search's forwarding (mayForward): not when the remote turned forwarding off, not on its cache view, not on an endpoint that fills no
// caches, and not when a word, a tag or a text of the $filter is protected for this remote; a withheld query is counted.
func (f *Format) mayForwardV2(ctx context.Context, s searchSource, q odata.Query) (bool, error) {
	switch {
	case !settingsOf(s.call.Repo.Config).ForwardSearch, s.rq.CacheView:
		return false, nil
	case s.rq.Subject.Endpoint != "" && !s.rq.Subject.CacheFill:
		return false, nil
	}
	v2, err := upstreamSpeaksV2(ctx, s.call.Host, s.call)
	switch {
	case err == nil && !v2:
		return false, nil
	case err != nil && (ctx.Err() != nil || isInternalFault(err)):
		return false, err
	case err != nil:
		f.forwardV2Failed(s, err)
		return false, nil
	}
	terms, err := v2SearchTerms(q)
	if err != nil {
		return false, err
	}
	// The tags and the texts the $filter compares leave as written: each is read word by word, a quote a word's end, so that no
	// quote carries a protected name past the rule.
	for _, text := range append(append([]string(nil), q.Tags...), q.Filter.Texts()...) {
		more, _ := search.Parse(strings.ReplaceAll(text, `"`, " "))
		terms = append(terms, more...)
	}
	for _, name := range withheldNames(terms) {
		away, err := s.rq.Host.Resolver().KeepsAway(ctx, s.rq, s.ref, name)
		if err != nil {
			return false, err
		}
		if away {
			f.replicaOf(s.rq.Host).search.withheldQuery(s.ref.Name.String())
			return false, nil
		}
	}
	return true, nil
}

// forwardV2 asks the upstream and keeps what the caller may see of its answer. answered is false when the remote answers from what it
// holds instead: it may not contact its upstream for this caller and holds no copy (formats.ErrOffline), or the upstream failed or
// answered with something that is no feed; a failure is counted. A replica without memory for the answer refuses the request, which the
// client repeats: an answer from what the remote holds would pass for the upstream's.
func (f *Format) forwardV2(ctx context.Context, s searchSource, scope formats.ReadScope, q odata.Query) (v2Answer, bool, error) {
	a, err := f.askV2Upstream(ctx, s, scope, q)
	switch {
	case err == nil:
		return a, true, nil
	case ctx.Err() != nil:
		return v2Answer{}, false, ctx.Err()
	case errors.Is(err, formats.ErrOffline):
		return v2Answer{}, false, nil
	case isInternalFault(err), isNoRoom(err):
		return v2Answer{}, false, err
	}
	f.forwardV2Failed(s, err)
	return v2Answer{}, false, nil
}

// isNoRoom reports the memory guard's refusal of what an answer holds (R-ARCH-005).
func isNoRoom(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeServerBusy
}

func (f *Format) forwardV2Failed(s searchSource, err error) {
	f.replicaOf(s.rq.Host).search.forwardFailed(s.ref.Name.String())
	logOf(s.rq).Info("the forwarded v2 search of a NuGet remote failed; the remote answers from what it holds", "repo", s.ref.Name, "error", err)
}

// askV2Upstream fills the client's page from the upstream's answers: from $skip on, asked again from where an answer ended while the
// page is not full and the upstream says more follow (its m:count, else its next link), within maxV2SearchAsks requests. The count is
// the upstream's less the entries removed from the pages seen, never below what the page shows, for a caller who reads the remote
// whole; a caller whose read is decided per package or version is told what the pages seen support, one page more while the upstream
// has more (rowLevelCount, Q-NUGET-163). The next page starts where the upstream's entries the page took ended.
func (f *Format) askV2Upstream(ctx context.Context, s searchSource, scope formats.ReadScope, q odata.Query) (v2Answer, error) {
	want := q.Limit()
	k := f.v2Keeper(s, scope)
	w := newV2Writer(s.rq)
	budget := remote.NewBudget(ctx, maxV2SearchBytes)
	defer budget.Release()
	var (
		a        v2Answer
		consumed int
		removed  int
		count    int64
		hasCount bool
		more     bool
	)
	for ask := 0; ask < maxV2SearchAsks; ask++ {
		feed, err := f.v2UpstreamPage(ctx, s, budget, q, q.Skip+consumed, want-consumed)
		if err != nil {
			return v2Answer{}, err
		}
		if ask == 0 {
			count, hasCount = feed.Count, feed.HasCount
		}
		page := feed.Entries[:min(len(feed.Entries), want-consumed)]
		for _, ue := range page {
			e, ok, err := k.keep(ctx, w, ue)
			if err != nil {
				return v2Answer{}, err
			}
			if !ok {
				removed++
				continue
			}
			a.entries = append(a.entries, e)
		}
		consumed += len(page)
		more = len(feed.Entries) > 0 && (feed.HasCount && int64(q.Skip+consumed) < feed.Count || feed.Next != "")
		if !more || consumed >= want {
			break
		}
	}
	a.paged = true
	if more {
		a.next = q.Skip + consumed
	}
	switch {
	case rowLevel(scope, s.ref), !hasCount:
		a.total = rowLevelCount(q.Skip, len(a.entries), more, want)
	default:
		a.total = max(int(min(max(count, 0), math.MaxInt32))-removed, q.Skip+len(a.entries))
	}
	return a, nil
}

// v2UpstreamPage asks the upstream's Search() for top entries from skip on: the query as the parser read it, with the count asked
// for and pre-releases included for a Packages() query, whose answer holds every listed version (R-NUGET-042).
func (f *Format) v2UpstreamPage(ctx context.Context, s searchSource, budget *remote.Budget, q odata.Query, skip, top int) (*odata.UpstreamFeed, error) {
	asked := odata.Query{
		Function: odata.Search, Filter: q.Filter, OrderBy: q.OrderBy, Skip: skip, Top: max(top, 0), HasTop: true, InlineCount: true,
		SearchTerm: q.SearchTerm, Words: q.Words, Tags: q.Tags, IncludePrerelease: q.IncludePrerelease || q.Function == odata.Packages,
		SemVer2: q.SemVer2,
	}
	params, err := url.ParseQuery(asked.Encode())
	if err != nil {
		return nil, internalError(err)
	}
	res, err := s.rq.Host.Remote().Query(ctx, s.call, formats.Query{
		Path: formats.Path{Path: v2SearchPath}, Params: params, TTL: f.replicaOf(s.rq.Host).cfg.Search.RemoteResultTTL,
	})
	if err != nil {
		return nil, err
	}
	return budget.V2Search(res.Body, odata.MaxTop)
}

// v2Keeper decides on the entries of a forwarded answer for one caller.
type v2Keeper struct {
	f     *Format
	s     searchSource
	scope formats.ReadScope
	view  formats.ExposureView
}

func (f *Format) v2Keeper(s searchSource, scope formats.ReadScope) *v2Keeper {
	return &v2Keeper{f: f, s: s, scope: scope, view: viewOf(s.rq)}
}

// keep writes an entry of the upstream's answer as this caller may see it; ok is false for one that is removed: one that is no NuGet
// version, one the patterns do not admit, one the remote's delivery rules refuse, one a claim or a pin rule keeps away from the remote
// (addressed directly; a virtual repository decides that in its merge), one the endpoint does not expose, and one the caller may not
// read. The entry is written anew from the upstream's properties (R-NUGET-041), with the latest flags and the counts the upstream
// stated and the repository's own addresses.
func (k *v2Keeper) keep(ctx context.Context, w *v2Writer, ue odata.UpstreamEntry) (odata.Entry, bool, error) {
	e, ok := remote.ReadV2Entry(ue)
	if !ok {
		return odata.Entry{}, false, nil
	}
	s, id, ver := k.s, e.LowerID, e.Version.Row.LowerVersion
	if !s.call.Repo.Admits(id, false) || !s.admits.admits(id) {
		return odata.Entry{}, false, nil
	}
	if set := formats.Delivery(s.call); set != nil && (!set.Package(id).Delivered || !set.Decide(id, ver).Delivered) {
		return odata.Entry{}, false, nil
	}
	if !s.merged {
		away, err := searchguard.KeepsPackage(ctx, s.rq, s.ref, id)
		if err != nil || away {
			return odata.Entry{}, false, err
		}
	}
	if k.view != nil && (!k.view.Package(id) || !k.view.Version(id, ver)) {
		return odata.Entry{}, false, nil
	}
	switch k.scope.Shape(s.ref.Name) {
	case formats.ReadAll:
	case formats.ReadRows:
		if !k.scope.MayRead(s.ref.Name, id, ver) {
			return odata.Entry{}, false, nil
		}
	default:
		return odata.Entry{}, false, nil
	}
	reg := e.Version.Row
	reg.Downloads = e.VersionDownloads
	m := v2Match{lowerID: id, row: odata.Row{IsLatestVersion: e.IsLatest, IsAbsoluteLatestVersion: e.IsAbsoluteLatest}, downloads: e.Downloads}
	out, err := w.entry(m, reg, e.SHA512, e.Size)
	if err != nil {
		return odata.Entry{}, false, nil //nolint:nilerr // an entry whose metadata cannot be written is one the upstream got wrong: removed
	}
	return out, true, nil
}

// v2MemberAnswer is the answer of one member of a virtual repository to a v2 search.
type v2MemberAnswer struct {
	member formats.PlannedMember
	a      v2Answer
	err    error
}

// v2VirtualSearch answers a search of a virtual repository (R-NUGET-047): the members the plan leaves are asked for the first
// $skip+$top entries within 6,000, at most maxMemberSearches at once and on one scan budget, as R-NUGET-018 asks them, with the patterns
// that apply to each member's IDs (Q-NUGET-77); the read scope of the local members decides their rows as a read through the virtual
// repository. The answers are merged by mergeV2, and the virtual repository pages the merge by its own $skip.
func (f *Format) v2VirtualSearch(ctx context.Context, rq *formats.Request, q odata.Query) (v2Answer, error) {
	plan, err := rq.Host.Resolver().Plan(ctx, rq, formats.Path{}, formats.PathInfo{Kind: formats.PathVolatile})
	if err != nil {
		return v2Answer{}, err
	}
	if !plan.Admitted || len(plan.Members) == 0 {
		return v2Answer{}, nil
	}
	admits, err := memberPatterns(rq, plan)
	if err != nil {
		return v2Answer{}, err
	}
	var keys []qname.Repo
	for _, m := range plan.Members {
		if m.Tier == formats.TierLocal {
			keys = append(keys, m.Member.Name)
		}
	}
	var scope formats.ReadScope
	if len(keys) > 0 {
		if scope, err = rq.Host.Resolver().ReadScope(ctx, rq, keys); err != nil {
			return v2Answer{}, err
		}
	}
	mq := q
	mq.Skip, mq.Top, mq.HasTop, mq.InlineCount = 0, min(q.Skip+q.Limit(), odata.MaxTop), true, true
	if q.Skip >= odata.MaxTop {
		mq.Top = 0 // a page past the bound needs no entry; the members only count
	}
	results := make([]v2MemberAnswer, len(plan.Members))
	budget := newScanBudget()
	sem := make(chan struct{}, maxMemberSearches)
	var wg sync.WaitGroup
	for i, m := range plan.Members {
		results[i].member = m
		if err := ctx.Err(); err != nil {
			results[i].err = err
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			results[i].err = ctx.Err()
			continue
		}
		wg.Add(1)
		// A panic in a member's answer fails the search with the internal error a handler's panic answers (R-ARCH-028).
		panics.Go(logOf(rq), "a member's v2 search of a NuGet virtual repository", func() {
			defer func() { <-sem }()
			admit := admits[m.Member.Name.String()]
			if m.Tier == formats.TierLocal {
				t := searchTarget{key: m.Member.Name, id: m.Member.ID, admits: admit}
				results[i].a, results[i].err = f.v2FromRows(ctx, rq, mq, scope, t, budget)
				return
			}
			call, err := memberRequest(rq, m.Member.Name)
			if err != nil {
				results[i].err = err
				return
			}
			s := searchSource{rq: rq, call: call, ref: m.Member, merged: true, admits: admit, budget: budget, page: q.Limit()}
			results[i].a, results[i].err = f.v2SearchOf(ctx, s, mq)
		}, func(err error) {
			if err != nil {
				results[i].err = errs.Wrap(err, "nuget.search")
			}
			wg.Done()
		})
	}
	wg.Wait()
	for _, r := range results {
		if r.err != nil {
			return v2Answer{}, r.err
		}
	}
	return f.mergeV2(ctx, rq, q, results, admits)
}

// mergedV2 is an entry of the merge with what its order reads.
type mergedV2 struct {
	e       odata.Entry
	lowerID string
	row     odata.Row
}

// mergeV2 merges the members' answers (R-NUGET-047, R-NUGET-018): member by member in resolution order, each member's own order kept;
// the entries of an ID come from the first member that answered it, a later member's are duplicates; an entry the member's patterns
// do not admit or a claim or a pin rule keeps away from its member is removed. An ID the searchTerm names exactly comes first; a
// $orderby orders the whole, then the ID and the version, as a local repository's answer. The count is the members' counts less the
// duplicates and the removals the window showed, never below what was merged.
func (f *Format) mergeV2(ctx context.Context, rq *formats.Request, q odata.Query, results []v2MemberAnswer, admits map[string]admission) (v2Answer, error) {
	owner := map[string]string{}
	away := map[string]bool{}
	var all []mergedV2
	removed, duplicates, total := 0, 0, 0
	for _, r := range results {
		key := r.member.Member.Name.String()
		total += r.a.total
		for _, e := range r.a.entries {
			lower, ok := lowerID(e.ID)
			if !ok || !admits[key].admits(lower) {
				removed++
				continue
			}
			kept, decided := away[key+"\x00"+lower]
			if !decided {
				k, err := searchguard.KeepsPackage(ctx, rq, r.member.Member, lower)
				if err != nil {
					return v2Answer{}, err
				}
				kept, away[key+"\x00"+lower] = k, k
			}
			if kept {
				removed++
				continue
			}
			if o, seen := owner[lower]; seen && o != key {
				duplicates++
				continue
			}
			owner[lower] = key
			pv, err := version.Parse(e.Version)
			if err != nil {
				removed++
				continue
			}
			all = append(all, mergedV2{e: e, lowerID: lower, row: odata.Row{ID: e.ID, Version: pv}})
		}
	}
	if q.OrderBy != odata.OrderNone {
		slices.SortStableFunc(all, func(a, b mergedV2) int {
			if c := q.OrderBy.Compare(&a.row, &b.row); c != 0 {
				return c
			}
			if c := strings.Compare(a.lowerID, b.lowerID); c != 0 {
				return c
			}
			return version.Compare(b.row.Version, a.row.Version)
		})
	} else if exact := exactV2IDs(q); len(exact) > 0 {
		slices.SortStableFunc(all, func(a, b mergedV2) int {
			switch {
			case exact[a.lowerID] == exact[b.lowerID]:
				return 0
			case exact[a.lowerID]:
				return -1
			}
			return 1
		})
	}
	out := v2Answer{total: max(total-removed-duplicates, len(all))}
	end := min(q.Skip+q.Limit(), len(all), odata.MaxTop)
	for i := q.Skip; i < end; i++ {
		out.entries = append(out.entries, all[i].e)
	}
	return out, nil
}

// exactV2IDs are the words of a searchTerm that are an ID whole, lower-cased: such an ID comes first (R-NUGET-018 step 3).
func exactV2IDs(q odata.Query) map[string]bool {
	out := map[string]bool{}
	for _, w := range q.Words {
		if id, ok := lowerID(w); ok {
			out[id] = true
		}
	}
	return out
}
