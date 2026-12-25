// Package searchguard is the search guard as a format that forwards a free text meets it (remote-curation.md R-CUR-002, R-REPO-023):
// [formats.Resolver] KeepsAway decides one name, so a text is read word by word, and one word kept away from a member keeps the whole
// text from its upstream.
package searchguard

import (
	"context"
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
