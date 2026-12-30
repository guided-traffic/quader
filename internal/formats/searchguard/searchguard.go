// Package searchguard is the search guard as a format that forwards a free text meets it (remote-curation.md R-CUR-002, R-REPO-023):
// [formats.Resolver] KeepsAway decides one name, so a text is read word by word, and one word kept away from a member keeps the whole
// text from its upstream. One exact name is judged by its own resolution, never by the stem of a protected prefix: KeepsPackage for a name a
// list gives, KeepsQuery for one a query sends, and KeepsName for one the delivery rules and the patterns do not know (Ansible's role).
package searchguard

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// Words are the names a search text can carry to an upstream: each run of the characters a name of the format may hold, as typed and
// without the punctuation at its ends, which an upstream ignores, each once and in the text's order.
func Words(text string, nameRune func(rune) bool, punctuation string) []string {
	var out []string
	seen := map[string]bool{}
	for _, run := range strings.FieldsFunc(text, func(r rune) bool { return !nameRune(r) }) {
		for _, w := range []string{run, strings.Trim(run, punctuation)} {
			if w != "" && !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
	}
	return out
}

// KeepsAway reports whether the configuration in effect for the request keeps one of the words away from the member: a search that
// carries it is not sent to the member's upstream.
func KeepsAway(ctx context.Context, rq *formats.Request, member formats.RepoRef, words []string) (bool, error) {
	for _, w := range words {
		if away, err := rq.Host.Resolver().KeepsAway(ctx, rq, member, w); err != nil || away {
			return away, err
		}
	}
	return false, nil
}

// KeepsName reports whether the configuration in effect for the request keeps the package of exactly this name away from the member: a
// claim, a pin rule or an exclude pattern. KeepsAway also holds the stem of a protected prefix (boost of boost-*), as a typed word may be one, so an
// exact name is kept only where its resolution leaves the member out as well. info is the PathInfo of the request's path; the name is the
// plan's alone, so the caller's right to a member is decided as for the request.
func KeepsName(ctx context.Context, rq *formats.Request, member formats.RepoRef, info formats.PathInfo, name string) (bool, error) {
	away, err := rq.Host.Resolver().KeepsAway(ctx, rq, member, name)
	if err != nil || !away {
		return false, err
	}
	return leavesOut(ctx, rq, member, info, name)
}

// KeepsPackage reports whether the configuration in effect for the request keeps the package of exactly this name, in the format's
// canonical form, from the member: the delivery rules, a claim, a pin rule or a pattern. A format asks it for the package a client's
// request names and for each package of a search's answer or a merged index, so that a list names what the package's own request serves.
// The patterns of a virtual repository, of those nested on the member's chain and of the member are matched first, at the cost of no
// resolution. Who may read the member is not part of the answer for a caller who reads anything in it: the format decides that per name.
func KeepsPackage(ctx context.Context, rq *formats.Request, member formats.RepoRef, name string) (bool, error) {
	if !rq.Repo.AdmitsThrough(member.Name, name) {
		return true, nil
	}
	return KeepsQuery(ctx, rq, member, name)
}

// KeepsQuery is KeepsPackage for a query that sends the name to the member's upstream: an include list keeps no name there, since it says
// what is delivered and not what is secret. A name beside a protected prefix (boost of boost-*) is not kept, as KeepsAway keeps it for a
// typed word.
func KeepsQuery(ctx context.Context, rq *formats.Request, member formats.RepoRef, name string) (bool, error) {
	away, err := rq.Host.Resolver().KeepsAway(ctx, rq, member, name)
	if err != nil || !away {
		return false, err
	}
	// The plan knows no delivery rules, and that of a repository addressed directly no patterns.
	if !deliveryOf(rq, member).Package(name).Delivered {
		return true, nil
	}
	if rq.Repo.Class != formats.Virtual && !rq.Repo.Admits(name, false) {
		return true, nil
	}
	if rq.Repo.Class == formats.Local {
		return false, nil // no claim keeps a name from a local repository addressed directly (R-REPO-023)
	}
	return leavesOut(ctx, rq, member, formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}, name)
}

// deliveryOf is the member's delivery rules, nil for none.
func deliveryOf(rq *formats.Request, member formats.RepoRef) *rules.Set {
	if rq.Repo.Class != formats.Virtual {
		return rq.Repo.Delivery()
	}
	for _, m := range rq.Repo.Members() {
		if m.Name == member.Name {
			return m.Delivery()
		}
	}
	return nil
}

// leavesOut reports whether the resolution of the name leaves the member out.
func leavesOut(ctx context.Context, rq *formats.Request, member formats.RepoRef, info formats.PathInfo, name string) (bool, error) {
	info.Package, info.RoutingName = "", name
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, info)
	if err != nil {
		return false, err
	}
	return !plan.Admitted || !slices.ContainsFunc(plan.Members, func(m formats.PlannedMember) bool { return m.Member.Name == member.Name }), nil
}
