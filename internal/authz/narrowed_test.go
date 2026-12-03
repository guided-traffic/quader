package authz

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTHZ_015_ARefusalOfANarrowedSubjectNamesWhatItLost: the commit-time re-check of a write decides on the subject renewed with
// the groups and the external status of now (Subject.Renewed, identity-and-authentication.md Q-AUTH-612). A refusal that the subject
// as its request began would not have met is 403 naming the group left or the external mark, also where a read would be 404; a
// group that still grants keeps the write, and a refusal the old groups meet too stays what it was. Unit, one in-memory index.
func TestR_AUTHZ_015_ARefusalOfANarrowedSubjectNamesWhatItLost(t *testing.T) {
	f := newFixture().repo("generic-local", "local", "generic", "").repo("generic-other", "local", "generic", "").
		repo("npm-internal", "local", "npm", "")
	f.levels("npm-internal", "internal", "internal")
	f.policy(policyDef{name: "up", selectors: []string{"generic-local"}, entries: map[string][]string{
		idDevs: {"read", "deploy"}, idWeb: {"read", "deploy"},
	}})
	e := newTestEngine(t, f, nil)
	ctx := t.Context()
	devs, web := principal.GroupRef{ID: idDevs, Name: "developers"}, principal.GroupRef{ID: idWeb, Name: "team-web"}
	deploy := write("generic-local", "", "rel/a.bin", Deploy)
	decide := func(sub Subject, c Coordinate) Decision {
		t.Helper()
		idx, err := e.Begin(ctx, sub, c.Repository)
		if err != nil {
			t.Fatal(err)
		}
		return e.DecideOn(ctx, idx, sub, c)
	}
	forbidden := func(t *testing.T, d Decision, want ...string) {
		t.Helper()
		err, ok := errs.As(d.Err())
		if !ok || d.Status() != 403 || err.Code != errs.CodeForbidden {
			t.Fatalf("decision %+v: %v, want 403 forbidden", d, d.Err())
		}
		for _, w := range want {
			if !strings.Contains(err.Detail, w) {
				t.Fatalf("detail %q does not say %q", err.Detail, w)
			}
		}
	}

	t.Run("R-AUTHZ-015 a member removed from the only granting group is refused with 403 naming the group", func(t *testing.T) {
		sub := bearer(userSub(idAlice, "alice", idDevs)).Renewed(nil, false)
		forbidden(t, decide(sub, deploy), "The action deploy is not permitted on it/generic-local",
			"alice is no longer a member of the group developers", "nothing of the write was stored")
		// A new request of the same principal gets the plain 403 of a write: it lost nothing during the request.
		if d := decide(bearer(userSub(idAlice, "alice")), deploy); d.Status() != 403 || strings.Contains(d.Err().Error(), "member") {
			t.Fatalf("a new request: %+v, want the plain 403", d)
		}
	})
	t.Run("R-AUTHZ-015 a member removed from one of two granting groups is allowed", func(t *testing.T) {
		sub := bearer(userSub(idAlice, "alice", idDevs, idWeb)).Renewed([]principal.GroupRef{web}, false)
		if d := decide(sub, deploy); d.Outcome != Allow {
			t.Fatalf("decision %+v, want allowed by team-web", d)
		}
	})
	t.Run("R-AUTHZ-015 two groups left are both named", func(t *testing.T) {
		sub := bearer(userSub(idAlice, "alice", idDevs, idWeb)).Renewed(nil, false)
		forbidden(t, decide(sub, deploy), "no longer a member of the groups developers and team-web")
	})
	t.Run("R-AUTHZ-030 a user marked external is refused what only an internal user reads, with 403 naming the mark", func(t *testing.T) {
		sub := bearer(userSub(idCarol, "carol")).Renewed(nil, true)
		forbidden(t, decide(sub, read("npm-internal", "x", "")), "carol is now an external user")
		// The same read of a request that began external is the 404 of a missing package.
		if d := decide(bearer(external(userSub(idCarol, "carol"))), read("npm-internal", "x", "")); d.Status() != 404 {
			t.Fatalf("a request that began external: %+v, want 404", d)
		}
	})
	t.Run("R-AUTHZ-015 a refusal the groups the request began with meet too stays as it was", func(t *testing.T) {
		sub := bearer(userSub(idAlice, "alice", idDevs)).Renewed(nil, false)
		d := decide(sub, write("generic-other", "", "rel/a.bin", Deploy))
		if d.Status() != 403 || strings.Contains(d.Err().Error(), "member") {
			t.Fatalf("decision %+v: %v, want the plain 403", d, d.Err())
		}
		if d := decide(sub, read("generic-other", "", "rel/a.bin")); d.Status() != 404 {
			t.Fatalf("a read: %+v, want the plain 404", d)
		}
	})
	t.Run("R-AUTHZ-002 renewing a renewed subject counts the loss from the request's start, and a group joined again is no loss", func(t *testing.T) {
		once := bearer(userSub(idAlice, "alice", idDevs, idWeb)).Renewed([]principal.GroupRef{web}, true)
		twice := once.Renewed(nil, true)
		if n := twice.Narrowed; n == nil || len(n.Left) != 2 || !n.External {
			t.Fatalf("narrowed = %+v, want both groups left and the mark gained", n)
		}
		if back := twice.Renewed([]principal.GroupRef{devs, web}, false); back.Narrowed != nil {
			t.Fatalf("narrowed = %+v after everything came back", back.Narrowed)
		}
	})
}
