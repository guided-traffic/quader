//go:build integration

package backup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/backup/postrestore"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// observingReplayer reports what the schema check of a replica says while the replay runs.
type observingReplayer struct {
	journal.Replayer
	e       *jenv
	during  error
	failing bool
}

func (o *observingReplayer) Replay(ctx context.Context, opts journal.ReplayOptions) (*journal.Summary, error) {
	o.during = o.e.db.CheckSchema(ctx, "0.1.0")
	if o.failing {
		return nil, errors.New("the object store is gone")
	}
	return o.Replayer.Replay(ctx, opts)
}

func (e *jenv) postRestorer(fixups []fixup.Fixup, rp *observingReplayer) *postrestore.PostRestorer {
	return postrestore.New(postrestore.Options{
		DB: e.db, Fixups: fixups, Recorder: e.rec, Margin: time.Minute, Log: quietLog,
		OpenReplayer: func(context.Context, string) (journal.Replayer, error) { return rp, nil },
		ClaimMarkers: func(_ context.Context, installation, incarnation string) ([]string, error) {
			e.claims = append(e.claims, installation+"/"+incarnation)
			return []string{"default"}, nil
		},
	})
}

func countingFixups(n *int) []fixup.Fixup {
	mk := func(name string, order int) fixup.Fixup {
		return fixup.Fixup{Name: name, Order: order, Apply: func(context.Context, meta.Tx, fixup.Env) error { *n++; return nil }}
	}
	return []fixup.Fixup{
		mk("jobs", fixup.OrderJobs), mk("system_state", fixup.OrderSystemState), mk("revisions", fixup.OrderRevisions),
		mk("index_builds", fixup.OrderFormats), mk("index_holds", fixup.OrderIndexHolds),
	}
}

// TestR_HA_025_ReplicasAreHeldUntilThePostRestoreHasReplayed: the schema check of a replica fails with ErrRestoreInProgress
// from the first transaction of post-restore to the last, so no pod serves the restored database's old access in between
// (audit finding H1); a failed replay leaves the marker, and the run is resumed without repeating the clean-up (L3).
func TestR_HA_025_ReplicasAreHeldUntilThePostRestoreHasReplayed(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	restorePoint := time.Now().Add(-time.Second)
	opts := backup.PostRestoreOptions{RestoredTo: restorePoint}
	var cleanups int
	fx := countingFixups(&cleanups)
	if err := e.db.CheckSchema(ctx, "0.1.0"); err != nil {
		t.Fatalf("setup: the schema check must pass before post-restore: %v", err)
	}

	failing := &observingReplayer{Replayer: e.replayer(e.store, e.rec), e: e, failing: true}
	if _, err := e.postRestorer(fx, failing).PostRestore(ctx, opts); err == nil {
		t.Fatal("a failing replay must fail the command")
	}
	if !errors.Is(failing.during, postgres.ErrRestoreInProgress) {
		t.Errorf("during the replay the schema check = %v, want ErrRestoreInProgress", failing.during)
	}
	if err := e.db.CheckSchema(ctx, "0.1.0"); !errors.Is(err, postgres.ErrRestoreInProgress) {
		t.Fatalf("after a failed run the marker must stay: %v", err)
	}
	if cleanups != 5 {
		t.Fatalf("the clean-up ran %d fix-ups, want 5", cleanups)
	}

	// Another restore point while this one is unfinished is refused.
	if _, err := e.postRestorer(fx, failing).PostRestore(ctx, backup.PostRestoreOptions{RestoredTo: restorePoint.Add(-time.Hour)}); err == nil ||
		backup.ExitCode(err) != backup.ExitPrecondition {
		t.Fatalf("another restore point = %v, want a precondition failure", err)
	}

	// The same restore point resumes at the replay: no second clean-up, then the marker goes.
	ok := &observingReplayer{Replayer: e.replayer(e.store, e.rec), e: e}
	rep, err := e.postRestorer(fx, ok).PostRestore(ctx, opts)
	if err != nil {
		t.Fatalf("resumed PostRestore: %v", err)
	}
	if cleanups != 5 || !strings.Contains(strings.Join(rep.Steps, "\n"), "resuming") {
		t.Errorf("the clean-up was repeated (%d fix-ups) or the resume not reported:\n%s", cleanups, strings.Join(rep.Steps, "\n"))
	}
	if !errors.Is(ok.during, postgres.ErrRestoreInProgress) {
		t.Errorf("during the resumed replay the schema check = %v", ok.during)
	}
	if err := e.db.CheckSchema(ctx, "0.1.0"); err != nil {
		t.Fatalf("after the replay and system.restored the replicas must be released: %v", err)
	}
	if n := e.count("SELECT count(*)::text FROM audit_event WHERE action = 'system.restored'"); n != "1" {
		t.Errorf("system.restored written %s times, want 1", n)
	}
	// R-BAK-025, Q-BAK-133: both runs wrote the database's incarnation into the connections' markers, so the replicas the release
	// starts are not refused by their own locations
	facts, err := e.db.SystemFacts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := facts.InstallationID + "/" + facts.Incarnation; len(e.claims) != 2 || e.claims[0] != want || e.claims[1] != want ||
		!strings.Contains(strings.Join(rep.Steps, "\n"), "the markers of 1 connections name the new incarnation") {
		t.Errorf("claims %v, want two of %s; steps:\n%s", e.claims, want, strings.Join(rep.Steps, "\n"))
	}
}

