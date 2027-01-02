//go:build integration

package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_048_AShadowingCheckNamesWhatTheCallerReadsOrAdministers: removing a claim that kept names from two other local members asks
// each caller with the names it is told (Q-REPO-15350). A holder of manage on the claiming repository who reads one of the members gets 403
// shadowing_withheld with that member's name alone, with and without a confirmation made for all of them, and nothing is stored; a
// Maintainer, whose role reads every repository of the project, and an Owner get 409 with both names, and the Owner confirms them. The
// claim decides without a question to a remote member. Each 403 is one audit event with the caller, the repository of the claims and the
// code, and without a name or a repository that holds one (Q-AUTHZ-15550). Three callers, rows only, no payloads.
func TestR_REPO_048_AShadowingCheckNamesWhatTheCallerReadsOrAdministers(t *testing.T) {
	e := newEnv(t, false)
	members := []string{"nam-claims", "nam-read", "nam-closed"}
	for _, k := range members {
		e.stack.Repository(k, "local", "npm", `{"local":{"autoClaim":false}}`)
	}
	e.stack.Repository("nam-v", "virtual", "npm", `{}`)
	for i, m := range members {
		e.exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		        SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = 'nam-v' AND m.key = $1`, m, i)
	}
	for repo, name := range map[string]string{"nam-read": "acme-open", "nam-closed": "acme-closed"} {
		e.exec(`WITH p AS (INSERT INTO packages (repo_id, name, display_name) SELECT id, $2::text, $2::text FROM repositories WHERE key = $1 RETURNING id)
		        INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) SELECT id, '1.0.0', '1.0.0', '\x01'::bytea, false FROM p`, repo, name)
	}
	e.exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme-*', 'manual', 'members' FROM repositories WHERE key = 'nam-claims'`)
	e.stack.Policy("nam-managers", []string{"read", "manage"}, []string{"nam-claims"}, e.alice.Person)
	e.stack.Policy("nam-readers", []string{"read"}, []string{"nam-read"}, e.alice.Person)
	e.stack.Member("it", e.carol.Person, "maintainer")
	e.stack.Member("it", e.bob.Person, "owner")
	owner := e.stack.Token(e.bob.Person, scope.Scope{Inherit: true, Admin: true})
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "nam", Role: "api", Env: everyRefusal})
	remove := func(token, confirmation string) testenv.Answer {
		path := "/api/v1/projects/it/repositories/nam-claims/claims"
		if confirmation != "" {
			path += "?confirmShadowing=" + confirmation
		}
		return e.stack.Do(r, http.MethodPut, path, token, map[string]any{"claims": []any{}}, "If-Match", "*")
	}
	claims := func() int64 {
		return e.scalar(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'nam-claims'`)
	}
	withheld := func(what string, a testenv.Answer) {
		t.Helper()
		body := a.JSON(t)
		shadowed, _ := body["shadowed"].([]any)
		unchecked, listed := body["unchecked"].([]any)
		if _, confirmation := body["confirmation"]; a.Status != http.StatusForbidden || a.Code(t) != "shadowing_withheld" ||
			!slices.Equal(shadowed, []any{"acme-open"}) || !listed || len(unchecked) != 0 || confirmation || strings.Contains(string(a.Body), "acme-closed") {
			t.Fatalf("%s: %d %s, want 403 shadowing_withheld with acme-open alone and no confirmation", what, a.Status, a.Body)
		}
		if n := claims(); n != 1 {
			t.Fatalf("%s: %d claims are stored, want the one of before", what, n)
		}
	}
	named := func(what string, a testenv.Answer) string {
		t.Helper()
		body := a.JSON(t)
		shadowed, _ := body["shadowed"].([]any)
		confirmation, _ := body["confirmation"].(string)
		if a.Status != http.StatusConflict || a.Code(t) != "shadowing_unconfirmed" || !slices.Equal(shadowed, []any{"acme-closed", "acme-open"}) ||
			!confirmationForm.MatchString(confirmation) {
			t.Fatalf("%s: %d %s, want 409 shadowing_unconfirmed with both names", what, a.Status, a.Body)
		}
		return confirmation
	}

	withheld("a holder of manage who reads one member", remove(e.alice.token, ""))
	confirmation := named("a Maintainer", remove(e.carol.token, ""))
	withheld("that holder with the confirmation of all names", remove(e.alice.token, confirmation))
	if got := named("an Owner", remove(owner, "")); got != confirmation {
		t.Errorf("the confirmation %q of the Owner is not the Maintainer's %q", got, confirmation)
	}
	if a := remove(owner, confirmation); a.Status != http.StatusOK || claims() != 0 {
		t.Fatalf("the Owner's confirmed write: %d %s", a.Status, a.Body)
	}
	if n := e.scalar(`SELECT count(*) FROM quader.audit_event WHERE action = 'repository.remote_package_shadowed' AND details->>'change' = 'it/nam-claims'`); n != 2 {
		t.Errorf("%d events for the two names", n)
	}
	e.refused(e.alice.ID, "it/nam-claims", "deny.shadowing_withheld", "confirmShadowing", 2) // one for each 403
	if n := e.scalar(`SELECT count(*) FROM quader.audit_event e WHERE action = 'authz.denied'
	                  AND (to_jsonb(e)::text LIKE '%acme-%' OR to_jsonb(e)::text LIKE '%nam-read%' OR to_jsonb(e)::text LIKE '%nam-closed%')`); n != 0 {
		t.Errorf("%d events of a refusal name a package or a repository that holds one", n)
	}
}

// everyRefusal records each refusal as an event of its own: repeats are not folded into a summary (R-OPS-015).
var everyRefusal = []string{"QUADER_AUDIT_DENIAL_DEDUP_WINDOW=0s"}

// refused waits until the audit holds want refusals of the actor's changes of repository with that reason and required action, each
// answered 403, and fails when it holds more.
func (e *env) refused(actor, repository, reason, required string, want int64) {
	e.t.Helper()
	count := func() int64 {
		return e.scalar(`SELECT count(*) FROM quader.audit_event WHERE action = 'authz.denied' AND outcome = 'denied' AND actor_id = $1::uuid
		                 AND repository = $2 AND reason = $3 AND details->>'required_action' = $4 AND details->>'status' = '403'`, actor, repository, reason, required)
	}
	testenv.WaitFor(e.t, fmt.Sprintf("%d refusals of %s with %s", want, repository, reason), 5*time.Second, func() bool { return count() >= want })
	if n := count(); n != want {
		e.t.Errorf("%d events of a refused change of %s with %s, want %d", n, repository, reason, want)
	}
}
