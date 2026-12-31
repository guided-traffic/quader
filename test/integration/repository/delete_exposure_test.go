//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_EP_020_DeletingARepositoryRecordsItsExposureRules: the foreign key removes
// the rules with the repository row, and the delete hook records each one as
// endpoint.exposure.deleted with the cause repository_deleted, with the journal
// entry, in the transaction that removes the row (R-EP-020, Q-EP-25). The deletion
// job (finishDelete) is what runs here; the immediate removal of a virtual
// repository (deleteNow) calls the same hook before it deletes the row. A rule is
// created under a share of the repository's row, so a deletion that meets one
// records it too, and a repository that is being deleted takes none (R-EP-012).
func TestR_EP_020_DeletingARepositoryRecordsItsExposureRules(t *testing.T) {
	e := newStackEnv(t)
	// The worker records the rule events (the job runs there); the web replica
	// only asks for the deletion.
	worker := e.newReplica("h164-worker", stackOpts{role: "worker", poll: 200 * time.Millisecond})
	web := e.newReplica("h164-web", stackOpts{})
	ctx := context.Background()
	const exposureDeleted = "endpoint.exposure.deleted"
	exposureEvents := func() []event { return e.eventsLike(worker.Name, exposureDeleted) }

	rule := func(repo, endpoint, name string) {
		e.exec(`INSERT INTO endpoint_exposure_rule (id, endpoint, name, repo_id)
		        SELECT gen_random_uuid(), $1, $2, id FROM repositories WHERE key = $3`, endpoint, name, repo)
	}
	check := func(t *testing.T, ev event, endpoint, name, repo string) {
		t.Helper()
		var d map[string]any
		if err := json.Unmarshal([]byte(ev.Details), &d); err != nil {
			t.Fatal(err)
		}
		if d["endpoint"] != endpoint || d["name"] != name || d["repository"] != repo || d["cause"] != "repository_deleted" {
			t.Errorf("details = %v", d)
		}
		if e, _ := d["epoch"].(float64); e < 1 {
			t.Errorf("epoch = %v", d["epoch"])
		}
		// The journal entry carries the event's id, written in the same transaction
		// (R-EP-020). The worker ships it, so it is in the outbox or in the store.
		var ids []string
		for _, j := range e.stack.Journal(t, exposureDeleted) {
			ids = append(ids, j.ID)
		}
		if e.scalar(`SELECT count(*) FROM audit_event a WHERE a.id::text = ANY($1::text[])
			AND a.action = $2 AND a.repository = $3 AND a.details->>'name' = $4`, ids, exposureDeleted, ev.Subject, name) < 1 {
			t.Error("the event carries no journal entry (R-EP-020)")
		}
	}

	t.Run("R-EP-020 the deletion job records the rules of the repository, one event each", func(t *testing.T) {
		e := e.at(t)
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "doomed-rules"))); err != nil {
			t.Fatal(err)
		}
		rule("doomed-rules", "customers", "rel")
		rule("doomed-rules", "partners", "rel")
		if _, err := web.svc.Delete(ctx, caller, qr("doomed-rules"), false); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the rules gone with the repository", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM repositories WHERE key = 'doomed-rules'`) == 0
		})
		if n := e.scalar(`SELECT count(*) FROM endpoint_exposure_rule`); n != 0 {
			t.Fatalf("%d rules left", n)
		}
		waitFor(t, "the events", 5*time.Second, func() bool { return len(exposureEvents()) == 2 })
		got := exposureEvents()
		check(t, got[0], "customers", "rel", "it/doomed-rules")
		check(t, got[1], "partners", "rel", "it/doomed-rules")
	})

	t.Run("R-EP-020 a repository without rules records no exposure event", func(t *testing.T) {
		e := e.at(t)
		before := len(exposureEvents())
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "doomed-plain"))); err != nil {
			t.Fatal(err)
		}
		if _, err := web.svc.Delete(ctx, caller, qr("doomed-plain"), false); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the repository gone", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM repositories WHERE key = 'doomed-plain'`) == 0
		})
		if got := len(exposureEvents()); got != before {
			t.Errorf("%d exposure events, want %d", got, before)
		}
	})

	t.Run("R-EP-020 a failing recorder keeps the repository and its rules (one transaction)", func(t *testing.T) {
		e := e.at(t)
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "doomed-atomic"))); err != nil {
			t.Fatal(err)
		}
		rule("doomed-atomic", "customers", "atomic")
		// Only the rule event is refused: the deletion itself is recorded by the web
		// replica and has to get through.
		lift := e.failAudit(exposureDeleted)
		if _, err := web.svc.Delete(ctx, caller, qr("doomed-atomic"), false); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second) // the job fails and retries while the recorder refuses
		if e.scalar(`SELECT count(*) FROM repositories WHERE key = 'doomed-atomic'`) != 1 ||
			e.scalar(`SELECT count(*) FROM endpoint_exposure_rule WHERE name = 'atomic'`) != 1 {
			t.Fatal("the row or the rule is gone although its audit record could not be written")
		}
		lift()
		waitFor(t, "the retry to finish", 30*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM endpoint_exposure_rule WHERE name = 'atomic'`) == 0
		})
	})

	admin := e.stack.User("rules-admin")
	actor := authz.Subject{Kind: principal.KindUser, ID: admin.ID, Name: admin.Name}
	_, runner := web.App.CITokenIssuer()
	rules := authz.NewExposureService(authz.ExposureServiceOptions{
		DB: runner, Changes: web.App.Changes(), Recorder: &recorder{},
		Ceiling: authz.NewExposureCeiling(map[string]string{"customers": authz.ExposureModeRules}, nil),
	})
	create := func(tx meta.Tx, repo, name string) error {
		_, err := rules.Create(ctx, tx, actor, "customers", authz.ExposureRuleInput{Name: name, Repository: "it/" + repo, Enabled: true}, nil)
		return err
	}

	t.Run("R-EP-012 a deletion waits for a rule that is being created and records it", func(t *testing.T) {
		e := e.at(t)
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "doomed-late"))); err != nil {
			t.Fatal(err)
		}
		before := len(exposureEvents())
		created, commit, stored := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			var once sync.Once
			stored <- runner.InTx(ctx, func(tx meta.Tx) error {
				defer once.Do(func() { close(created) })
				if err := create(tx, "doomed-late", "late"); err != nil {
					return err
				}
				once.Do(func() { close(created) })
				<-commit
				return nil
			})
		}()
		<-created
		deleted := make(chan error, 1)
		go func() {
			_, err := web.svc.Delete(ctx, caller, qr("doomed-late"), false)
			deleted <- err
		}()
		var once sync.Once
		release := func() { once.Do(func() { close(commit) }) }
		defer release()
		waitFor(t, "a session that waits for the rule's transaction", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
		})
		release()
		if err := <-stored; err != nil {
			t.Fatalf("the rule: %v", err)
		}
		if err := <-deleted; err != nil {
			t.Fatalf("the deletion: %v", err)
		}
		waitFor(t, "the repository gone", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM repositories WHERE key = 'doomed-late'`) == 0
		})
		got := exposureEvents()
		if len(got) != before+1 {
			t.Fatalf("%d events of a removed rule, want 1", len(got)-before)
		}
		check(t, got[before], "customers", "late", "it/doomed-late")
	})

	t.Run("R-EP-012 a repository that is being deleted takes no rule", func(t *testing.T) {
		e := e.at(t)
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "doomed-first"))); err != nil {
			t.Fatal(err)
		}
		e.exec(`UPDATE repositories SET lifecycle = 'deleting' WHERE key = 'doomed-first'`)
		err := runner.InTx(ctx, func(tx meta.Tx) error { return create(tx, "doomed-first", "first") })
		if f := wantCode(t, err, 422, errs.CodeValidation).Fields; len(f) != 1 || f[0].Pointer != "/repository" || f[0].Reason != errs.ReasonUnknown {
			t.Fatalf("fields = %+v", f)
		}
	})
}
