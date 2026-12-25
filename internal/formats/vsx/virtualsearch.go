package vsx

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// The search and the UUIDs of a virtual repository (R-VSX-031, Q-VSX-31): questions that name no extension, so the format asks the members
// of the plan itself.
//
//	the local members' rows ─▶ one list of their hits, in the search's order ─┐
//	the remote members' upstreams, in their order, from the offset past it ───┴▶ one window over the lists laid end to end
//	   ─▶ without a hit another member serves in this one's place (KeepsAway) ─▶ the page's extensions, each through its merge
//
// The count is the sum of the members' counts, of the local members' what the caller may read (Q-VSX-88), less the hits left out of a window
// that reaches the end of the lists (count, Q-VSX-2800). A query that names an extension a claim, a pin rule or a rule keeps away from a
// remote is not sent to its upstream.

// vmember is a member of a virtual repository's plan with the request made for it.
type vmember struct {
	formats.PlannedMember
	rq *formats.Request
}

// searchMembers are the members of a question that names no extension: those the caller reads anything of, the local ones first.
func (f *Format) searchMembers(ctx context.Context, rq *formats.Request) ([]vmember, error) {
	p := formats.Path{Path: pathSearch}
	return plannedMembers(ctx, rq, p, f.Classify(p))
}

// plannedMembers are the members of the request's plan for a path, in the resolution order; none where the virtual's own patterns refuse
// it.
func plannedMembers(ctx context.Context, rq *formats.Request, p formats.Path, info formats.PathInfo) ([]vmember, error) {
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, info)
	if err != nil || !plan.Admitted {
		return nil, err
	}
	var out []vmember
	for _, m := range plan.Members {
		mrq, err := memberRequest(rq, m.Member.Name.String())
		if err != nil {
			return nil, err
		}
		if mrq != nil {
			out = append(out, vmember{PlannedMember: m, rq: mrq})
		}
	}
	slices.SortStableFunc(out, func(a, b vmember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	return out, nil
}

// virtualHits is the page of a virtual repository's search, the count over every member, how many hits of the window the page leaves out,
// whether hits follow the window, and whether a remote member could not be asked.
type virtualHits struct {
	page    []extension
	total   int
	left    int
	more    bool
	partial bool
}

// count is the number of hits the answer states where shown of the page's are rendered: the ones a window that reaches the end leaves out
// are not counted, so that an empty answer says none. While hits follow, the sum stands, as a client reaches them by it.
func (h virtualHits) count(shown int) int {
	if h.more {
		return max(h.total, shown)
	}
	return max(h.total-h.left-(len(h.page)-shown), shown)
}

// virtualSearch searches the members: s is the search as a local member's rows answer it, params as a remote member's upstream does. A
// remote member that fails is left out; where no member answered, the first failure is the answer.
func (f *Format) virtualSearch(ctx context.Context, rq *formats.Request, st Store, s localSearch, params url.Values) (virtualHits, error) {
	members, err := f.searchMembers(ctx, rq)
	if err != nil {
		return virtualHits{}, err
	}
	seen := map[extension]bool{}
	hits, err := mergedLocalHits(ctx, rq, st, members, s.Search, seen)
	if err != nil {
		return virtualHits{}, err
	}
	var out virtualHits
	out.page, out.total = s.page(hits)
	answered := false
	var failed error
	for _, m := range members {
		if m.Tier == formats.TierLocal {
			answered = true
			continue
		}
		if !m.MayFill {
			continue // its search is its upstream's, which this caller may not ask (H-4440)
		}
		found, held, total, err := remoteHits(ctx, rq, m, s, params, out.total)
		if errs.IsMemberFailure(err) {
			failed, out.partial = cmp.Or(failed, err), true
			continue
		}
		if err != nil {
			return virtualHits{}, err
		}
		answered = true
		out.total += total
		out.left += held - len(found)
		for _, e := range found {
			if seen[e] {
				out.left++
				continue
			}
			seen[e] = true
			out.page = append(out.page, e)
		}
	}
	out.more = out.total > s.offset+s.size
	if !answered && failed != nil {
		return virtualHits{}, failed
	}
	return out, nil
}

// mergedLocalHits are the hits of every local member, each extension once with its latest time, less those another member serves in the
// member's place and those the caller may not read through the virtual. seen takes each of them.
func mergedLocalHits(ctx context.Context, rq *formats.Request, st Store, members []vmember, s rows.Search, seen map[extension]bool) ([]rows.Hit, error) {
	byID := map[string]rows.Hit{}
	for _, m := range members {
		if m.Tier != formats.TierLocal {
			continue
		}
		hits, err := localHits(ctx, m.rq, st, s)
		if err != nil {
			return nil, err
		}
		for _, h := range hits {
			away, err := searchguard.KeepsPackage(ctx, rq, m.Member, h.Folded)
			if err != nil {
				return nil, err
			}
			if have, ok := byID[h.Folded]; !away && (!ok || h.PublishedAt.After(have.PublishedAt)) {
				byID[h.Folded] = h
			}
		}
	}
	all := make([]rows.Hit, 0, len(byID))
	for _, h := range byID {
		all = append(all, h)
	}
	readable, err := readableExtensions(ctx, rq, extensionsOf(all))
	if err != nil {
		return nil, err
	}
	kept := make([]rows.Hit, 0, len(readable))
	for _, e := range readable {
		seen[e] = true
		kept = append(kept, byID[e.id()])
	}
	return kept, nil
}

// remoteHits asks a remote member's upstream for its part of the window of s, where before hits of other members lie before its first: its
// hits that the member serves, how many hits its answer held in the window, and its whole count. An upstream that may not be asked, one
// without a search and a query a word of which is kept away from the member (keptAway) find nothing. The upstream is asked for one hit
// where the window ends before the member's first, as only its answer says how many it has.
func remoteHits(ctx context.Context, rq *formats.Request, m vmember, s localSearch, params url.Values, before int) (kept []extension, held, total int, err error) {
	away, err := keptAway(ctx, rq, m.Member, params)
	if err != nil || away {
		return nil, 0, 0, err
	}
	offset := max(s.offset-before, 0)
	size := s.offset + s.size - before - offset
	asked := url.Values{}
	for k, v := range params {
		asked[k] = v
	}
	asked.Set("offset", strconv.Itoa(offset))
	asked.Set("size", strconv.Itoa(max(size, 1)))
	res, err := m.rq.Host.Remote().Query(ctx, m.rq, formats.Query{Path: formats.Path{Path: pathSearch}, Params: asked})
	switch {
	case errors.Is(err, formats.ErrOffline), errs.KindOf(err) == errs.NotFound:
		return nil, 0, 0, nil
	case err != nil:
		return nil, 0, 0, err
	}
	a, order, err := readSearch(res.Body)
	if err != nil {
		return nil, 0, 0, err
	}
	if size <= 0 {
		return nil, 0, a.TotalSize, nil
	}
	for _, e := range order[:min(size, len(order))] {
		away, err := searchguard.KeepsPackage(ctx, rq, m.Member, e.id())
		if err != nil {
			return nil, 0, 0, err
		}
		if !away {
			kept = append(kept, e)
		}
	}
	return kept, min(size, len(a.Extensions)), a.TotalSize, nil
}

// searchVirtual answers a gallery's filter that names no extension over the members.
func (f *Format) searchVirtual(ctx context.Context, rq *formats.Request, flt query.Filter, flags query.Flags) (galleryResult, error) {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return galleryResult{}, err
	}
	found, err := f.virtualSearch(ctx, rq, st, gallerySearch(flt), searchParams(flt))
	if err != nil {
		return galleryResult{}, err
	}
	exts, partial, err := f.answerOf(ctx, rq, st, found.page, flags, nil)
	if err != nil {
		return galleryResult{}, err
	}
	res := result(exts, found.count(len(exts)))
	res.partial = found.partial || partial
	return res, nil
}

