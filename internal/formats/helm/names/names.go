// Package names is the chart name rule of the Helm format (formats/helm.md R-HELM-003): a name is what `helm create` accepts, and it is
// the chart's identity as written, case and all; two names that differ only by case are a confusion the format refuses (Q-HELM-3).
//
// It is a leaf: it imports the standard library only.
package names

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxLength is the longest name, `maxChartNameLength` of Helm's `chartutil/create.go`.
const MaxLength = 250

// ErrInvalid is the error every refused name wraps.
var ErrInvalid = errors.New("invalid chart name")

// Check reports whether name is a chart name: 1 to MaxLength of the characters `[a-zA-Z0-9._-]`, as Helm's `chartName` expression
// admits, and neither `.` nor `..`, which Helm's chart validation refuses. Such a name is a path segment as it stands.
func Check(name string) error {
	if name == "" || len(name) > MaxLength {
		return fmt.Errorf("%w: a chart name has 1 to %d characters", ErrInvalid, MaxLength)
	}
	for i := 0; i < len(name); i++ {
		if !allowed(name[i]) {
			r, _ := utf8.DecodeRuneInString(name[i:])
			return fmt.Errorf("%w: %q holds %q; a chart name has only letters, digits, '.', '_' and '-'", ErrInvalid, name, r)
		}
	}
	if name == "." || name == ".." {
		return fmt.Errorf("%w: %q is not a chart name", ErrInvalid, name)
	}
	return nil
}

// Fold is the form two names share when they differ only by case: the key a store looks a confusion up by. A valid name is ASCII, so
// the fold is ASCII's lower case.
func Fold(name string) string { return strings.ToLower(name) }

// Confused reports whether name differs from held only by case: an upload of name is refused while the repository holds held (Q-HELM-3).
// Equal names are one chart, not a confusion.
func Confused(name, held string) bool { return name != held && strings.EqualFold(name, held) }

func allowed(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}
