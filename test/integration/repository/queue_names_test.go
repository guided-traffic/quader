//go:build integration

package repository

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// queueEntries names what a page of the queue answered: a row by its name and version, a bulk and a sync by its subject.
func queueEntries(t *testing.T, a testenv.Answer) string {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	items, _ := a.JSON(t)["items"].([]any)
	out := make([]string, len(items))
	for i, it := range items {
		m := it.(map[string]any)
		if s, ok := m["subject"].(string); ok {
			out[i] = s
			continue
		}
		out[i] = strings.TrimSpace(m["name"].(string) + " " + m["version"].(string))
	}
	return strings.Join(out, ", ")
}

// TestR_CUR_005_APartialReadersQueueHoldsItsNamesAlone: the statements of the queue's lists, narrowed to the names a caller reads
// (R-CUR-005, R-CUR-012, Q-CUR-343): of three queued names a token that reads one gets that one's rows over two pages with counts of its
// own, its bulk and its sync, the read of the index, and the sub-section its owner manages or started; the other names' rows and lookups
// answer 404, and a retry of every failed row leaves them as they are. The upstream is never asked and nothing is stored. One replica,
// thirteen rows, about 2 s, nearly all of it the replica's start.
func TestR_CUR_005_APartialReadersQueueHoldsItsNamesAlone(t *testing.T) {
	e := newRulesEnv(t)
	tokenOf := func(name, role string, actions ...string) (testenv.Person, string) {
		p := e.st.User(name)
		e.st.Member("web", p, role)
		return p, e.st.Token(p, scope.Scope{Repositories: []scope.Grant{{
			Repositories: []string{rulesRemote}, Packages: scope.Patterns{Include: []string{"left-pad"}}, Actions: actions,
		}}})
	}
	pia, piaToken := tokenOf("pia", "reader", "read")
	_, leadToken := tokenOf("lead", "maintainer", "read", "manage")
	// The rows failed, so that no dispatch touches them; the newest comes first in the list.
	const seed = `INSERT INTO remote_download (id, repo_id, name, version, probe, origin, state, max_attempts, created_at, finished_at, failure)
		SELECT gen_random_uuid(), r.id, v.name, v.version, v.probe::jsonb, 'person', 'failed', 5, now() - v.age, now(), '{"class":"network","step":"connect"}'
		  FROM repositories r, (VALUES ('left-pad', '1.0.0', NULL, interval '5 min'), ('left-pad', '2.0.0', NULL, interval '4 min'),
		       ('secret-lib', '1.0.0', NULL, interval '3 min'), ('other-lib', '1.0.0', NULL, interval '2 min'),
		       ('stable/main', '', '{"files":[],"index":true}', interval '1 min')) AS v (name, version, probe, age)
		 WHERE r.key = 'npm-remote'`
	e.st.Exec(seed)
	for _, x := range []struct{ level, subject, by string }{
		{"package", "left-pad", ""}, {"package", "secret-lib", pia.ID}, {"section", "@mine", pia.ID}, {"section", "@others", ""},
	} {
		e.st.Exec(`INSERT INTO remote_download_bulks (id, repo_id, level, subject, max_versions, max_bytes, include_prereleases, state, started_by, finished_at)
			SELECT gen_random_uuid(), id, $1, $2, 10, 1000, false, 'done', NULLIF($3, '')::uuid, now() FROM repositories WHERE key = 'npm-remote'`, x.level, x.subject, x.by)
		e.st.Exec(`INSERT INTO remote_download_syncs (id, repo_id, level, subject, max_versions, max_bytes, include_prereleases, paused, next_run_at, created_by)
			SELECT gen_random_uuid(), id, $1, $2, 10, 1000, false, true, now(), NULLIF($3, '')::uuid FROM repositories WHERE key = 'npm-remote'`, x.level, x.subject, x.by)
	}
	r := e.st.Start(t, testenv.ReplicaOptions{Name: "web1", Role: "web", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=false"}})
	base := testenv.ManagementURL("web", "npm-remote")
	get := func(token, path string) testenv.Answer { return e.st.Do(r, http.MethodGet, base+path, token, nil) }

	for _, tc := range []struct {
		name, token, rows, second, subjects string
		failed                              float64
	}{
		{"a reader of one name", piaToken, "stable/main, left-pad 2.0.0", "left-pad 1.0.0", "@mine, left-pad", 3},
		{"a manager whose token reads one name", leadToken, "stable/main, left-pad 2.0.0", "left-pad 1.0.0", "@others, @mine, left-pad", 3},
		{"a reader of the whole repository", e.tok["reader"], "stable/main, other-lib 1.0.0", "secret-lib 1.0.0, left-pad 2.0.0", "@others, @mine, secret-lib, left-pad", 5},
	} {
		t.Run("R-CUR-012 "+tc.name, func(t *testing.T) {
			a := get(tc.token, "/downloads?limit=2")
			page := a.JSON(t)
			if got := queueEntries(t, a); got != tc.rows || page["counts"].(map[string]any)["failed"] != tc.failed {
				t.Errorf("the first page: %q, counts %v; want %q, %v failed", got, page["counts"], tc.rows, tc.failed)
			}
			next, _ := page["nextCursor"].(string)
			if got := queueEntries(t, get(tc.token, "/downloads?limit=2&cursor="+url.QueryEscape(next))); next == "" || got != tc.second {
				t.Errorf("the second page: %q, want %q", got, tc.second)
			}
			if got := queueEntries(t, get(tc.token, "/download-bulks")); got != tc.subjects {
				t.Errorf("the bulks: %q, want %q", got, tc.subjects)
			}
			if got := queueEntries(t, get(tc.token, "/download-syncs")); got != tc.subjects {
				t.Errorf("the syncs: %q, want %q", got, tc.subjects)
			}
			if q := get(tc.token, "/upstream").JSON(t)["queue"].(map[string]any); q["failed"] != tc.failed {
				t.Errorf("the catalogue page's counts: %v, want %v failed", q, tc.failed)
			}
		})
	}
	id := func(name string) string {
		return e.st.Text(`SELECT id::text FROM remote_download WHERE name = $1 LIMIT 1`, name)
	}
	for name, want := range map[string]int{"left-pad": http.StatusOK, "stable/main": http.StatusOK, "secret-lib": http.StatusNotFound} {
		if a := get(piaToken, "/downloads/"+id(name)); a.Status != want {
			t.Errorf("R-CUR-012 the row of %s: %d %s, want %d", name, a.Status, a.Body, want)
		}
	}
	if a := get(piaToken, "/upstream/package?name=secret-lib"); a.Status != http.StatusNotFound || a.Code(t) != "catalogue_not_found" {
		t.Errorf("R-CUR-009 the lookup of a name the caller does not read: %d %s, want 404 catalogue_not_found", a.Status, a.Body)
	}
	a := e.st.Do(r, http.MethodPost, base+"/downloads/retry", leadToken, map[string]any{})
	if n := e.st.Number(`SELECT count(*) FROM remote_download WHERE name IN ('secret-lib', 'other-lib') AND state = 'failed'`); a.Status != http.StatusOK ||
		a.JSON(t)["retried"] != float64(3) || n != 2 {
		t.Errorf("R-CUR-012 the retry of every failed row: %d %s, %d of the names not read still failed; want 3 retried and 2 left", a.Status, a.Body, n)
	}
}
