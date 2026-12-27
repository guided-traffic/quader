//go:build integration

package debvirtual

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_026_OnlyAChangeOfWhatIsServedStartsABuild: a change of the description or of the administrator's notes of a virtual repository
// or of its member enqueues no build of the virtual repository, a change of the patterns of either enqueues one (R-REPO-011). Integration,
// about 2.5 s, no package: the job rows of a replica that runs no job.
func TestR_DEB_026_OnlyAChangeOfWhatIsServedStartsABuild(t *testing.T) {
	const member, virtual = "deb-served", "apt-served"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "debserved"})
	ops := st.User("ops")
	st.Bind("admin", ops)
	admin := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	r := st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})
	st.CreateRepository(r, admin, map[string]any{"key": member, "class": "local", "format": "deb"})
	st.CreateRepository(r, admin, map[string]any{
		"key": virtual, "class": "virtual", "format": "deb", "virtual": map[string]any{"members": []string{member}},
	})
	st.BuildsOfChanges(r, admin, debdata.IndexJobKind, virtual,
		testenv.ServedChange{Repo: member, Patch: map[string]any{"description": "the team's packages"}},
		testenv.ServedChange{Repo: member, Patch: map[string]any{"adminNotes": "ask the team"}},
		testenv.ServedChange{Repo: virtual, Patch: map[string]any{"description": "every package"}},
		testenv.ServedChange{Repo: member, Patch: map[string]any{"excludePatterns": []string{"acme-*"}}, Serves: true},
		testenv.ServedChange{Repo: virtual, Patch: map[string]any{"description": "most packages", "excludePatterns": []string{"acme-*"}}, Serves: true},
	)
}
