package repository

import (
	"context"
	"log/slog"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The virtual repository (R-REPO-017): its settings, how the relational part of
// the document (members, deploy target, pin rules) is read and rendered, and the
// view of it that the snapshot carries for routing.
//
// The members, the deploy target and the pin rules are rows (Q-REPO-104): the
// foreign keys carry the rule of R-REPO-013 that a repository which is a member or a
// target cannot be deleted. repositories.config keeps only the part of the
// `virtual` section that is not a reference, mergedMetadataTtlSeconds; the
// document of a read is rendered from both, and a write splits it again.

// Limits and defaults of the virtual section (R-REPO-017, R-REPO-023).
const (
	// DefaultMergedMetadataTTLSeconds is the default of mergedMetadataTtlSeconds.
	DefaultMergedMetadataTTLSeconds = 7200
	// MaxMergedMetadataTTLSeconds is the upper bound of mergedMetadataTtlSeconds.
	MaxMergedMetadataTTLSeconds = 86400
	// DefaultMaxVirtualMembers is the default of repositories.max_virtual_members.
	DefaultMaxVirtualMembers = 100
	// MaxPinRules is the number of pin rules a virtual repository holds.
	MaxPinRules = 200
	// MaxPinPatterns is the number of patterns of one pin rule (the CHECK of
	// virtual_pin_rules).
	MaxPinPatterns = 50
)

// VirtualSettings is the `virtual` section of a document (R-REPO-017).
type VirtualSettings struct {
	// Members are the keys of the member repositories in resolution order.
	Members []string `json:"members"`
	// DeployTarget is the key of the local member that takes writes (R-REPO-021);
	// null for a read-only virtual repository.
	DeployTarget *string `json:"deployTarget"`
	// MergedMetadataTTLSeconds is the period a merged document is cached
	// (R-REPO-020); 0 to 86400.
	MergedMetadataTTLSeconds *int    `json:"mergedMetadataTtlSeconds"`
	Pinning                  Pinning `json:"pinning"`
	// EffectiveMembers is read-only (R-REPO-018): the local and remote repositories the members expand into, depth-first, each with
	// the virtual members it was reached through. A read computes it from the stored rows; a write ignores what it is sent.
	EffectiveMembers []EffectiveMember `json:"effectiveMembers"`
}

// Pinning is the `pinning` member of the virtual section (R-REPO-023).
type Pinning struct {
	Rules []PinRule `json:"rules"`
}

// PinRule says which members are consulted for the names that its patterns
// select (R-REPO-023). A rule without members answers 404 for its names.
type PinRule struct {
	Packages []string `json:"packages"`
	Members  []string `json:"members"`
}

// normalize fills the defaults of omitted members.
func (v *VirtualSettings) normalize() {
	if v.Members == nil {
		v.Members = []string{}
	}
	if v.MergedMetadataTTLSeconds == nil {
		ttl := DefaultMergedMetadataTTLSeconds
		v.MergedMetadataTTLSeconds = &ttl
	}
	if v.Pinning.Rules == nil {
		v.Pinning.Rules = []PinRule{}
	}
	// Read-only: what a write sends is dropped, so a document read and written back changes nothing.
	v.EffectiveMembers = []EffectiveMember{}
	for i := range v.Pinning.Rules {
		if v.Pinning.Rules[i].Packages == nil {
			v.Pinning.Rules[i].Packages = []string{}
		}
		if v.Pinning.Rules[i].Members == nil {
			v.Pinning.Rules[i].Members = []string{}
		}
	}
}

func (v VirtualSettings) clone() VirtualSettings {
	out := v
	out.Members = slices.Clone(v.Members)
	if v.DeployTarget != nil {
		t := *v.DeployTarget
		out.DeployTarget = &t
	}
	if v.MergedMetadataTTLSeconds != nil {
		ttl := *v.MergedMetadataTTLSeconds
		out.MergedMetadataTTLSeconds = &ttl
	}
	out.Pinning.Rules = make([]PinRule, len(v.Pinning.Rules))
	for i, r := range v.Pinning.Rules {
		out.Pinning.Rules[i] = PinRule{Packages: slices.Clone(r.Packages), Members: slices.Clone(r.Members)}
	}
	out.EffectiveMembers = make([]EffectiveMember, len(v.EffectiveMembers))
	for i, m := range v.EffectiveMembers {
		out.EffectiveMembers[i] = EffectiveMember{Key: m.Key, Chain: slices.Clone(m.Chain)}
	}
	return out
}

// storedVirtual is what repositories.config keeps of the virtual section: the
// part that is not a reference to another repository.
type storedVirtual struct {
	MergedMetadataTTLSeconds int `json:"mergedMetadataTtlSeconds"`
}

// virtualState is the routing view of a virtual repository that a snapshot
// carries. It is immutable once the snapshot is built.
type virtualState struct {
	settings VirtualSettings
	// direct are the members as the list names them, virtual ones included, in list order; members are the effective members
	// (R-REPO-018): the local and remote repositories the list expands into, depth-first, each at its first occurrence, and chains
	// holds, by the name of an effective member reached through nested virtual repositories, those virtual repositories, outermost
	// first. All three are nil in a repository that did not come from the snapshot.
	direct    []Repository
	members   []Repository
	memberIDs map[int64]bool
	chains    map[qname.Repo][]Repository
	target    *Repository
	pins      *pinIndex
	// spell and plain say how the effective members that take part name a package (formats/oci.md Q-OCI-29060): spell is the spellings of
	// the first one of the repository's format whose names have two, nil for none, and plain that some member's names have one. Only
	// what is decided before a member is chosen reads them (Repository.Admits); authz.memberNames holds the same two facts of the grant index.
	spell func(name string) (canonical, other string)
	plain bool
}

// link expands the direct members into the effective members and their chains (R-REPO-018), the way memberGraph.expand does from
// the rows: depth-first in list order, a nested virtual repository's own members in its place, each repository at its first
// occurrence and each virtual repository entered once, so a stored cycle, which a save refuses, ends the walk. A nested virtual
// repository that takes no part (disabled or being deleted) is not entered: its subtree is not resolved through it, and a repository
// of that subtree the list reaches elsewhere is an effective member there (Q-REPO-588). A nested virtual repository's direct
// members are read through its own state, which the snapshot links before any expansion (linkVirtual).
func (st *virtualState) link(self qname.Repo, format string) {
	st.members, st.memberIDs, st.chains, st.spell, st.plain = nil, map[int64]bool{}, nil, nil, false
	seen := map[qname.Repo]bool{self: true}
	var walk func(direct []Repository, chain []Repository)
	walk = func(direct []Repository, chain []Repository) {
		for _, m := range direct {
			if seen[m.Name] {
				continue
			}
			seen[m.Name] = true
			if m.Class == Virtual {
				if m.virt != nil && m.TakesPart() {
					walk(m.virt.direct, append(slices.Clip(chain), m))
				}
				continue
			}
			st.members = append(st.members, m)
			st.memberIDs[m.rid] = true
			switch {
			case !m.TakesPart():
			case m.spell == nil || m.Format != format:
				st.plain = true
			case st.spell == nil:
				st.spell = m.spell
			}
			if len(chain) > 0 {
				if st.chains == nil {
					st.chains = map[qname.Repo][]Repository{}
				}
				st.chains[m.Name] = slices.Clone(chain)
			}
		}
	}
	walk(st.direct, nil)
}

// chainOf is the nested virtual repositories an effective member is reached through, outermost first; nil for a direct member.
func (st *virtualState) chainOf(member qname.Repo) []Repository { return st.chains[member] }

// Through returns the nested virtual repositories an effective member of a virtual repository is reached through, outermost first
// (R-REPO-018); nil for a direct member and for a repository of another class. A format that judges a member's names itself, without
// the routing (a search, a list of every package), applies their include and exclude patterns as it applies the member's own
// (Q-REPO-588).
func (r Repository) Through(member qname.Repo) []Repository {
	if r.virt == nil {
		return nil
	}
	return slices.Clone(r.virt.chainOf(member))
}

// AdmitsThrough reports whether the include and exclude patterns on the way from a virtual repository to its effective member admit the
// name of a package: the repository's own, those of every nested virtual repository on the member's chain, both in the member's names, and
// the member's (R-REPO-005, R-REPO-018), as they decide the package's request (routeOf). The name is in the format's canonical form.
// Patterns that match paths say nothing of a name, and a repository of another class has no such way. It reads compiled patterns alone.
func (r Repository) AdmitsThrough(member qname.Repo, name string) bool {
	if r.virt == nil {
		return true
	}
	m := Repository{Name: member}
	for i := range r.virt.members {
		if r.virt.members[i].Name == member {
			m = r.virt.members[i]
			break
		}
	}
	refuses := func(w Repository) bool { return w.adm.ofNames() && !w.AdmitsFor(m, name) }
	return !refuses(r) && !refuses(m) && !slices.ContainsFunc(r.virt.chainOf(member), refuses)
}

// Virtual returns the virtual section of a virtual repository as the snapshot
// holds it: the members in order, the deploy target, the merged-metadata period
// and the pin rules. ok is false for a repository of another class.
func (r Repository) Virtual() (VirtualSettings, bool) {
	if r.virt == nil {
		return VirtualSettings{}, false
	}
	return r.virt.settings.clone(), true
}

// Members returns the effective members of a virtual repository in resolution order (R-REPO-018), as the snapshot holds them:
// the local and remote repositories its member list expands into, a nested virtual repository's members in its place and never
// the nested repository itself (the list is shared: do not modify it). It is empty for a repository of another class and for one
// that did not come from the snapshot.
func (r Repository) Members() []Repository {
	if r.virt == nil {
		return nil
	}
	return r.virt.members
}

// Nested returns the virtual repositories a virtual repository's effective members are reached through (R-REPO-018), each once, in
// the order the expansion first meets them: what decides the resolution besides the repository itself and its effective members (their
// patterns, pin rules and switches), for a fingerprint of the configuration a merge was built on. It is empty for a repository without
// nested virtual members and for one of another class.
func (r Repository) Nested() []Repository {
	if r.virt == nil || len(r.virt.chains) == 0 {
		return nil
	}
	var out []Repository
	seen := map[qname.Repo]bool{}
	for _, m := range r.virt.members {
		for _, c := range r.virt.chainOf(m.Name) {
			if !seen[c.Name] {
				seen[c.Name] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// DeployTarget returns the deployment target of a virtual repository
// (R-REPO-021); ok is false when there is none.
func (r Repository) DeployTarget() (Repository, bool) {
	if r.virt == nil || r.virt.target == nil {
		return Repository{}, false
	}
	return *r.virt.target, true
}

// WriteTarget is the repository a write addressed to the virtual repository goes to (R-REPO-021, authorization.md R-AUTHZ-009
// rule 5): its deployment target, 405 no_deploy_target when there is none, and 404 repository_disabled when the target is disabled
// or being deleted, like any request to it. The virtual engine and the files service answer a write through a virtual repository
// with it.
func (r Repository) WriteTarget() (Repository, error) {
	t, ok := r.DeployTarget()
	if !ok {
		return Repository{}, NoDeployTarget()
	}
	if t.Disabled || t.Lifecycle == Deleting {
		return Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The deployment target of the virtual repository is not available.")
	}
	return t, nil
}

// NoDeployTarget is the answer to a write addressed to a virtual repository without a deploy target (R-REPO-021): 405
// no_deploy_target with the methods such a repository serves.
func NoDeployTarget() error {
	return errs.E(errs.MethodNotAllowed, errs.CodeNoDeployTarget,
		"The virtual repository has no deployment target, so it takes no deploys.", errs.WithAllow(FilesMethods(Virtual)...))
}

// relRef is a repository named by a row of the virtual tables.
type relRef struct {
	id  int64
	key string
}

type relPin struct {
	patterns []string
	members  []relRef
}

// virtualRel is the relational part of one virtual repository's document.
type virtualRel struct {
	members []relRef
	target  *relRef
	pins    []relPin
}

func keysOf(refs []relRef) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.key
	}
	return out
}

// settings renders the relational part into the section the document shows.
func (rel *virtualRel) settings(mergedTTL int) VirtualSettings {
	v := VirtualSettings{Members: []string{}, MergedMetadataTTLSeconds: &mergedTTL, Pinning: Pinning{Rules: []PinRule{}}, EffectiveMembers: []EffectiveMember{}}
	if rel == nil {
		return v
	}
	v.Members = keysOf(rel.members)
	if rel.target != nil {
		t := rel.target.key
		v.DeployTarget = &t
	}
	for _, p := range rel.pins {
		v.Pinning.Rules = append(v.Pinning.Rules, PinRule{Packages: slices.Clone(p.patterns), Members: keysOf(p.members)})
	}
	return v
}

// loadVirtualRels reads the relational part of the given virtual repositories.
func loadVirtualRels(ctx context.Context, qs *q.Queries, ids []int64) (map[int64]*virtualRel, error) {
	out := make(map[int64]*virtualRel, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for _, id := range ids {
		out[id] = &virtualRel{}
	}
	members, err := qs.ListVirtualMembers(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		rel := out[m.VirtualID]
		rel.members = append(rel.members, relRef{id: m.MemberID, key: m.MemberKey})
	}
	targets, err := qs.ListVirtualDeployTargets(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		out[t.VirtualID].target = &relRef{id: t.TargetID, key: t.TargetKey}
	}
	rules, err := qs.ListVirtualPinRules(ctx, ids)
	if err != nil {
		return nil, err
	}
	type ruleKey struct {
		virtual  int64
		position int32
	}
	at := map[ruleKey]int{}
	for _, p := range rules {
		rel := out[p.VirtualID]
		at[ruleKey{p.VirtualID, p.Position}] = len(rel.pins)
		rel.pins = append(rel.pins, relPin{patterns: p.PackagePatterns})
	}
	pm, err := qs.ListVirtualPinMembers(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range pm {
		rel := out[m.VirtualID]
		i := at[ruleKey{m.VirtualID, m.Position}]
		rel.pins[i].members = append(rel.pins[i].members, relRef{id: m.MemberID, key: m.MemberKey})
	}
	return out, nil
}

// virtualIDs lists the ids of the virtual repositories among rows.
func virtualIDs(rows []q.Repository) []int64 {
	var ids []int64
	for _, r := range rows {
		if Class(r.Class) == Virtual {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// mergedTTLOf reads mergedMetadataTtlSeconds from a stored configuration; the
// default when the document does not hold one.
func mergedTTLOf(s Settings) int {
	if s.Virtual != nil && s.Virtual.MergedMetadataTTLSeconds != nil {
		return *s.Virtual.MergedMetadataTTLSeconds
	}
	return DefaultMergedMetadataTTLSeconds
}

// render puts the relational part into a document read from a row.
func (d *Document) renderVirtual(rel *virtualRel) {
	if d.Class != Virtual {
		d.Virtual = nil
		return
	}
	v := rel.settings(mergedTTLOf(d.Settings))
	d.Virtual = &v
}

// snapshotRows are the rows a snapshot is built from: the repositories, the relational part of the virtual repositories, the
// project keys by project ID and the facts of the repositories of the project upstream by repository ID.
type snapshotRows struct {
	rows     []q.Repository
	rels     map[int64]*virtualRel
	projects map[string]string
	upstream map[int64]q.UpstreamRepository
	// rules are the delivery rules of the remote repositories (remote-curation.md R-CUR-006).
	rules map[int64][]storedRule
}

// readSnapshot reads the repository table and then the relational part of the
// virtual repositories. The two reads are not one snapshot: a member created
// between them is missing from the list and is left out of its virtual
// repository (fail closed). That creation is a repo_config change, for which the
// fill rule of the cache (R-ARCH-018) discards the load or flushes the stored
// snapshot, so the next load sees both. The facts of the project upstream are read
// in the same transaction; a write of them is a repo_config change as well.
func readSnapshot(ctx context.Context, run meta.Runner) (snapshotRows, error) {
	var out snapshotRows
	err := run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		out, err = readSnapshotRows(ctx, qs)
		return err
	})
	return out, err
}

// readSnapshotRows reads the rows of a snapshot through qs: in a transaction of their own (readSnapshot), or in the
// transaction of a configuration write, which sees the write (the shadowing check of a configuration change, R-REPO-048).
func readSnapshotRows(ctx context.Context, qs *q.Queries) (snapshotRows, error) {
	var out snapshotRows
	var err error
	if out.rows, err = qs.ListRepositories(ctx); err != nil {
		return out, err
	}
	if out.projects, err = projectKeys(ctx, qs); err != nil {
		return out, err
	}
	if out.upstream, err = upstreamFactsByID(ctx, qs); err != nil {
		return out, err
	}
	if out.rules, err = rulesByRepository(ctx, qs); err != nil {
		return out, err
	}
	out.rels, err = loadVirtualRels(ctx, qs, virtualIDs(out.rows))
	return out, err
}

// linkVirtual gives every virtual repository of repos its routing view: the
// direct members, the effective members with their chains (R-REPO-018), the
// deploy target and the pin index. A reference to a repository that is not in the
// list is left out and logged, which only removes a member (fail closed). Every
// virtual repository gets its state first and the members are expanded last, so
// a nested virtual repository is read through the state it ends with.
func linkVirtual(repos []Repository, rels map[int64]*virtualRel, cat *catalog.Registry, log *slog.Logger) {
	byID := make(map[int64]int, len(repos))
	for i, r := range repos {
		byID[r.rid] = i
	}
	var virtuals []int
	for i := range repos {
		v := &repos[i]
		if v.Class != Virtual || v.virt == nil {
			continue
		}
		st := &virtualState{settings: rels[v.rid].settings(mergedTTLOfState(v.virt))}
		st.pins = newPinIndex(cat, v.Format, st.settings.Pinning.Rules, log, v.Name.String())
		v.virt = st
		virtuals = append(virtuals, i)
	}
	for _, i := range virtuals {
		v := &repos[i]
		rel := rels[v.rid]
		if rel == nil {
			continue
		}
		for _, m := range rel.members {
			j, ok := byID[m.id]
			if !ok {
				log.Warn("repository: a virtual repository names a member that is not in the snapshot yet", "virtual", v.Name.String(), "member", m.key)
				continue
			}
			v.virt.direct = append(v.virt.direct, repos[j])
			// The deploy target is a direct local member of the repository itself (Q-REPO-587).
			if rel.target != nil && rel.target.id == m.id && repos[j].Class == Local {
				t := repos[j]
				v.virt.target = &t
			}
		}
	}
	for _, i := range virtuals {
		repos[i].virt.link(repos[i].Name, repos[i].Format)
	}
}

func mergedTTLOfState(s *virtualState) int {
	if s != nil && s.settings.MergedMetadataTTLSeconds != nil {
		return *s.settings.MergedMetadataTTLSeconds
	}
	return DefaultMergedMetadataTTLSeconds
}
