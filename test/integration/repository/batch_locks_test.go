//go:build integration

package repository

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_REPO_014_ABatchTakesItsLocksBeforeItsFirstEntry: a batch takes the settings' locks and the rows of all its entries in id order,
// whatever order the request names them in; what it reads to learn its locks is not what it stores; and an entry that would need a lock
// the batch did not take runs the batch again, up to the bound of R-ARCH-019. A second connection holds what a batch waits for, so no
// pause decides an order. Integration tier, about 1 s, a few rows.
func TestR_REPO_014_ABatchTakesItsLocksBeforeItsFirstEntry(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("batch-locks", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	ctx := meta.WithStatementTimeout(context.Background(), 10*time.Second)
	update := func(updates ...repository.BatchUpdate) error {
		return a.db.InTx(ctx, func(tx meta.Tx) error {
			_, err := a.svc.BatchUpdateTx(ctx, tx, caller, "it", updates, repository.BatchConfirm{})
			return err
		})
	}
	describe := func(key string) repository.BatchUpdate {
		return repository.BatchUpdate{Key: key, Pre: repository.MatchAny(), Apply: mergePatch(`{"description":"batched"}`)}
	}

	// The batch names the repository with the higher id first; the lock of the lower one is held.
	a.mustCreate("order-low", "local", "pkgfmt", "")
	a.mustCreate("order-high", "local", "pkgfmt", "")
	for _, tc := range []struct{ name, hold, free string }{
		{
			"R-ARCH-017 a batch that waits for the settings of one entry holds those of no entry with a higher id",
			`SELECT pg_advisory_xact_lock_shared(9, id::int) FROM quader.repositories WHERE key = 'order-low'`,
			`SELECT count(*) FILTER (WHERE pg_try_advisory_xact_lock_shared(9, id::int)) FROM repositories WHERE key = 'order-high'`,
		},
		{
			"R-ARCH-017 a batch that waits for the row of one entry holds that of no entry with a higher id",
			`SELECT 1 FROM quader.repositories WHERE key = 'order-low' FOR SHARE`,
			`SELECT count(*) FROM (SELECT 1 FROM repositories WHERE key = 'order-high' FOR SHARE SKIP LOCKED) free`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.at(t)
			release := testenv.HoldLocks(t, e.db, tc.hold)
			done := make(chan error, 1)
			go func() { done <- update(describe("order-high"), describe("order-low")) }()
			waitFor(t, "the batch waiting for the held lock", 5*time.Second, func() bool { return e.lockWaits() > 0 })
			free := e.scalar(tc.free)
			release()
			if err := <-done; err != nil {
				t.Fatalf("the batch after the lock was free: %v", err)
			}
			if free != 1 {
				t.Fatal("the batch holds a lock of the entry with the higher id while it waits for the lower one's")
			}
		})
	}

	t.Run("R-REPO-014 a batch stores what the patch makes of the document under the row's lock, not what the lock pass read", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("pass-member", "local", "pkgfmt", "")
		a.mustCreate("pass-virtual", "virtual", "pkgfmt", "")
		calls := 0
		err := update(repository.BatchUpdate{Key: "pass-virtual", Pre: repository.MatchAny(), Apply: func(cur []byte) ([]byte, error) {
			patch := `{"virtual":{"members":["pass-member"]}}`
			if calls++; calls > 1 {
				patch = `{"virtual":{"members":["pass-member"]},"description":"under the lock"}`
			}
			return mergePatch(patch)(cur)
		}})
		if err != nil {
			t.Fatal(err)
		}
		if n := e.scalar(`SELECT count(*) FROM repositories r JOIN virtual_members m ON m.virtual_id = r.id
			WHERE r.key = 'pass-virtual' AND r.config->>'description' = 'under the lock'`); n != 1 {
			t.Fatalf("the document of the patch's last run is not stored (%d runs)", calls)
		}
	})

	t.Run("R-REPO-014 entries that change what the ones after them are served through need no second run", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("nest-member", "local", "pkgfmt", "")
		a.mustCreate("nest-inner", "virtual", "pkgfmt", "")
		a.mustCreate("nest-outer", "virtual", "pkgfmt", "")
		runs := 0
		once := func(fn func(tx meta.Tx) error) {
			t.Helper()
			runs = 0
			if err := a.db.InTx(ctx, func(tx meta.Tx) error { runs++; return fn(tx) }); err != nil || runs != 1 {
				t.Fatalf("%d runs, %v: want one", runs, err)
			}
		}
		members := func(key, list string) repository.BatchUpdate {
			return repository.BatchUpdate{Key: key, Pre: repository.MatchAny(), Apply: mergePatch(`{"virtual":{"members":[` + list + `]}}`)}
		}
		once(func(tx meta.Tx) error {
			_, err := a.svc.BatchUpdateTx(ctx, tx, caller, "it", []repository.BatchUpdate{
				members("nest-outer", `"nest-inner"`), members("nest-inner", `"nest-member"`), describe("nest-member"),
			}, repository.BatchConfirm{})
			return err
		})
		once(func(tx meta.Tx) error {
			res, err := a.svc.BatchDeleteTx(ctx, tx, caller, "it", []string{"nest-member", "nest-inner", "nest-outer", "nest-inner"}, true, nil)
			for i, r := range res {
				if gone := i == 3; (r.Err != nil) != gone {
					t.Errorf("the delete of %s: %v", r.Key, r.Err)
				}
			}
			return err
		})
		if n := e.scalar(`SELECT count(*) FROM repositories WHERE key LIKE 'nest-%' AND lifecycle = 'active'`); n != 0 {
			t.Fatalf("%d repositories stayed", n)
		}
	})

	// listedMeanwhile deletes a repository in a batch and, while the batch waits for the project, has a virtual repository list it: in the
	// first run alone or in every one. It returns the runs and the batch's answer.
	listedMeanwhile := func(t *testing.T, key, virtual string, everyRun bool) (runs int, res []repository.BatchDeleted, err error) {
		e := e.at(t)
		started, proceed := make(chan struct{}), make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- a.db.InTx(ctx, func(tx meta.Tx) (err error) {
				started <- struct{}{}
				<-proceed
				res, err = a.svc.BatchDeleteTx(ctx, tx, caller, "it", []string{key}, true, nil)
				return err
			})
		}()
		for {
			select {
			case err := <-done:
				return runs, res, err
			case <-started:
			}
			if runs++; runs > 1 && !everyRun {
				proceed <- struct{}{}
				continue
			}
			e.exec(`DELETE FROM virtual_members WHERE member_id = (SELECT id FROM repositories WHERE key = $1)`, key)
			release := testenv.HoldLocks(t, e.db, `SELECT 1 FROM quader.project WHERE key = 'it' FOR UPDATE`)
			proceed <- struct{}{}
			waitFor(t, "the batch waiting for the project", 5*time.Second, func() bool { return e.lockWaits() > 0 })
			e.exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, virtual, key)
			release()
		}
	}

	t.Run("R-REPO-014 a batch runs again when a virtual repository came to list an entry after the batch took its locks", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("listed-once", "local", "pkgfmt", "")
		a.mustCreate("lists-once", "virtual", "pkgfmt", "")
		runs, res, err := listedMeanwhile(t, "listed-once", "lists-once", false)
		if err != nil || len(res) != 1 || res[0].Err != nil {
			t.Fatalf("the batch answered %+v, %v", res, err)
		}
		if runs != 2 {
			t.Fatalf("%d runs: want a second one, which takes the locks of the virtual repository first", runs)
		}
		if n := e.scalar(`SELECT count(*) FROM repositories WHERE key = 'listed-once' AND lifecycle = 'deleting'
			AND NOT EXISTS (SELECT 1 FROM virtual_members WHERE member_id = repositories.id)`); n != 1 {
			t.Fatal("the repository is not deleted or still listed")
		}
	})

	t.Run("R-ARCH-019 a batch whose entries need another lock in every run answers 503 unavailable and deletes nothing", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("listed-always", "local", "pkgfmt", "")
		a.mustCreate("lists-always", "virtual", "pkgfmt", "")
		runs, _, err := listedMeanwhile(t, "listed-always", "lists-always", true)
		ee, ok := errs.As(err)
		if !ok || ee.Status() != 503 || ee.Code != errs.CodeUnavailable || ee.RetryAfter <= 0 {
			t.Fatalf("answered %v: want 503 unavailable with Retry-After", err)
		}
		if runs != 4 {
			t.Errorf("%d runs: want the first and three more", runs)
		}
		if e.scalar(`SELECT count(*) FROM repositories WHERE key = 'listed-always' AND lifecycle = 'active' AND config_version = 1`) != 1 {
			t.Fatal("the refused batch changed the repository")
		}
	})
}

