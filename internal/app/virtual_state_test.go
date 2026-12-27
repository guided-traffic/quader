package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_026_R_RPM_021_AVirtualsStateFollowsWhatIsServed: the state a Debian or RPM virtual repository is built from stays after a
// change that left the serving version of the repository, of a nested virtual repository and of a member (a description's, R-REPO-011), and
// is another one after a change that raised any of the three. Unit, no data.
func TestR_DEB_026_R_RPM_021_AVirtualsStateFollowsWhatIsServed(t *testing.T) {
	type counters struct{ version, serving int64 }
	state := func(virtual, nested, member counters) string {
		repo := func(id, key string, c repository.Class, n counters) repository.Repository {
			return repository.Repository{
				ID: id, Name: qname.Repo{Project: "it", Key: key}, Class: c, Lifecycle: repository.Active, Version: n.version, Serving: n.serving,
			}
		}
		inner := repository.Assemble(repo("2", "inner", repository.Virtual, nested), []repository.Repository{repo("3", "local", repository.Local, member)}, nil, 0)
		outer := repository.Assemble(repo("1", "all", repository.Virtual, virtual), []repository.Repository{inner}, nil, 0)
		return virtualState(outer, outer.Members())
	}
	old, described, changed := counters{1, 1}, counters{2, 1}, counters{2, 2}
	built := state(old, old, old)
	if got := state(described, described, described); got != built {
		t.Errorf("the state after a change of the descriptions is %q, was %q", got, built)
	}
	for what, got := range map[string]string{
		"the virtual repository": state(changed, old, old), "the nested one": state(old, changed, old), "the member": state(old, old, changed),
	} {
		if got == built {
			t.Errorf("the state after a change of what %s serves is still %q", what, got)
		}
	}
}
