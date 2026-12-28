package repository

import (
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/vuln"
)

// A claim makes a name internal in the local repositories it is in effect for (R-VULN-010): its own, those that share a virtual
// repository of the format with its own, and all of the format when it is global (R-REPO-023). This file queues the names again whose
// claims, or whose claims' reach, a write changes.

// claimSettle delays the evaluation that a claim change queues past the change-log propagation bound (R-ARCH-018: milliseconds
// with Valkey, cluster.epoch_poll_interval without it), so that the worker's claim index and snapshot hold the change when it decides
// the names' scope.
const claimSettle = 5 * time.Second

// ClaimKeys knows the ecosystems whose advisories do not name the stored package a claim covers but a key of it, as the evaluation matches
// it (R-VULN-009). The vulnerability scanning implements it.
type ClaimKeys interface {
	// KeyNames returns the names under which the advisories of the ecosystem name the stored versions of the claimed packages, those with
	// one of the names or starting with one of the prefixes, in the local repositories of its formats. keyed is false for an ecosystem
	// whose advisories name the stored package itself.
	KeyNames(ctx context.Context, tx meta.Tx, ecosystem string, names, prefixes []string) (keyNames []string, keyed bool, err error)
}

// reevaluateClaimed queues, in the claim's transaction, the names of an added or removed claim: a name a claim makes internal loses
// its public findings, one it no longer covers is matched again, and the claimed-name matches follow. A claim that changes its scope
// is one of the added ones (diffClaims).
func (s *Service) reevaluateClaimed(ctx context.Context, tx meta.Tx, qs *q.Queries, format string, added []claimChange, removed []string) error {
	patterns := slices.Clone(removed)
	for _, a := range added {
		patterns = append(patterns, a.Pattern)
	}
	return s.queueClaimedNames(ctx, tx, qs, format, patterns)
}

// queueClaimedNames queues the advisories that name a package one of the patterns covers, or a key of its stored versions (ClaimKeys),
// and wakes the evaluation (R-VULN-010, R-VULN-011), without waiting for the next change of an advisory. A format whose local
// repositories are matched in no ecosystem queues nothing.
func (s *Service) queueClaimedNames(ctx context.Context, tx meta.Tx, qs *q.Queries, format string, patterns []string) error {
	eco := s.claimEcosystem(format)
	if eco == "" || len(patterns) == 0 {
		return nil
	}
	names, prefixes := []string{}, []string{}
	for _, p := range patterns {
		cp, err := ParseClaimPattern(p)
		if err != nil {
			continue // a stored pattern was validated when it was written
		}
		if cp.kind == claimExact {
			names = append(names, cp.literal)
		} else {
			prefixes = append(prefixes, cp.literal)
		}
	}
	if s.claimKeys != nil {
		keys, keyed, err := s.claimKeys.KeyNames(ctx, tx, eco, names, prefixes)
		if err != nil {
			return err
		}
		if keyed {
			names, prefixes = keys, []string{}
		}
	}
	n, err := qs.QueueAdvisoriesOfClaimedNames(ctx, q.QueueAdvisoriesOfClaimedNamesParams{Ecosystem: eco, Names: names, Prefixes: prefixes})
	if err != nil || n == 0 || s.jobs == nil {
		return err
	}
	_, err = s.jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{Kind: vuln.KindEvaluate, DedupKey: vuln.DedupEvaluate, Delay: claimSettle})
	return err
}

// claimEcosystem is the ecosystem the local repositories of the format are matched in, "" for none: only they hold claims.
func (s *Service) claimEcosystem(format string) string {
	e, ok := s.cat.Lookup(format)
	if !ok {
		return ""
	}
	return e.EcosystemOf(catalog.Local, "")
}

// claimReach is where the claims of scope members are in effect before a write changes the members of virtual repositories: the
// local effective members of each virtual repository the write can change.
type claimReach struct {
	format   string
	virtuals []int64
	before   map[int64][]int64
}

// claimReachBefore reads, before the write, the reach of the claims in the virtual repositories of the format that hold the
// repository id, directly or through nested ones, and in id itself when it is one. Nil when no claim of the format hides a finding.
// The rows are those of the transaction, under the lock of virtual membership, not the replica's snapshot, which may lag.
func (s *Service) claimReachBefore(ctx context.Context, qs *q.Queries, format string, id int64) (*claimReach, error) {
	if s.claimEcosystem(format) == "" {
		return nil, nil
	}
	above, err := qs.VirtualsAbove(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	cr := &claimReach{format: format, virtuals: []int64{id}}
	for _, a := range above {
		cr.virtuals = append(cr.virtuals, a.VirtualID)
	}
	cr.before, err = localMembers(ctx, qs, cr)
	return cr, err
}

func localMembers(ctx context.Context, qs *q.Queries, cr *claimReach) (map[int64][]int64, error) {
	rows, err := qs.EffectiveLocalMembers(ctx, q.EffectiveLocalMembersParams{Ids: cr.virtuals, Format: cr.format})
	if err != nil {
		return nil, err
	}
	out := map[int64][]int64{}
	for _, r := range rows {
		out[r.VirtualID] = append(out[r.VirtualID], r.MemberID)
	}
	return out, nil
}

// reevaluateReach queues, after the write, the names of the claims whose reach it changed.
func (s *Service) reevaluateReach(ctx context.Context, tx meta.Tx, qs *q.Queries, cr *claimReach) error {
	if cr == nil {
		return nil
	}
	after, err := localMembers(ctx, qs, cr)
	if err != nil {
		return err
	}
	repos := reachChanged(cr.virtuals, cr.before, after)
	if len(repos) == 0 {
		return nil
	}
	patterns, err := qs.ClaimPatternsOf(ctx, q.ClaimPatternsOfParams{RepoIds: repos, Scopes: []string{ScopeMembers}})
	if err != nil {
		return err
	}
	return s.queueClaimedNames(ctx, tx, qs, cr.format, patterns)
}

// reevaluateHolder queues the names of a local repository's claims when its matchPublicAdvisories changes to or from always: with
// always its claims make no name internal, wherever they are in effect. Its own versions are rescanned by the scanning's hook.
func (s *Service) reevaluateHolder(ctx context.Context, tx meta.Tx, qs *q.Queries, row q.Repository, before, after Repository) error {
	always := func(r Repository) bool { return r.VulnerabilitySettings().MatchPublicAdvisories == vuln.MatchAlways }
	if after.Class != Local || always(before) == always(after) {
		return nil
	}
	patterns, err := qs.ClaimPatternsOf(ctx, q.ClaimPatternsOfParams{RepoIds: []int64{row.ID}, Scopes: []string{ScopeMembers, ScopeGlobal}})
	if err != nil {
		return err
	}
	return s.queueClaimedNames(ctx, tx, qs, row.Format, patterns)
}

// reachChanged returns the local repositories whose claims reach other repositories after the write than before it, by the local
// members of each virtual repository: where one joins or leaves, its claims begin or end to count for the others and theirs for it, so
// all of them are returned, those that stay included. A repository alone in a virtual repository shares it with none.
func reachChanged(virtuals []int64, before, after map[int64][]int64) []int64 {
	var out []int64
	for _, v := range virtuals {
		b, a := before[v], after[v]
		if slices.Equal(b, a) {
			continue
		}
		for _, members := range [][]int64{b, a} {
			if len(members) > 1 {
				out = append(out, members...)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
