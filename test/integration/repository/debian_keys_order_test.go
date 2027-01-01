//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/repository"
)

// refusedFor reads the reason a refused document names at a pointer, the zero reason for an error that names none there.
func refusedFor(err error, pointer string) errs.Reason {
	e, ok := errs.As(err)
	if !ok {
		return errs.Reason{}
	}
	for _, f := range e.Fields {
		if f.Pointer == pointer {
			return f.Reason
		}
	}
	return errs.Reason{}
}

// TestR_DEB_020_AMembersLastKeyAndTheSaveOfItsVirtualRepository: a remote Debian repository keeps its upstream keys while a virtual
// repository lists it, whichever of the two changes comes first, and the two changes do not end each other: each transaction runs once
// where the virtual repository's save is open when the keys are removed. Integration tier, under a second, one key and a few rows.
func TestR_DEB_020_AMembersLastKeyAndTheSaveOfItsVirtualRepository(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("debian-keys-order", replicaOpts{poll: 300 * time.Millisecond})
	ctx := meta.WithStatementTimeout(context.Background(), 10*time.Second)
	_, public, _, err := openpgp.Generate("upstream", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	quoted, err := json.Marshal(string(public))
	if err != nil {
		t.Fatal(err)
	}
	keys := `"deb":{"upstreamKeys":` + string(quoted) + `}`
	removeKeys := func(key string, runs *int) error {
		_, err := a.svc.Patch(ctx, caller, qr(key), repository.MatchAny(), func(cur []byte) ([]byte, error) {
			*runs++
			return mergePatch(`{"deb":{"upstreamKeys":null}}`)(cur)
		})
		return err
	}

	t.Run("R-DEB-020 the removal of a member's last key is refused beside an open save of the virtual repository, and both run once", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("ko-listed", "remote", "deb", keys)
		a.mustCreate("ko-listing", "virtual", "deb", `"virtual":{"members":["ko-listed"]}`)
		open, proceed := make(chan struct{}), make(chan struct{})
		var opened, proceeded sync.Once
		letGo := func() { proceeded.Do(func() { close(proceed) }) }
		t.Cleanup(letGo)
		saves, removals := 0, 0
		save, removal := make(chan error, 1), make(chan error, 1)
		go func() {
			_, err := a.svc.Patch(ctx, caller, qr("ko-listing"), repository.MatchAny(), func(cur []byte) ([]byte, error) {
				saves++
				opened.Do(func() { close(open) })
				<-proceed
				return mergePatch(`{"description":"saved"}`)(cur)
			})
			save <- err
		}()
		<-open
		go func() { removal <- removeKeys("ko-listed", &removals) }()
		var refused error
		waitFor(t, "the removal's answer or its wait", 10*time.Second, func() bool {
			select {
			case refused = <-removal:
				removal <- refused
				return true
			default:
				return e.lockWaits() > 0
			}
		})
		letGo()
		if err := <-save; err != nil {
			t.Fatalf("the save of the virtual repository: %v", err)
		}
		if refused = <-removal; refusedFor(refused, "/deb/upstreamKeys") != errs.ReasonInUse {
			t.Fatalf("the removal answered %v, want in_use at the keys", refused)
		}
		if saves != 1 || removals != 1 {
			t.Errorf("the save ran %d times and the removal %d times, want each once", saves, removals)
		}
	})

	t.Run("R-DEB-020 the removal that meets an uncommitted save which adds the remote waits for it and is refused", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("ko-added", "remote", "deb", keys)
		a.mustCreate("ko-adding", "virtual", "deb", "")
		saved, proceed := make(chan struct{}), make(chan struct{})
		var once, proceeded sync.Once
		letGo := func() { proceeded.Do(func() { close(proceed) }) }
		t.Cleanup(letGo)
		save, removal := make(chan error, 1), make(chan error, 1)
		go func() {
			save <- a.db.InTx(ctx, func(tx meta.Tx) error {
				_, err := a.svc.BatchUpdateTx(ctx, tx, caller, "it", []repository.BatchUpdate{{
					Key: "ko-adding", Pre: repository.MatchAny(), Apply: mergePatch(`{"virtual":{"members":["ko-added"]}}`),
				}}, repository.BatchConfirm{})
				once.Do(func() { close(saved) })
				<-proceed
				return err
			})
		}()
		<-saved
		runs := 0
		go func() { removal <- removeKeys("ko-added", &runs) }()
		waitFor(t, "the removal waiting for the save", 10*time.Second, func() bool { return e.lockWaits() > 0 })
		letGo()
		if err := <-save; err != nil {
			t.Fatalf("the save that adds the remote: %v", err)
		}
		if err := <-removal; refusedFor(err, "/deb/upstreamKeys") != errs.ReasonInUse {
			t.Fatalf("the removal answered %v, want in_use at the keys", err)
		}
	})

	t.Run("R-DEB-020 a save that adds a remote whose keys an uncommitted change removes waits for it and is refused", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("ko-emptied", "remote", "deb", keys)
		a.mustCreate("ko-late", "virtual", "deb", "")
		tx, err := admin(t, e.db).Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(ctx, `UPDATE quader.repositories SET config = config #- '{deb,upstreamKeys}' WHERE key = 'ko-emptied'`); err != nil {
			t.Fatal(err)
		}
		save := make(chan error, 1)
		go func() {
			_, err := a.svc.Patch(ctx, caller, qr("ko-late"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["ko-emptied"]}}`))
			save <- err
		}()
		waitFor(t, "the save waiting for the removal", 10*time.Second, func() bool { return e.lockWaits() > 0 })
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-save; refusedFor(err, "/virtual/members/0") != errs.ReasonNeedsOther {
			t.Fatalf("the save answered %v, want needs_other at the member", err)
		}
	})
}
