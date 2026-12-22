//go:build integration

package backup

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited: the fix-ups of `quader backup restore` and of `quader admin
// post-restore` leave every Debian, RPM and Alpine repository with one waiting build of its index, a full one that is due at once, also
// where the restored database held a build of the changed units alone: one that waited out its delay, one that was running, or one behind
// a running one. A waiting reindex stays the reindex it is. Both run on the rows of a restored database, without a restore. A repeated
// post-restore for the same moment queues nothing again, and its restored_from names the incarnation before it, which the adoption of the
// backup target asks for (R-BAK-002). One database, 21 repository rows and 15 job rows per command.
func TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	backups := []struct {
		name          string
		jobs          []string // the state and the arguments of each job the restored database held
		wantArguments string
	}{
		{"none", nil, `{"full": true}`},
		{"waited", []string{"queued", `{}`}, `{"full": true}`},
		{"ran", []string{"running", `{}`}, `{"full": true}`},
		{"ran-and-waited", []string{"running", `{"full": true}`, "queued", `{}`}, `{"full": true}`},
		{"reindex", []string{"queued", `{"full": true, "reindex": true}`}, `{"full": true, "reindex": true}`},
	}
	jobs, wants := map[string][]string{}, map[string]string{} // by the repository's key
	add := func(key, class, format string, held []string, want string) {
		e.stack.Repository(key, class, format, "{}")
		jobs[key], wants[key] = held, want
	}
	for _, repo := range []string{"deb", "rpm", "apk"} {
		for _, b := range backups {
			add(repo+"-"+b.name, "local", repo, b.jobs, b.wantArguments)
		}
		if repo != "apk" { // a virtual Alpine repository keeps no index
			for _, b := range backups[:3] {
				add(repo+"-virtual-"+b.name, "virtual", repo, b.jobs, b.wantArguments)
			}
		}
	}
	restoredTo := time.Now().Add(-time.Minute)
	postRestore := func(t *testing.T) string {
		t.Helper()
		rep, err := e.postRestorer(nil, nil).PostRestore(ctx, backup.PostRestoreOptions{RestoredTo: restoredTo, SkipJournal: true})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(rep.Steps, "\n")
	}
	restore := func(t *testing.T) {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error {
			for _, f := range fixup.Fixups() {
				if f.Order != fixup.OrderJobs && f.Order != fixup.OrderFormats && f.Order != fixup.OrderIndexHolds {
					continue
				}
				if err := f.Apply(ctx, tx, fixup.Env{Now: time.Now()}); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		command string
		run     func(t *testing.T)
	}{
		{"backup restore", restore},
		{"admin post-restore", func(t *testing.T) { postRestore(t) }},
	} {
		t.Run(c.command, func(t *testing.T) {
			e := e.at(t)
			e.stack.Exec(`DELETE FROM job`)
			for key, held := range jobs {
				for i := 0; i < len(held); i += 2 {
					e.stack.Exec(`INSERT INTO job (id, kind, queue, state, args, run_at, dedup_key, dedup_mode, locked_by, locked_until, target_kind, target_key)
						SELECT gen_random_uuid(), format || '-index', 'index', $2::job_state, $3::text::jsonb, now() + interval '1 hour', 'index:' || id, 'coalesce',
						       CASE WHEN $2 = 'running' THEN gen_random_uuid() END, CASE WHEN $2 = 'running' THEN now() END, 'repository', id::text
						  FROM repositories WHERE key = $1`, key, held[i], held[i+1])
				}
			}
			before := e.count(`SELECT value #>> '{}' FROM system_state WHERE key = 'incarnation'`)
			c.run(t)
			for key, want := range wants {
				got := e.stack.Text(`SELECT COALESCE(string_agg(j.state || ' ' || j.args::text || CASE WHEN j.run_at > now() THEN ' later' ELSE '' END, ', '), 'none')
					FROM repositories r JOIN job j ON j.dedup_key = 'index:' || r.id AND j.state IN ('queued', 'running', 'cancelling') WHERE r.key = $1`, key)
				if got != "queued "+want {
					t.Errorf("the builds of %s after the restore: %s, want one: queued %s", key, got, want)
				}
			}
			if c.command != "admin post-restore" {
				return
			}
			facts, err := backup.NewPGFacts(e.db, "quader").SystemFacts(ctx)
			if err != nil {
				t.Fatal(err)
			}
			target := format.NewMarker(facts.InstallationID, before, restoredTo) // written by a backup before the restore
			if from := facts.RestoredFrom; from == nil || facts.Incarnation == before || !target.CanAdopt(from.InstallationID, from.Incarnation) ||
				from.BackupID != "" || !from.SnapshotAt.Equal(restoredTo) {
				t.Errorf("restored_from = %+v, want the incarnation %s, no backup and %s", from, before, restoredTo)
			}
			// The builds have run; a repeat for the same moment finds nothing to do.
			e.stack.Exec(`DELETE FROM job`)
			if out := postRestore(t); !strings.Contains(out, "nothing changed") {
				t.Errorf("a repeated post-restore says:\n%s", out)
			}
			if n := e.count(`SELECT count(*)::text FROM job`); n != "0" {
				t.Errorf("a repeated post-restore queued %s jobs, want none", n)
			}
		})
	}
}
