package formattest

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// Claimed is the resolver of a virtual repository in which a claim protects a name prefix (remote-curation.md Q-CUR-2660), as the
// production host's answers: the plan of a name below the prefix has the claimant alone, and KeepsAway also holds the prefix's stem, the
// name without its last character, since a typed word may be one. A member's delivery rules count for KeepsAway, stems included, and not
// for the plan. A remote repository addressed directly is asked the same, its claim a global one.
type Claimed struct {
	Resolver
	// Planned are the members of every plan, in the resolution order; a remote addressed directly plans itself.
	Planned []formats.PlannedMember
	// Prefix ends in the separator of the claimed pattern: "acme-" of acme-*.
	Prefix string
	// Owner is the claimant.
	Owner qname.Repo
}

// Plan implements formats.Resolver.
func (c Claimed) Plan(_ context.Context, rq *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	planned := c.Planned
	if rq.Repo.Class == formats.Remote {
		planned = []formats.PlannedMember{{Member: rq.RepoRef(), Tier: formats.TierRemote, MayFill: true}}
	}
	name := info.Package
	if name == "" {
		name = info.RoutingName
	}
	out := &formats.VirtualPlan{Admitted: true}
	for _, m := range planned {
		if m.Member.Name == c.Owner || !strings.HasPrefix(name, c.Prefix) {
			out.Members = append(out.Members, m)
		}
	}
	return out, nil
}

// KeepsAway implements formats.Resolver.
func (c Claimed) KeepsAway(_ context.Context, rq *formats.Request, member formats.RepoRef, term string) (bool, error) {
	if h, ok := rq.Host.(*Host); ok && h.f.Descriptor().Names != nil {
		if term, ok = h.f.Descriptor().Names.Normalize(term); !ok {
			return false, nil
		}
	}
	if member.Name != c.Owner && (strings.HasPrefix(term, c.Prefix) || term == c.Prefix[:len(c.Prefix)-1]) {
		return true, nil
	}
	set := rq.Repo.Delivery()
	for _, m := range rq.Repo.Members() {
		if m.Name == member.Name {
			set = m.Delivery()
		}
	}
	return set.KeepsAway(term) || slices.ContainsFunc([]string{".", "-", "_"}, func(sep string) bool { return set.Blocks(term + sep) }), nil
}
