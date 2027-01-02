//go:build integration

package api

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// confirmationForm is the pattern of ConfirmShadowing in api/openapi.yaml.
var confirmationForm = regexp.MustCompile(`^[0-9a-f]{64}(\.[0-9A-Za-z_-]+)?$`)

// TestR_REPO_048_ADeleteThatLeavesAClaimedNameToAnotherMemberAsksFirst is the delete's shadowing check through the management API
// on a replica of the role api, which has no remote engine (Q-REPO-530): the delete of a local repository whose claim decided a name
// another local member of a virtual repository holds answers 409 shadowing_unconfirmed with the name and its confirmation, the
// refusal is stored under the Idempotency-Key and replayed for it, and the confirmation under a new key deletes and audits the name.
// The claim decides without a question to a remote member, so the role's missing engine plays no part. Rows only, no payloads.
func TestR_REPO_048_ADeleteThatLeavesAClaimedNameToAnotherMemberAsksFirst(t *testing.T) {
	e := newEnv(t, false)
	for _, k := range []string{"del-owner", "del-team"} {
		e.stack.Repository(k, "local", "npm", `{"local":{"autoClaim":false}}`)
	}
	e.stack.Repository("del-v", "virtual", "npm", `{}`)
	for i, m := range []string{"del-owner", "del-team"} {
		e.exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		        SELECT v.id, $2, m.id FROM repositories v, repositories m WHERE v.key = 'del-v' AND m.key = $1`, m, i)
	}
	e.exec(`WITH p AS (INSERT INTO packages (repo_id, name, display_name) SELECT id, 'acme-x', 'acme-x' FROM repositories WHERE key = 'del-team' RETURNING id)
	        INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) SELECT id, '1.0.0', '1.0.0', '\x01'::bytea, false FROM p`)
	// A claim of scope members is written by a holder of manage on its repository; the replica reads the seed when it starts.
	e.stack.Policy("del-managers", []string{"manage"}, []string{"del-owner"}, e.admin.Person)
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "del-shadow", Role: "api"})
	claims := map[string]any{"claims": []any{map[string]any{"pattern": "acme-x"}}}
	if a := e.stack.Do(r, http.MethodPut, "/api/v1/projects/it/repositories/del-owner/claims", e.admin.token, claims, "If-Match", "*"); a.Status != http.StatusOK {
		t.Fatalf("the claim: %d %s", a.Status, a.Body)
	}
	del := func(key, query string) testenv.Answer {
		return e.stack.Do(r, http.MethodDelete, "/api/v1/projects/it/repositories/del-owner?detach=true"+query, e.admin.token, nil, "Idempotency-Key", key)
	}
	lifecycle := func() string { return e.stack.Text(`SELECT lifecycle FROM repositories WHERE key = 'del-owner'`) }

	refused := del("del-1", "")
	if refused.Status != http.StatusConflict || refused.Code(t) != "shadowing_unconfirmed" {
		t.Fatalf("the delete: %d %s, want 409 shadowing_unconfirmed", refused.Status, refused.Body)
	}
	body := refused.JSON(t)
	shadowed, _ := body["shadowed"].([]any)
	token, _ := body["confirmation"].(string)
	if !slices.Equal(shadowed, []any{"acme-x"}) || !confirmationForm.MatchString(token) || lifecycle() != "active" {
		t.Fatalf("shadowed %v confirmation %q lifecycle %s", shadowed, token, lifecycle())
	}
	if again := del("del-1", "&confirmShadowing="+token); again.Status != http.StatusUnprocessableEntity || again.Code(t) != "idempotency_key_reused" {
		t.Fatalf("the confirmation under the refused key: %d %s, want 422 idempotency_key_reused", again.Status, again.Body)
	}
	if ok := del("del-2", "&confirmShadowing="+token); ok.Status != http.StatusAccepted {
		t.Fatalf("the confirmed delete: %d %s", ok.Status, ok.Body)
	}
	if got := lifecycle(); got != "deleting" {
		t.Fatalf("lifecycle %s after the confirmed delete", got)
	}
	if n := e.scalar(`SELECT count(*) FROM quader.audit_event WHERE action = 'repository.remote_package_shadowed'
	                  AND repository = 'it/del-team' AND details->>'change' = 'it/del-owner'`); n != 1 {
		t.Fatalf("%d events for the shadowed name", n)
	}
}

// TestR_REPO_013_AnOwnerDeletesNoRepositoryWithAGlobalClaim: the delete and the batch delete of a repository that holds a claim of scope
// global ask for repositories:write-config besides the role Owner (Q-AUTHZ-15370): an Owner gets 403 with the patterns, a repository-admin
// deletes. A holder of manage on a repository without that permission gets 403 for a claim of scope global as well (R-REPO-023). Each
// refusal is one audit event with the caller, the repository and the permission, in a batch one per refused key; the stored answer of an
// Idempotency-Key records none (Q-AUTHZ-15550). Rows only, no payloads.
func TestR_REPO_013_AnOwnerDeletesNoRepositoryWithAGlobalClaim(t *testing.T) {
	e := newEnv(t, false)
	for _, k := range []string{"gcl-one", "gcl-two", "gcl-three", "gcl-none"} {
		e.stack.Repository(k, "local", "npm", `{"local":{"autoClaim":false}}`)
	}
	e.exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, '@' || key || '/**', 'manual', 'global' FROM repositories WHERE key IN ('gcl-one', 'gcl-two', 'gcl-three')`)
	e.stack.Member("it", e.alice.Person, "owner")
	e.stack.Bind("repository-admin", e.bob.Person)
	e.stack.Policy("gcl-managers", []string{"read", "manage"}, []string{"gcl-none"}, e.carol.Person)
	owner := e.stack.Token(e.alice.Person, scope.Scope{Inherit: true, Admin: true})
	admin := e.stack.Token(e.bob.Person, scope.Scope{Inherit: true, System: []string{"repositories:write-config"}})
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "gcl", Role: "api", Env: everyRefusal})
	path := "/api/v1/projects/it/repositories/"
	lifecycle := func(key string) string { return e.stack.Text(`SELECT lifecycle FROM repositories WHERE key = $1`, key) }

	global := map[string]any{"claims": []any{map[string]any{"pattern": "@gcl-none/**", "scope": "global"}}}
	if a := e.stack.Do(r, http.MethodPut, path+"gcl-none/claims", e.carol.token, global, "If-Match", "*"); a.Status != http.StatusForbidden || a.Code(t) != "forbidden" {
		t.Fatalf("the global claim of a holder of manage: %d %s, want 403", a.Status, a.Body)
	}
	a := e.stack.Do(r, http.MethodDelete, path+"gcl-one", owner, nil, "Idempotency-Key", "gcl-1")
	if detail, _ := a.JSON(t)["detail"].(string); a.Status != http.StatusForbidden || a.Code(t) != "forbidden" || !strings.Contains(detail, "(@gcl-one/**)") {
		t.Fatalf("the Owner's delete: %d %s, want 403 with the pattern", a.Status, a.Body)
	}
	batch := func() testenv.Answer {
		keys := map[string]any{"keys": []string{"gcl-two", "gcl-none", "gcl-three"}}
		return e.stack.Do(r, http.MethodPost, path+"batch-delete", owner, keys, "Idempotency-Key", "gcl-2")
	}
	b := batch()
	results, _ := b.JSON(t)["results"].([]any)
	if b.Status != http.StatusAccepted || len(results) != 3 {
		t.Fatalf("the Owner's batch delete: %d %s", b.Status, b.Body)
	}
	for i, want := range []float64{403, 202, 403} {
		if got := results[i].(map[string]any)["status"]; got != want {
			t.Errorf("key %d answers %v, want %v: %s", i, got, want, b.Body)
		}
	}
	if one, two := lifecycle("gcl-one"), lifecycle("gcl-two"); one != "active" || two != "active" {
		t.Fatalf("lifecycles %s and %s after the refusals", one, two)
	}
	if a := e.stack.Do(r, http.MethodDelete, path+"gcl-one", owner, nil, "Idempotency-Key", "gcl-1"); a.Status != http.StatusForbidden {
		t.Fatalf("the Owner's delete again: %d %s, want the stored 403", a.Status, a.Body)
	}
	if b := batch(); b.Status != http.StatusAccepted {
		t.Fatalf("the batch again: %d %s, want the stored answer", b.Status, b.Body)
	}
	// The refusal under no key is recorded after what the stored answers would have left.
	if a := e.stack.Do(r, http.MethodDelete, path+"gcl-one", owner, nil); a.Status != http.StatusForbidden {
		t.Fatalf("the Owner's delete without a key: %d %s", a.Status, a.Body)
	}
	for key, want := range map[string]int64{"gcl-one": 2, "gcl-two": 1, "gcl-three": 1} {
		e.refused(e.alice.ID, "it/"+key, "deny.capability", "repositories:write-config", want)
	}
	e.refused(e.carol.ID, "it/gcl-none", "deny.capability", "repositories:write-config", 1)
	if n := e.scalar(`SELECT count(*) FROM quader.audit_event WHERE action = 'authz.denied'`); n != 5 {
		t.Errorf("%d refusals in the audit, want the five", n)
	}
	if a := e.stack.Do(r, http.MethodDelete, path+"gcl-one", admin, nil); a.Status != http.StatusAccepted {
		t.Fatalf("the repository administrator's delete: %d %s", a.Status, a.Body)
	}
}