// TestR_ARCH_019_ABatchInACycleOfWaitsRunsAgainByItself holds what the lock pass leaves to an entry's turn, and the two calls of a first
// publish's step (Q-REPO-102370): the rows of local RPM and Debian repositories an update changes, the members' rows of a virtual
// repository's update, and the settings a publish shares one repository after the other. Each case lets a batch and another writer wait for
// each other: PostgreSQL ends one, the runner runs it again, and every batch is stored. Every step waits for the lock before it, so no pause
// decides an order. Integration tier, about 1 s with the database's deadlock_timeout at 50 ms, a few rows.
func TestR_ARCH_019_ABatchInACycleOfWaitsRunsAgainByItself(t *testing.T) {
	e := newEnv(t)
	e.exec(`ALTER DATABASE ` + e.db + ` SET deadlock_timeout = '50ms'`)
	a := e.newReplica("batch-cycles", replicaOpts{poll: 300 * time.Millisecond})
	ctx, cancel := context.WithTimeout(meta.WithStatementTimeout(context.Background(), 10*time.Second), 30*time.Second)
	defer cancel()
	// reach waits for ch on a batch's goroutine, or to the end of the test.
	reach := func(ch <-chan struct{}) error {
		select {
		case <-ch:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	var runs atomic.Int64
	// batch updates the repositories keys in this order; before runs ahead of the patch of an entry, with how often the patch was asked for.
	batch := func(before func(key string, call int) error, keys ...string) <-chan error {
		updates := make([]repository.BatchUpdate, len(keys))
		for i, key := range keys {
			calls := 0
			updates[i] = repository.BatchUpdate{Key: key, Pre: repository.MatchAny(), Apply: func(cur []byte) ([]byte, error) {
				calls++
				if before != nil {
					if err := before(key, calls); err != nil {
						return nil, err
					}
				}
				return mergePatch(`{"description":"of ` + keys[0] + ` first"}`)(cur)
			}}
		}
		done := make(chan error, 1)
		go func() {
			done <- a.db.InTx(ctx, func(tx meta.Tx) error {
				runs.Add(1)
				_, err := a.svc.BatchUpdateTx(ctx, tx, caller, "it", updates, repository.BatchConfirm{})
				return err
			})
		}()
		return done
	}
	// wantStored checks that the writers ran once more than they are and that each of the batches changed every repository like pattern.
	wantStored := func(t *testing.T, e *env, pattern string, repositories, changes int64) {
		t.Helper()
		if n := runs.Load(); n != 3 {
			t.Errorf("the two writers ran %d times: want one of them twice", n)
		}
		if n := e.scalar(`SELECT count(*) FROM repositories WHERE key LIKE $1 AND config_version = 1 + $2`, pattern, changes); n != repositories {
			t.Errorf("%d of %d repositories hold %d changes", n, repositories, changes)
		}
	}

	t.Run("R-REPO-014 two batches that update the same two local RPM repositories in opposite order are both stored", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		runs.Store(0)
		a.mustCreate("whole-a", "local", "rpm", "")
		a.mustCreate("whole-b", "local", "rpm", "")
		// Each batch goes on from its first entry, whose row it holds, once the other one holds its own.
		holds := map[string]chan struct{}{"whole-a": make(chan struct{}), "whole-b": make(chan struct{})}
		meet := func(first, other string) func(string, int) error {
			return func(key string, call int) error {
				if key != first || call > 1 {
					return nil
				}
				close(holds[first])
				return reach(holds[other])
			}
		}
		one := batch(meet("whole-a", "whole-b"), "whole-a", "whole-b")
		two := batch(meet("whole-b", "whole-a"), "whole-b", "whole-a")
		if err1, err2 := <-one, <-two; err1 != nil || err2 != nil {
			t.Fatalf("the batches answered %v and %v", err1, err2)
		}
		wantStored(t, e, "whole-%", 2, 2)
	})

	t.Run("R-REPO-018 a batch of two virtual repositories and a batch of their members in the other order are both stored", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		runs.Store(0)
		a.mustCreate("row-low", "local", "npm", "")
		a.mustCreate("row-high", "local", "npm", "")
		a.mustCreate("lists-low", "virtual", "npm", `"virtual":{"members":["row-low"]}`)
		a.mustCreate("lists-high", "virtual", "npm", `"virtual":{"members":["row-high"]}`)
		// The lock pass asks for the patch of a virtual repository once and the entry again: at the second entry's turn the batch shares the
		// row of the first one's member.
		turn, proceed := make(chan struct{}), make(chan struct{})
		virtuals := batch(func(key string, call int) error {
			if key != "lists-low" || call != 2 {
				return nil
			}
			close(turn)
			return reach(proceed)
		}, "lists-high", "lists-low")
		if err := reach(turn); err != nil {
			t.Fatalf("the batch of the virtual repositories did not reach its second entry: %v", err)
		}
		members := batch(nil, "row-low", "row-high")
		waitFor(t, "the batch of the members waiting for a row", 5*time.Second, func() bool { return e.lockWaits() == 1 })
		close(proceed)
		if err1, err2 := <-virtuals, <-members; err1 != nil || err2 != nil {
			t.Fatalf("the batches answered %v and %v", err1, err2)
		}
		wantStored(t, e, "row-%", 2, 1)
		wantStored(t, e, "lists-%", 2, 1)
	})

	t.Run("R-REPO-048 a batch of a local repository and a remote one served beside it, and a first publish into the local one, both end", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		runs.Store(0)
		a.mustCreate("beside-remote", "remote", "npm", "")
		a.mustCreate("beside-local", "local", "npm", "")
		a.mustCreate("beside", "virtual", "npm", `"virtual":{"members":["beside-local","beside-remote"]}`)
		a.settled(e, "beside-remote", "beside-local", "beside")
		// The batch waits for the remote repository's settings, and the publish, which shares the local one's, behind it.
		release := testenv.HoldLocks(t, e.db, `SELECT pg_advisory_xact_lock_shared(9, id::int) FROM quader.repositories WHERE key = 'beside-remote'`)
		updates := batch(nil, "beside-local", "beside-remote")
		waitFor(t, "the batch waiting for the remote repository's settings", 5*time.Second, func() bool { return e.lockWaits() == 1 })
		open := make(chan struct{})
		close(open)
		h := a.holdPublish("beside-local", "beside-name", open, nil)
		waitFor(t, "the publish waiting behind the batch", 5*time.Second, func() bool { return e.lockWaits() == 2 })
		release()
		if err := <-updates; err != nil {
			t.Fatalf("the batch answered %v", err)
		}
		<-h.done
		// A publish that runs again reads the changed remote repository, which its shadowing check did not ask.
		if ee, ok := errs.As(h.err); h.err != nil && (!ok || ee.Code != errs.CodeShadowCheckUnavailable) {
			t.Fatalf("the publish answered %v", h.err)
		}
		runs.Add(int64(h.attempts))
		wantStored(t, e, "beside-%", 2, 1)
	})
}
