//go:build integration

package backup

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited: the restore's fix-ups leave every Debian, RPM and Alpine repository
// with one waiting build of its index, a full one that is due at once, also where the backup held a build of the changed units alone: one
// that waited out its delay, one that was running, or one behind a running one. A waiting reindex stays the reindex it is. The fix-ups run
// on the rows of a restored database, without a backup. One database, 21 repository rows and 15 job rows.
func TestR_BAK_022_ARestoreBuildsEveryIndexInFullWhateverBuildWaited(t *testing.T) {
	e := newJEnv(t)
	backups := []struct {
		name          string
		jobs          []string // the state and the arguments of each job the backup held
		wantArguments string
	}{
		{"none", nil, `{"full": true}`},
		{"waited", []string{"queued", `{}`}, `{"full": true}`},
		{"ran", []string{"running", `{}`}, `{"full": true}`},
		{"ran-and-waited", []string{"running", `{"full": true}`, "queued", `{}`}, `{"full": true}`},
		{"reindex", []string{"queued", `{"full": true, "reindex": true}`}, `{"full": true, "reindex": true}`},
	}
	keys := map[string]string{} // the repository's key, with the arguments wanted
	add := func(key, class, format string, jobs []string, want string) {
		e.stack.Repository(key, class, format, "{}")
		keys[key] = want
		for i := 0; i < len(jobs); i += 2 {
			e.stack.Exec(`INSERT INTO job (id, kind, queue, state, args, run_at, dedup_key, dedup_mode, locked_by, locked_until, target_kind, target_key)
				SELECT gen_random_uuid(), format || '-index', 'index', $2::job_state, $3::text::jsonb, now() + interval '1 hour', 'index:' || id, 'coalesce',
				       CASE WHEN $2 = 'running' THEN gen_random_uuid() END, CASE WHEN $2 = 'running' THEN now() END, 'repository', id::text
				  FROM repositories WHERE key = $1`, key, jobs[i], jobs[i+1])
		}
	}
	for _, format := range []string{"deb", "rpm", "apk"} {
		for _, b := range backups {
			add(format+"-"+b.name, "local", format, b.jobs, b.wantArguments)
		}
		if format != "apk" { // a virtual Alpine repository keeps no index
			for _, b := range backups[:3] {
				add(format+"-virtual-"+b.name, "virtual", format, b.jobs, b.wantArguments)
			}
		}
	}
	if err := e.db.InTx(context.Background(), func(tx meta.Tx) error {
		for _, f := range fixup.Fixups() {
			if f.Order != fixup.OrderJobs && f.Order != fixup.OrderFormats && f.Order != fixup.OrderIndexHolds {
				continue
			}
			if err := f.Apply(context.Background(), tx, fixup.Env{Now: time.Now()}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for key, want := range keys {
		got := e.stack.Text(`SELECT COALESCE(string_agg(j.state || ' ' || j.args::text || CASE WHEN j.run_at > now() THEN ' later' ELSE '' END, ', '), 'none')
			FROM repositories r JOIN job j ON j.dedup_key = 'index:' || r.id AND j.state IN ('queued', 'running', 'cancelling') WHERE r.key = $1`, key)
		if got != "queued "+want {
			t.Errorf("the builds of %s after the restore: %s, want one: queued %s", key, got, want)
		}
	}
}
