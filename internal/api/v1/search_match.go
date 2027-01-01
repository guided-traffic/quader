package v1

import (
	"cmp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/textfold"
)

// How a suggestion matches and is ranked (R-API-062). The text is q trimmed and folded (textfold.Fold, Q-HA-511); its terms are
// its parts between white space; its words are textfold.Words of it. A kind ranks its readable matches and cuts them at the limit,
// so the filter always runs before the cut (Q-API-276).

// suggestTerms are the parts of the text between white space.
func suggestTerms(text string) []string { return strings.Fields(text) }

// containsAll reports whether every term is part of one of the fields, each lower-cased.
func containsAll(terms []string, fields ...string) bool {
	for _, t := range terms {
		found := false
		for _, f := range fields {
			found = found || strings.Contains(f, t)
		}
		if !found {
			return false
		}
	}
	return true
}

// wordStarts reports whether the text, or one of its words between white space, starts with prefix.
func wordStarts(text, prefix string) bool {
	if strings.HasPrefix(text, prefix) {
		return true
	}
	for _, w := range strings.Fields(text) {
		if strings.HasPrefix(w, prefix) {
			return true
		}
	}
	return false
}

// repositoryRank is the rank of a repository (R-API-062): 0 the key or <project>/<key> equals the text; 1 the key starts with
// it; 2 <project>/<key> starts with it; 3 any other match. -1 when not every term is part of <project>/<key>.
func repositoryRank(text string, terms []string, name qname.Repo) int {
	full, key := name.String(), name.Key
	switch {
	case !containsAll(terms, full):
		return -1
	case key == text || full == text:
		return 0
	case strings.HasPrefix(key, text):
		return 1
	case strings.HasPrefix(full, text):
		return 2
	}
	return 3
}

// projectRank is the rank of a project (R-API-062): 0 the key equals the text; 1 the key starts with it; 2 the display name or
// one of its words starts with it; 3 any other match. -1 when not every term is part of the key or of the display name.
func projectRank(text string, terms []string, key, displayName string) int {
	display := textfold.Fold(displayName)
	switch {
	case !containsAll(terms, key, display):
		return -1
	case key == text:
		return 0
	case strings.HasPrefix(key, text):
		return 1
	case wordStarts(display, text):
		return 2
	}
	return 3
}

// similarRank is the rank of a repository or a project no name of which holds the text and one is like it (R-API-062, Q-API-7500): below
// every other, the most similar first.
const similarRank = 4

// orSimilar is rank, or for no match (-1) similarRank with its likeness when one of the names is like the text.
func orSimilar(rank int, like textfold.Likeness, names ...string) (int, float32) {
	if rank >= 0 {
		return rank, 0
	}
	if score := like.Of(names...); score > 0 {
		return similarRank, score
	}
	return -1, 0
}

// shownName is one of the names of a row, with the member of the answer that holds it.
type shownName struct{ member, name string }

// similarNames are the members of the names that are like the text, for a row of which no name holds it (similarNames of R-API-062): a list
// marks the name that was meant (Q-UI-13410). A row found only by its names read together, such as webnpm in web/npm, names them all.
func similarNames(like textfold.Likeness, names ...shownName) *[]string {
	var out, all []string
	for _, n := range names {
		if n.name == "" {
			continue
		}
		all = append(all, n.member)
		if like.Of(n.name) > 0 {
			out = append(out, n.member)
		}
	}
	if len(out) == 0 {
		out = all
	}
	return &out
}

// similarRepositoryNames are the similarNames of a repository: its project's key and its own.
func similarRepositoryNames(like textfold.Likeness, name qname.Repo) *[]string {
	return similarNames(like, shownName{"project", name.Project}, shownName{"key", name.Key})
}

// similarProjectNames are the similarNames of a project.
func similarProjectNames(like textfold.Likeness, key, displayName string) *[]string {
	return similarNames(like, shownName{"key", key}, shownName{"displayName", displayName})
}

// ranked is a match of a kind with its rank, its likeness to the text (similarRank) and the text it is ordered by within them.
type ranked[T any] struct {
	rank  int
	score float32
	order string
	item  T
}

// cutRanked orders the readable matches of a kind by rank, then the most similar first, then by their text in byte order, and keeps limit of them; more
// reports that a readable match was left out (R-API-061, Q-API-276). The caller passes readable matches only.
func cutRanked[T any](matches []ranked[T], limit int) (items []T, more bool) {
	slices.SortStableFunc(matches, func(a, b ranked[T]) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.score, a.score), strings.Compare(a.order, b.order))
	})
	items = make([]T, 0, min(limit, len(matches)))
	for _, m := range matches[:min(limit, len(matches))] {
		items = append(items, m.item)
	}
	return items, len(matches) > limit
}
