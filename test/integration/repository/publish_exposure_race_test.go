//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
	"github.com/guided-traffic/quader/test/integration/testenv"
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
	return r.holdFirst(repoKey, name, repository.OwnName, release, committing)
}

// holdFirst is holdPublish for a first version whose name has the origin: a copy's of a version a remote fetched is FetchedName.
func (r *replica) holdFirst(repoKey, name string, origin repository.NameOrigin, release, committing <-chan struct{}) *heldPublish {
	r.t.Helper()
	h := &heldPublish{bodyDone: make(chan struct{}), committed: make(chan struct{}), done: make(chan struct{})}
	ctx := context.Background()
	repo, err := r.reader.ByName(ctx, qr(repoKey))
	if err != nil {
		r.t.Fatal(err)
	}
	checked := r.publishChecked(repo, name) // the shadowing check, before the transaction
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
			if _, err := r.routing.AutoClaim(ctx, tx, repo, name, origin, caller, checked); err != nil {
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

// publishChecked is the basis the shadowing check of a first publish hands its commit: none when a claim of the repository covers
// the name, where the check stops (virtual.Resolver.ShadowCheck), else what the exposure set was read from.
func (r *replica) publishChecked(repo repository.Repository, name string) repository.ShadowBasis {
	r.t.Helper()
	covered, err := r.routing.CoveredByOwnClaim(context.Background(), repo, name)
	if err != nil {
		r.t.Fatal(err)
	}
	if covered {
		return repository.ShadowBasis{}
	}
	return r.checked(repo, name)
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
		e := e.at(t)
		a := a.at(t)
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

	t.Run("R-REPO-048 the first copy of a fetched version, which claims nothing, is confirmed as a publish without an auto claim is", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("exp-copy", "local", "pkgfmt", "")
		a.mustCreate("exp-copy-v", "virtual", "pkgfmt", `"virtual":{"members":["exp-remote"]}`)
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdFirst("exp-copy", "exp-copy-pkg", repository.FetchedName, release, nil)
		<-h.bodyDone
		if _, err := a.svc.Patch(ctx, caller, qr("exp-copy-v"), repository.MatchAny(), mergePatch(`{"virtual":{"members":["exp-remote","exp-copy"]}}`)); err != nil {
			t.Fatalf("the membership change while the copy is open: %v", err)
		}
		releaseOnce()
		<-h.done
		unanswered(t, h)
		if n := heldPackages(e, "exp-copy", "exp-copy-pkg"); n != 0 {
			t.Fatalf("%d versions stored: the copy shadows the remote member without a check", n)
		}
	})

	t.Run("R-REPO-048 a first publish into a member of a virtual repository that gains a remote member before the commit is refused", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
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
		a := a.at(t)
		e := e.at(t)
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

// settled waits until the replica's snapshot holds the stored configuration versions of the repositories, so that a shadowing
// check reads what the test set up and not an older snapshot.
func (r *replica) settled(e *env, keys ...string) {
	r.t.Helper()
	want := make(map[string]int64, len(keys))
	for _, k := range keys {
		want[k] = e.scalar(`SELECT r.config_version FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'it' AND r.key = $1`, k)
	}
	waitFor(r.t, "the replica's snapshot at the stored versions", 10*time.Second, func() bool {
		for k, v := range want {
			repo, err := r.reader.ByName(context.Background(), qr(k))
			if err != nil || repo.Version != v {
				return false
			}
		}
		return true
	})
}

// claimed waits until the replica's claim index holds a claim of the format that covers the name.
func (r *replica) claimed(name string) {
	r.t.Helper()
	waitFor(r.t, "the replica's claim index holding the claim", 10*time.Second, func() bool {
		m, err := r.routing.ClaimsFor(context.Background(), "pkgfmt", name)
		return err == nil && len(m) > 0
	})
}

// A change of a virtual repository's patterns, of the local repository's patterns, of a remote member's switch or of a claim
// that kept the name from the remote members, and a first publish of that name into a local member meet: the publish's shadowing
// check ran before its transaction, and the change's check reads the committed packages. Either serial order has the publish
// checked or the change asked (R-REPO-048 "Outcome" and "Configuration changes"); the race must yield one of them. A change that
// commits before the publish's pre-commit step refuses the publish with 503; one that meets the step waits for the commit and asks.
func TestR_REPO_048_FirstPublishMeetsAConfigurationChange(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("exposure-config-race", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	ctx := context.Background()

	refused := func(t *testing.T, h *heldPublish, repoKey, name string) {
		t.Helper()
		if e, ok := errs.As(h.err); !ok || e.Code != errs.CodeShadowCheckUnavailable || e.Kind != errs.Unavailable {
			t.Fatalf("the publish answered %v in %d runs: want 503 shadow_check_unavailable, its check ran before the change", h.err, h.attempts)
		}
		if n := heldPackages(e, repoKey, name); n != 0 {
			t.Fatalf("%d versions stored: the publish shadows a remote member without a check", n)
		}
	}
	// during holds a first publish open after its body, makes the change and lets the publish commit.
	during := func(t *testing.T, repoKey, name string, change func() error) *heldPublish {
		t.Helper()
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdPublish(repoKey, name, release, nil)
		<-h.bodyDone
		if err := change(); err != nil {
			t.Fatalf("the change while a first publish is open: %v", err)
		}
		releaseOnce()
		<-h.done
		return h
	}
	// meets holds a first publish open after its pre-commit steps, starts the change, waits until it waits for a lock, lets the
	// publish commit and returns what the change answered.
	meets := func(t *testing.T, repoKey, name string, change func() error) error {
		t.Helper()
		release, committing := make(chan struct{}), make(chan struct{})
		var once sync.Once
		commitOnce := func() { once.Do(func() { close(committing) }) }
		t.Cleanup(commitOnce) // a failure below must not leave the held transaction open
		h := a.holdPublish(repoKey, name, release, committing)
		<-h.bodyDone
		close(release)
		select {
		case <-h.committed:
		case <-h.done: // a step before the hold refused the publish
			t.Fatalf("the publish before the change: %v", h.err)
		}
		answer := make(chan error, 1)
		go func() { answer <- change() }()
		waitFor(t, "the change waiting for the publish's commit", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		commitOnce()
		<-h.done
		if h.err != nil {
			t.Fatalf("the publish: %v", h.err)
		}
		return <-answer
	}
	// asked holds the change to have seen the committed name: unchecked behind a remote member no guard asks, or shadowed where
	// the claim that decided it goes.
	asked := func(t *testing.T, err error, name string) {
		t.Helper()
		e, ok := errs.As(err)
		named := ok && (slicesContain(e.Extensions["unchecked"], name) || slicesContain(e.Extensions["shadowed"], name))
		if !named || e.Code != errs.CodeShadowingUnconfirmed {
			t.Fatalf("the change answered %v: want 409 shadowing_unconfirmed naming %s, which the publish committed", err, name)
		}
	}
	patch := func(key, body string) func() error {
		return func() error {
			_, err := a.svc.Patch(ctx, caller, qr(key), repository.MatchAny(), mergePatch(body))
			return err
		}
	}
	claims := func(key string, patterns ...string) func() error {
		return func() error {
			in := repository.ClaimInput{Claims: []repository.ClaimEntry{}}
			for _, p := range patterns {
				in.Claims = append(in.Claims, repository.ClaimEntry{Pattern: p})
			}
			_, err := a.svc.PutClaims(ctx, caller, qr(key), repository.MatchAny(), in, allowGlobal)
			return err
		}
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("R-REPO-048 a first publish into a member of a virtual repository whose patterns widen before the commit is refused", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-v-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("cfg-v-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-v", "virtual", "pkgfmt", `"excludePatterns":["cfg-v-pkg"],"virtual":{"members":["cfg-v-local","cfg-v-remote"]}`)
		a.settled(e, "cfg-v-local", "cfg-v-remote", "cfg-v")
		h := during(t, "cfg-v-local", "cfg-v-pkg", patch("cfg-v", `{"excludePatterns":null}`))
		refused(t, h, "cfg-v-local", "cfg-v-pkg")
	})

	t.Run("R-REPO-048 a first publish into a repository whose own patterns widened after its check is refused", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-own-local", "local", "pkgfmt", `"local":{"autoClaim":false},"excludePatterns":["cfg-own-pkg"]`)
		a.mustCreate("cfg-own-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-own-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-own-local","cfg-own-remote"]}`)
		a.settled(e, "cfg-own-local", "cfg-own-remote", "cfg-own-v")
		// The change commits between the check and the transaction. The body here is the publish's without the hold.
		repo, err := a.reader.ByName(ctx, qr("cfg-own-local"))
		must(t, err)
		checked := a.publishChecked(repo, "cfg-own-pkg")
		must(t, patch("cfg-own-local", `{"excludePatterns":null}`)())
		err = a.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			if _, err := ptx.Exec(ctx, `WITH p AS (INSERT INTO packages (repo_id, name, display_name)
			        SELECT id, $2, $2 FROM repositories WHERE key = $1 RETURNING id)
			        INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) SELECT id, '1.0.0', '1.0.0', '\x01'::bytea, false FROM p`, "cfg-own-local", "cfg-own-pkg"); err != nil {
				return err
			}
			_, err := a.routing.AutoClaim(ctx, tx, repo, "cfg-own-pkg", repository.OwnName, caller, checked)
			return err
		})
		refused(t, &heldPublish{err: err, attempts: 1}, "cfg-own-local", "cfg-own-pkg")
	})

	// A remote repository has no patterns of its own (its delivery rules say what it delivers, R-CUR-002); what makes it take part
	// is its switch, which an administrator's switch-on of a well-known repository (R-REPO-068) writes the same way.
	t.Run("R-REPO-048 a first publish into a member of a virtual repository whose remote member is switched on before the commit is refused", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-r-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("cfg-r-remote", "remote", "pkgfmt", `"disabled":true`)
		a.mustCreate("cfg-r-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-r-local","cfg-r-remote"]}`)
		a.settled(e, "cfg-r-local", "cfg-r-remote", "cfg-r-v")
		h := during(t, "cfg-r-local", "cfg-r-pkg", patch("cfg-r-remote", `{"disabled":false}`))
		refused(t, h, "cfg-r-local", "cfg-r-pkg")
	})

	t.Run("R-REPO-048 a switch-on of a remote member that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-rw-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("cfg-rw-remote", "remote", "pkgfmt", `"disabled":true`)
		a.mustCreate("cfg-rw-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-rw-local","cfg-rw-remote"]}`)
		// A second virtual repository lists both: the step meets the remote member twice and confirms it once.
		a.mustCreate("cfg-rw-v2", "virtual", "pkgfmt", `"virtual":{"members":["cfg-rw-remote","cfg-rw-local"]}`)
		a.settled(e, "cfg-rw-local", "cfg-rw-remote", "cfg-rw-v", "cfg-rw-v2")
		asked(t, meets(t, "cfg-rw-local", "cfg-rw-pkg", patch("cfg-rw-remote", `{"disabled":false}`)), "cfg-rw-pkg")
	})

	// A virtual repository that is off is in no exposure set, yet the publish holds its row too (VirtualsAbove): the change that enables it
	// meets the publish or refuses it, as a change of one that is on does.
	t.Run("R-REPO-048 a first publish into a member of a virtual repository that is switched on before the commit is refused", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-on-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("cfg-on-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-on-v", "virtual", "pkgfmt", `"disabled":true,"virtual":{"members":["cfg-on-local","cfg-on-remote"]}`)
		a.settled(e, "cfg-on-local", "cfg-on-remote", "cfg-on-v")
		h := during(t, "cfg-on-local", "cfg-on-pkg", patch("cfg-on-v", `{"disabled":false}`))
		refused(t, h, "cfg-on-local", "cfg-on-pkg")
	})

	t.Run("R-REPO-048 a switch-on of a virtual repository that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-onw-local", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("cfg-onw-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-onw-v", "virtual", "pkgfmt", `"disabled":true,"virtual":{"members":["cfg-onw-local","cfg-onw-remote"]}`)
		a.settled(e, "cfg-onw-local", "cfg-onw-remote", "cfg-onw-v")
		asked(t, meets(t, "cfg-onw-local", "cfg-onw-pkg", patch("cfg-onw-v", `{"disabled":false}`)), "cfg-onw-pkg")
	})

	t.Run("R-REPO-048 a first publish of a name the repository's own claim covers is refused when the claim is removed before the commit, and commits with local.autoClaim off while it stays", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-own-claim", "local", "pkgfmt", "")
		a.mustCreate("cfg-off-claim", "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate("cfg-claim-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-claim-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-own-claim","cfg-off-claim","cfg-claim-remote"]}`)
		must(t, claims("cfg-own-claim", "cfg-claim-pkg")())
		must(t, claims("cfg-off-claim", "cfg-off-pkg")())
		a.settled(e, "cfg-own-claim", "cfg-off-claim", "cfg-claim-remote", "cfg-claim-v")
		a.claimed("cfg-claim-pkg")
		a.claimed("cfg-off-pkg")
		h := during(t, "cfg-own-claim", "cfg-claim-pkg", claims("cfg-own-claim"))
		refused(t, h, "cfg-own-claim", "cfg-claim-pkg")
		open := make(chan struct{})
		close(open)
		kept := a.holdPublish("cfg-off-claim", "cfg-off-pkg", open, nil)
		<-kept.done
		if kept.err != nil || heldPackages(e, "cfg-off-claim", "cfg-off-pkg") != 1 {
			t.Fatalf("a first publish of a name the repository's claim covers, with local.autoClaim off: %v", kept.err)
		}
	})

	// What approves a name whose check no longer holds is a claim of the repository that covers it at the commit: a first publish's exact
	// claim, a prefix claimed by hand, and a claim the same transaction writes after the step.
	t.Run("R-REPO-048 a first copy whose virtual repository gains a remote member before the commit commits only while a claim of the repository covers the name", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-cov-local", "local", "pkgfmt", "")
		a.mustCreate("cfg-cov-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-cov-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-cov-local"]}`)
		a.settled(e, "cfg-cov-local", "cfg-cov-remote", "cfg-cov-v")
		repo, err := a.reader.ByName(ctx, qr("cfg-cov-local"))
		must(t, err)
		const auto, pending, other = "cfg-cov-auto", "cfg-cov-pending", "cfg-cov-other"
		stale := map[string]repository.ShadowBasis{}
		for _, name := range []string{auto, "cfg-cov-by/hand", pending, other} {
			stale[name] = a.publishChecked(repo, name)
		}
		claim := func(ctx context.Context, tx meta.Tx, name string, origin repository.NameOrigin, checked repository.ShadowBasis, want bool) error {
			res, err := a.routing.AutoClaim(ctx, tx, repo, name, origin, caller, checked)
			if err == nil && res.Created != want {
				err = fmt.Errorf("the auto claim of %s: %s, want created %v", name, res, want)
			}
			return err
		}
		must(t, a.db.InTx(ctx, func(tx meta.Tx) error { return claim(ctx, tx, auto, repository.OwnName, stale[auto], true) }))
		must(t, claims("cfg-cov-local", "cfg-cov-by/*")())
		must(t, patch("cfg-cov-v", `{"virtual":{"members":["cfg-cov-local","cfg-cov-remote"]}}`)())
		a.settled(e, "cfg-cov-v")
		fresh := a.publishChecked(repo, pending) // the claim's own publish is checked on the new configuration

		err = a.db.InTx(ctx, func(tx meta.Tx) error {
			for _, name := range []string{auto, "cfg-cov-by/hand"} {
				if err := claim(ctx, tx, name, repository.FetchedName, stale[name], false); err != nil {
					return err
				}
			}
			if err := claim(ctx, tx, pending, repository.OwnName, fresh, true); err != nil {
				return err
			}
			return claim(ctx, tx, pending, repository.FetchedName, stale[pending], false)
		})
		if err != nil {
			t.Fatalf("the copies of names the repository's claims cover: %v", err)
		}
		err = a.db.InTx(ctx, func(tx meta.Tx) error { return claim(ctx, tx, other, repository.FetchedName, stale[other], false) })
		refused(t, &heldPublish{err: err, attempts: 1}, "cfg-cov-local", other)
	})

	// The step shares the configuration lock of the claims, which every write of claims takes exclusively first (Q-REPO-624): the
	// removal of the claim that approved the publish waits for the commit and then sees the name.
	t.Run("R-REPO-048 a write of the repository's own claims that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-ownw-claim", "local", "pkgfmt", "")
		a.mustCreate("cfg-ownw-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-ownw-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-ownw-claim","cfg-ownw-remote"]}`)
		must(t, claims("cfg-ownw-claim", "cfg-ownw-pkg")())
		a.settled(e, "cfg-ownw-claim", "cfg-ownw-remote", "cfg-ownw-v")
		a.claimed("cfg-ownw-pkg")
		asked(t, meets(t, "cfg-ownw-claim", "cfg-ownw-pkg", claims("cfg-ownw-claim")), "cfg-ownw-pkg")
	})

	t.Run("R-REPO-048 a first publish of a name another member's claim keeps from the remote member is refused when the claim is removed before the commit", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-m-local", "local", "pkgfmt", "")
		a.mustCreate("cfg-m-owner", "local", "pkgfmt", "")
		a.mustCreate("cfg-m-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-m-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-m-local","cfg-m-owner","cfg-m-remote"]}`)
		must(t, claims("cfg-m-owner", "cfg-m-pkg")())
		a.settled(e, "cfg-m-local", "cfg-m-owner", "cfg-m-remote", "cfg-m-v")
		a.claimed("cfg-m-pkg")
		h := during(t, "cfg-m-local", "cfg-m-pkg", claims("cfg-m-owner"))
		refused(t, h, "cfg-m-local", "cfg-m-pkg")
	})

	t.Run("R-REPO-048 a write of another member's claims that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.mustCreate("cfg-mw-local", "local", "pkgfmt", "")
		a.mustCreate("cfg-mw-owner", "local", "pkgfmt", "")
		a.mustCreate("cfg-mw-remote", "remote", "pkgfmt", "")
		a.mustCreate("cfg-mw-v", "virtual", "pkgfmt", `"virtual":{"members":["cfg-mw-local","cfg-mw-owner","cfg-mw-remote"]}`)
		must(t, claims("cfg-mw-owner", "cfg-mw-pkg")())
		a.settled(e, "cfg-mw-local", "cfg-mw-owner", "cfg-mw-remote", "cfg-mw-v")
		a.claimed("cfg-mw-pkg")
		asked(t, meets(t, "cfg-mw-local", "cfg-mw-pkg", claims("cfg-mw-owner")), "cfg-mw-pkg")
	})

	// A pin rule that selects the name and names only the local member keeps the remote member from it, so the check finds nothing
	// exposed; the rule's removal lets the remote member serve the name beside the local one.
	pinned := func(v, local, remote, name string) {
		a.mustCreate(local, "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate(remote, "remote", "pkgfmt", "")
		a.mustCreate(v, "virtual", "pkgfmt", `"virtual":{"members":["`+local+`","`+remote+`"],"pinning":{"rules":[{"packages":["`+name+`"],"members":["`+local+`"]}]}}`)
		a.settled(e, local, remote, v)
	}
	unpin := func(v string) func() error { return patch(v, `{"virtual":{"pinning":{"rules":[]}}}`) }

	t.Run("R-REPO-048 a first publish into a member of a virtual repository whose pin rule for the name goes before the commit is refused", func(t *testing.T) {
		pinned("cfg-pin-v", "cfg-pin-local", "cfg-pin-remote", "cfg-pin-pkg")
		h := during(t, "cfg-pin-local", "cfg-pin-pkg", unpin("cfg-pin-v"))
		refused(t, h, "cfg-pin-local", "cfg-pin-pkg")
	})

	t.Run("R-REPO-048 a change of pin rules that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		pinned("cfg-pinw-v", "cfg-pinw-local", "cfg-pinw-remote", "cfg-pinw-pkg")
		asked(t, meets(t, "cfg-pinw-local", "cfg-pinw-pkg", unpin("cfg-pinw-v")), "cfg-pinw-pkg")
	})

	// A global claim of a repository that no virtual repository lists keeps the name from the remote member, so the check finds
	// nothing exposed; the delete of that repository takes the claim out of routing with the row (Q-REPO-530). The delete changes no
	// version the step compares: the step holds the claim's repository FOR KEY SHARE, which the delete takes FOR UPDATE.
	owned := func(t *testing.T, v, local, owner, remote, name string) {
		a.mustCreate(local, "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate(owner, "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate(remote, "remote", "pkgfmt", "")
		a.mustCreate(v, "virtual", "pkgfmt", `"virtual":{"members":["`+local+`","`+remote+`"]}`)
		in := repository.ClaimInput{Claims: []repository.ClaimEntry{{Pattern: name, Scope: repository.ScopeGlobal}}}
		_, err := a.svc.PutClaims(ctx, caller, qr(owner), repository.MatchAny(), in, allowGlobal)
		must(t, err)
		a.settled(e, local, owner, remote, v)
		a.claimed(name)
	}
	deleted := func(key string) func() error {
		return func() error {
			_, err := a.svc.Delete(ctx, caller, qr(key), false)
			return err
		}
	}

	t.Run("R-REPO-048 a first publish of a name another repository's global claim keeps from the remote member is refused when that repository is deleted before the commit", func(t *testing.T) {
		owned(t, "cfg-del-v", "cfg-del-local", "cfg-del-owner", "cfg-del-remote", "cfg-del-pkg")
		h := during(t, "cfg-del-local", "cfg-del-pkg", deleted("cfg-del-owner"))
		refused(t, h, "cfg-del-local", "cfg-del-pkg")
	})

	t.Run("R-REPO-048 the delete of the repository whose global claim keeps the name from the remote member that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		owned(t, "cfg-delw-v", "cfg-delw-local", "cfg-delw-owner", "cfg-delw-remote", "cfg-delw-pkg")
		asked(t, meets(t, "cfg-delw-local", "cfg-delw-pkg", deleted("cfg-delw-owner")), "cfg-delw-pkg")
	})

	// A preset repository of the project upstream is switched on by an administrator's operation (R-REPO-073: one, or Switch all on),
	// which writes the repository's switch with the product's caller and runs the shadowing check of its own around the write.
	switchOn := func(key string) func() error {
		return func() error {
			_, err := a.svc.SetUpstreamState(ctx, caller, key, true)
			return err
		}
	}
	// beside creates a local repository and a virtual repository that lists it beside the well-known repositories of keys.
	beside := func(v, local string, keys ...string) {
		members := `"` + local + `"`
		for _, k := range keys {
			members += `,"upstream/` + k + `"`
		}
		a.mustCreate(local, "local", "pkgfmt", `"local":{"autoClaim":false}`)
		a.mustCreate(v, "virtual", "pkgfmt", `"virtual":{"members":[`+members+`]}`)
		a.settled(e, local, v)
	}

	// Switch all on switches on every preset that is off: each pair of these subtests creates the presets it switches, and a
	// refused switch leaves its presets off for the next. The second preset of a pair is created first, so its id is the lower one
	// and its key the later one.
	t.Run("R-REPO-048 a first publish into a member of a virtual repository whose well-known members Switch all on turns on before the commit is refused", func(t *testing.T) {
		a := a.at(t)
		a.preset("cfg-all-b")
		a.preset("cfg-all-a")
		beside("cfg-all-v", "cfg-all-local", "cfg-all-a", "cfg-all-b")
		h := during(t, "cfg-all-local", "cfg-all-pkg", a.switchAllOn)
		refused(t, h, "cfg-all-local", "cfg-all-pkg")
	})

	t.Run("R-REPO-048 Switch all on that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		a := a.at(t)
		a.preset("cfg-allw-b")
		a.preset("cfg-allw-a")
		beside("cfg-allw-v", "cfg-allw-local", "cfg-allw-a", "cfg-allw-b")
		asked(t, meets(t, "cfg-allw-local", "cfg-allw-pkg", a.switchAllOn), "cfg-allw-pkg")
	})

	t.Run("R-REPO-048 a first publish into a member of a virtual repository whose well-known member is switched on before the commit is refused", func(t *testing.T) {
		a := a.at(t)
		a.preset("cfg-one")
		beside("cfg-one-v", "cfg-one-local", "cfg-one")
		h := during(t, "cfg-one-local", "cfg-one-pkg", switchOn("cfg-one"))
		refused(t, h, "cfg-one-local", "cfg-one-pkg")
	})

	t.Run("R-REPO-048 a switch-on of a well-known repository that meets a first publish in its pre-commit step waits for the commit and asks to confirm the shadowing of the name", func(t *testing.T) {
		a := a.at(t)
		a.preset("cfg-onew")
		beside("cfg-onew-v", "cfg-onew-local", "cfg-onew")
		asked(t, meets(t, "cfg-onew-local", "cfg-onew-pkg", switchOn("cfg-onew")), "cfg-onew-pkg")
	})

	// The pre-commit step of a first publish shares the settings of the remote members in id order. A bulk operation over the presets
	// that took them exclusively in key order could hold one the step wants while waiting for one the step holds, a cycle PostgreSQL
	// breaks only after its deadlock timeout by aborting one side. Held at the preset of the lower id, the bulk holds no other lock
	// of the pair, whose key comes first.
	t.Run("R-REPO-048 the bulk operations of the project upstream take the locks of the settings in the order of a first publish's pre-commit step", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.preset("cfg-lock-b")
		a.preset("cfg-lock-a")
		id := func(key string) int64 {
			return e.scalar(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, wellknown.ProjectKey, key)
		}
		low, high := id("cfg-lock-b"), id("cfg-lock-a")
		level := func(level string) func() error {
			return func() error {
				return a.db.InTx(ctx, func(tx meta.Tx) error {
					_, _, err := a.svc.SetAllUpstreamVisibilityTx(ctx, tx, caller, level)
					return err
				})
			}
		}
		for name, bulk := range map[string]func() error{"Switch all on": a.switchAllOn, "Set the level of all": level("private")} {
			// as the step of a publish whose basis holds that member
			release := testenv.HoldLocks(t, e.db, `SELECT pg_advisory_xact_lock_shared(9, $1::int)`, low)
			answer := make(chan error, 1)
			go func() { answer <- bulk() }()
			waitFor(t, name+" waiting for the held settings", 10*time.Second, func() bool {
				return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
			})
			free := e.scalar(`SELECT pg_try_advisory_xact_lock_shared(9, $1::int)::int`, high)
			release()
			<-answer // what the bulk answers is the other subtests'; the order of its locks is this one's
			if free != 1 {
				t.Fatalf("%s holds the settings of the preset of the higher id while it waits for those of the lower id", name)
			}
		}

		// Then the rows, in id order as well and after the settings of both.
		release := testenv.HoldLocks(t, e.db, `SELECT 1 FROM quader.repositories WHERE id = $1 FOR SHARE`, low)
		answer := make(chan error, 1)
		go func() { answer <- level("internal")() }()
		waitFor(t, "the bulk waiting for the held row", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype IN ('transactionid', 'tuple')`) > 0
		})
		settings := e.settingsLocks("cfg-lock-a", "ExclusiveLock", true) + e.settingsLocks("cfg-lock-b", "ExclusiveLock", true)
		free := a.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			_, err := ptx.Exec(ctx, `SELECT id FROM repositories WHERE id = $1 FOR SHARE NOWAIT`, high)
			return err
		})
		release()
		err := <-answer
		if free != nil {
			t.Fatalf("the bulk holds the row of the preset of the higher id while it waits for that of the lower id: %v", free)
		}
		if settings != 2 {
			t.Fatalf("the bulk holds the settings of %d of 2 presets while it waits for a row", settings)
		}
		if err != nil {
			t.Fatalf("the bulk after the held row was released: %v", err)
		}
	})

	// The cascade of a lowered project (R-AUTHZ-033 rule 3) writes no key of the rows it lowers: it takes them FOR NO KEY UPDATE,
	// which the FOR KEY SHARE of a first publish's pre-commit step on its remote members and claim owners never waits for, and in
	// id order. The rows are written so that both the heap and the key order put the higher id first.
	t.Run("R-REPO-048 R-AUTHZ-033 the lowering of a project's level does not wait for a first publish's pre-commit step and takes its repositories in id order", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		e.exec(`INSERT INTO project (id, key, display_name, visibility) VALUES (gen_random_uuid(), 'cfg-low', 'cfg-low', 'internal')`)
		for _, key := range []string{"low-b", "low-a"} {
			if _, err := a.svc.Create(ctx, caller, "cfg-low", doc(key, "local", "pkgfmt", "")); err != nil {
				t.Fatalf("create %s: %v", key, err)
			}
		}
		id := func(key string) int64 {
			return e.scalar(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'cfg-low' AND r.key = $1`, key)
		}
		low, high := id("low-b"), id("low-a")
		for _, rid := range []int64{high, low} {
			e.exec(`UPDATE repositories SET visibility_artifacts = 'internal' WHERE id = $1`, rid)
		}
		var project string
		if err := a.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			return ptx.QueryRow(ctx, `SELECT id::text FROM project WHERE key = 'cfg-low'`).Scan(&project)
		}); err != nil {
			t.Fatal(err)
		}
		errRollBack := errors.New("rolled back by the test")
		// lower runs the cascade to private and rolls it back; a lock it waits for longer than the bound fails it.
		lower := func() (int, error) {
			var n int
			err := a.db.InTx(ctx, func(tx meta.Tx) error {
				ptx, _ := postgres.Unwrap(tx)
				if _, err := ptx.Exec(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
					return err
				}
				rows, err := q.New(ptx).ProjectLowerRepositories(ctx, q.ProjectLowerRepositoriesParams{ProjectID: project, Level: "private"})
				if err != nil {
					return err
				}
				n = len(rows)
				return errRollBack
			})
			if errors.Is(err, errRollBack) {
				err = nil
			}
			return n, err
		}

		releaseLow, releaseHigh := a.holdRow(low, "FOR KEY SHARE"), a.holdRow(high, "FOR KEY SHARE") // as publishes' steps
		n, err := lower()
		releaseLow()
		releaseHigh()
		if err != nil || n != 2 {
			t.Fatalf("the lowering beside the rows a first publish's step holds lowered %d of 2: %v", n, err)
		}

		release := a.holdRow(low, "FOR NO KEY UPDATE") // as a write of that repository
		answer := make(chan error, 1)
		go func() {
			_, err := lower()
			answer <- err
		}()
		waitFor(t, "the lowering waiting for the held row", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		taken := a.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			_, err := ptx.Exec(ctx, `SELECT id FROM repositories WHERE id = $1 FOR NO KEY UPDATE NOWAIT`, high)
			return err
		})
		release()
		if err := <-answer; err != nil {
			t.Fatalf("the lowering after the held row was released: %v", err)
		}
		if taken != nil {
			t.Fatalf("the lowering holds the repository of the higher id while it waits for the one of the lower id: %v", taken)
		}
	})

	// The lowering holds the project FOR UPDATE and the delete takes virtual repositories in key order after its own row: a delete
	// that took its row first could hold a row the lowering waits for while it waits for one the lowering holds. It takes the
	// project FOR SHARE first, as every update does, and waits there.
	t.Run("R-REPO-013 R-AUTHZ-033 a delete takes its project before the repository, as the lowering of the project's level orders its locks", func(t *testing.T) {
		e := e.at(t)
		held, end, done := make(chan error, 1), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(done)
			_ = a.db.InTx(ctx, func(tx meta.Tx) error {
				ptx, _ := postgres.Unwrap(tx)
				_, err := ptx.Exec(ctx, `SELECT id FROM project WHERE key = 'cfg-low' FOR UPDATE`) // as the lowering does
				held <- err
				if err == nil {
					<-end
				}
				return err
			})
		}()
		var once sync.Once
		release := func() { once.Do(func() { close(end); <-done }) }
		t.Cleanup(release)
		if err := <-held; err != nil {
			t.Fatal(err)
		}
		answer := make(chan error, 1)
		go func() {
			_, err := a.svc.Delete(ctx, caller, qname.Repo{Project: "cfg-low", Key: "low-b"}, false)
			answer <- err
		}()
		waitFor(t, "the delete waiting for the project", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		taken := a.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			_, err := ptx.Exec(ctx, `SELECT id FROM repositories r WHERE r.key = 'low-b' AND r.project_id = (SELECT id FROM project WHERE key = 'cfg-low') FOR UPDATE NOWAIT`)
			return err
		})
		release()
		if err := <-answer; err != nil {
			t.Fatalf("the delete after the project was released: %v", err)
		}
		if taken != nil {
			t.Fatalf("the delete holds the repository while it waits for its project: %v", taken)
		}
	})
}

// heldChange is a configuration change under the shadowing check whose transaction stays open once the change went through, so what it
// stores is committed only when release is called, which returns the change's answer.
func (r *replica) heldChange(change func(tx meta.Tx, c repository.Caller) error) (release func() error) {
	r.t.Helper()
	through, end, answer := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	wentThrough := sync.OnceFunc(func() { close(through) })
	go func() {
		answer <- r.svc.WithShadowing(context.Background(), caller, func(c repository.Caller) error {
			return r.db.InTx(context.Background(), func(tx meta.Tx) error {
				if err := change(tx, c); err != nil {
					return err
				}
				wentThrough()
				<-end
				return nil
			})
		})
	}()
	release = sync.OnceValue(func() error { close(end); return <-answer })
	r.t.Cleanup(func() { _ = release() }) // a failure must not leave the transaction open
	select {
	case <-through:
	case err := <-answer:
		answer <- err
		r.t.Fatalf("the first change: %v", err)
	}
	return release
}

// TestR_REPO_048_ChangesOfTheRoutingRunOneAfterTheOther: a change whose shadowing check compares the routing waits for the commit of
// another one, whichever repositories the two change, and compares with what that one stored; one that moves no routing, and a first
// publish, wait for neither (R-REPO-048 "Configuration changes", R-ARCH-017). Integration tier, under 3 s, a few rows, no content.
func TestR_REPO_048_ChangesOfTheRoutingRunOneAfterTheOther(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("routing-changes", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	ctx := context.Background()
	batch := func(patches map[string]string) func(meta.Tx, repository.Caller) error {
		var updates []repository.BatchUpdate
		for _, key := range slices.Sorted(maps.Keys(patches)) {
			updates = append(updates, repository.BatchUpdate{Key: key, Pre: repository.MatchAny(), Apply: mergePatch(patches[key])})
		}
		return func(tx meta.Tx, c repository.Caller) error {
			_, err := a.svc.BatchUpdateTx(ctx, tx, c, "it", updates, repository.BatchConfirm{})
			return err
		}
	}
	patch := func(key, body string) error {
		_, err := a.svc.Patch(ctx, caller, qr(key), repository.MatchAny(), mergePatch(body))
		return err
	}
	// membershipWaits counts the changes that wait for the lock of virtual membership (cluster.ConfigVirtualMembership).
	membershipWaits := func() int64 {
		return e.scalar(`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid = 4 AND objid = 1 AND NOT granted
		                    AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
	}
	// waits runs the change beside the held one: it must wait for the commit of that one. It returns what the change answered then.
	waits := func(t *testing.T, release func() error, change func() error) error {
		t.Helper()
		answer := make(chan error, 1)
		go func() { answer <- change() }()
		waitFor(t, "the second change waiting for the first one", 10*time.Second, func() bool {
			select {
			case err := <-answer:
				t.Fatalf("the second change did not wait for the first one: it answered %v, the first one %v", err, release())
			default:
			}
			return membershipWaits() == 1
		})
		if err := release(); err != nil {
			t.Fatalf("the first change: %v", err)
		}
		return <-answer
	}
	asked := func(t *testing.T, err error, name string) {
		t.Helper()
		e, ok := errs.As(err)
		if !ok || e.Code != errs.CodeShadowingUnconfirmed || !slicesContain(e.Extensions["unchecked"], name) && !slicesContain(e.Extensions["shadowed"], name) {
			t.Fatalf("the second change answered %v: want 409 shadowing_unconfirmed naming %s", err, name)
		}
	}
	// member creates a local repository with one package.
	member := func(t *testing.T, key, name, more string) {
		t.Helper()
		a := a.at(t)
		a.mustCreate(key, "local", "pkgfmt", more)
		e.at(t).exec(`WITH p AS (INSERT INTO packages (repo_id, name, display_name) SELECT id, $2, $2 FROM repositories WHERE key = $1 RETURNING id)
			INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) SELECT id, '1.0.0', '1.0.0', '\x01'::bytea, false FROM p`, key, name)
	}

	t.Run("R-REPO-048 the switch-on of a remote member asks about the name that wider patterns of a local member let in before it, and a save of a description and a first publish do not wait", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		member(t, "two-local", "two-pkg", `"local":{"autoClaim":false},"excludePatterns":["two-pkg"]`)
		a.mustCreate("two-remote", "remote", "pkgfmt", `"disabled":true`)
		a.mustCreate("two-v", "virtual", "pkgfmt", `"virtual":{"members":["two-local","two-remote"]}`)
		a.mustCreate("two-other", "local", "pkgfmt", "")
		a.mustCreate("two-other-v", "virtual", "pkgfmt", `"virtual":{"members":["two-other"]}`)
		a.settled(e, "two-local", "two-remote", "two-v", "two-other", "two-other-v")
		release := a.heldChange(batch(map[string]string{"two-local": `{"excludePatterns":null}`}))

		beside := make(chan error, 1)
		go func() {
			if err := patch("two-remote", `{"description":"beside"}`); err != nil {
				beside <- fmt.Errorf("the save of a description: %w", err)
				return
			}
			open := make(chan struct{})
			close(open)
			h := a.holdPublish("two-other", "two-other-pkg", open, nil)
			<-h.done
			beside <- h.err
		}()
		select {
		case err := <-beside:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the save of a description or the first publish waits for a change of the routing")
		}

		asked(t, waits(t, release, func() error { return patch("two-remote", `{"disabled":false}`) }), "two-pkg")
	})

	t.Run("R-REPO-048 the switch-on of a well-known repository asks about the name that wider patterns of a local member let in before it", func(t *testing.T) {
		e := e.at(t)
		a := a.at(t)
		a.preset("two-preset")
		member(t, "two-known", "two-known-pkg", `"local":{"autoClaim":false},"excludePatterns":["two-known-pkg"]`)
		a.mustCreate("two-known-v", "virtual", "pkgfmt", `"virtual":{"members":["two-known","`+wellknown.ProjectKey+`/two-preset"]}`)
		a.settled(e, "two-known", "two-known-v")
		release := a.heldChange(batch(map[string]string{"two-known": `{"excludePatterns":null}`}))
		asked(t, waits(t, release, func() error {
			_, err := a.svc.SetUpstreamState(ctx, caller, "two-preset", true)
			return err
		}), "two-known-pkg")
	})

	t.Run("R-REPO-048 the removal of another member's claim asks about the name that wider patterns of a local member let in before it", func(t *testing.T) {
		a := a.at(t)
		member(t, "two-claim", "two-claim-pkg", `"local":{"autoClaim":false},"excludePatterns":["two-claim-pkg"]`)
		a.mustCreate("two-claim-owner", "local", "pkgfmt", "")
		a.mustCreate("two-claim-remote", "remote", "pkgfmt", "")
		a.mustCreate("two-claim-v", "virtual", "pkgfmt", `"virtual":{"members":["two-claim","two-claim-owner","two-claim-remote"]}`)
		put := func(claims ...repository.ClaimEntry) error {
			_, err := a.svc.PutClaims(ctx, caller, qr("two-claim-owner"), repository.MatchAny(), repository.ClaimInput{Claims: claims}, allowGlobal)
			return err
		}
		if err := put(repository.ClaimEntry{Pattern: "two-claim-pkg"}); err != nil {
			t.Fatal(err)
		}
		release := a.heldChange(batch(map[string]string{"two-claim": `{"excludePatterns":null}`}))
		asked(t, waits(t, release, func() error { return put() }), "two-claim-pkg")
	})

	t.Run("R-REPO-014 R-REPO-048 a batch that widens the patterns of two local members asks about their names beside a remote member switched on before it", func(t *testing.T) {
		a := a.at(t)
		member(t, "two-batch-a", "two-batch-pkg", `"local":{"autoClaim":false},"excludePatterns":["two-batch-pkg"]`)
		member(t, "two-batch-b", "two-batch-other", `"local":{"autoClaim":false},"excludePatterns":["two-batch-other"]`)
		a.mustCreate("two-batch-remote", "remote", "pkgfmt", `"disabled":true`)
		a.mustCreate("two-batch-v", "virtual", "pkgfmt", `"virtual":{"members":["two-batch-a","two-batch-b","two-batch-remote"]}`)
		release := a.heldChange(batch(map[string]string{"two-batch-remote": `{"disabled":false}`}))
		widen := batch(map[string]string{"two-batch-a": `{"excludePatterns":null}`, "two-batch-b": `{"excludePatterns":null}`})
		asked(t, waits(t, release, func() error {
			return a.svc.WithShadowing(ctx, caller, func(c repository.Caller) error {
				return a.db.InTx(ctx, func(tx meta.Tx) error { return widen(tx, c) })
			})
		}), "two-batch-pkg")
	})

	// The save reads the class before it locks the project, which the test holds meanwhile; the lock of virtual membership is held too.
	t.Run("R-REPO-011 R-REPO-018 a save whose repository is created again as a virtual one while it waits runs again and asks for the lock of virtual membership before its row", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("two-again", "local", "pkgfmt", "")
		begin := func(stmt string) pgx.Tx {
			tx, err := admin(t, e.db).Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
			if _, err := tx.Exec(ctx, stmt); err != nil {
				t.Fatal(err)
			}
			return tx
		}
		membership := begin(`SELECT pg_advisory_xact_lock(4, 1)`)
		replacing := begin(`SELECT id FROM quader.project WHERE key = 'it' FOR UPDATE`)
		save := make(chan error, 1)
		go func() { save <- patch("two-again", `{"description":"again"}`) }()
		waitFor(t, "the save waiting for the project", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		if _, err := replacing.Exec(ctx, `DELETE FROM quader.repositories WHERE key = 'two-again'`); err != nil {
			t.Fatal(err)
		}
		if _, err := replacing.Exec(ctx, `INSERT INTO quader.repositories (key, format, class, config, project_id)
			SELECT 'two-again', 'pkgfmt', 'virtual', '{}', id FROM quader.project WHERE key = 'it'`); err != nil {
			t.Fatal(err)
		}
		if err := replacing.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the save waiting for the lock of virtual membership", 10*time.Second, func() bool { return membershipWaits() == 1 })
		free := a.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			_, err := ptx.Exec(ctx, `SELECT id FROM repositories WHERE key = 'two-again' FOR UPDATE NOWAIT`)
			return err
		})
		if err := membership.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-save; err != nil {
			t.Fatalf("the save of the repository created again: %v", err)
		}
		if free != nil {
			t.Fatalf("the save holds the repository while it waits for the lock of virtual membership: %v", free)
		}
		if n := e.scalar(`SELECT count(*) FROM repositories WHERE key = 'two-again' AND class = 'virtual' AND config->>'description' = 'again'`); n != 1 {
			t.Fatal("the save did not store its description")
		}
	})
}

