//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// stepHeld is a first publish held in its pre-commit step after the repository's own steps ran, so it holds every lock they take; the
// cleanup lets it commit when a failure leaves it open.
func (r *replica) stepHeld(t *testing.T, repoKey, name string) (h *heldPublish, commit func()) {
	t.Helper()
	release, committing := make(chan struct{}), make(chan struct{})
	var once sync.Once
	commit = func() { once.Do(func() { close(committing) }) }
	t.Cleanup(func() { commit(); <-h.done })
	h = r.holdPublish(repoKey, name, release, committing)
	<-h.bodyDone
	close(release)
	<-h.committed
	return h, commit
}

// publishedWithin runs a first publish of the name into the repository to its commit and reports whether it committed within d; it waits for
// its end either way, so a held publish that blocks it is released by the caller first.
func (r *replica) publishedWithin(repoKey, name string, d time.Duration) (ok bool, wait func() error) {
	open := make(chan struct{})
	close(open)
	h := r.holdPublish(repoKey, name, open, nil)
	select {
	case <-h.done:
		return h.err == nil, func() error { return h.err }
	case <-time.After(d):
		return false, func() error { <-h.done; return h.err }
	}
}

// lockWaits counts the sessions of the database that wait for a lock.
func (e *env) lockWaits() int64 {
	return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`)
}

// TestR_REPO_048_AChangeHoldsBackOnlyTheFirstPublishesItChanges holds the repository locks of Q-REPO-624: a save of a virtual
// repository and an auto claim into a member of one take the locks of the virtual repositories they change exclusively and the step of
// a first publish shares the locks of its repository and of the virtual repositories above it, so the two wait for the first publishes
// below what they change and for no other, and a change of a nested virtual repository still waits for a first publish into a member
// of the virtual repository above it. Integration tier, about 2 s, a few rows.
func TestR_REPO_048_AChangeHoldsBackOnlyTheFirstPublishesItChanges(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("repository-locks", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	ctx := context.Background()
	a.mustCreate("lk-remote", "remote", "pkgfmt", "")
	a.mustCreate("lk-remote-2", "remote", "pkgfmt", "")

	t.Run("R-REPO-048 a save of a virtual repository that waits for a first publish into its member holds back no first publish into a repository outside it", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("lk-in", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("lk-out", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("lk-v", "virtual", "pkgfmt", `"virtual":{"members":["lk-in"]}`)
		held, commit := a.stepHeld(t, "lk-in", "lk-in-pkg")
		save := make(chan error, 1)
		go func() {
			_, err := a.svc.Patch(ctx, caller, qr("lk-v"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["lk-in","lk-remote"]}}`))
			save <- err
		}()
		waitFor(t, "the save waiting for the publish's commit", 10*time.Second, func() bool { return e.lockWaits() > 0 })
		ok, wait := a.publishedWithin("lk-out", "lk-out-pkg", 3*time.Second)
		commit()
		if err := wait(); err != nil {
			t.Fatalf("the first publish into the repository outside the virtual repository: %v", err)
		}
		if !ok {
			t.Fatal("the first publish into a repository outside the virtual repository waited for the save, which waited for a first publish into a member")
		}
		<-held.done
		if held.err != nil {
			t.Fatalf("the held publish: %v", held.err)
		}
		if err := <-save; err == nil {
			t.Fatal("the save committed beside the published name of its new remote member without asking")
		}
	})

	t.Run("R-REPO-023 an auto claim into a member of a virtual repository holds back no first publish into a member of another virtual repository", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("lk-one", "local", "pkgfmt", "")
		a.mustCreate("lk-two", "local", "pkgfmt", "")
		a.mustCreate("lk-one-v", "virtual", "pkgfmt", `"virtual":{"members":["lk-one"]}`)
		a.mustCreate("lk-two-v", "virtual", "pkgfmt", `"virtual":{"members":["lk-two"]}`)
		held, commit := a.stepHeld(t, "lk-one", "lk-claimed")
		ok, wait := a.publishedWithin("lk-two", "lk-other", 3*time.Second)
		commit()
		if err := wait(); err != nil {
			t.Fatalf("the first publish into the member of the other virtual repository: %v", err)
		}
		if !ok {
			t.Fatal("the first publish into a member of another virtual repository waited for an auto claim into a member")
		}
		<-held.done
		if held.err != nil {
			t.Fatalf("the held publish: %v", held.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern IN ('lk-claimed', 'lk-other')`); n != 2 {
			t.Fatalf("%d claims: want one per publish", n)
		}
	})

	t.Run("R-REPO-048 a membership change of a nested virtual repository that meets a first publish into a member of the virtual repository above it waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("lk-top-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("lk-nest-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("lk-nested", "virtual", "pkgfmt", `"virtual":{"members":["lk-nest-local"]}`)
		a.mustCreate("lk-top", "virtual", "pkgfmt", `"virtual":{"members":["lk-top-local","lk-nested"]}`)
		held, commit := a.stepHeld(t, "lk-top-local", "lk-nest-pkg")
		change := make(chan error, 1)
		go func() {
			_, err := a.svc.Patch(ctx, caller, qr("lk-nested"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["lk-nest-local","lk-remote-2"]}}`))
			change <- err
		}()
		waitFor(t, "the change of the nested virtual repository waiting for the publish's commit", 10*time.Second, func() bool {
			return e.lockWaits() > 0
		})
		commit()
		<-held.done
		if held.err != nil {
			t.Fatalf("the publish: %v", held.err)
		}
		err := <-change
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeShadowingUnconfirmed {
			t.Fatalf("the change answered %v: want 409 shadowing_unconfirmed for the name the publish committed", err)
		}
	})
}