// breakingReplayer writes an audit event as a handler of its replay does, and ends with an error.
type breakingReplayer struct{ write func(context.Context) error }

func (b breakingReplayer) Replay(ctx context.Context, _ journal.ReplayOptions) (*journal.Summary, error) {
	return nil, errors.Join(b.write(ctx), errors.New("the database is gone"))
}

// revoked is the id of a new token whose revocation is in the journal and no longer in the database: what a restore to a time before it
// leaves. The revocation's own event is the newest act the restored database holds.
func (e *jenv) revoked(user string) (id string) {
	e.t.Helper()
	ctx := context.Background()
	id = e.tokenID(e.stack.Token(e.stack.User(user), scope.Default()))
	if _, err := e.tokens.Revoke(ctx, principal.Caller{Actor: audit.Actor{Kind: "admin-cli", Name: "test"}}, id, token.ReasonAdmin); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.shipper.Ship(ctx); err != nil {
		e.t.Fatal(err)
	}
	e.unrevoke(id)
	return id
}

// TestR_HA_054_TheStartOfAReplayIsDecidedOncePerRestorePoint: a --restored-to that lies later than the database starts the replay at the
// newest act the database held before the clean-up, and a later run for the same restore point starts there too, whatever was written in
// between: by a format's hook of a replay that did not finish, which names no one, or by an installation that ran after a run without the
// journal. The report names both times. Integration: PostgreSQL and the stack's bucket, one token and one journal entry a case, about 1 s
// beside its environment.
func TestR_HA_054_TheStartOfAReplayIsDecidedOncePerRestorePoint(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	for i, c := range []struct {
		name  string
		actor audit.Actor
		first func(opts *backup.PostRestoreOptions) // the first run's own options
		ended bool                                  // the first run ends without an error
	}{
		{"a replay that did not finish removed an npm version", audit.Actor{Kind: "anonymous"}, func(*backup.PostRestoreOptions) {}, false},
		{"the installation ran after a run without the journal", audit.Actor{Kind: "admin-cli", Name: "later"}, func(o *backup.PostRestoreOptions) { o.SkipJournal = true }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			id := e.revoked("alice-" + c.actor.Kind)
			write := func(ctx context.Context) error {
				return e.db.InTx(ctx, func(tx meta.Tx) error {
					return e.rec.RecordTx(ctx, tx, audit.Event{
						Type: audit.EventNPMUnpublish, Outcome: audit.Success, Actor: c.actor,
						Details: []byte(`{"package":"left-pad","version":"1.0.0","integrity":"sha512-AA=="}`), Journal: []byte(`{}`),
					})
				})
			}
			restorer := func(rp journal.Replayer) *postrestore.PostRestorer {
				var n int
				return postrestore.New(postrestore.Options{
					DB: e.db, Fixups: countingFixups(&n), Recorder: e.rec, Margin: 5 * time.Second, Log: quietLog,
					OpenReplayer: func(context.Context, string) (journal.Replayer, error) { return rp, nil },
				})
			}
			opts := backup.PostRestoreOptions{RestoredTo: time.Now().Add(time.Duration(i+1) * time.Hour)}
			first := opts
			c.first(&first)
			if _, err := restorer(breakingReplayer{write}).PostRestore(ctx, first); (err == nil) != c.ended {
				t.Fatalf("the first run = %v, want one that ends well: %v", err, c.ended)
			}
			if c.ended {
				if err := write(ctx); err != nil {
					t.Fatal(err)
				}
			}
			// Half an hour after the revocation, far more than the margin; the next case starts from a database without it.
			move := func(by string) {
				t.Helper()
				if n := e.stack.Text(`WITH moved AS (UPDATE audit_event SET occurred_at = occurred_at + $2::text::interval
					WHERE action = 'npm.unpublish' AND actor_type = $1 RETURNING 1) SELECT count(*)::text FROM moved`, c.actor.Kind, by); n != "1" {
					t.Fatalf("setup: %s events of the first run", n)
				}
			}
			move("30 minutes")
			defer move("-30 minutes")
			rep, err := restorer(e.replayer(e.store, e.rec)).PostRestore(ctx, opts)
			if err != nil {
				t.Fatal(err)
			}
			steps := strings.Join(rep.Steps, "\n")
			if !e.revokedAt(id) {
				t.Errorf("the second run skipped the revocation:\n%s", steps)
			}
			if want := "is older than --restored-to (" + opts.RestoredTo.UTC().Format(time.RFC3339) + "): the journal was replayed from it; check the restore point"; !strings.Contains(steps, want) {
				t.Errorf("the report lacks %q:\n%s", want, steps)
			}
		})
	}
}
