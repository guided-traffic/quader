//go:build integration

package limits

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_LIM_032_AnOwnersRuleNamesOnlyCallersItsProjectKnows: a project's Owner writes a rule for a technical token of an account of its
// project or for a caller the project's repositories saw in the last 30 days (Q-LIM-660). A token of another project, a CI project only
// another project saw, a token nobody holds and an issuer nobody registered answer one 404 and store nothing; an administrator names
// each of them. One replica, a handful of rows, no download, about two seconds.
func TestR_LIM_032_AnOwnersRuleNamesOnlyCallersItsProjectKnows(t *testing.T) {
	var owner, own, foreign, visiting, issuer string
	e := newEnvWith(t, envOptions{seed: func(st *testenv.Stack) {
		o := st.User("olivia")
		st.Member(testenv.DefaultProject, o, "owner")
		// An Owner administers its project through a session or a token with admin true (R-AUTHZ-026).
		owner = st.Token(o, scope.Scope{Inherit: true, Admin: true})
		st.Repository("other/files", "local", "generic", `{}`)
		// An account of the instance, or with project one of the project's.
		technical := func(project, account string) string {
			id := st.Text(`WITH p AS (INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'service_account', $1) RETURNING id) SELECT id::text FROM p`, account)
			st.Exec(`INSERT INTO service_account (principal_id, project_id) VALUES ($1::uuid, (SELECT id FROM project WHERE key = $2))`, id, project)
			return st.Text(`INSERT INTO technical_token (id, service_account_id, name) VALUES (gen_random_uuid(), $1::uuid, 'pull') RETURNING id::text`, id)
		}
		own, foreign, visiting = technical(testenv.DefaultProject, testenv.DefaultProject+"/bot"), technical("other", "other/bot"), technical("", "mirror")
		// The issuer row as the issuer service stores one: nothing here fetches its keys or exchanges.
		issuer = st.Text(`INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, public_issuer)
			VALUES (gen_random_uuid(), 'gitlab-main', 'gitlab', 'https://gitlab.example', '{https://quader.test}', '{}', '{project_id}', false, false) RETURNING id::text`)
		for id, path := range map[string]string{"11": "acme/web", "12": "acme/secret-service"} {
			st.Exec(`INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, job_id, claims,
				grants, granted_scope, issued_at, expires_at) VALUES (gen_random_uuid(), $1::uuid, '{}', '{}', $2, $3, '9', '{}'::jsonb, '{}'::jsonb,
				'read', now(), now() + interval '1 hour')`, issuer, id, path)
		}
		// What the repositories saw three days ago, as the usage store keeps it (R-LIM-027).
		saw := func(project, kind, ref string) {
			st.Exec(`INSERT INTO usage_bucket (granularity, bucket_start, subject_kind, subject_ref, place, repository_id, requests)
				SELECT '1h', date_trunc('hour', now() - interval '3 days'), $1, $2, 'instance', r.id, 1 FROM repositories r
				JOIN project p ON p.id = r.project_id WHERE p.key = $3 AND r.key = $4`, kind, ref, project, rFiles)
		}
		saw(testenv.DefaultProject, "ci", issuer+":11")
		saw(testenv.DefaultProject, "technical_token", visiting)
		saw("other", "ci", issuer+":12")
		saw("other", "technical_token", foreign)
	}})
	create := func(token string, who map[string]any) testenv.Answer {
		return e.st.Do(e.r, "POST", "/api/v1/projects/"+testenv.DefaultProject+"/limits/assignments", token,
			map[string]any{"who": who, "profile": "restricted"})
	}
	token := func(id string) map[string]any { return map[string]any{"kind": "technicalToken", "technicalToken": id} }
	job := func(issuer, id string) map[string]any {
		return map[string]any{"kind": "ciProject", "issuer": issuer, "projectId": id}
	}

	var refusal string
	for _, c := range []struct {
		name string
		who  map[string]any
	}{
		{"a technical token of another project", token(foreign)},
		{"a CI project only another project saw", job("gitlab-main", "12")},
		{"a technical token nobody holds", token("0192f0d1-1c2a-7c3e-8a51-6f7d2b9c4e42")},
		{"a CI issuer nobody registered", job("gitlab-none", "11")},
	} {
		a := create(owner, c.who)
		if a.Status != 404 || a.Code(t) != "not_found" {
			t.Fatalf("%s: %d %s, want the 404", c.name, a.Status, a.Body)
		}
		detail, _ := a.JSON(t)["detail"].(string)
		if refusal == "" {
			refusal = detail
		}
		if detail == "" || detail != refusal {
			t.Errorf("%s answers %q, the first refusal %q", c.name, detail, refusal)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM limit_assignment WHERE NOT builtin`); n != 0 {
		t.Fatalf("the refused creates stored %d rules", n)
	}
	for _, c := range []struct {
		name, holds string
		who         map[string]any
	}{
		{"a technical token of the project's own account", "sa:" + testenv.DefaultProject + "/bot", token(own)},
		{"a technical token of the instance the project saw", "sa:mirror", token(visiting)},
		{"a CI project the project saw", "acme/web", job("gitlab-main", "11")},
	} {
		if a := create(owner, c.who); a.Status != 201 || !strings.Contains(string(a.Body), c.holds) {
			t.Errorf("%s: %d %s, want 201 with %s", c.name, a.Status, a.Body, c.holds)
		}
	}
	if a := create(e.admin, token(foreign)); a.Status != 201 || !strings.Contains(string(a.Body), "sa:other/bot") {
		t.Errorf("an administrator names a token of another project: %d %s", a.Status, a.Body)
	}
}
