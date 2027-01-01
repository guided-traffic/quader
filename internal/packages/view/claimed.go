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
// remote sees it, to delete it, and so does the reader of a virtual repository whose pin rules lead the name to the remote, which serves
// it.

// Claims states what global claims refuse of a remote repository's names, and which members of a virtual repository a request for a name is
// put to; *repository.Routing implements it.
type Claims interface {
	RefusedNames(ctx context.Context, remote repository.Repository, through []repository.Repository) (repository.RefusedNames, error)
	RoutedMembers(ctx context.Context) (func(virtual, member repository.Repository, name string) bool, error)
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

// Through says whether a request for a package through a virtual repository is put to a member, as the routing of the request decides it
// (Q-REPO-234560). It takes the routing's question when it is first asked and keeps each answer, for one request. A nil Through leaves no
// member out.
type Through struct {
	claims Claims
	topo   Topology
	routed func(virtual, member repository.Repository, name string) bool
	kept   map[throughKey]bool
}

type throughKey struct {
	virtual, member int64
	name            string
}

// NewThrough returns the question over the routing and the topology; nil claims leave no member out.
func NewThrough(claims Claims, topo Topology) *Through {
	if claims == nil {
		return nil
	}
	return &Through{claims: claims, topo: topo, kept: map[throughKey]bool{}}
}

// Refuses reports whether the virtual repository puts no request for the name to the member.
func (t *Through) Refuses(ctx context.Context, virtual, member int64, name string) (bool, error) {
	if t == nil {
		return false, nil
	}
	key := throughKey{virtual, member, name}
	if refused, known := t.kept[key]; known {
		return refused, nil
	}
	if t.routed == nil {
		routed, err := t.claims.RoutedMembers(ctx)
		if err != nil {
			return false, err
		}
		t.routed = routed
	}
	v, _ := t.topo.Repository(virtual)
	m, _ := t.topo.Repository(member)
	t.kept[key] = !t.routed(v, m, name)
	return t.kept[key], nil
}

// refuse narrows the row decision of each repository by the names the claims refuse it.
func (sc *Scope) refuse(refused refusedIn) {
	for id, r := range refused {
		sc.narrow(id, r.names.Restrict)
	}
}
