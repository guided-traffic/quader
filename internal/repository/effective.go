package repository

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// Nested virtual repositories (R-REPO-018): the expansion of a virtual repository into its effective members, and the checks of a
// member list that names virtual repositories (a cycle, the depth), with the lock that serialises the saves of member lists.

// DefaultMaxVirtualDepth is the default of repositories.max_virtual_depth: the most virtual repositories that stand inside each
// other, the outermost counted (Q-REPO-581).
const DefaultMaxVirtualDepth = 5

// EffectiveMember is one entry of virtual.effectiveMembers (R-REPO-018): a local or remote repository the virtual repository
// resolves through, written as a member list writes it, and the virtual members it was reached through, outermost first; the chain
// of a direct member is empty.
type EffectiveMember struct {
	Key   string   `json:"key"`
	Chain []string `json:"chain"`
}

// memberEdge is a member of a virtual repository as the expansion and the checks read it.
type memberEdge struct {
	id      int64
	key     string
	virtual bool
}

// memberGraph holds the members of virtual repositories in list order, by the virtual repository's id.
type memberGraph map[int64][]memberEdge

// expand returns the effective members of the virtual repository root (R-REPO-018): depth-first in member order, a virtual member's
// own members in its place, each repository at its first occurrence only. A virtual repository is entered once, so a cycle, which
// a save refuses, ends the walk instead of looping.
func (g memberGraph) expand(root int64) []EffectiveMember {
	out := []EffectiveMember{}
	seen := map[int64]bool{root: true}
	var walk func(id int64, chain []string)
	walk = func(id int64, chain []string) {
		for _, m := range g[id] {
			if seen[m.id] {
				continue
			}
			seen[m.id] = true
			if m.virtual {
				walk(m.id, append(slices.Clone(chain), m.key))
				continue
			}
			out = append(out, EffectiveMember{Key: m.key, Chain: slices.Clone(chain)})
		}
	}
	walk(root, []string{})
	return out
}

// reaches reports whether target is reached from the virtual repository from through virtual members.
func (g memberGraph) reaches(from, target int64) bool {
	seen := map[int64]bool{}
	var walk func(id int64) bool
	walk = func(id int64) bool {
		if id == target {
			return true
		}
		if seen[id] {
			return false
		}
		seen[id] = true
		for _, m := range g[id] {
			if m.virtual && walk(m.id) {
				return true
			}
		}
		return false
	}
	return walk(from)
}

// depth is the number of virtual repositories on the longest chain down from the virtual repository id, id counted. A repository
// on the way is not entered again, so a cycle counts as ending there.
func (g memberGraph) depth(id int64, memo map[int64]int, onWay map[int64]bool) int {
	if d, ok := memo[id]; ok {
		return d
	}
	if onWay[id] {
		return 0
	}
	onWay[id] = true
	deepest := 0
	for _, m := range g[id] {
		if m.virtual {
			deepest = max(deepest, g.depth(m.id, memo, onWay))
		}
	}
	onWay[id] = false
	memo[id] = 1 + deepest
	return memo[id]
}

// height is the number of virtual repositories on the longest chain from an outermost virtual repository down to id, id counted;
// parents gives the virtual repositories that list a repository.
func height(id int64, parents map[int64][]int64, memo map[int64]int, onWay map[int64]bool) int {
	if h, ok := memo[id]; ok {
		return h
	}
	if onWay[id] {
		return 0
	}
	onWay[id] = true
	highest := 0
	for _, p := range parents[id] {
		highest = max(highest, height(p, parents, memo, onWay))
	}
	onWay[id] = false
	memo[id] = 1 + highest
	return memo[id]
}

// nesting is what a save of a virtual repository's member list is checked against (R-REPO-018): self is the virtual repository
// (0 for a create, which nothing contains yet), below the stored members of the virtual repositories reachable from its new
// virtual members, parents the virtual repositories that list each repository on the chains above self, max
// repositories.max_virtual_depth.
type nesting struct {
	self    int64
	below   memberGraph
	parents map[int64][]int64
	max     int
}

// nestingFault is a refused member: its index in the member list and the code, virtual_cycle or virtual_too_deep.
type nestingFault struct {
	index int
	code  string
}

// check returns the members of the new list that close a cycle or nest deeper than max, each once, in list order (Q-REPO-581): a
// virtual member closes a cycle when self is reached from it; it nests too deep when the longest chain above self plus the
// longest chain down through it hold more than max virtual repositories.
func (n nesting) check(members []memberEdge) []nestingFault {
	var out []nestingFault
	above := 1
	if n.self != 0 {
		above = height(n.self, n.parents, map[int64]int{}, map[int64]bool{})
	}
	memo := map[int64]int{}
	for i, m := range members {
		switch {
		case !m.virtual:
		case n.self != 0 && n.below.reaches(m.id, n.self):
			out = append(out, nestingFault{index: i, code: errs.CodeVirtualCycle})
		case above+n.below.depth(m.id, memo, map[int64]bool{}) > n.max:
			out = append(out, nestingFault{index: i, code: errs.CodeVirtualTooDeep})
		}
	}
	return out
}

