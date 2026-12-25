package ansible

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
)

// patternChars are the characters of a name pattern (R-AUTHZ-005); a string that holds one is a pattern and is not checked against the
// grammar.
const patternChars = `*?[]{},!\`

// names is the package-name rule of the format (R-ANS-002, R-AUTHZ-005): a package is "<ns>.<name>". It implements the widest rule
// the format accepts anywhere: upper case is folded, because a remote may serve what the client's own grammar [a-zA-Z0-9_] accepts and
// a request for it must find the folded name; a publish refuses upper case in Inspect. A pattern is folded as the names it
// is compared with (Q-ANS-250).
type names struct{}

func (names) Normalize(s string) (string, bool) {
	if strings.ContainsAny(s, patternChars) {
		return strings.ToLower(s), true
	}
	return normalizeName(s)
}

// nameRune reports a character a collection's name may hold, in either case.
func nameRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.'
}

// normalizeName folds a request's "<ns>.<name>" to lower case and checks it.
func normalizeName(s string) (string, bool) {
	l := strings.ToLower(s)
	if id, ok := strings.CutPrefix(l, RolePrefix); ok && digits(id, maxRoleIDDigits) {
		// The package of a role of a remote's upstream (R-ANS-020, Q-ANS-36): no collection name has a slash.
		return l, true
	}
	if _, _, ok := collection.SplitName(l); !ok {
		return "", false
	}
	return l, true
}