// answerVirtualSearch answers GET api/-/search over the members, with the parameters restSearchParams checked.
func (f *Format) answerVirtualSearch(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, params url.Values, tp string, all bool) error {
	s := restSearch(params, tp)
	found, err := f.virtualSearch(ctx, rq, st, s, params)
	if err != nil {
		return err
	}
	hits, partial, err := searchHits(ctx, rq, st, found.page, tp, all)
	if err != nil {
		return err
	}
	markPartial(w, found.partial || partial)
	return writeJSON(rq, w, restPage[restSearchEntry]{Offset: s.offset, TotalSize: found.count(len(hits)), Extensions: hits})
}

// virtualUUIDs resolves the UUIDs of a query (R-VSX-009, R-VSX-031): Quader's from the rows of every member, another by the first remote
// member that resolves it, one whose upstream the caller may not ask from the answers it stores. What a member's rows name is read
// through the merge like any extension, so a UUID opens nothing the caller may not read. A member that fails is passed over.
func (f *Format) virtualUUIDs(ctx context.Context, rq *formats.Request, st Store, uuids []string) (map[string]extension, error) {
	members, err := f.searchMembers(ctx, rq)
	if err != nil {
		return nil, err
	}
	out := map[string]extension{}
	left := uuids
	for _, m := range members {
		own, err := ownUUIDs(ctx, st, m.Member.ID, left)
		if err != nil {
			return nil, err
		}
		for u, e := range own {
			out[u] = e
		}
		left = slices.DeleteFunc(slices.Clone(left), func(u string) bool { _, ok := out[u]; return ok })
	}
	found := make([]extension, len(left))
	ok := make([]bool, len(left))
	atOnce(ctx, len(left), func(i int) error {
		for _, m := range members {
			if m.Tier == formats.TierLocal {
				continue
			}
			mrq := *m.rq
			mrq.CacheView = mrq.CacheView || !m.MayFill
			if e, hit, err := foreignUUID(ctx, &mrq, left[i]); err == nil && hit {
				found[i], ok[i] = e, true
				return nil
			}
		}
		return nil
	})
	for i, u := range left {
		if ok[i] {
			out[u] = found[i]
		}
	}
	return out, nil
}
