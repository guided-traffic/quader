//go:build integration

package repository

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
)

// heldPublish is a first publish of a name whose transaction stays open: its body writes the package with one live version
// (whose foreign keys hold the repository's row FOR KEY SHARE, as every publish's body does) and runs the auto claim with the
// basis of the shadowing check that ran before the transaction. The transaction waits for release after the body and, when
// committing is given, once more after the publish's own pre-commit steps, so a test can act while those steps hold what they
// take.
type heldPublish struct {
	bodyDone  chan struct{}
	committed chan struct{} // closed once the publish's own pre-commit steps ran
	done      chan struct{}
	attempts  int
	err       error
}

func (r *replica) holdPublish(repoKey, name string, release, committing <-chan struct{}) *heldPublish {
	r.t.Helper()
	h := &heldPublish{bodyDone: make(chan struct{}), committed: make(chan struct{}), done: make(chan struct{})}
	ctx := context.Background()
	repo, err := r.reader.ByName(ctx, qr(repoKey))
	if err != nil {
		r.t.Fatal(err)
	}
	checked := r.checked(repo, name) // the shadowing check, before the transaction
	go func() {
		defer close(h.done)
		var bodyOnce, stepOnce sync.Once
		h.err = r.db.InTx(ctx, func(tx meta.Tx) error {
			h.attempts++
			defer bodyOnce.Do(func() { close(h.bodyDone) })
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return errs.E(errs.Internal, errs.CodeInternal, "the transaction is not PostgreSQL's")
			}
			if _, err := ptx.Exec(ctx, `WITH p AS (INSERT INTO packages (repo_id, name, display_name)
			        SELECT id, $2, $2 FROM repositories WHERE key = $1 RETURNING id)
			        INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) SELECT id, '1.0.0', '1.0.0', '\x01'::bytea, false FROM p`, repoKey, name); err != nil {
				return err
			}
			if _, err := r.routing.AutoClaim(ctx, tx, repo, name, caller, checked); err != nil {
				return err
			}
			if committing != nil {
				tx.Before(func(context.Context, meta.Tx) error {
					stepOnce.Do(func() { close(h.committed) })
					<-committing
					return nil
				})
			}
			bodyOnce.Do(func() { close(h.bodyDone) })
			<-release
			return nil
		})
	}()
	return h
}

// heldPackages counts the live versions of the name in the repository.
func heldPackages(e *env, repoKey, name string) int64 {
	return e.scalar(`SELECT count(*) FROM package_versions v JOIN packages p ON p.id = v.package_id JOIN repositories r ON r.id = p.repo_id
	                  WHERE r.key = $1 AND p.name = $2 AND v.trashed_at IS NULL`, repoKey, name)
}

