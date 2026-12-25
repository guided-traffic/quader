//go:build integration

package limits

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_LIM_029_R_LIM_014_WhoSeesWhichUsageAndTheSumOfASubject: a reader downloads one file of the project's repository at the
// instance's budget and again under a rule of its own at the repository. The sum of its two budget keys is its row, and the detail
// lists each key (R-LIM-014); its project's Owner reads the project's usage with the reader's name and not the instance's, a member
// that is no Owner and the reader itself read their own usage only, and a technical token reads none through its own credential
// (R-LIM-029). A block marks its row in the project only at a place its usage there was counted at (R-LIM-034). One replica, three
// downloads of 64 KiB.
func TestR_LIM_029_R_LIM_014_WhoSeesWhichUsageAndTheSumOfASubject(t *testing.T) {
	var owner, developer, technical string
	e := newEnvWith(t, envOptions{valkey: true, seed: func(st *testenv.Stack) {
		o, d, bot := st.User("olivia"), st.User("dev"), st.ServiceAccount("deployer")
		st.Member(testenv.DefaultProject, o, "owner")
		st.Member(testenv.DefaultProject, d, "developer")
		// An Owner administers its project through a session or a token with admin true (R-AUTHZ-026).
		owner = st.Token(o, scope.Scope{Inherit: true, Admin: true})
		developer = st.Token(d, scope.Scope{Inherit: true, Admin: true})
		technical = st.Token(bot, scope.Scope{Inherit: true})
		st.Repository("other/files", "local", "generic", `{}`)
	}})
	cached := `SELECT COALESCE(sum(cached_bytes), 0) FROM usage_bucket WHERE granularity = '5m' AND subject_kind = 'user' AND subject_ref = $1`
	places := `SELECT count(DISTINCT place) FROM usage_bucket WHERE granularity = '5m' AND subject_kind = 'user' AND subject_ref = $1`
	for range 2 {
		if a := e.st.Do(e.r, "GET", e.filePath, e.reader, nil); a.Status != 200 {
			t.Fatalf("the download at the instance's budget: %d", a.Status)
		}
	}
	e.awaitRows(t, "the reader's downloads at the instance", `SELECT count(*) FROM usage_bucket WHERE subject_ref = $1 AND place = 'instance'
		AND cached_bytes >= $2`, e.readerPrincipl, 2*fileSize)
	e.rule(t, rFiles, map[string]any{"kind": "user", "user": "reader"}, map[string]any{})
	if a := e.st.Do(e.r, "GET", e.filePath, e.reader, nil); a.Status != 200 {
		t.Fatalf("the download under the repository's rule: %d", a.Status)
	}
	testenv.WaitFor(t, "the reader's rows at two places", 10*time.Second, func() bool {
		return e.st.Number(places, e.readerPrincipl) == 2 && e.st.Number(cached, e.readerPrincipl) >= 3*fileSize
	})

	readerRow := func(t *testing.T, a testenv.Answer) map[string]any {
		t.Helper()
		if a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		items, _ := a.JSON(t)["items"].([]any)
		for _, it := range items {
			row, _ := it.(map[string]any)
			if sub, _ := row["subject"].(map[string]any); sub["name"] == "reader" {
				return row
			}
		}
		t.Fatalf("the reader is not listed: %s", a.Body)
		return nil
	}
	t.Run("R-LIM-014 the row of a subject is the sum of its budget keys, the detail lists each", func(t *testing.T) {
		e := e.at(t)
		if row := readerRow(t, e.st.Do(e.r, "GET", "/api/v1/usage?kind=user", e.admin, nil)); row["cachedBytes"] != float64(3*fileSize) ||
			row["requests"] != float64(3) {
			t.Fatalf("the reader's row: %v, want 3 requests and %d bytes", row, 3*fileSize)
		}
		a := e.st.Do(e.r, "GET", "/api/v1/usage/subjects/user/reader", e.admin, nil)
		if a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		budgets, _ := a.JSON(t)["budgets"].([]any)
		var kinds []any
		for _, b := range budgets {
			place, _ := b.(map[string]any)["place"].(map[string]any)
			kinds = append(kinds, place["kind"])
		}
		if len(kinds) != 2 || kinds[0] != "instance" || kinds[1] != "repository" {
			t.Fatalf("the budget keys of the detail: %v, want the instance and the repository", kinds)
		}
	})
	t.Run("R-LIM-029 an Owner reads its project's usage with the names, and not the instance's", func(t *testing.T) {
		e := e.at(t)
		row := readerRow(t, e.st.Do(e.r, "GET", "/api/v1/projects/"+testenv.DefaultProject+"/usage?kind=user", owner, nil))
		if row["cachedBytes"] != float64(3*fileSize) {
			t.Fatalf("the reader's row in the project: %v", row)
		}
		if a := e.st.Do(e.r, "GET", "/api/v1/projects/"+testenv.DefaultProject+"/usage/subjects/user/reader", owner, nil); a.Status != 200 {
			t.Fatalf("the reader's detail in the project: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, "GET", "/api/v1/usage", owner, nil); a.Status != 403 {
			t.Fatalf("an Owner reads the instance's usage: %d", a.Status)
		}
	})
	t.Run("R-LIM-034 a block marks the row of a project's list only at a place of the usage it shows", func(t *testing.T) {
		e := e.at(t)
		block := func(project string) {
			e.st.Exec(`INSERT INTO limit_block (id, subject_kind, subject_ref, place, started_at, until, refused_count, refused_limit)
				SELECT gen_random_uuid(), 'user', $1, 'repository:' || r.id, now(), now() + interval '1 hour', 1, 1 FROM repositories r
				JOIN project p ON p.id = r.project_id WHERE p.key = $2 AND r.key = $3`, e.readerPrincipl, project, rFiles)
		}
		list := func() map[string]any {
			return readerRow(t, e.st.Do(e.r, "GET", "/api/v1/projects/"+testenv.DefaultProject+"/usage?kind=user", owner, nil))
		}
		block("other")
		if row := list(); row["state"] == "blocked" || row["blockedUntil"] != nil {
			t.Errorf("a block at another project's repository marks the row: %v", row)
		}
		if row := readerRow(t, e.st.Do(e.r, "GET", "/api/v1/usage?kind=user", e.admin, nil)); row["state"] != "blocked" {
			t.Errorf("the instance's list does not show the block: %v", row)
		}
		block(testenv.DefaultProject)
		if row := list(); row["state"] != "blocked" || row["blockedUntil"] == nil {
			t.Errorf("a block at the project's own repository does not mark the row: %v", row)
		}
	})
	t.Run("R-LIM-029 a member that is no Owner and a reader read their own usage only", func(t *testing.T) {
		e := e.at(t)
		for name, tok := range map[string]string{"the developer": developer, "the reader": e.reader} {
			if a := e.st.Do(e.r, "GET", "/api/v1/users/me/usage", tok, nil); a.Status != 200 {
				t.Errorf("%s's own usage: %d %s", name, a.Status, a.Body)
			}
			if a := e.st.Do(e.r, "GET", "/api/v1/projects/"+testenv.DefaultProject+"/usage", tok, nil); a.Status != 403 && a.Status != 404 {
				t.Errorf("%s reads the project's usage: %d", name, a.Status)
			}
			if a := e.st.Do(e.r, "GET", "/api/v1/usage", tok, nil); a.Status != 403 {
				t.Errorf("%s reads the instance's usage: %d", name, a.Status)
			}
		}
	})
	t.Run("R-LIM-029 a technical token reads no usage through its own credential", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, "GET", "/api/v1/users/me/usage", technical, nil); a.Status != 403 {
			t.Fatalf("a technical token's own usage: %d %s", a.Status, a.Body)
		}
	})
}
