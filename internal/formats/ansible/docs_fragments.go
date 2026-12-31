package ansible

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// The documentation fragments docs-blob/ takes over from other collections (R-ANS-063, Q-ANS-9940). An address answers for what it serves:
// a local repository's merges the collections the repository holds, a virtual one's those of the members an install of the collection
// through it takes. A fragment of any other repository stays a name there; the page of the entry merges it (internal/api/v1).

// fragmentPlace is a repository docs-blob/ may take fragments from. gives asks whether the caller is served a version of a collection there.
type fragmentPlace struct {
	id    int64
	name  string
	gives func(coll, ver string) bool
}

// placeOf is the repository mrq addresses: the caller may read the wiki of the version there, and its delivery rules, where the member of a
// virtual repository has any, admit it.
func placeOf(ctx context.Context, rq, mrq *formats.Request) fragmentPlace {
	ref := mrq.RepoRef()
	set := memberDelivery(rq, ref.Name)
	return fragmentPlace{id: ref.ID, name: ref.Name.Project + "/" + ref.Name.Key, gives: func(coll, ver string) bool {
		ns, n := split(coll)
		return (set == nil || set.Decide(coll, ver).Delivered) && wikiReadable(ctx, mrq, docsTarget(ns, n, ver))
	}}
}

// withFragments is src with the fragments of other collections merged into its entries. repoID is the repository that holds the version
// name ver; places are the repositories a collection may come from, by tier.
func withFragments(src docsSource, st Store, repoID int64, name, ver string, places func(ctx context.Context, coll string) ([][]fragmentPlace, error)) docsSource {
	load := src.load
	src.load = func(ctx context.Context) (rows.DocSet, bool, error) {
		set, found, err := load(ctx)
		if err != nil || !found {
			return set, found, err
		}
		m := docgen.NewForeign(ctx, name, func(coll string) (*docgen.Holding, error) {
			tiers, err := places(ctx, coll)
			if err != nil {
				return nil, err
			}
			requirement, err := st.Requirement(ctx, repoID, name, ver, coll)
			if err != nil {
				return nil, err
			}
			return heldAt(ctx, st, tiers, coll, requirement)
		})
		defer m.Release()
		set.Entries = slices.Clone(set.Entries)
		for i := range set.Entries {
			if set.Entries[i].Doc, _, err = m.Merge(set.Entries[i].Doc); err != nil {
				return rows.DocSet{}, false, err
			}
		}
		return set, true, nil
	}
	return src
}

// heldAt picks the version of coll the caller is given fragments of, nil for none.
func heldAt(ctx context.Context, st Store, tiers [][]fragmentPlace, coll, requirement string) (*docgen.Holding, error) {
	byID := map[int64]fragmentPlace{}
	ids := make([][]int64, len(tiers))
	for i, tier := range tiers {
		for _, p := range tier {
			byID[p.id] = p
			ids[i] = append(ids[i], p.id)
		}
	}
	held, err := st.FragmentHolders(ctx, slices.Concat(ids...), coll)
	if err != nil {
		return nil, err
	}
	tries := 0
	for _, k := range docgen.PickHeld(ids, held, requirement) {
		if !byID[k.RepoID].gives(coll, k.Version) {
			continue
		}
		if tries++; tries > docgen.MaxHeldTries {
			break
		}
		// A number a tombstone withholds although the row is there (a restore's replay, R-ANS-029) is not served, and gives nothing.
		if _, withheld, err := st.Tombstoned(ctx, k.RepoID, coll, k.Version); err != nil {
			return nil, err
		} else if withheld {
			continue
		}
		return &docgen.Holding{Version: k.Version, Repository: byID[k.RepoID].name, Fragments: func(names []string) ([]rows.DocFragment, error) {
			return st.DocFragments(ctx, k.RepoID, coll, k.Version, names)
		}}, nil
	}
	return nil, nil
}

// memberPlaces are the members of the virtual repository rq addresses that an install of a collection through it would take: planned for
// that collection, so its claims, pin rules and patterns apply. The member that holds the documentation goes first, then the others in the
// order of docsMembers.
func (f *Format) memberPlaces(rq *formats.Request, holder formats.RepoRef) func(context.Context, string) ([][]fragmentPlace, error) {
	return func(ctx context.Context, coll string) ([][]fragmentPlace, error) {
		ns, n := split(coll)
		p := formats.Path{Path: VersionsDocumentPath(ns, n)}
		plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
		if errs.KindOf(err) == errs.NotFound || err == nil && !plan.Admitted {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		tiers := make([][]fragmentPlace, 2)
		for _, pm := range plan.Members {
			mrq, err := memberRequest(rq, pm.Member.Name)
			if err != nil {
				return nil, err
			}
			place := placeOf(ctx, rq, mrq)
			through := place.gives
			place.gives = func(coll, ver string) bool {
				ns, n := split(coll)
				return wikiReadable(ctx, rq, docsTarget(ns, n, ver)) && through(coll, ver)
			}
			tier := 1
			if pm.Member.ID == holder.ID {
				tier = 0
			}
			tiers[tier] = append(tiers[tier], place)
		}
		return tiers, nil
	}
}
