//go:build integration

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
)

// heldAutoClaim runs the body of a first publish in a transaction that stays open after the claim was decided: the package
// row (whose foreign key holds the repository's row FOR KEY SHARE, as every publish's body does) and the auto claim. decided
// is closed when the first run decided, and the transaction goes on to its pre-commit step, where the claim is written, once
// release is closed. It stands for a publish whose commit has not begun while another write decides and commits. attempts
// counts the runs of the transaction function: a decision that a commit overtook runs it again.
type heldAutoClaim struct {
	decided  chan struct{}
	done     chan struct{}
	res      repository.AutoClaimResult
	attempts int
	err      error
}

func (r *replica) holdAutoClaim(repoKey, name string, release <-chan struct{}) *heldAutoClaim {
	r.t.Helper()
	h := &heldAutoClaim{decided: make(chan struct{}), done: make(chan struct{})}
	ctx := context.Background()
	repo, err := r.reader.ByName(ctx, qr(repoKey))
	if err != nil {
		r.t.Fatal(err)
	}
	checked := r.checked(repo, name)
	go func() {
		defer close(h.done)
		var once sync.Once
		h.err = r.db.InTx(ctx, func(tx meta.Tx) error {
			h.attempts++
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return errs.E(errs.Internal, errs.CodeInternal, "the transaction is not PostgreSQL's")
			}
			if _, err := ptx.Exec(ctx, `INSERT INTO packages (repo_id, name, display_name) SELECT id, $2, $2 FROM repositories WHERE key = $1`, repoKey, name); err != nil {
				once.Do(func() { close(h.decided) })
				return err
			}
			var err error
			h.res, err = r.routing.AutoClaim(ctx, tx, repo, name, repository.OwnName, caller, checked)
			once.Do(func() { close(h.decided) })
			if err != nil {
				return err
			}
			<-release
			return nil
		})
		once.Do(func() { close(h.decided) })
	}()
	return h
}

// overtakeAutoClaims runs two first publishes that decide on the same committed claims: both decide while neither has
// committed, then the first commits, then the second goes on to its pre-commit step and finds the first's claim there.
func (e *env) overtakeAutoClaims(r *replica, repoA, nameA, repoB, nameB string) (first, second *heldAutoClaim) {
	e.t.Helper()
	release1, release2 := make(chan struct{}), make(chan struct{})
	h1 := r.holdAutoClaim(repoA, nameA, release1)
	<-h1.decided
	h2 := r.holdAutoClaim(repoB, nameB, release2)
	<-h2.decided
	close(release1)
	<-h1.done
	close(release2)
	<-h2.done
	if h1.err != nil || h2.err != nil {
		e.t.Fatalf("the publishes failed: %v, %v", h1.err, h2.err)
	}
	return h1, h2
}

// heldPastChecks is a first publish whose transaction waits after the checks of its pre-commit step, which inserted its claim, and
// before the stage of the repository's rows raises the claims version (Q-REPO-624). checked is closed when the first run got there,
// commit lets every run go on.
type heldPastChecks struct {
	checked  chan struct{}
	commit   chan struct{}
	done     chan struct{}
	res      repository.AutoClaimResult
	attempts int
	err      error
}

func (r *replica) holdPastChecks(repoKey, name string) *heldPastChecks {
	r.t.Helper()
	h := &heldPastChecks{checked: make(chan struct{}), commit: make(chan struct{}), done: make(chan struct{})}
	ctx := context.Background()
	repo, err := r.reader.ByName(ctx, qr(repoKey))
	if err != nil {
		r.t.Fatal(err)
	}
	checked := r.checked(repo, name)
	go func() {
		defer close(h.done)
		var once sync.Once
		h.err = r.db.InTx(ctx, func(tx meta.Tx) error {
			h.attempts++
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return errs.E(errs.Internal, errs.CodeInternal, "the transaction is not PostgreSQL's")
			}
			if _, err := ptx.Exec(ctx, `INSERT INTO packages (repo_id, name, display_name) SELECT id, $2, $2 FROM repositories WHERE key = $1`, repoKey, name); err != nil {
				return err
			}
			var err error
			if h.res, err = r.routing.AutoClaim(ctx, tx, repo, name, repository.OwnName, caller, checked); err != nil {
				return err
			}
			tx.Before(func(context.Context, meta.Tx) error { // after the step AutoClaim registered, before the raise
				once.Do(func() { close(h.checked) })
				<-h.commit
				return nil
			})
			return nil
		})
		once.Do(func() { close(h.checked) })
	}()
	return h
}

