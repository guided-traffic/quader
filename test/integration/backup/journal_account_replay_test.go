//go:build integration

package backup

import (
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_AUTHZ_039_TheReplaySwitchesAnAccountOffOnce: an account of a repository whose journaled actions are no part of the stored ones is
// switched off and reported `suspended` by the run that did so. A second run writes and announces nothing and says `already in effect` with a
// note and the journaled actions; once an administrator has switched the account on again, the next run switches it off again (R-HA-054).
// Integration, area backup, about a second, one account.
func TestR_AUTHZ_039_TheReplaySwitchesAnAccountOffOnce(t *testing.T) {
	tw := newTwin(t)
	db := tw.open(tw.src)
	db.exec("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'web', 'web')")
	db.exec("INSERT INTO repositories (key, class, format, config, project_id) SELECT 'npm-internal', 'local', 'npm', '{}'::jsonb, id FROM project WHERE key = 'web'")
	id := db.text("INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'service_account', 'web/npm-internal/release') RETURNING id::text")
	db.exec("INSERT INTO service_account (principal_id, project_id, repository_id) SELECT $1::uuid, project_id, id FROM repositories WHERE key = 'npm-internal'", id)
	db.exec("INSERT INTO service_account_repository_grant (service_account_id, actions) VALUES ($1::uuid, ARRAY['read','deploy'])", id)
	store := newMemStore()
	handWritten(t, store, "serviceaccount.updated",
		fmt.Appendf(nil, `{"principalId":%q,"actions":{"before":["annotate","read","deploy"],"after":["annotate","read"]}}`, id))

	epochs := func() string {
		return fmt.Sprint(db.epoch(cluster.AreaAuth), db.epoch(cluster.AreaAuthz), db.number("SELECT revision FROM principal WHERE id = $1::uuid", id))
	}
	replay := func(pass string, want journal.Outcome) journal.Result {
		t.Helper()
		sum, printed := db.replay(store, time.Now().Add(-time.Minute), db.changes)
		if len(sum.Results) != 1 || sum.Results[0].Outcome != want {
			t.Errorf("%s pass, want %s:\n%s", pass, want, printed)
		}
		if status := db.text("SELECT status FROM principal WHERE id = $1::uuid", id); status != "disabled" {
			t.Errorf("%s pass: the account is %s", pass, status)
		}
		return sum.Results[0]
	}
	first := replay("first", journal.Suspended)
	before := epochs()
	second := replay("second", journal.AlreadyInEffect)
	if first.Note != "" || second.Note != journal.NoteKeepsMore || len(first.Detail) == 0 || string(second.Detail) != string(first.Detail) {
		t.Errorf("first pass: note %q, detail %s; second pass: note %q, detail %s", first.Note, first.Detail, second.Note, second.Detail)
	}
	if after := epochs(); after != before {
		t.Errorf("the second pass moved the epochs of auth and authz or the account's revision from %s to %s", before, after)
	}
	db.exec("UPDATE principal SET status = 'active' WHERE id = $1::uuid", id)
	replay("third", journal.Suspended)
}