// checkNesting adds the faults of a member list that names virtual repositories to v (R-REPO-018). It reads the stored members
// below the new virtual members and the chains above self in the write's transaction, which holds the lock of virtual membership
// (lockMembership), so a concurrent save is either committed and seen or waits for this one.
func (s *Service) checkNesting(ctx context.Context, qs *q.Queries, v *validation, self int64, members []memberEdge) error {
	var ids []int64
	for _, m := range members {
		if m.virtual {
			ids = append(ids, m.id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	below, err := loadMemberGraph(ctx, qs, ids)
	if err != nil {
		return err
	}
	parents := map[int64][]int64{}
	if self != 0 {
		rows, err := qs.ListVirtualEdgesAbove(ctx, self)
		if err != nil {
			return err
		}
		for _, r := range rows {
			parents[r.MemberID] = append(parents[r.MemberID], r.VirtualID)
		}
	}
	n := nesting{self: self, below: below, parents: parents, max: s.maxDepth}
	for _, f := range n.check(members) {
		m := members[f.index]
		ptr := "/virtual/members/" + strconv.Itoa(f.index)
		if f.code == errs.CodeVirtualCycle {
			v.named(f.code, ptr, errs.ReasonNesting, m.key+" contains this virtual repository, directly or through its own virtual members, so it cannot be its member")
			continue
		}
		v.named(f.code, ptr, errs.ReasonNesting, "through "+m.key+" more than "+strconv.Itoa(s.maxDepth)+" virtual repositories would stand inside each other (repositories.max_virtual_depth)")
	}
	return nil
}

// loadMemberGraph reads the members of the virtual repositories ids and of every virtual repository below them.
func loadMemberGraph(ctx context.Context, qs *q.Queries, ids []int64) (memberGraph, error) {
	rows, err := qs.ListVirtualEdgesBelow(ctx, ids)
	if err != nil {
		return nil, err
	}
	g := memberGraph{}
	for _, r := range rows {
		g[r.VirtualID] = append(g[r.VirtualID], memberEdge{id: r.MemberID, key: r.MemberKey, virtual: r.MemberVirtual})
	}
	return g, nil
}

// effectiveMembers reads the effective members of the virtual repository id from PostgreSQL (R-REPO-018).
func effectiveMembers(ctx context.Context, qs *q.Queries, id int64) ([]EffectiveMember, error) {
	g, err := loadMemberGraph(ctx, qs, []int64{id})
	if err != nil {
		return nil, err
	}
	return g.expand(id), nil
}

// graphOfRels is the member graph of relational parts already read, the class of each member from rows (a list's snapshot).
func graphOfRels(rels map[int64]*virtualRel, rows []q.Repository) memberGraph {
	virtual := map[int64]bool{}
	for _, r := range rows {
		virtual[r.ID] = Class(r.Class) == Virtual
	}
	g := memberGraph{}
	for id, rel := range rels {
		for _, m := range rel.members {
			g[id] = append(g[id], memberEdge{id: m.id, key: m.key, virtual: virtual[m.id]})
		}
	}
	return g
}

// lockMembership takes the configuration lock of virtual membership, pg_advisory_xact_lock(4, 1) (R-REPO-018, R-ARCH-017), before
// the write locks any repository row, so that two saves of virtual repositories run one after the other and the second checks
// its cycle and depth against what the first committed (Q-REPO-583).
func lockMembership(ctx context.Context, tx meta.Tx) error {
	return cluster.LockConfigObject(ctx, tx, cluster.ConfigVirtualMembership)
}

// lockVirtualSave takes, after the lock of virtual membership and before the row of the virtual repository id, the repository locks
// of the repository and of every virtual repository above it exclusively (cluster.LockRepositories, Q-REPO-624): a save of it changes
// what each of them resolves, and the pre-commit step of a first publish into a repository below one shares its lock, so it committed
// before the save reads or waits for the save's commit. The virtual repositories above are read under the lock of virtual membership,
// which every change of a member list takes, so they do not change before the commit. Taking them before the row keeps the order
// of the lock of virtual membership, which a publish waited for without holding a row the save takes.
func lockVirtualSave(ctx context.Context, tx meta.Tx, qs *q.Queries, id int64) error {
	_, err := lockVirtualSaves(ctx, tx, qs, []int64{id})
	return err
}

// lockVirtualSaves is lockVirtualSave for several virtual repositories in one call, so their locks are taken in one ascending order.
// It returns the virtual repositories it locked: ids and those above them.
func lockVirtualSaves(ctx context.Context, tx meta.Tx, qs *q.Queries, ids []int64) ([]int64, error) {
	above, err := qs.VirtualsAbove(ctx, ids)
	if err != nil {
		return nil, err
	}
	locks := make([]cluster.RepositoryLock, 0, len(ids)+len(above))
	for _, id := range ids {
		locks = append(locks, cluster.RepositoryLock{ID: id, Exclusive: true})
	}
	for _, a := range above {
		locks = append(locks, cluster.RepositoryLock{ID: a.VirtualID, Exclusive: true})
	}
	taken := make([]int64, len(locks))
	for i, l := range locks {
		taken[i] = l.ID
	}
	return taken, cluster.LockRepositories(ctx, tx, locks)
}

// lockForDelete takes, before the row of the repository name, the locks of the saves its delete stands for (Q-REPO-624): for a virtual
// repository those of its own save (lockMembership, lockVirtualSave), for any other one that virtual repositories list those of a save
// of each of them, whose lists its detach rewrites (R-REPO-013). A first publish below what the delete changes then committed before
// the delete reads, or waits for its commit. It returns the virtual repositories it locked: a virtual row locked under another id, or
// a reference detachReferences finds under the row beyond them, was created in between, and the delete runs again (lockedDelete).
func lockForDelete(ctx context.Context, tx meta.Tx, qs *q.Queries, name qname.Repo) (lockedDelete, error) {
	ids, err := qs.VirtualRepositoryID(ctx, q.VirtualRepositoryIDParams{Project: name.Project, Key: name.Key})
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		if ids, err = qs.ReferencingVirtualIDs(ctx, q.ReferencingVirtualIDsParams{Project: name.Project, Key: name.Key}); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if err := lockMembership(ctx, tx); err != nil {
		return nil, err
	}
	var taken []int64
	err = takeRepository(ctx, servedTogether(name), func() (err error) {
		taken, err = lockVirtualSaves(ctx, tx, qs, ids)
		return err
	})
	return lockedDelete(taken), err
}

// lockedDelete are the virtual repositories whose save locks lockForDelete took.
type lockedDelete []int64

// check reports a virtual repository the delete changes whose save locks it did not take: the virtual repository being deleted, or one
// that lists the repository a detach takes out. It was created, or the list changed, between the read without a lock and the row, and
// the runner runs the delete again (meta.ErrConcurrentChange).
func (l lockedDelete) check(ids ...int64) error {
	for _, id := range ids {
		if !slices.Contains(l, id) {
			return errs.E(errs.Unavailable, errs.CodeUnavailable, "The virtual repositories the delete changes changed while it locked them; try again.",
				errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange))
		}
	}
	return nil
}

// lockForCreate locks the project a repository is created in, after the lock of virtual membership when the repository is a
// virtual one (Q-REPO-583).
func lockForCreate(ctx context.Context, tx meta.Tx, qs *q.Queries, project string, class Class) (id, level string, err error) {
	if class == Virtual {
		if err := lockMembership(ctx, tx); err != nil {
			return "", "", err
		}
	}
	return lockProject(ctx, qs, project)
}

// lockForWrite locks the row of the repository name for an update (lockForUpdate), after the lock of virtual membership and the
// repository locks of lockVirtualSave when it is a virtual one (Q-REPO-583, Q-REPO-624). The class is read without a lock: it never
// changes, and a repository deleted and created again as a virtual one between this read and the row's lock takes the locks once the
// row is locked.
func lockForWrite(ctx context.Context, tx meta.Tx, qs *q.Queries, name qname.Repo, pre Precondition) (q.Repository, string, error) {
	ids, err := qs.VirtualRepositoryID(ctx, q.VirtualRepositoryIDParams{Project: name.Project, Key: name.Key})
	if err != nil {
		return q.Repository{}, "", err
	}
	save := func(id int64) error {
		return takeRepository(ctx, servedTogether(name), func() error { return lockVirtualSave(ctx, tx, qs, id) })
	}
	virtual := len(ids) > 0
	if virtual {
		if err := lockMembership(ctx, tx); err != nil {
			return q.Repository{}, "", err
		}
		if err := save(ids[0]); err != nil {
			return q.Repository{}, "", err
		}
	}
	row, level, err := lockForUpdate(ctx, qs, name, pre)
	if err != nil || virtual && row.ID == ids[0] || Class(row.Class) != Virtual {
		return row, level, err
	}
	if err := lockMembership(ctx, tx); err != nil {
		return q.Repository{}, "", err
	}
	return row, level, save(row.ID)
}
