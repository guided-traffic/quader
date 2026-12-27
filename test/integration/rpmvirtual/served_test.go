//go:build integration

package rpmvirtual

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_RPM_021_OnlyAChangeOfWhatIsServedStartsABuild: a change of the description or of the administrator's notes of a virtual repository
// or of its member enqueues no build of the virtual repository, a change of the patterns of either enqueues one (R-REPO-011). Integration,
// about 2.5 s, no package: the job rows of a replica that runs no job.
func TestR_RPM_021_OnlyAChangeOfWhatIsServedStartsABuild(t *testing.T) {
	const member, virtual = "rpm-served", "rpm-served-all"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "rpmserved"})
	ops := st.User("ops")
	st.Bind("admin", ops)
	admin := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	r := st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})
	st.CreateRepository(r, admin, map[string]any{"key": member, "class": "local", "format": "rpm"})
	st.CreateRepository(r, admin, map[string]any{
		"key": virtual, "class": "virtual", "format": "rpm", "virtual": map[string]any{"members": []string{member}},
	})
	st.BuildsOfChanges(r, admin, rpmdata.IndexJobKind, virtual,
		testenv.ServedChange{Repo: member, Patch: map[string]any{"description": "the team's packages"}},
		testenv.ServedChange{Repo: member, Patch: map[string]any{"adminNotes": "ask the team"}},
		testenv.ServedChange{Repo: virtual, Patch: map[string]any{"description": "every package"}},
		testenv.ServedChange{Repo: member, Patch: map[string]any{"excludePatterns": []string{"acme-*"}}, Serves: true},
		testenv.ServedChange{Repo: virtual, Patch: map[string]any{"description": "most packages", "excludePatterns": []string{"acme-*"}}, Serves: true},
	)
}