func TestAutoClaimConcurrentPublishes(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("auto-race", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})

	t.Run("R-REPO-023 two first publishes of one name into two repositories of one virtual repository create one claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("shared-a", "local", "pkgfmt", "")
		a.mustCreate("shared-b", "local", "pkgfmt", "")
		a.mustCreate("shared-v", "virtual", "pkgfmt", `"virtual":{"members":["shared-a","shared-b"]}`)
		first, second := e.overtakeAutoClaims(a, "shared-a", "contested-name", "shared-b", "contested-name")
		if !first.res.Created || second.res.Created || second.res.Reason != repository.AutoClaimSkipped {
			t.Fatalf("results %+v, %+v: want the first created and the second skipped", first.res, second.res)
		}
		if second.attempts != 2 {
			t.Fatalf("the second publish ran %d times, want 2: its pre-commit step did not see the first's claim", second.attempts)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'contested-name'`); n != 1 {
			t.Fatalf("%d claims of the name, want 1", n)
		}
	})

	t.Run("R-REPO-023 a first publish of a name into a member whose step meets the step of a first publish of the name into another member that inserted its claim waits for that commit and skips the name", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("meet-a", "local", "pkgfmt", "")
		a.mustCreate("meet-b", "local", "pkgfmt", "")
		a.mustCreate("meet-v", "virtual", "pkgfmt", `"virtual":{"members":["meet-a","meet-b"]}`)
		first := a.holdPastChecks("meet-a", "met-name")
		var once sync.Once
		commitFirst := func() { once.Do(func() { close(first.commit) }) }
		t.Cleanup(func() { commitFirst(); <-first.done }) // a failure below must not leave the held transaction open
		<-first.checked
		open := make(chan struct{})
		close(open)
		second := a.holdAutoClaim("meet-b", "met-name", open)
		// The second step takes the lock of the virtual repository both are members of, which the first holds exclusively
		// (Q-REPO-285, Q-REPO-624); without it the second would insert beside the first's uncommitted claim.
		deadline := time.Now().Add(5 * time.Second)
		for e.lockWaits() == 0 && time.Now().Before(deadline) {
			select {
			case <-second.done:
				deadline = time.Now()
			case <-time.After(10 * time.Millisecond):
			}
		}
		commitFirst()
		<-first.done
		<-second.done
		if first.err != nil || second.err != nil {
			t.Fatalf("the publishes failed: %v, %v", first.err, second.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'met-name'`); n != 1 {
			t.Fatalf("%d claims of the name in two members of one virtual repository, want 1", n)
		}
		if second.res.Created || second.res.Reason != repository.AutoClaimSkipped || second.attempts != 2 {
			t.Fatalf("the second publish %+v in %d runs: want skipped in a second run", second.res, second.attempts)
		}
	})

	t.Run("R-REPO-023 two first publishes of one name into repositories that share no virtual repository both claim it", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("apart-a", "local", "pkgfmt", "")
		a.mustCreate("apart-b", "local", "pkgfmt", "")
		first, second := e.overtakeAutoClaims(a, "apart-a", "apart-name", "apart-b", "apart-name")
		if !first.res.Created || !second.res.Created || second.attempts != 1 {
			t.Fatalf("results %+v, %+v (the second in %d runs): want both created at once", first.res, second.res, second.attempts)
		}
	})

	t.Run("R-REPO-023 two first publishes of different names into a repository one automatic claim below the limit create one claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("nearly-full", "local", "pkgfmt", "")
		e.exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope)
		        SELECT r.id, 'n' || i, 'auto', 'members' FROM repositories r, generate_series(1, $1::int) AS i WHERE r.key = 'nearly-full'`, repository.MaxAutoClaims-1)
		first, second := e.overtakeAutoClaims(a, "nearly-full", "last-slot-a", "nearly-full", "last-slot-b")
		if !first.res.Created || second.res.Created || second.res.Reason != repository.AutoClaimLimit || second.attempts != 2 {
			t.Fatalf("results %+v, %+v (the second in %d runs): want the first created and the second at the limit", first.res, second.res, second.attempts)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'nearly-full'`); n != repository.MaxAutoClaims {
			t.Fatalf("%d claims, want %d", n, repository.MaxAutoClaims)
		}
	})

	t.Run("R-REPO-023 two first publishes of different names into a repository one automatic claim below the limit that both passed their checks create one claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("nearly-full-2", "local", "pkgfmt", "")
		e.exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope)
		        SELECT r.id, 'n' || i, 'auto', 'members' FROM repositories r, generate_series(1, $1::int) AS i WHERE r.key = 'nearly-full-2'`, repository.MaxAutoClaims-1)
		// Both steps check and insert their claim before either raises the claims version (Q-REPO-624): the raise of the
		// second finds the first's, and the count, past the limit, runs it again.
		first, second := a.holdPastChecks("nearly-full-2", "both-checked-a"), a.holdPastChecks("nearly-full-2", "both-checked-b")
		<-first.checked
		<-second.checked
		close(first.commit)
		<-first.done
		close(second.commit)
		<-second.done
		if first.err != nil || second.err != nil {
			t.Fatalf("the publishes failed: %v, %v", first.err, second.err)
		}
		if !first.res.Created || second.res.Created || second.res.Reason != repository.AutoClaimLimit || second.attempts != 2 {
			t.Fatalf("results %+v, %+v (the second in %d runs): want the first created and the second at the limit", first.res, second.res, second.attempts)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'nearly-full-2'`); n != repository.MaxAutoClaims {
			t.Fatalf("%d claims, want %d", n, repository.MaxAutoClaims)
		}
	})

	t.Run("R-REPO-023 first publishes of different names into one repository run their pre-commit checks side by side", func(t *testing.T) {
		a := a.at(t)
		a.mustCreate("side-by-side", "local", "pkgfmt", "")
		// The first holds its transaction open after its checks inserted its claim; the second's checks and insert must not wait
		// for it (Q-REPO-624). Only the raise of the claims version, after both, orders them.
		first, second := a.holdPastChecks("side-by-side", "side-a"), a.holdPastChecks("side-by-side", "side-b")
		t.Cleanup(func() {
			for _, h := range []*heldPastChecks{first, second} {
				select {
				case <-h.commit:
				default:
					close(h.commit)
				}
			}
		})
		select {
		case <-second.checked:
		case <-time.After(10 * time.Second):
			t.Fatal("the second publish's checks waited for the first publish's open pre-commit step")
		}
		<-first.checked
		close(second.commit)
		<-second.done
		close(first.commit)
		<-first.done
		if first.err != nil || second.err != nil || !first.res.Created || !second.res.Created || first.attempts != 1 || second.attempts != 1 {
			t.Fatalf("results %+v in %d runs, %+v in %d runs: %v, %v; want both created at once", first.res, first.attempts, second.res, second.attempts, first.err, second.err)
		}
	})

	t.Run("R-REPO-023 a first publish whose transaction is still open holds no lock: a first publish into the same repository commits meanwhile", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("busy-local", "local", "pkgfmt", "")
		a.mustCreate("busy-v", "virtual", "pkgfmt", `"virtual":{"members":["busy-local"]}`)
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdAutoClaim("busy-local", "busy-first", release)
		<-h.decided
		other := make(chan error, 1)
		go func() {
			res, err := a.autoClaim("busy-local", "busy-second")
			if err == nil && !res.Created {
				err = errs.E(errs.Internal, errs.CodeInternal, "the second publish created no claim: "+res.String())
			}
			other <- err
		}()
		select {
		case err := <-other:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the second publish waited for the first one's open transaction")
		}
		releaseOnce()
		<-h.done
		if h.err != nil || !h.res.Created || h.attempts != 1 {
			t.Fatalf("the held publish: %+v in %d runs, %v: want created at once", h.res, h.attempts, h.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'busy-local'`); n != 2 {
			t.Fatalf("%d claims, want 2", n)
		}
	})

	// A virtual repository gains the publishing repository as a member while the first publish is open: the publish decided
	// without the other repositories' claims (or without those of the virtual repository it now shares), and its commit must
	// not take a name that another member's claim covers there.
	joinWhileOpen := func(t *testing.T, local, name, members string) *heldAutoClaim {
		t.Helper()
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdAutoClaim(local, name, release)
		<-h.decided
		if h.err != nil || !h.res.Created {
			t.Fatalf("auto claim %+v, %v: want created, no claim in effect covers the name yet", h.res, h.err)
		}
		// The membership write locks the members FOR SHARE, which the publish's FOR KEY SHARE does not hold back; the
		// session's lock_timeout bounds a wait on it.
		if _, err := a.svc.Patch(context.Background(), caller, qr("join-v"), repository.MatchAny(), mergePatch(`{"virtual":{"members":`+members+`}}`)); err != nil {
			t.Fatalf("the membership change while a first publish into a member is open: %v", err)
		}
		releaseOnce()
		<-h.done
		return h
	}
	a.mustCreate("join-owner", "local", "pkgfmt", "")
	a.mustCreate("join-new", "local", "pkgfmt", "")
	a.mustCreate("join-old", "local", "pkgfmt", "")
	a.mustCreate("join-v", "virtual", "pkgfmt", `"virtual":{"members":["join-owner"]}`)
	a.mustCreate("join-other-v", "virtual", "pkgfmt", `"virtual":{"members":["join-old"]}`)
	if _, err := a.svc.PutClaims(context.Background(), caller, qr("join-owner"), repository.MatchAny(),
		repository.ClaimInput{Claims: []repository.ClaimEntry{{Pattern: "joined-*"}}}, allowGlobal); err != nil {
		t.Fatal(err)
	}

	t.Run("R-REPO-023 a first publish into a repository that joins a virtual repository before its commit skips a name another member claims there", func(t *testing.T) {
		e := e.at(t)
		h := joinWhileOpen(t, "join-new", "joined-new", `["join-owner","join-new"]`)
		if h.err != nil || h.res.Created || h.res.Reason != repository.AutoClaimSkipped || h.attempts != 2 {
			t.Fatalf("auto claim %+v in %d runs, %v: want skipped in a second run, as a member", h.res, h.attempts, h.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'joined-new'`); n != 0 {
			t.Fatalf("%d claims of the name: the publish took it from the claiming member", n)
		}
	})

	t.Run("R-REPO-023 a first publish into a member whose step runs while it joins a second virtual repository skips a name another member claims there", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		ctx := context.Background()
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdAutoClaim("join-old", "joined-old", release)
		<-h.decided
		if h.err != nil || !h.res.Created {
			t.Fatalf("auto claim %+v, %v: want created, no claim in effect covers the name yet", h.res, h.err)
		}
		// The membership change as the service writes it (the lock of virtual membership, the repository locks of the virtual
		// repository and of the member it adds, lockMembers, then the row of virtual_members), left open while the publish runs its
		// pre-commit step: the step shares the added member's repository lock (Q-REPO-624) and waits for the change's commit before it
		// reads the membership.
		conn := admin(t, e.db)
		if _, err := conn.Exec(ctx, "SET search_path TO "+schemaName); err != nil {
			t.Fatal(err)
		}
		change, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = change.Rollback(ctx) }()
		if _, err := change.Exec(ctx, `SELECT pg_advisory_xact_lock(4, 1)`); err != nil { // cluster.ConfigVirtualMembership
			t.Fatal(err)
		}
		// cluster.LockRepository of the saved virtual repository and of the member it adds, exclusively and in id order
		if _, err := change.Exec(ctx, `SELECT pg_advisory_xact_lock(5, id::int) FROM (SELECT id FROM repositories WHERE key IN ('join-v', 'join-old') ORDER BY id) r`); err != nil {
			t.Fatal(err)
		}
		if _, err := change.Exec(ctx, `SELECT id FROM repositories WHERE key IN ('join-owner', 'join-new', 'join-old') ORDER BY id FOR SHARE`); err != nil {
			t.Fatal(err)
		}
		if _, err := change.Exec(ctx, `INSERT INTO virtual_members (virtual_id, position, member_id)
		        SELECT v.id, (SELECT count(*) FROM virtual_members WHERE virtual_id = v.id), m.id
		          FROM repositories v, repositories m WHERE v.key = 'join-v' AND m.key = 'join-old'`); err != nil {
			t.Fatal(err)
		}
		releaseOnce()
		waitFor(t, "the publish's pre-commit step waiting for the membership change", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		if err := change.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		<-h.done
		if h.err != nil || h.res.Created || h.res.Reason != repository.AutoClaimSkipped || h.attempts != 2 {
			t.Fatalf("auto claim %+v in %d runs, %v: want skipped in a second run", h.res, h.attempts, h.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'joined-old'`); n != 0 {
			t.Fatalf("%d claims of the name: the publish took it from the claiming member", n)
		}
	})

	t.Run("R-REPO-023 two first publishes of one name in one transaction create one claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("one-tx", "local", "pkgfmt", "")
		ctx := context.Background()
		repo, err := a.reader.ByName(ctx, qr("one-tx"))
		if err != nil {
			t.Fatal(err)
		}
		before := claimsVersion(e, "one-tx")
		var got []repository.AutoClaimResult
		err = a.db.InTx(ctx, func(tx meta.Tx) error {
			got = got[:0]
			for _, name := range []string{"twice", "twice", "once"} {
				res, err := a.routing.AutoClaim(ctx, tx, repo, name, repository.OwnName, caller, a.checked(repo, name))
				if err != nil {
					return err
				}
				got = append(got, res)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !got[0].Created || got[1].Reason != repository.AutoClaimCovered || !got[2].Created {
			t.Fatalf("results %+v: want created, covered, created", got)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'one-tx'`); n != 2 {
			t.Fatalf("%d claims, want 2", n)
		}
		if after := claimsVersion(e, "one-tx"); after != before+2 {
			t.Fatalf("claims_version %d after %d, want two raises", after, before)
		}
	})

	t.Run("R-REPO-023 a publish that rolls back leaves no claim and no lock", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		a.mustCreate("rolled-a", "local", "pkgfmt", "")
		a.mustCreate("rolled-b", "local", "pkgfmt", "")
		a.mustCreate("rolled-v", "virtual", "pkgfmt", `"virtual":{"members":["rolled-a","rolled-b"]}`)
		ctx := context.Background()
		repo, err := a.reader.ByName(ctx, qr("rolled-a"))
		if err != nil {
			t.Fatal(err)
		}
		errAbort := errs.E(errs.Conflict, errs.CodeConflict, "the publish failed after the claim")
		err = a.db.InTx(ctx, func(tx meta.Tx) error {
			if res, err := a.routing.AutoClaim(ctx, tx, repo, "never-published", repository.OwnName, caller, a.checked(repo, "never-published")); err != nil || !res.Created {
				t.Fatalf("result = %+v, %v", res, err)
			}
			return errAbort
		})
		if err == nil {
			t.Fatal("the transaction committed")
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'never-published'`); n != 0 {
			t.Fatalf("%d claims after the rollback", n)
		}
		if res, err := a.autoClaim("rolled-b", "never-published"); err != nil || !res.Created {
			t.Fatalf("result = %+v, %v", res, err)
		}
	})
}

func TestAutoClaimAndManualClaimOfOneName(t *testing.T) {
	e := newEnv(t)
	a := e.newReplica("manual-race", replicaOpts{poll: 300 * time.Millisecond, catalog: pkgCatalog()})
	a.mustCreate("mixed-a", "local", "pkgfmt", "")
	a.mustCreate("mixed-b", "local", "pkgfmt", "")
	a.mustCreate("mixed-v", "virtual", "pkgfmt", `"virtual":{"members":["mixed-a","mixed-b"]}`)

	t.Run("R-REPO-023 a manual claim committed while a first publish of the name in a sibling member is open makes the publish skip its claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdAutoClaim("mixed-a", "both-ways", release)
		<-h.decided
		if h.err != nil || !h.res.Created {
			t.Fatalf("auto claim %+v, %v", h.res, h.err)
		}
		set, err := a.svc.PutClaims(context.Background(), caller, qr("mixed-b"), repository.MatchAny(),
			repository.ClaimInput{Claims: []repository.ClaimEntry{{Pattern: "both-ways"}}}, allowGlobal)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Warnings) != 0 {
			t.Fatalf("warnings = %+v: the manual write saw a claim the open publish has not written", set.Warnings)
		}
		releaseOnce()
		<-h.done
		if h.err != nil || h.res.Created || h.res.Reason != repository.AutoClaimSkipped {
			t.Fatalf("auto claim %+v, %v: want skipped, the sibling's manual claim covers the name", h.res, h.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims WHERE pattern = 'both-ways'`); n != 1 {
			t.Fatalf("%d claims of the name, want the manual one", n)
		}
	})

	t.Run("R-REPO-023 a manual claims write does not wait for a first publish into the repository that is still open, and the publish keeps the manual claim", func(t *testing.T) {
		a := a.at(t)
		e := e.at(t)
		release := make(chan struct{})
		var once sync.Once
		releaseOnce := func() { once.Do(func() { close(release) }) }
		t.Cleanup(releaseOnce) // a failure below must not leave the held transaction open
		h := a.holdAutoClaim("mixed-a", "held-open", release)
		<-h.decided
		if h.err != nil || !h.res.Created {
			t.Fatalf("auto claim %+v, %v", h.res, h.err)
		}
		// The publish holds the repository's row FOR KEY SHARE and will want the configuration lock the write holds: a write
		// that waited for the row would wait for the publish, until the session's lock_timeout or a deadlock ended it.
		if _, err := a.svc.PutClaims(context.Background(), caller, qr("mixed-a"), repository.MatchAny(),
			repository.ClaimInput{Claims: []repository.ClaimEntry{{Pattern: "held-*"}}}, allowGlobal); err != nil {
			t.Fatalf("the manual claims write while a first publish into the repository is open: %v", err)
		}
		select {
		case <-h.done:
			t.Fatal("the publish ended before it was released")
		default:
		}
		releaseOnce()
		<-h.done
		if h.err != nil || h.res.Reason != repository.AutoClaimCovered || h.attempts != 2 {
			t.Fatalf("auto claim %+v in %d runs, %v: want covered in a second run, the manual claim committed first", h.res, h.attempts, h.err)
		}
		if n := e.scalar(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = 'mixed-a'`); n != 1 {
			t.Fatalf("%d claims of the repository, want the manual one", n)
		}
		if n := e.scalar(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'mixed-a' AND p.name = 'held-open'`); n != 1 {
			t.Fatalf("%d package rows: the publish did not commit", n)
		}
	})
}
