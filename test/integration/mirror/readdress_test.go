//go:build integration

package mirror

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apiv1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_053_AnotherAddressClearsTheStateInTheUpdate (Q-REPO-131350): an update of remote.url through the wired service clears the pass,
// its hold, its names, the versions left out, the feed's place and the upstream's wait, and keeps the request, the last pass and the
// failures; names a pass is writing go too; a write with the hold of before touches nothing; the end of a pass claimed after the update
// with the repository of before clears the same. Another repository and an update of the description change nothing. Integration, area
// mirror, about 4 s with its installation: two state rows and a few names.
func TestR_REPO_053_AnotherAddressClearsTheStateInTheUpdate(t *testing.T) {
	e := newEnv(t, newWorld(1), "mirror", nil, nil)
	e.st.Repository("other-mirror", "remote", "npm", remoteDoc("mirror", nil, nil))
	other := e.st.Number(`SELECT id FROM repositories WHERE key = 'other-mirror'`)
	svc := e.start("web", "web").App.RepositoryService()
	ctx := context.Background()
	hold := mirror.Fence{RepoID: e.repoN, JobID: uuid.NewString(), Holder: uuid.NewString()}
	seed := func(id int64) {
		e.st.Exec(`DELETE FROM mirror_state WHERE repo_id = $1`, id)
		e.st.Exec(`INSERT INTO mirror_state (repo_id, next_pass_at, pass_requested_at, pass_requested_full, pass_started_at, pass_kind, pass_method,
		        pass_job_id, pass_holder, pass_cursor, pass_names, rate_limited_until, bound_reached, bound_reached_at,
		        feed_cursor, feed_method, patterns_fingerprint, last_full_pass_at, last_pass, last_complete_pass_at, consecutive_failures)
		    VALUES ($1, now() + interval '1 hour', now(), true, now(), 'incremental', 'feed', $2, $3, '{"i":1}', 7, now() + interval '1 hour',
		        'bytes', now(), '{"seq":9}', 'feed', '\x01', now(), '{"outcome":"complete"}', now(), 2)`, id, hold.JobID, hold.Holder)
		e.st.Exec(`INSERT INTO mirror_pending (repo_id, name) SELECT $1, unnest(ARRAY['a', 'b', 'c']) ON CONFLICT DO NOTHING`, id)
		e.st.Exec(`INSERT INTO mirror_skipped (repo_id, name, version, reason, detail, skipped_at) VALUES ($1, 'a', '1.0.0', 'not_accepted', 'no', now())
		    ON CONFLICT DO NOTHING`, id)
		e.st.Exec(`INSERT INTO remote_download_limits (repo_id, since, until, waits, hinted, failure) VALUES ($1, now(), now() + interval '1 hour', 1, true, '{}')
		    ON CONFLICT DO NOTHING`, id)
	}
	rows := func(id int64) int64 {
		return e.st.Number(`SELECT (SELECT count(*) FROM mirror_pending WHERE repo_id = $1) + (SELECT count(*) FROM mirror_skipped WHERE repo_id = $1)
		    + (SELECT count(*) FROM remote_download_limits WHERE repo_id = $1)`, id)
	}
	state := func(id int64) mirror.State {
		t.Helper()
		st, ok, err := e.store.State(ctx, id)
		if err != nil || !ok {
			t.Fatalf("the state: %v, %v", ok, err)
		}
		return st
	}
	patch := func(doc string) error {
		_, err := svc.Patch(ctx, repository.Caller{Actor: audit.Actor{Kind: "user", ID: "0198a000-0000-7000-8000-000000000001", Name: "alice"}},
			testenvName(repoKey), repository.MatchAny(), apiv1.MergePatcher([]byte(doc)))
		return err
	}
	cleared := func(what string) {
		t.Helper()
		st := state(e.repoN)
		if st.InProgress() || st.PassJobID != "" || st.PassHolder != "" || st.PassCursor != nil || st.PassNames != 0 || !st.RateLimitedUntil.IsZero() ||
			st.BoundReached != "" || len(st.FeedCursor) != 0 || st.FeedMethod != "" || len(st.PatternsFingerprint) != 0 || !st.LastFullPassAt.IsZero() {
			t.Errorf("%s leaves %+v", what, st)
		}
		if d := time.Since(st.NextPassAt); d < -time.Second || d > time.Minute {
			t.Errorf("%s: the next pass is due at %v", what, st.NextPassAt)
		}
		if n := rows(e.repoN); n != 0 {
			t.Errorf("%s leaves %d rows of names, versions and waits", what, n)
		}
	}
	seed(e.repoN)
	seed(other)
	untouched := state(other)

	if err := patch(`{"description":"another text"}`); err != nil {
		t.Fatal(err)
	}
	if st := state(e.repoN); st.PassJobID != hold.JobID || len(st.FeedCursor) == 0 || rows(e.repoN) != 5 {
		t.Errorf("an update of the description cleared the state: %+v", st)
	}

	// A pass that writes names holds the row the update waits for; the names it commits go with the others.
	wrote, commit := make(chan struct{}), make(chan struct{})
	writer, saved := make(chan error, 1), make(chan error, 1)
	go func() {
		writer <- e.db.InPgxTx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `SELECT 1 FROM mirror_state WHERE repo_id = $1 FOR UPDATE`, e.repoN)
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO mirror_pending (repo_id, name) VALUES ($1, 'late')`, e.repoN)
			}
			close(wrote)
			<-commit
			return err
		})
	}()
	<-wrote
	go func() { saved <- patch(`{"remote":{"url":"https://registry.example.net/"}}`) }()
	testenv.WaitFor(t, "the update to wait for the writer", 10*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
	})
	close(commit)
	if err := errors.Join(<-writer, <-saved); err != nil {
		t.Fatal(err)
	}
	cleared("the update of the address")
	if st := state(e.repoN); st.PassRequestedAt.IsZero() || !st.PassRequestedFull || st.ConsecutiveFailures != 2 {
		t.Errorf("the update drops the request or the failures: %+v", st)
	}
	if n := e.st.Number(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND last_pass->>'outcome' = 'complete' AND last_complete_pass_at IS NOT NULL`, e.repoN); n != 1 {
		t.Error("the update drops the last pass")
	}
	if st := state(other); st.PassJobID != untouched.PassJobID || len(st.FeedCursor) == 0 || rows(other) != 5 {
		t.Errorf("the update of one repository cleared another: %+v", st)
	}

	if _, err := e.store.AddNames(ctx, hold, mirror.Names{Names: []string{"d"}}); !errors.Is(err, mirror.ErrFenceLost) || rows(e.repoN) != 0 {
		t.Errorf("a write with the hold of before: %v, %d rows", err, rows(e.repoN))
	}

	// The end of a pass that claimed the row after the update with the repository of before.
	now := time.Now()
	if ok, err := e.store.Claim(ctx, mirror.Claim{Fence: hold, KindIfNew: discover.PassIncremental, Now: now}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if v := e.st.Number(`SELECT config_version FROM repositories WHERE id = $1`, e.repoN); state(e.repoN).RepoVersion != v {
		t.Errorf("the state names version %d of the repository, stored is %d", state(e.repoN).RepoVersion, v)
	}
	if _, err := e.store.AddNames(ctx, hold, mirror.Names{Names: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.store.RecordRateLimit(ctx, hold, now, time.Hour, 429, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.EndPass(ctx, hold, mirror.End{
		Outcome: mirror.OutcomeStopped, LastPass: []byte(`{"outcome":"stopped"}`), Now: now, NextPassAt: now, ClearPending: true, ClearBound: true, Forget: true,
	}); err != nil {
		t.Fatal(err)
	}
	cleared("the end of a pass at another address")
}