// preset declares a preset repository of the format pkgfmt in the project upstream, switched off, as the reconcile does.
func (r *replica) preset(key string) {
	r.t.Helper()
	r.declared(wellknown.Declaration{
		Key: key, Format: "pkgfmt", Class: catalog.Remote, Kind: wellknown.KindPreset, DisplayName: key,
		URL: "https://" + key + ".example.test/", Level: wellknown.PresetLevel,
	})
}

// declared creates a repository of the project upstream as the reconcile does.
func (r *replica) declared(decl wellknown.Declaration) {
	r.t.Helper()
	if err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
		return r.svc.UpstreamStore(tx).Create(context.Background(), decl)
	}); err != nil {
		r.t.Fatalf("declare %s: %v", decl.Key, err)
	}
}

// switchAllOn runs Switch all on without a confirmation, under the shadowing check as the API runs it.
func (r *replica) switchAllOn() error {
	return r.svc.WithShadowing(context.Background(), caller, func(c repository.Caller) error {
		return r.db.InTx(context.Background(), func(tx meta.Tx) error {
			_, _, err := r.svc.SwitchOnAllUpstreamTx(context.Background(), tx, c)
			return err
		})
	})
}

// holdRow takes the row of a repository in a transaction of its own with the lock mode given and holds it until release is called.
func (r *replica) holdRow(id int64, mode string) (release func()) {
	r.t.Helper()
	held, done, end := make(chan error, 1), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_ = r.db.InTx(context.Background(), func(tx meta.Tx) error {
			ptx, _ := postgres.Unwrap(tx)
			_, err := ptx.Exec(context.Background(), `SELECT id FROM repositories WHERE id = $1 `+mode, id)
			held <- err
			if err == nil {
				<-end
			}
			return err
		})
	}()
	if err := <-held; err != nil {
		r.t.Fatalf("hold row %d %s: %v", id, mode, err)
	}
	var once sync.Once
	release = func() { once.Do(func() { close(end); <-done }) }
	r.t.Cleanup(release)
	return release
}
