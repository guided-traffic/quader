package rows

import (
	"regexp"
	"slices"
	"strings"
)

var suiteName = regexp.MustCompile(`^[a-z0-9][a-z0-9._+-]{0,63}$`)

// ValidSuite reports whether s is a suite or a component of a local or virtual repository, and a member's key in a merged index
// (R-DEB-002): the three have one grammar. The format checks a request with it, the data port a journal entry.
func ValidSuite(s string) bool { return suiteName.MatchString(s) }

// FileProperties are the read-only properties of a stored package file with its present coordinates, the value every change of the
// coordinates writes again, a restore's replay included (R-DEB-007): deb.coordinate lists them as suite/component, sorted,
// comma-joined.
func FileProperties(b Binary, coords []Coordinate) map[string]string {
	props := map[string]string{
		"deb.package": b.Package, "deb.version": b.Version, "deb.architecture": b.Architecture, "deb.source": b.Source,
	}
	if len(coords) > 0 {
		cs := make([]string, 0, len(coords))
		for _, c := range coords {
			cs = append(cs, c.Suite+"/"+c.Component)
		}
		slices.Sort(cs)
		props["deb.coordinate"] = strings.Join(cs, ",")
	}
	return props
}
