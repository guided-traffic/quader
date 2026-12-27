//go:build integration

package rubygemsvirtual

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	rubygemsdata "github.com/guided-traffic/quader/internal/formatdata/rubygems"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_GEMS_020_OnlyAChangeOfWhatIsServedStartsABuild: a change of the description or of the administrator's notes of a virtual repository
// or of a member enqueues no build of the virtual repository; a change of a member's patterns enqueues one, and so does a remote member
// that goes online, whose index that build fetches (R-REPO-011, Q-GEMS-19940). Integration, about 2.5 s, no gem and no upstream: the job rows
// of a replica that runs no job.
func TestR_GEMS_020_OnlyAChangeOfWhatIsServedStartsABuild(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "gemsserved", Env: []string{
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
	}})
	ops := st.User("ops")
	st.Bind("admin", ops)
	admin := st.Token(ops, scope.Scope{Inherit: true, Admin: true})
	r := st.Start(t, testenv.ReplicaOptions{Name: "api-1", Role: "api"})
	st.CreateRepository(r, admin, map[string]any{"key": local, "class": "local", "format": "rubygems"})
	st.CreateRepository(r, admin, map[string]any{
		"key": remote, "class": "remote", "format": "rubygems",
		"remote": map[string]any{"url": "https://127.0.0.1:9", "availability": map[string]any{"mode": "offline"}},
	})
	st.CreateRepository(r, admin, map[string]any{
		"key": all, "class": "virtual", "format": "rubygems", "virtual": map[string]any{"members": []string{local, remote}},
	})
	mode := func(m string) map[string]any {
		return map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": m}}}
	}
	st.BuildsOfChanges(r, admin, rubygemsdata.IndexJobKind, all,
		testenv.ServedChange{Repo: remote, Patch: mode("online"), Serves: true},
		testenv.ServedChange{Repo: remote, Patch: map[string]any{"description": "the public gems"}},
		testenv.ServedChange{Repo: local, Patch: map[string]any{"adminNotes": "ask the team"}},
		testenv.ServedChange{Repo: all, Patch: map[string]any{"description": "every gem"}},
		testenv.ServedChange{Repo: local, Patch: map[string]any{"excludePatterns": []string{"acme-*"}}, Serves: true},
	)
}
