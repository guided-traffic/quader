//go:build integration

package limits

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser: the explanation of a user or a technical token is resolved on its
// administrator role and its groups, which an Owner may not read of anyone. So an Owner explains itself, and another subject only where
// its project's usage already shows the rule that applies to it (usage at the project's repositories in the last 24 hours, R-LIM-034);
// an administrator who never called the project's repositories answers as a name nobody holds, without the role. A CI project's answer
// names its path, so it follows the same bound. The Owner's subject detail opens on the 30 days the usage list can show (R-LIM-034),
// and its profiles name no use and no author (R-LIM-031). One replica, one download of 64 KiB, about two seconds.
func TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser(t *testing.T) {
	var owner, issuer string
	e := newEnvWith(t, envOptions{seed: func(st *testenv.Stack) {
		o := st.User("olivia")
		st.Member(testenv.DefaultProject, o, "owner")
		// An Owner administers its project through a session or a token with admin true (R-AUTHZ-026).
		owner = st.Token(o, scope.Scope{Inherit: true, Admin: true})
		// ines holds the role admin, is no member of the project and never called its repositories.
		st.Bind("admin", st.User("ines"))
		// The issuer row as the issuer service stores one, and the jobs of two of its projects: 11 called the project's repository an
		// hour ago, 12 never did. vera called it three days ago.
		issuer = st.Text(`INSERT INTO ci_issuers (id, name, kind, issuer, allowed_audiences, required_claims, pin_claims, single_use_subject_tokens, public_issuer)
			VALUES (gen_random_uuid(), 'gitlab-main', 'gitlab', 'https://gitlab.example', '{https://quader.test}', '{}', '{project_id}', false, false) RETURNING id::text`)
		for id, path := range map[string]string{"11": "acme/web", "12": "acme/secret-service"} {
			st.Exec(`INSERT INTO ci_token_issuances (token_id, issuer_id, mapping_ids, mapping_names, repository_id, repository_path, job_id, claims,
				grants, granted_scope, issued_at, expires_at) VALUES (gen_random_uuid(), $1::uuid, '{}', '{}', $2, $3, '9', '{}'::jsonb, '{}'::jsonb,
				'read', now(), now() + interval '1 hour')`, issuer, id, path)
		}
		saw := func(granularity, unit, age, kind, ref string) {
			st.Exec(`INSERT INTO usage_bucket (granularity, bucket_start, subject_kind, subject_ref, place, repository_id, requests)
				SELECT $1, date_trunc($2, now() - $3::text::interval), $4, $5, 'instance', r.id, 1 FROM repositories r
				JOIN project p ON p.id = r.project_id WHERE p.key = $6 AND r.key = $7`, granularity, unit, age, kind, ref, testenv.DefaultProject, rFiles)
		}
		saw("5m", "hour", "1 hour", "ci", issuer+":11")
		saw("1h", "hour", "3 days", "user", st.User("vera").ID)
	}})
	explain := func(subject string) testenv.Answer {
		return e.st.Do(e.r, "GET", "/api/v1/limits/explain?subject="+subject+"&repository="+testenv.DefaultProject+"/"+rFiles, owner, nil)
	}

	t.Run("R-LIM-035 an administrator without usage in the project answers as an unknown name", func(t *testing.T) {
		admin, unknown := explain("user/ines"), explain("user/nobody-has-this-name")
		if admin.Status != 404 || unknown.Status != 404 {
			t.Fatalf("the Owner's explanation of an administrator: %d %s; of an unknown name: %d", admin.Status, admin.Body, unknown.Status)
		}
		if strings.Contains(string(admin.Body), "administrator") || admin.JSON(t)["detail"] != unknown.JSON(t)["detail"] {
			t.Fatalf("the refusal tells the administrator apart from an unknown name: %s / %s", admin.Body, unknown.Body)
		}
	})
	t.Run("R-LIM-035 an Owner explains itself", func(t *testing.T) {
		if a := explain("user/olivia"); a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-LIM-035 an Owner explains a user its project's usage shows", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, "GET", e.filePath, e.reader, nil); a.Status != 200 {
			t.Fatalf("the reader's download: %d", a.Status)
		}
		e.awaitRows(t, "the reader's download", `SELECT count(*) FROM usage_bucket WHERE subject_ref = $1`, e.readerPrincipl)
		if a := explain("user/reader"); a.Status != 200 || a.JSON(t)["administrator"] != false {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	detail := func(subject string) testenv.Answer {
		return e.st.Do(e.r, "GET", "/api/v1/projects/"+testenv.DefaultProject+"/usage/subjects/"+subject, owner, nil)
	}
	t.Run("R-LIM-034 an Owner opens a subject of the last 30 days, its explanation follows the last 24 hours", func(t *testing.T) {
		if a := detail("user/reader"); a.Status != 200 {
			t.Errorf("the detail of a user of today: %d %s", a.Status, a.Body)
		}
		if a := detail("user/vera"); a.Status != 200 {
			t.Errorf("the detail of a user of three days ago: %d %s", a.Status, a.Body)
		}
		if a := explain("user/vera"); a.Status != 404 {
			t.Errorf("the explanation of a user of three days ago: %d %s", a.Status, a.Body)
		}
		unseen, unknown := detail("user/ines"), detail("user/nobody-has-this-name")
		if unseen.Status != 404 || unknown.Status != 404 || unseen.JSON(t)["detail"] != unknown.JSON(t)["detail"] {
			t.Errorf("a user the project never saw: %d %s, an unknown name: %d %s", unseen.Status, unseen.Body, unknown.Status, unknown.Body)
		}
	})
	t.Run("R-LIM-035 an Owner reads the path of a CI project only where its project saw it", func(t *testing.T) {
		if a := explain("ci/gitlab-main:11"); a.Status != 200 || !strings.Contains(string(a.Body), "acme/web") {
			t.Errorf("a CI project the project saw: %d %s", a.Status, a.Body)
		}
		if a := explain("ci/gitlab-main:12"); a.Status != 404 || strings.Contains(string(a.Body), "secret-service") {
			t.Errorf("a CI project the project never saw: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-LIM-031 an Owner's profiles name no use and no author", func(t *testing.T) {
		e := e.at(t)
		for name, c := range map[string]struct {
			token string
			hides bool
		}{"an Owner": {owner, true}, "an administrator": {e.admin, false}} {
			a := e.st.Do(e.r, "GET", "/api/v1/limits/profiles", c.token, nil)
			items, _ := a.JSON(t)["items"].([]any)
			if a.Status != 200 || len(items) == 0 {
				t.Fatalf("%s: %d %s", name, a.Status, a.Body)
			}
			p, _ := items[0].(map[string]any)
			if used, has := p["usedBy"]; !has || (used == nil) != c.hides {
				t.Errorf("%s reads usedBy = %v (present: %t)", name, used, has)
			}
		}
	})
}
