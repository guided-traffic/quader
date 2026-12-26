package v1

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/formats/ansible/docgen"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The documentation fragments an entry's page takes over from other collections (R-ANS-063, Q-ANS-9940): any repository of the
// installation can hold the collection, and the reader gets what they may read there. Nothing is fetched from an upstream.

// foreignDocs finds the versions of other collections one documentation read takes fragments from.
type foreignDocs struct {
	ps      PackageServices
	st      AnsibleStore
	scopeOf func(view.ScopeRequest) (view.Scope, error)
	// repo holds the version name ver that is read; virtuals are the virtual repositories the reader gets it through.
	repo      repository.Repository
	name, ver string
	virtuals  []qname.Repo
}

// hold picks the version of coll the read takes its fragments from, nil for none: the highest version the read version's dependency
// admits, of the nearest repositories that hold an archive the reader is shown and whose wiki they may read.
func (f foreignDocs) hold(ctx context.Context, coll string) (*docgen.Holding, error) {
	sc, err := f.scopeOf(view.ScopeRequest{Formats: []string{"ansible"}, ExactName: coll})
	if err != nil {
		return nil, err
	}
	topo := sc.Topology()
	tiers := fragmentTiers(topo, f.repo, f.virtuals)
	held, err := f.st.FragmentHolders(ctx, slices.Concat(tiers...), coll)
	if err != nil || len(held) == 0 {
		return nil, err
	}
	requirement, err := f.st.Requirement(ctx, f.repo.NumericID(), f.name, f.ver, coll)
	if err != nil {
		return nil, err
	}
	tries := 0
	for _, k := range docgen.PickHeld(tiers, held, requirement) {
		repo := topo.Name(k.RepoID)
		if !sc.MayReadWiki(repo, coll, k.Version) {
			continue
		}
		if tries++; tries > docgen.MaxHeldTries {
			break
		}
		// The version a reader is not shown there, a withheld one among them, gives nothing.
		d, found, err := f.ps.View.Version(ctx, sc, "ansible", coll, k.Version)
		if err != nil {
			return nil, err
		}
		if !found || !slices.ContainsFunc(d.Repositories, func(e view.RepositoryEntry) bool { return e.Repo == repo }) {
			continue
		}
		return &docgen.Holding{Version: k.Version, Repository: repo.Project + "/" + repo.Key, Fragments: func(names []string) ([]rows.DocFragment, error) {
			return f.st.DocFragments(ctx, k.RepoID, coll, k.Version, names)
		}}, nil
	}
	return nil, nil
}

// fragmentTiers are the physical Ansible repositories in the order a fragment's collection is looked for: the repository of the
// documentation, the other members of the virtual repositories it is read through, the others of its project, the rest.
func fragmentTiers(topo view.Topology, repo repository.Repository, virtuals []qname.Repo) [][]int64 {
	own := repo.NumericID()
	members := topo.Expand(topo.IDs(virtuals))
	tiers := make([][]int64, 4)
	for _, id := range topo.Physical() {
		r, ok := topo.Repository(id)
		if !ok || r.Format != "ansible" {
			continue
		}
		tier := 3
		switch {
		case id == own:
			tier = 0
		case slices.Contains(members, id):
			tier = 1
		case r.Name.Project == repo.Name.Project:
			tier = 2
		}
		tiers[tier] = append(tiers[tier], id)
	}
	return tiers
}

// mergedFragments is the member mergedFragments of an entry, nil for none.
func mergedFragments(taken []docgen.Taken) *[]gen.PackageDocMergedFragment {
	if len(taken) == 0 {
		return nil
	}
	out := make([]gen.PackageDocMergedFragment, len(taken))
	for i, t := range taken {
		out[i] = gen.PackageDocMergedFragment{Name: t.Fragment, Collection: t.Collection, Version: t.Version, Repository: t.Repository}
	}
	return &out
}
