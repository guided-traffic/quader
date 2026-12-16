//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// heldNameLock is a transaction of the replica that holds the lock of a name until release is closed; locked is closed once it holds it,
// done carries the transaction's end.
type heldNameLock struct {
	locked chan struct{}
	done   chan error
}

func (r *replica) holdNameLock(category int32, repoID int64, name string, release <-chan struct{}) *heldNameLock {
	h := &heldNameLock{locked: make(chan struct{}), done: make(chan error, 1)}
	go func() {
		h.done <- r.db.InTx(context.Background(), func(tx meta.Tx) error {
			if err := cluster.LockRepositoryName(context.Background(), tx, category, repoID, name); err != nil {
				return err
			}
			close(h.locked)
			<-release
			return nil
		})
	}()
	return h
}

// TestR_ARCH_017_ALockOfANameIsKeyedByTheNamesRow holds the locks of a name within a repository (categories 7 and 8, Q-ARCH-1314):
// two transactions that lock one name run one after the other, also when the name is new and both insert its row of lock_names; a lock
// of another name, or of the same name in the other category, does not wait; the name gets one row; and once the row is committed, the
// lock diagnostics name the holder and the waiter of the name's lock by its repository's id and the name. Integration tier, about 2 s,
// a few rows.
func TestR_ARCH_017_ALockOfANameIsKeyedByTheNamesRow(t *testing.T) {
	e := newEnv(t)
	r := e.newReplica("names", replicaOpts{role: "web"})
	repo := repoID(e.repoRow("names-npm", repository.Local))
	const dir = "dists/stable"

	release := make(chan struct{})
	first := r.holdNameLock(cluster.LockDebRemoteDirectory, repo, dir, release)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	select {
	case <-first.locked:
	case err := <-first.done:
		t.Fatalf("the first lock: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the first lock was not taken in 5 s")
	}

	// The second transaction finds no committed row and inserts the name too: its insert waits for the first's.
	secondRelease := make(chan struct{})
	close(secondRelease)
	second := r.holdNameLock(cluster.LockDebRemoteDirectory, repo, dir, secondRelease)
	t.Run("a second lock of a new name waits for the first", func(t *testing.T) {
		e := e.at(t)
		waitFor(t, "the second lock waits", 5*time.Second, func() bool { return e.lockWaits() > 0 })
		select {
		case err := <-second.done:
			t.Fatalf("the second lock ended while the first was held: %v", err)
		case <-time.After(300 * time.Millisecond):
		}
	})

	t.Run("a lock of another name or of the other category does not wait", func(t *testing.T) {
		for _, c := range []struct {
			category int32
			name     string
		}{{cluster.LockDebRemoteDirectory, "dists/testing"}, {cluster.LockGoModuleFold, dir}} {
			open := make(chan struct{})
			close(open)
			h := r.holdNameLock(c.category, repo, c.name, open)
			select {
			case err := <-h.done:
				if err != nil {
					t.Fatalf("%d %s: %v", c.category, c.name, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("the lock of %d %s waited", c.category, c.name)
			}
		}
	})

	close(release)
	if err := <-first.done; err != nil {
		t.Fatalf("the first transaction: %v", err)
	}
	select {
	case err := <-second.done:
		if err != nil {
			t.Fatalf("the second transaction: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the second lock was not taken in 5 s after the first committed")
	}
	if n := e.scalar(`SELECT count(*) FROM lock_names WHERE repo_id = $1`, repo); n != 3 {
		t.Errorf("%d rows of lock_names, want 3: one per name and category", n)
	}

	t.Run("the lock diagnostics name the holder and the waiter of a name by its repository and the name", func(t *testing.T) {
		e := e.at(t)
		hold := make(chan struct{})
		holder := r.holdNameLock(cluster.LockDebRemoteDirectory, repo, dir, hold)
		<-holder.locked
		open := make(chan struct{})
		close(open)
		waiter := r.holdNameLock(cluster.LockDebRemoteDirectory, repo, dir, open)
		defer func() {
			close(hold)
			if err := <-holder.done; err != nil {
				t.Errorf("the holder: %v", err)
			}
			if err := <-waiter.done; err != nil {
				t.Errorf("the waiter: %v", err)
			}
		}()
		waitFor(t, "the waiter waits", 5*time.Second, func() bool { return e.lockWaits() > 0 })
		snap, err := cluster.LockSource{DB: r.db, Sys: config.System{HeartbeatInterval: time.Second, HeartbeatStaleAfter: time.Minute}}.Locks(context.Background(), cluster.LockCategoryDebRemoteDirectory)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("%d:%s", repo, dir)
		var granted, waiting int
		for _, it := range snap.Items {
			if it.Category != cluster.LockCategoryDebRemoteDirectory || it.Key != want || it.Replica != "names" {
				t.Errorf("listed %+v, want the key %s of the replica names", it, want)
			}
			switch {
			case it.Granted:
				granted++
			case !it.WaitStart.IsZero():
				waiting++
			}
		}
		if granted != 1 || waiting != 1 {
			t.Errorf("%d granted and %d waiting locks of %s in %+v, want one each", granted, waiting, want, snap.Items)
		}
	})
}
