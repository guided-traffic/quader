package report

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// imageDigests reads the digests of the manifests that only the given tags of images stand for in a repository
// (store.API.WithheldImageDigests).
type imageDigests func(ctx context.Context, repoID int64, tags []store.NameVersion) ([]store.NameVersion, error)

// refusedPackages answers packages of the repositories, by their ID, that the claims may refuse them: each one the request can meet, and
// others beside it.
type refusedPackages func(ctx context.Context, refused map[int64]repository.RefusedNames) ([]store.Pair, error)

// refusedFindings are the packages of the findings the filter selects: the ones it names, else read from the findings and not from the
// packages, since a resolved finding outlives its package (H-318).
func (s *Service) refusedFindings(f store.Filter) refusedPackages {
	if names := f.PackageNames(); len(names) > 0 {
		return refusedNames(names...)
	}
	return func(ctx context.Context, refused map[int64]repository.RefusedNames) ([]store.Pair, error) {
		ids := slices.Sorted(maps.Keys(refused))
		if ids = narrowIDs(ids, f); len(ids) == 0 {
			return nil, nil
		}
		var exact []string
		var ranges []store.NameRange
		for _, id := range ids {
			exact = append(exact, refused[id].Exact...)
			for _, r := range refused[id].Prefixes {
				ranges = append(ranges, store.NameRange(r))
			}
		}
		// The remotes of a format are refused the same names, so each name is asked for once.
		slices.Sort(exact)
		slices.SortFunc(ranges, func(a, b store.NameRange) int { return cmp.Or(cmp.Compare(a.Low, b.Low), cmp.Compare(a.High, b.High)) })
		pairs, cut, err := s.st.RefusedPackages(ctx, ids, slices.Compact(exact), slices.Compact(ranges), f, s.cfg.MaxScopeRows+1)
		if err == nil && (cut || len(pairs) > s.cfg.MaxScopeRows) {
			err = tooBroad()
		}
		return pairs, err
	}
}

// refusedNames are the packages of the names, in each of the repositories.
func refusedNames(names ...string) refusedPackages {
	return func(_ context.Context, refused map[int64]repository.RefusedNames) ([]store.Pair, error) {
		out := make([]store.Pair, 0, len(refused)*len(names))
		for _, id := range slices.Sorted(maps.Keys(refused)) {
			for _, n := range names {
				out = append(out, store.Pair{RepoID: id, Package: n})
			}
		}
		return out, nil
	}
}

// withhold takes away from the scope what the package view does not show the caller of the remote repositories it reads and does not
// decide: what a request's examination keeps (withholdExamined) and the names a global claim refuses the remote (withholdClaimed). Their
// findings are in no list, count, grade and export, and their versions are no holders of a package view. The anonymous subject decides
// nothing.
func (s *Service) withhold(ctx context.Context, sc *Scope, c Caller, images imageDigests, packages refusedPackages) error {
	var remotes []int64
	for _, id := range sc.Readable {
		if class, _ := sc.snap.Topo.Class(id); class == repository.Remote && (c.Decides == nil || c.Anonymous || !c.Decides(id)) {
			remotes = append(remotes, id)
		}
	}
	if len(remotes) == 0 {
		return nil
	}
	if err := s.withholdExamined(ctx, sc, remotes, images); err != nil {
		return err
	}
	return s.withholdClaimed(ctx, sc, remotes, packages)
}

// withholdExamined takes away what a request's examination keeps from who does not decide (remote-curation.md R-CUR-015, Q-CUR-283), read
// by the reader the package view asks: a withheld version, and a package withheld whole. An image's findings name the manifest, not the
// tag (R-VULN-037): of a tag withheld while another tag of its name is shown, the manifests only withheld tags stand for are withheld as
// versions too (images).
func (s *Service) withholdExamined(ctx context.Context, sc *Scope, remotes []int64, images imageDigests) error {
	if s.withheld == nil {
		return nil
	}
	all, err := s.withheld(ctx, remotes)
	if err != nil {
		return err
	}
	for _, id := range remotes {
		w, ok := all[id]
		if !ok || w.Empty() {
			continue
		}
		r, _ := sc.snap.Repository(id)
		var tags []store.NameVersion
		for _, name := range w.Names() {
			if w.Package(name) {
				sc.WithheldPackages = append(sc.WithheldPackages, store.PackageEntry(id, name))
				continue
			}
			for _, v := range w.Versions(name) {
				sc.WithheldRows = append(sc.WithheldRows, store.RowEntry(id, name, v))
				if r.Format == imageFormat {
					tags = append(tags, store.NameVersion{Name: name, Version: v})
				}
			}
		}
		if len(tags) > 0 {
			digests, err := images(ctx, id, tags)
			if err != nil {
				return err
			}
			for _, d := range digests {
				sc.WithheldRows = append(sc.WithheldRows, store.RowEntry(id, d.Name, d.Version))
			}
		}
	}
	sc.Holders = slices.DeleteFunc(sc.Holders, func(h store.Candidate) bool {
		w, ok := all[h.RepoID]
		return ok && slices.Contains(remotes, h.RepoID) && w.Version(h.Package, h.Version)
	})
	return nil
}

// withholdClaimed takes away what a remote stored of a name a global claim covers (repositories-and-proxy.md R-REPO-023, Q-REPO-18850):
// it is served to nobody, unless a pin rule of a virtual repository the caller reads leaves the name to the remote. An installation
// without a global claim asks the database nothing.
func (s *Service) withholdClaimed(ctx context.Context, sc *Scope, remotes []int64, packages refusedPackages) error {
	if s.claims == nil {
		return nil
	}
	refused, err := view.RefusedNamesOf(ctx, s.claims, sc.snap.Topo, remotes, nil, func(v int64) bool { return sc.virtual[v] })
	if err != nil || len(refused) == 0 {
		return err
	}
	pairs, err := packages(ctx, refused)
	if err != nil {
		return err
	}
	rows := make(map[int64]*rowfilter.Evaluator, len(refused))
	holds := func(id int64, name string) bool {
		names, ok := refused[id]
		if !ok {
			return false
		}
		if rows[id] == nil {
			rows[id] = names.Restrict(rowfilter.All()).Evaluator()
		}
		return !rows[id].Allows(name, "")
	}
	for _, p := range pairs {
		if holds(p.RepoID, p.Package) {
			sc.WithheldPackages = append(sc.WithheldPackages, store.PackageEntry(p.RepoID, p.Package))
		}
	}
	sc.Holders = slices.DeleteFunc(sc.Holders, func(h store.Candidate) bool { return holds(h.RepoID, h.Package) })
	return nil
}
