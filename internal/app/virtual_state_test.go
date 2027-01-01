package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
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

// TestR_DEB_036_R_RPM_021_AVirtualsStateFollowsItsMembersRules: the delivery rules of a remote member decide the merge, so a member without
// rules, one with a block and one that delivers only what is allowed give three states, and a member without rules adds nothing to the
// serving versions (R-CUR-003). Unit, no data.
func TestR_DEB_036_R_RPM_021_AVirtualsStateFollowsItsMembersRules(t *testing.T) {
	state := func(member repository.Repository) string {
		repo := repository.Repository{
			ID: "1", Name: qname.Repo{Project: "it", Key: "all"}, Class: repository.Virtual, Lifecycle: repository.Active, Version: 1, Serving: 1,
		}
		all := repository.Assemble(repo, []repository.Repository{member}, nil, 0)
		return virtualState(all, all.Members())
	}
	plain := repository.Repository{
		ID: "2", Name: qname.Repo{Project: "it", Key: "upstream"}, Class: repository.Remote, Lifecycle: repository.Active, Version: 1, Serving: 1,
	}
	with := func(mode rc.Mode) repository.Repository {
		r, err := repository.WithRules(plain, mode, []rules.Rule{{Kind: rc.KindVersion, Name: "tool", Version: "1.0-1", Effect: rc.Block}}, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	none, block, allowed := state(plain), state(with(rc.AllExceptBlocked)), state(with(rc.OnlyAllowed))
	if none != "s1|upstream:1" {
		t.Errorf("the state over a member without rules is %q, want the serving versions alone", none)
	}
	if none == block || block == allowed || allowed == none {
		t.Errorf("the states without rules, with a block and with only what is allowed are %q, %q and %q, want three different ones", none, block, allowed)
	}
}
