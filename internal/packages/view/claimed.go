package view

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// What a remote stored of a name a global claim covers is in no list and on no page of the view (repositories-and-proxy.md R-REPO-023,
// Q-REPO-739, Q-REPO-18850), as the files view hides its files (internal/files/kept.go): a claim removes no stored row. Who manages the
// remote sees it, to delete it, and so does the reader of a virtual repository whose pin rule leaves the name to the remote, which serves
// it.

// Claims states what global claims refuse of a remote repository's names; *repository.Routing implements it.
type Claims interface {
	RefusedNames(ctx context.Context, remote repository.Repository, through []repository.Repository) (repository.RefusedNames, error)
}

// refusedIn is what the claims refuse, by the remote repositories that store any of it.
type refusedIn map[int64]refusedRemote

type refusedRemote struct {
	names repository.RefusedNames
	rows  *rowfilter.Evaluator
}

// holds reports whether the name is refused the repository.
func (r refusedIn) holds(id int64, name string) bool {
	x, ok := r[id]
	return ok && !x.rows.Allows(name, "")
}

// RefusedNamesOf states what the claims refuse of the names of each remote repository of ids that the caller does not manage, by its ID,
// without those they refuse nothing; reads says which virtual repositories the caller reads, whose pin rules leave a name to the remote.
// The package view and the vulnerability report (vulnerability-scanning.md R-VULN-019) ask it, so both show a caller the same names.
func RefusedNamesOf(ctx context.Context, claims Claims, topo Topology, ids []int64, manages, reads func(int64) bool) (map[int64]repository.RefusedNames, error) {
	out := map[int64]repository.RefusedNames{}
	for _, id := range ids {
		remote, _ := topo.Repository(id)
		if remote.Class != repository.Remote || manages != nil && manages(id) {
			continue
		}
		var through []repository.Repository
		for _, v := range topo.Containers(id) {
			if vr, _ := topo.Repository(v); vr.Format == remote.Format && reads != nil && reads(v) {
				through = append(through, vr)
			}
		}
		names, err := claims.RefusedNames(ctx, remote, through)
		if err != nil {
			return nil, err
		}
		if !names.Empty() {
			out[id] = names
		}
	}
	return out, nil
}

// refusedOf reads what the claims refuse in the remote repositories of ids the caller does not manage; reads says which virtual
// repositories it reads. A remote that stores no refused name, which is every one but those that stored it before the claim, is left out:
// one statement by index says so, and only where the format has a global claim.
func (s *Service) refusedOf(ctx context.Context, topo Topology, ids []int64, manages, reads func(int64) bool) (refusedIn, error) {
	if s.claims == nil {
		return nil, nil
	}
	names, err := RefusedNamesOf(ctx, s.claims, topo, ids, manages, reads)
	if err != nil {
		return nil, err
	}
	found := refusedIn{}
	p := q.PackageViewStoresRefusedParams{ExactRepos: []int64{}, ExactNames: []string{}, RangeRepos: []int64{}, Lows: []string{}, Highs: []string{}}
	for id, names := range names {
		found[id] = refusedRemote{names: names, rows: names.Restrict(rowfilter.All()).Evaluator()}
		for _, n := range names.Exact {
			p.ExactRepos, p.ExactNames = append(p.ExactRepos, id), append(p.ExactNames, n)
		}
		for _, r := range names.Prefixes {
			p.RangeRepos, p.Lows, p.Highs = append(p.RangeRepos, id), append(p.Lows, r.Low), append(p.Highs, r.High)
		}
	}
	if len(found) == 0 {
		return nil, nil
	}
	var stores []int64
	if err := s.read(ctx, func(qs *q.Queries) (err error) {
		stores, err = qs.PackageViewStoresRefused(ctx, p)
		return err
	}); err != nil {
		return nil, err
	}
	for id := range found {
		if !slices.Contains(stores, id) {
			delete(found, id)
		}
	}
	return found, nil
}

// Through says whether a virtual repository refuses what a remote below it stored of a name (Q-REPO-18850): of a name a global claim
// covers, every one does but one whose pin rule leaves the name to the remote. It reads the claims on the first question about a remote and keeps
// what it read, for one request. A nil Through refuses nothing.
type Through struct {
	claims Claims
	topo   Topology
	// asks says whether a remote can hold a refused name at all; nil asks for every one.
	asks  func(remote int64) bool
	names map[int64]repository.RefusedNames
	rows  map[throughKey]*rowfilter.Evaluator
}

type throughKey struct{ remote, virtual int64 }

// NewThrough returns the question over the claims and the topology; nil claims refuse nothing.
func NewThrough(claims Claims, topo Topology) *Through {
	if claims == nil {
		return nil
	}
	return &Through{claims: claims, topo: topo, names: map[int64]repository.RefusedNames{}, rows: map[throughKey]*rowfilter.Evaluator{}}
}

// Refuses reports whether the virtual repository refuses the member's packages of the name. A member that is no remote repository is
// refused no name.
func (t *Through) Refuses(ctx context.Context, virtual, member int64, name string) (bool, error) {
	if t == nil {
		return false, nil
	}
	remote, _ := t.topo.Repository(member)
	if remote.Class != repository.Remote || t.asks != nil && !t.asks(member) {
		return false, nil
	}
	names, known := t.names[member]
	if !known {
		var err error
		if names, err = t.claims.RefusedNames(ctx, remote, nil); err != nil {
			return false, err
		}
		t.names[member] = names
	}
	if names.Empty() || !names.MayRefuse(name) {
		return false, nil
	}
	key := throughKey{member, virtual}
	rows := t.rows[key]
	if rows == nil {
		v, _ := t.topo.Repository(virtual)
		left, err := t.claims.RefusedNames(ctx, remote, []repository.Repository{v})
		if err != nil {
			return false, err
		}
		rows = left.Restrict(rowfilter.All()).Evaluator()
		t.rows[key] = rows
	}
	return !rows.Allows(name, ""), nil
}

// refuse narrows the row decision of each repository by the names the claims refuse it.
func (sc *Scope) refuse(refused refusedIn) {
	for id, r := range refused {
		sc.narrow(id, r.names.Restrict)
	}
}
