package app

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/repository"
)

// virtualState names what a virtual repository's build is configured by, for its fingerprint in Debian and RPM (R-DEB-026, R-RPM-021): the
// serving version (R-REPO-011) of the repository, of each nested virtual repository its members are reached through, whose patterns, pin
// rules and switch decide the merge as well (R-REPO-018), and of each member of its route in the resolution order. A change of a
// description alone leaves it.
func virtualState(repo repository.Repository, members []repository.Repository) string {
	s := "s" + strconv.FormatInt(repo.Serving, 10)
	for _, n := range repo.Nested() {
		s += "|n:" + n.Name.Key + ":" + strconv.FormatInt(n.Serving, 10)
	}
	for _, m := range members {
		s += "|" + repository.MemberRef(repo.Name.Project, m.Name) + ":" + strconv.FormatInt(m.Serving, 10)
	}
	return s
}
