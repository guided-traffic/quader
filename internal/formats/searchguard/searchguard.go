// Package searchguard is the search guard as a format that forwards a free text meets it (remote-curation.md R-CUR-002, R-REPO-023):
// [formats.Resolver] KeepsAway decides one name, so a text is read word by word, and one word kept away from a member keeps the whole
// text from its upstream. A request for one exact name asks KeepsName.
package searchguard

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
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
// claim, a pin rule or a pattern. KeepsAway also holds the stem of a protected prefix (boost of boost-*), as a typed word may be one, so an
// exact name is kept only where its resolution leaves the member out as well. info is the PathInfo of the request's path; the name is the
// plan's alone, so the caller's right to a member is decided as for the request.
func KeepsName(ctx context.Context, rq *formats.Request, member formats.RepoRef, info formats.PathInfo, name string) (bool, error) {
	away, err := rq.Host.Resolver().KeepsAway(ctx, rq, member, name)
	if err != nil || !away {
		return false, err
	}
	info.Package, info.RoutingName = "", name
	plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, info)
	if err != nil {
		return false, err
	}
	return !plan.Admitted || !slices.ContainsFunc(plan.Members, func(m formats.PlannedMember) bool { return m.Member.Name == member.Name }), nil
}
