package app

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/repository"
)

// virtualState names what a virtual repository's build is configured by, for its fingerprint in Debian and RPM (R-DEB-026, R-RPM-021): the
// serving version (R-REPO-011) of the repository, of each nested virtual repository its members are reached through, whose patterns, pin
// rules and switch decide the merge as well (R-REPO-018), and of each member of its route in the resolution order, there with the mode and
// the revision of a remote member's delivery rules, whose change raises no serving version (R-DEB-036, R-CUR-003). A member without rules
// adds its serving version alone, and a change of a description nothing.
func virtualState(repo repository.Repository, members []repository.Repository) string {
	s := "s" + strconv.FormatInt(repo.Serving, 10)
	for _, n := range repo.Nested() {
		s += "|n:" + n.Name.Key + ":" + strconv.FormatInt(n.Serving, 10)
	}
	for _, m := range members {
		s += "|" + repository.MemberRef(repo.Name.Project, m.Name) + ":" + strconv.FormatInt(m.Serving, 10)
		if rules := m.Delivery().Fingerprint(); rules != "" {
			s += ":" + rules
		}
	}
	return s
}