// A membership change that lets a remote member serve a name beside a local repository and a first publish of that name into
// the repository meet: the publish's shadowing check ran before its transaction, and the change's check reads the committed
// packages. Either serial order has the publish checked (R-REPO-048 "Outcome") or the change asked (R-REPO-048 "Configuration
// changes", 409 shadowing_unconfirmed); the race must yield one of them.
func TestR_REPO_048_FirstPublishMeetsAMembershipChange(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("exposure-race", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	ctx := context.Background()
	a.mustCreate("exp-remote", "remote", "pkgfmt", "")
	a.mustCreate("exp-remote-2", "remote", "pkgfmt", "")

	unanswered := func(t *testing.T, h *heldPublish) {
		t.Helper()
		if e, ok := errs.As(h.err); !ok || e.Code != errs.CodeShadowCheckUnavailable || e.Kind != errs.Unavailable {
			t.Fatalf("the publish answered %v in %d runs: want 503 shadow_check_unavailable, its check ran before the membership changed", h.err, h.attempts)
		}
	}

	t.Run("R-REPO-048 a first publish into a repository that joins a virtual repository with a remote member before the commit is refused, and its retry is checked as a member", func(t *testing.T) {
		a.mustCreate("exp-join", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("exp-v", "virtual", "pkgfmt", `"virtual":{"members":["exp-remote"]}`)
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdPublish("exp-join", "exp-pkg", release, nil)
		<-h.bodyDone
		if _, err := a.svc.Patch(ctx, caller, qr("exp-v"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["exp-remote","exp-join"]}}`)); err != nil {
			t.Fatalf("the membership change while a first publish into the repository is open: %v", err)
		}
		releaseOnce()
		<-h.done
		unanswered(t, h)
		if n := heldPackages(e, "exp-join", "exp-pkg"); n != 0 {
			t.Fatalf("%d versions stored: the publish shadows the remote member without a check", n)
		}
		// The client's next attempt is checked as a member: its exposure set holds the remote member, which the check asks
		// (the outcome of that question is tested against the engine in the area virtual), and its commit confirms what it read.
		repo, err := a.reader.ByName(ctx, qr("exp-join"))
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the replica's snapshot listing the repository in the virtual repository", 10*time.Second, func() bool {
			set, _, err := a.routing.ExposureSet(ctx, repo, "exp-pkg")
			return err == nil && len(set) == 1 && set[0].Virtual.Name == qr("exp-v") && set[0].Remote.Name == qr("exp-remote")
		})
		open := make(chan struct{})
		close(open)
		retry := a.holdPublish("exp-join", "exp-pkg", open, nil)
		<-retry.done
		if retry.err != nil || heldPackages(e, "exp-join", "exp-pkg") != 1 {
			t.Fatalf("the retry checked as a member: %v", retry.err)
		}
	})

	t.Run("R-REPO-048 a first publish into a member of a virtual repository that gains a remote member before the commit is refused", func(t *testing.T) {
		a.mustCreate("exp-in", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("exp-in-v", "virtual", "pkgfmt", `"virtual":{"members":["exp-in"]}`)
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdPublish("exp-in", "exp-in-pkg", release, nil)
		<-h.bodyDone
		if _, err := a.svc.Patch(ctx, caller, qr("exp-in-v"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["exp-in","exp-remote-2"]}}`)); err != nil {
			t.Fatalf("the membership change while a first publish into a member is open: %v", err)
		}
		releaseOnce()
		<-h.done
		unanswered(t, h)
		if n := heldPackages(e, "exp-in", "exp-in-pkg"); n != 0 {
			t.Fatalf("%d versions stored: the publish shadows the new remote member without a check", n)
		}
	})

	t.Run("R-REPO-048 a membership change that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		a.mustCreate("exp-wait", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("exp-wait-v", "virtual", "pkgfmt", `"virtual":{"members":["exp-remote"]}`)
		release, committing := make(chan struct{}), make(chan struct{})
		var once sync.Once
		commitOnce := func() { once.Do(func() { close(committing) }) }
		t.Cleanup(commitOnce) // a failure below must not leave the held transaction open
		h := a.holdPublish("exp-wait", "exp-wait-pkg", release, committing)
		<-h.bodyDone
		close(release)
		<-h.committed
		change := make(chan error, 1)
		go func() {
			_, err := a.svc.Patch(ctx, caller, qr("exp-wait-v"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["exp-remote","exp-wait"]}}`))
			change <- err
		}()
		waitFor(t, "the membership change waiting for the publish's commit", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		commitOnce()
		<-h.done
		if h.err != nil {
			t.Fatalf("the publish: %v", h.err)
		}
		err := <-change
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeShadowingUnconfirmed {
			t.Fatalf("the membership change answered %v: want 409 shadowing_unconfirmed for the name the publish committed", err)
		}
		if names, _ := errs.As(err); !slicesContain(names.Extensions["unchecked"], "exp-wait-pkg") {
			t.Fatalf("unchecked = %v: want the published name (no guard on this replica, so the remote member is not asked)", names.Extensions["unchecked"])
		}
		if n := e.scalar(`SELECT count(*) FROM virtual_members m JOIN repositories r ON r.id = m.member_id WHERE r.key = 'exp-wait'`); n != 0 {
			t.Fatalf("the repository is a member of %d virtual repositories after the refused change", n)
		}
	})
}

// slicesContain reports whether v, a []string extension of an error, holds s.
func slicesContain(v any, s string) bool {
	l, _ := v.([]string)
	return slices.Contains(l, s)
}
