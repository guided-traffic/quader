package cargo

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/qname"
)

// virtualSearch answers a search of a virtual repository (R-CARGO-014, Q-CARGO-14): each member the caller may read is searched as a request
// made for it, a local member and a remote member that may not ask its upstream or keeps a word of q from it (keptAway) from its rows
// (rowsSearch), a remote member through its upstream (remoteSearch), the local members first and each tier by position. A crate is named
// once, by the first member that names it, a copy a local member shows giving way to a remote member's crate (yields); a name a claim, a pin
// rule or a pattern of the virtual repository keeps away from a member is not taken from it (R-REPO-023). total counts the same way (Q-CARGO-2760): a member's rows are read whole, so each of its crates counts once and
// only where the answer could list it; an upstream is asked for one page, and what that page shows and the answer leaves out is taken out of
// the upstream's total (H-4133). The answer is the first page of the union. A remote member whose upstream fails answers from its rows, as one that may not ask its upstream does. The members are planned
// anywhere in each (the search's PathInfo.NameFiltered, Q-AUTHZ-456): a caller whose grants name crates searches a member as it would
// directly (readAccess), and readable keeps its hits to those crates.
func virtualSearch(ctx context.Context, rq *formats.Request, q string, perPage int) (*searchAnswer, error) {
	out := &searchAnswer{Crates: []searchCrate{}}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, (&Format{}).Classify(rq.Path))
	if err != nil || !plan.Admitted || len(plan.Members) == 0 {
		return out, err
	}
	members := slices.Clone(plan.Members)
	slices.SortStableFunc(members, func(a, b formats.PlannedMember) int {
		return cmp.Or(cmp.Compare(a.Tier, b.Tier), cmp.Compare(a.Position, b.Position))
	})
	keys := make([]qname.Repo, len(members))
	for i, m := range members {
		keys[i] = m.Member.Name
	}
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, keys)
	if err != nil {
		return nil, err
	}
	seen := map[string]int{} // the crate's place in the union
	for _, m := range members {
		shape := scope.Shape(m.Member.Name)
		if shape == formats.ReadNone {
			continue
		}
		mrq, ok, err := memberRequest(rq, m.Member.Name.String())
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		all := shape == formats.ReadAll
		var ans *searchAnswer
		away := m.Tier == formats.TierLocal
		if !away {
			if away, err = keptAway(ctx, rq, m.Member, q); err != nil {
				return nil, err
			}
		}
		if !away {
			// An upstream that fails or cannot be asked costs the member's crates it stores nothing: its rows answer for it.
			if ans, err = remoteSearch(ctx, mrq, all, q, perPage); err != nil && !errs.IsMemberFailure(err) {
				return nil, err
			}
		}
		if ans == nil {
			if ans, err = rowsSearch(ctx, mrq, all, q, maxSearchCrates); err != nil {
				return nil, err
			}
		}
		listed := 0
		for _, c := range ans.Crates {
			canonical := names.Canonical(c.Name)
			at, again := seen[canonical]
			if again && (m.Tier == formats.TierLocal || at >= len(out.Crates) || !out.Crates[at].yields(c)) {
				continue
			}
			away, err := searchguard.KeepsPackage(ctx, rq, m.Member, canonical)
			if err != nil {
				return nil, err
			}
			if away {
				continue
			}
			if again {
				out.Crates[at] = c
				continue
			}
			seen[canonical] = len(seen)
			listed++
			if len(out.Crates) < perPage {
				out.Crates = append(out.Crates, c)
			}
		}
		out.Meta.Total = min(out.Meta.Total+countLess(ans.Meta.Total, len(ans.Crates)-listed, listed), math.MaxInt32)
	}
	return out, nil
}