// TestR_REPO_013_ADeleteWaitsForTheFirstPublishesBelowWhatItChanges: the delete of a virtual repository, and the delete with detach of
// a repository that a virtual repository lists, take the locks of the saves they stand for (Q-REPO-624): each waits for a first publish
// held in its pre-commit step into a member of the virtual repository it changes and commits after it, as a save of that virtual
// repository does. Integration tier, about 2 s, a few rows.
func TestR_REPO_013_ADeleteWaitsForTheFirstPublishesBelowWhatItChanges(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("delete-locks", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	ctx := context.Background()
	// deleteBeside deletes key while the held publish is in its pre-commit step: the delete must wait for a lock until the publish
	// commits, and end after it.
	deleteBeside := func(t *testing.T, held *heldPublish, commit func(), key string, detach bool) {
		t.Helper()
		done := make(chan error, 1)
		go func() {
			_, err := a.svc.Delete(ctx, caller, qr(key), detach)
			done <- err
		}()
		waitFor(t, "the delete waiting for the publish's commit", 10*time.Second, func() bool {
			select {
			case err := <-done:
				commit()
				t.Fatalf("the delete of %s ended (%v) while a first publish below it was in its pre-commit step", key, err)
			default:
			}
			return e.lockWaits() > 0
		})
		commit()
		<-held.done
		if held.err != nil {
			t.Fatalf("the held publish: %v", held.err)
		}
		if err := <-done; err != nil {
			t.Fatalf("the delete of %s: %v", key, err)
		}
	}

	t.Run("R-REPO-013 the delete of a virtual repository waits for a first publish into its member", func(t *testing.T) {
		a := a.at(t)
		a.mustCreate("dl-in", "local", "pkgfmt", "")
		a.mustCreate("dl-v", "virtual", "pkgfmt", `"virtual":{"members":["dl-in"]}`)
		held, commit := a.stepHeld(t, "dl-in", "dl-pkg")
		deleteBeside(t, held, commit, "dl-v", false)
	})

	t.Run("R-REPO-013 the delete with detach of a member waits for a first publish into another member of the virtual repository", func(t *testing.T) {
		a := a.at(t)
		a.mustCreate("dd-gone", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("dd-stays", "local", "pkgfmt", "")
		a.mustCreate("dd-v", "virtual", "pkgfmt", `"virtual":{"members":["dd-gone","dd-stays"]}`)
		held, commit := a.stepHeld(t, "dd-stays", "dd-pkg")
		deleteBeside(t, held, commit, "dd-gone", true)
	})
}

// writeOpen opens a transaction on a connection of its own that stores a package row in the repository and leaves it uncommitted, as a
// publish holds its repository's row until its commit. The function it returns commits it; the cleanup does when a failure left it open.
func (e *env) writeOpen(t *testing.T, repoKey string) (commit func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := admin(t, e.db).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	commit = func() {
		once.Do(func() {
			if err := tx.Commit(ctx); err != nil {
				t.Errorf("the open write: %v", err)
			}
		})
	}
	t.Cleanup(commit)
	if _, err := tx.Exec(ctx, `INSERT INTO quader.packages (repo_id, name, display_name) SELECT id, $2, $2 FROM quader.repositories WHERE key = $1`, repoKey, "open-"+testenv.RandHex(6)); err != nil {
		t.Fatal(err)
	}
	return commit
}

// TestR_REPO_011_AChangeThatCannotTakeItsRepositoryInTimeSaysSo: the save and the delete of a repository wait for the writes open in it
// (Q-ARCH-41250), and one that cannot take the repository within the request's statement bound answers 503 repository_busy with
// Retry-After, never database_timeout, and stores nothing. The bound is 500 ms where the wait is to end; no pause decides an order.
// Integration tier, about 2 s, a few rows.
func TestR_REPO_011_AChangeThatCannotTakeItsRepositoryInTimeSaysSo(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("busy-repository", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	bounded := meta.WithStatementTimeout(context.Background(), 500*time.Millisecond)
	describe := func(ctx context.Context, key, text string) error {
		_, err := a.svc.Patch(ctx, caller, qr(key), repository.MatchAny(), mergePatch(`{"description":"`+text+`"}`))
		return err
	}
	stored := func(e *env, key, where string) int64 {
		return e.scalar(`SELECT count(*) FROM repositories WHERE key = $1 AND `+where, key)
	}
	wantBusy := func(t *testing.T, err error) {
		t.Helper()
		ee, ok := errs.As(err)
		if !ok || ee.Code != errs.CodeRepositoryBusy || ee.Status() != 503 || ee.RetryAfter <= 0 {
			t.Fatalf("answered %v: want 503 repository_busy with Retry-After", err)
		}
		if postgres.IsLockTimeout(err) {
			t.Fatal("the refusal reads as a lock timeout, which a request with an Idempotency-Key answers 409 idempotency_in_progress for")
		}
	}

	t.Run("R-REPO-011 a save waits for a write that is open in the repository and is stored once the write ends", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("busy-wait", "local", "pkgfmt", "")
		commit := e.writeOpen(t, "busy-wait")
		save := make(chan error, 1)
		go func() {
			save <- describe(meta.WithStatementTimeout(context.Background(), 5*time.Second), "busy-wait", "saved")
		}()
		waitFor(t, "the save waiting for the repository's row", 4*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_locks l JOIN pg_stat_activity s USING (pid) WHERE s.datname = current_database() AND NOT l.granted`) > 0
		})
		commit()
		if err := <-save; err != nil {
			t.Fatalf("the save after the write ended: %v", err)
		}
		if stored(e, "busy-wait", `config->>'description' = 'saved'`) != 1 {
			t.Fatal("the save answered without an error and the description is not stored")
		}
	})

	t.Run("R-REPO-011 a save whose repository stays held, by one write after another, answers repository_busy and stores nothing", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("busy-save", "local", "pkgfmt", "")
		first := e.writeOpen(t, "busy-save")
		e.writeOpen(t, "busy-save")
		save := make(chan error, 1)
		go func() { save <- describe(bounded, "busy-save", "lost") }()
		// The save waits for the open writes one after the other, each a wait of its own for the database: the bound is of them all.
		waitFor(t, "the save waiting for the first write", 4*time.Second, func() bool { return e.lockWaits() > 0 || len(save) > 0 })
		first()
		wantBusy(t, <-save)
		if stored(e, "busy-save", `config_version = 1 AND config->>'description' IS DISTINCT FROM 'lost'`) != 1 {
			t.Fatal("the refused save changed the repository")
		}
	})

	t.Run("R-REPO-013 a delete whose repository stays held answers repository_busy after one attempt and deletes nothing", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("busy-delete", "local", "pkgfmt", "")
		commit := e.writeOpen(t, "busy-delete")
		attempts := 0
		remove := func() error {
			return a.db.InTx(bounded, func(tx meta.Tx) error {
				attempts++
				_, err := a.svc.DeleteTx(bounded, tx, caller, qr("busy-delete"), false, nil)
				return err
			})
		}
		wantBusy(t, remove())
		if attempts != 1 || stored(e, "busy-delete", `lifecycle = 'active'`) != 1 {
			t.Fatalf("%d attempts: want one, and the repository active", attempts)
		}
		commit()
		if err := remove(); err != nil {
			t.Fatalf("the delete after the write ended: %v", err)
		}
	})

	t.Run("R-REPO-018 a save of a virtual repository that a first publish into its member holds back answers repository_busy", func(t *testing.T) {
		a := a.at(t)
		a.mustCreate("busy-member", "local", "pkgfmt", "")
		a.mustCreate("busy-virtual", "virtual", "pkgfmt", `"virtual":{"members":["busy-member"]}`)
		held, commit := a.stepHeld(t, "busy-member", "busy-pkg")
		wantBusy(t, describe(bounded, "busy-virtual", "lost"))
		commit()
		<-held.done
		if held.err != nil {
			t.Fatalf("the held publish: %v", held.err)
		}
	})
}

// TestR_ARCH_019_AWaitForAnotherChangeSaysWhatItWaitedFor: a change that cannot take a lock of Quader's own order within the request's
// statement bound (500 ms here) answers what it waited for, 503 with Retry-After, never database_timeout, stores nothing, and passes
// once the lock is free. Each lock is held by a second connection, so no pause decides an order. Integration tier, about 5 s, a few
// rows.
func TestR_ARCH_019_AWaitForAnotherChangeSaysWhatItWaitedFor(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("change-in-progress", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	bounded := meta.WithStatementTimeout(context.Background(), 500*time.Millisecond)
	e.exec("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'other', 'other')")
	a.mustCreate("wait-member", "local", "pkgfmt", "")
	a.mustCreate("wait-virtual", "virtual", "pkgfmt", `"virtual":{"members":["wait-member"]}`)
	a.mustCreate("wait-local", "local", "pkgfmt", "")
	a.mustCreate("wait-gone", "local", "pkgfmt", "")
	a.mustCreate("wait-lists", "virtual", "pkgfmt", `"virtual":{"members":["wait-gone","wait-member"]}`)
	a.mustCreate("wait-moves", "local", "pkgfmt", "")
	describe := func(key string) func() error {
		return func() error {
			_, err := a.svc.Patch(bounded, caller, qr(key), repository.MatchAny(), mergePatch(`{"description":"changed"}`))
			return err
		}
	}
	policies := authz.NewService(authz.ServiceOptions{DB: a.db, Changes: a.changes, Recorder: a.rec})
	moves := project.New(project.Options{DB: a.db, Changes: a.changes, Policies: policies, Recorder: a.rec})
	const row = `SELECT 1 FROM quader.repositories WHERE key = $1 FOR UPDATE`
	local := e.scalar(`SELECT id FROM repositories WHERE key = 'wait-local'`)
	inTx := func(fn func(meta.Tx) error) func() error {
		return func() error { return a.db.InTx(bounded, fn) }
	}

	for _, tc := range []struct {
		name string
		hold string // the statement whose locks another change holds
		args []any
		do   func() error
		code string
		// waitedFor is the member of change_in_progress, detail a part of the server's sentence.
		waitedFor, detail string
	}{
		{
			"R-REPO-018 a save of a virtual repository, for another one's", `SELECT pg_advisory_xact_lock(4, 1)`, nil,
			describe("wait-virtual"), "change_in_progress", "virtual_membership", "Another virtual repository is being saved",
		},
		{
			"R-REPO-011 a save, for a change of its project", `SELECT 1 FROM quader.project WHERE key = $1 FOR UPDATE`,
			[]any{"it"},
			describe("wait-local"), "change_in_progress", "project", "The project it is being changed or deleted",
		},
		{
			"R-REPO-023 a write of claims, for the first publishes", `SELECT pg_advisory_xact_lock_shared(4, 5)`, nil,
			func() error {
				_, err := a.svc.PutClaims(bounded, caller, qr("wait-local"), repository.MatchAny(), repository.ClaimInput{}, nil)
				return err
			}, "change_in_progress", "auto_claims", "Packages are being published for the first time",
		},
		{
			"R-REPO-023 a write of claims, for a save of its repository", row,
			[]any{"wait-local"},
			func() error {
				_, err := a.svc.PutClaims(bounded, caller, qr("wait-local"), repository.MatchAny(), repository.ClaimInput{}, nil)
				return err
			}, "repository_busy", "", "The repository it/wait-local is being changed",
		},
		{
			"R-REPO-013 a delete with detach, for the writes through a virtual repository that lists it", row,
			[]any{"wait-lists"},
			func() error { _, err := a.svc.Delete(bounded, caller, qr("wait-gone"), true); return err },
			"repository_busy", "", "A virtual repository that lists it/wait-gone is being written to",
		},
		{
			"R-REPO-060 a move, for the writes open in the repository", row,
			[]any{"wait-moves"},
			func() error {
				_, _, err := moves.MoveRepository(bounded, authz.Subject{Name: "test"}, qr("wait-moves"), "other", false)
				return err
			}, "repository_busy", "", "The repository it/wait-moves is being written to",
		},
		{
			"R-GO-003 a publish, for another version of the module", `INSERT INTO quader.lock_names (category, repo_id, name)
				SELECT 8, id, 'example.org/m' FROM quader.repositories WHERE key = $1`,
			[]any{"wait-local"},
			inTx(func(tx meta.Tx) error {
				return cluster.LockRepositoryName(bounded, tx, cluster.LockGoModuleFold, local, "example.org/m")
			}), "change_in_progress", "go_module_fold", "Another version of the same Go module is being stored",
		},
		{
			"R-DEB-025 a cached package, for an index of the repository", `SELECT pg_advisory_xact_lock(6, id::int) FROM quader.repositories WHERE key = $1`,
			[]any{"wait-local"},
			inTx(func(tx meta.Tx) error {
				return cluster.LockRepositoryKey(bounded, tx, cluster.LockDebRemoteCoordinates, local, false)
			}), "change_in_progress", "deb_remote_coordinates", "Another package or index of the same Debian repository is being stored",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.at(t)
			versions := func() int64 {
				return e.scalar(`SELECT sum(config_version + claims_version) + count(*) FILTER (WHERE lifecycle = 'active') FROM repositories`)
			}
			before := versions()
			release := testenv.HoldLocks(t, e.db, tc.hold, tc.args...)
			err := tc.do()
			ee, ok := errs.As(err)
			if !ok || ee.Code != tc.code || ee.Status() != 503 || ee.RetryAfter <= 0 || !strings.Contains(ee.Detail, tc.detail) {
				t.Fatalf("answered %v: want 503 %s with Retry-After and %q", err, tc.code, tc.detail)
			}
			if got, _ := ee.Extensions["waitedFor"].(string); got != tc.waitedFor {
				t.Errorf("waitedFor %q: want %q", got, tc.waitedFor)
			}
			if got := versions(); got != before {
				t.Fatalf("the refused change stored something: the versions are %d, were %d", got, before)
			}
			release()
			if err := tc.do(); err != nil {
				t.Fatalf("the change after the other one ended: %v", err)
			}
		})
	}
}

// replayed applies one journal entry the way the replayer does, in a transaction of its own through the handler of the event, with
// no notifier (Env.Notifier may be nil).
func (r *replica) replayed(event string, entry map[string]any) (journal.Result, error) {
	h, ok := journal.HandlerFor(event)
	if !ok {
		r.t.Fatal("no replay handler for " + event)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		r.t.Fatal(err)
	}
	x := testenv.RandHex(16)
	at := time.Now().Add(-time.Minute)
	o := journal.Object{
		V: journal.Version, ID: x[:8] + "-" + x[8:12] + "-4" + x[13:16] + "-8" + x[17:20] + "-" + x[20:], At: at.UTC(),
		Event: event, Entry: raw,
	}
	var res journal.Result
	err = r.db.InTx(context.Background(), func(tx meta.Tx) (err error) {
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now(), RestoredTo: at.Add(-time.Hour)}, o)
		return err
	})
	return res, err
}

// replayBeside runs the replay of the entry while the held first publish is in its pre-commit step, lets the publish commit once the
// replay waits for a lock or ended, and returns the replay's result.
func (e *env) replayBeside(t *testing.T, r *replica, held *heldPublish, commit func(), event string, entry map[string]any) journal.Result {
	t.Helper()
	type outcome struct {
		res journal.Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := r.replayed(event, entry)
		done <- outcome{res, err}
	}()
	deadline := time.Now().Add(5 * time.Second)
	var out *outcome
	for out == nil && e.lockWaits() == 0 && time.Now().Before(deadline) {
		select {
		case o := <-done:
			out = &o
		case <-time.After(10 * time.Millisecond):
		}
	}
	commit()
	<-held.done
	if held.err != nil {
		t.Fatalf("the publish: %v", held.err)
	}
	if out == nil {
		o := <-done
		out = &o
	}
	if out.err != nil {
		t.Fatalf("the replay: %v", out.err)
	}
	return out.res
}

// TestR_REPO_061_AReplayMeetsAFirstPublish holds the order of a journal replay with the first publishes that run beside it: a replay
// after a point-in-time restore runs while the Deployments may still serve (R-HA-025 step 4, Q-HA-157). The replay of claims takes the
// configuration lock of the auto claims exclusively, as a write of manual claims does, and the replay of a narrowing of a virtual
// repository the locks of a save of one, so each decides on the claim a first publish in its pre-commit step writes (Q-REPO-624).
// Integration tier, about 1 s, a few rows.
func TestR_REPO_061_AReplayMeetsAFirstPublish(t *testing.T) {
	e := newEnv(t)
	// The replay reads the product's catalogue (catalog.Default), so the repositories are of a format of it.
	a := e.newReplica("replay-order", replicaOpts{poll: 300 * time.Millisecond})
	id := func(key string) string {
		return fmt.Sprint(e.scalar(`SELECT id FROM repositories WHERE key = $1`, key))
	}

	t.Run("R-REPO-023 the replay of an auto claim into a member that meets a first publish of the name into another member in its pre-commit step creates no second claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("rp-a", "local", "npm", "")
		a.mustCreate("rp-b", "local", "npm", "")
		a.mustCreate("rp-v", "virtual", "npm", `"virtual":{"members":["rp-a","rp-b"]}`)
		held, commit := a.stepHeld(t, "rp-b", "rp-name")
		res := e.replayBeside(t, a, held, commit, repository.EventClaimsChanged, map[string]any{
			"repositoryId": id("rp-a"), "key": "it/rp-a", "source": "auto",
			"added": []map[string]string{{"pattern": "rp-name", "scope": "members"}},
		})
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'rp-name'`); n != 1 {
			t.Fatalf("%d claims of the name in two members of one virtual repository (replay %s): the replay decided on the claims without the publish's", n, res.Outcome)
		}
		if res.Outcome != journal.AlreadyInEffect {
			t.Fatalf("replay %s: want already in effect, the publish's claim covers the name", res.Outcome)
		}
	})

	t.Run("R-REPO-061 the replay of a member removed from a virtual repository that meets a first publish into that member in its pre-commit step disables the virtual repository for the member's new claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("rn-m", "local", "npm", "")
		a.mustCreate("rn-k", "local", "npm", "")
		a.mustCreate("rn-v", "virtual", "npm", `"virtual":{"members":["rn-m","rn-k"]}`)
		held, commit := a.stepHeld(t, "rn-m", "rn-name")
		res := e.replayBeside(t, a, held, commit, repository.EventNarrowed, map[string]any{
			"repositoryId": id("rn-v"), "key": "it/rn-v",
			"membersRemoved": []map[string]string{{"repositoryId": id("rn-m"), "key": "it/rn-m"}},
		})
		members := e.scalar(`SELECT count(*) FROM virtual_members m JOIN repositories r ON r.id = m.member_id WHERE r.key = 'rn-m'`)
		disabled := e.scalar(`SELECT count(*) FROM repositories WHERE key = 'rn-v' AND (config->>'disabled')::boolean`)
		if members != 1 || disabled != 1 {
			t.Fatalf("replay %s: the member is in %d virtual repositories and the virtual repository disabled %d: want it kept and the virtual "+
				"repository disabled, the member holds the claim of its first publish (Q-REPO-248)", res.Outcome, members, disabled)
		}
	})
}
