//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_011_TheRowCountsOnlyItsAttempts: the PostgreSQL side of the end of a run (remote-curation.md R-CUR-011, the query
// RemoteDownloadSettle): a run that met the upstream's rate limit or waited for its turn leaves the row waiting without counting the
// attempt, and only the rate limit holds the repository's queue; a failure of the upstream counts. What the queue decides is the unit
// test TestR_CUR_011_ARunThatWaitedForItsTurnIsNoAttempt. Integration tier, milliseconds after the migration of the area's fresh
// database; data: four rows of four repositories.
func TestR_CUR_011_TheRowCountsOnlyItsAttempts(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-download-attempts", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(db.Close)
	store := queue.NewPGStore(db, nil)
	svc, err := queue.New(queue.Options{Store: store, Maintenance: store, Settings: func() queue.Settings {
		return queue.Settings{PerRepository: 1, MaxWaiting: 10, MaxAttempts: 5}
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key      string
		failure  remotecuration.Failure
		attempts int
		limited  bool
	}{
		{"attempts-limit", remotecuration.Failure{Class: remotecuration.ClassUpstreamRateLimited, Code: errs.CodeUpstreamRateLimited, RetryAfter: 60}, 1, true},
		{"attempts-pace", remotecuration.Failure{Class: remotecuration.ClassBound, Code: errs.CodeUpstreamPaced, RetryAfter: 60}, 1, false},
		{"attempts-client", remotecuration.Failure{Class: remotecuration.ClassInternal, Code: remotecuration.CodePreempted}, 1, false},
		{"attempts-upstream", remotecuration.Failure{Class: remotecuration.ClassUpstreamError, Code: errs.CodeUpstreamError}, 2, false},
	} {
		mustExec(t, admin, "INSERT INTO quader.repositories (key, format, class, project_id) VALUES ($1, 'npm', 'remote', (SELECT id FROM quader.project WHERE key = 'it'))", c.key)
		repo := scalar[int64](t, admin, "SELECT id FROM quader.repositories WHERE key = $1", c.key)
		id := scalar[string](t, admin, `INSERT INTO quader.remote_download (id, repo_id, name, version, origin, state, attempts, max_attempts, job_id, started_at)
			VALUES (gen_random_uuid(), $1, 'left-pad', '1.0.0', 'bulk', 'running', 2, 5, gen_random_uuid(), now()) RETURNING id::text`, repo)
		row, found, err := store.GetRow(context.Background(), id, repo)
		if err != nil || !found {
			t.Fatalf("%s: %v, %v", c.key, found, err)
		}
		if _, err := svc.Finish(context.Background(), row, row.JobID, "it/"+c.key, queue.Result{Failed: true, Failure: &c.failure}); err != nil {
			t.Fatalf("%s: %v", c.key, err)
		}
		got, _, err := store.GetRow(context.Background(), id, repo)
		if err != nil {
			t.Fatal(err)
		}
		if got.State != remotecuration.StateWaiting || got.Attempts != c.attempts || got.NotBefore == nil || !got.NotBefore.After(time.Now()) ||
			got.Failure == nil || got.Failure.Retry == nil || got.Failure.Retry.At == nil {
			t.Errorf("%s: %+v, want waiting with %d attempts", c.key, got, c.attempts)
		}
		if _, limited, err := store.Limit(context.Background(), repo); err != nil || limited != c.limited {
			t.Errorf("%s: the repository's queue is held: %v, %v; want %v", c.key, limited, err, c.limited)
		}
	}
}
