//go:build integration

package debremote

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_DEB_019_TheRequestToJudgeDatesOutlivesItsJob: a remote stopped taking releases past their Valid-Until, and the job that was asked to
// judge the stored ones ended without having done so: on its last attempt, or replaced by the job without the request that waited behind it.
// The periodic task asks again, the release past its date loses its mark, and nothing is asked once a run has ended well, nor while the
// remote takes such releases. The end of each job is the queue's own statement. In process, releases of 6.5 KB, no wait for a retry.
func TestR_DEB_019_TheRequestToJudgeDatesOutlivesItsJob(t *testing.T) {
	e := newEnv(t)
	if err := e.stub.SetMode(debstub.Mode{ValidUntil: debstub.ValidUntilPassed}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	port, ok := e.r.App.FormatHost().FormatData(debformat.ID).(*debdata.Store)
	if !ok {
		t.Fatalf("the data port is %T", e.r.App.FormatHost().FormatData(debformat.ID))
	}
	db, err := postgres.Open(ctx, e.st.DatabaseConfig(), "debdates", meta.RoleWorker, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	in := func(t *testing.T, fn func(tx meta.Tx) error) {
		t.Helper()
		if err := db.InTx(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []struct {
		name, state string
		attempt     int
		behind      bool // a job without the request waits behind the one that fails
	}{
		{"its attempts are used up", jobs.StateFailed, 5, false},
		{"a job without the request replaces it", jobs.StateCancelled, 1, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			repo := e.fresh(true)
			id := e.repoID(repo)
			e.patch(repo, map[string]any{"deb": map[string]any{"acceptExpiredReleases": true}})
			eventually(t, 5*time.Second, "the release served", func() bool { return e.get(repo, suitePath+"InRelease").Status == http.StatusOK })
			asked := func(state string) int64 {
				return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = 'index:' || $1::bigint AND args @> '{"dates": true}'
					AND ($2 = '' OR state::text = $2)`, id, state)
			}
			refresh := func() {
				t.Helper()
				if err := (&debdata.RemoteJobs{Store: port, ByHashKeep: time.Hour}).Refresh(ctx, nil); err != nil {
					t.Fatal(err)
				}
			}

			// The run of the request, on a worker of its own, fails as the case says.
			job, worker := uuid.NewString(), uuid.NewString()
			e.st.Exec(`INSERT INTO job (id, kind, queue, args, state, attempt, max_attempts, dedup_key, dedup_mode, target_kind, target_key, locked_by, locked_until)
				VALUES ($1::uuid, $2, 'index', '{"dates": true}', 'running', $3, 5, 'index:' || $4::bigint, 'coalesce', 'repository', $4::bigint::text, $5::uuid,
				        now() + interval '1 hour')`, job, debdata.IndexJobKind, c.attempt, id, worker)
			if c.behind {
				in(t, func(tx meta.Tx) error { return port.EnqueueBuild(ctx, tx, id, 0) })
			}
			in(t, func(tx meta.Tx) error {
				ptx, _ := postgres.Unwrap(tx)
				ended, err := q.New(ptx).FailOrRetryJob(ctx, q.FailOrRetryJobParams{
					Error: `{"code":"job_failed"}`, ID: job, LockedBy: worker, Attempt: int32(c.attempt), //nolint:gosec // one or five
				})
				if err == nil && (len(ended) != 1 || ended[0].State != c.state) {
					t.Fatalf("the failed run ended %+v, want %s", ended, c.state)
				}
				return err
			})

			refresh()
			if n := asked(""); n != 1 {
				t.Errorf("%d jobs were asked to judge the dates while the remote takes passed ones, want the one that failed", n)
			}
			// The setting without the update's own request: the failed one is the request.
			e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{deb,acceptExpiredReleases}', 'false') WHERE id = $1`, id)
			refresh()
			eventually(t, 10*time.Second, "a run that judges the dates", func() bool { return asked(jobs.StateSucceeded) == 1 })
			if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND verified_by IS NOT NULL`, id); n != 0 {
				t.Errorf("%d releases past their date keep their mark", n)
			}
			refresh()
			if n := asked(""); n != 2 {
				t.Errorf("%d jobs were asked to judge the dates, want the one that failed and the one that did it", n)
			}
		})
	}
}
