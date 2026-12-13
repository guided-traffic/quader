//go:build integration

package audit

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

func partitions(t testing.TB, e *env) int {
	t.Helper()
	return scalar[int](t, e.admin, "SELECT count(*) FROM pg_inherits WHERE inhparent = 'quader.audit_event'::regclass")
}

func currentMonth(t testing.TB, e *env) string {
	t.Helper()
	return scalar[string](t, e.admin, `SELECT to_char(now() AT TIME ZONE 'UTC', 'YYYYMM')`)
}

func TestR_OPS_015_StartUpMaintainsThePartitionsThroughTheRuntimeRole(t *testing.T) {
	e := newMigratedEnv(t)
	// A replica that starts months after the last maintenance finds the window
	// gone: simulate it by dropping the partitions of this month and the next.
	mustExec(t, e.admin, "DROP TABLE quader.audit_event_"+currentMonth(t, e))
	mustExec(t, e.admin, `DO $$ BEGIN EXECUTE format('DROP TABLE quader.audit_event_%s',
		to_char(date_trunc('month', now() AT TIME ZONE 'UTC') + interval '1 month', 'YYYYMM')); END $$`)
	store := audit.NewStore(e.openWith(e.runtimeCfg()))
	ctx := context.Background()
	if ok, err := store.PartitionsReady(ctx); err != nil || ok {
		t.Fatalf("PartitionsReady = %v, %v; want false", ok, err)
	}
	if err := store.Prepare(ctx, 365, quiet); err != nil {
		t.Fatalf("Prepare as the runtime role: %v", err)
	}
	if ok, err := store.PartitionsReady(ctx); err != nil || !ok {
		t.Fatalf("PartitionsReady = %v, %v; want true", ok, err)
	}
	if n := partitions(t, e); n != 4 {
		t.Errorf("partitions = %d, want the current and the next three months", n)
	}
	// The recreated partition accepts the runtime role's inserts.
	w, _, _ := e.writer(e.openWith(e.runtimeCfg()), auditCfg(), time.Now)
	w.Record(ctx, hit(1))
	fctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := w.Flush(fctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, e, "audit_event", "action = 'probe.hit.logged'"); n != 1 {
		t.Errorf("rows = %d", n)
	}
}

func TestR_OPS_017_ARuntimeRoleCannotShortenTheRetentionAndAReplicaWarnsNamingMigrate(t *testing.T) {
	e := newMigratedEnv(t)
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	store := audit.NewStore(e.openWith(e.runtimeCfg()))
	if err := store.Prepare(context.Background(), 30, log); err != nil {
		t.Fatal(err)
	}
	if got := scalar[int](t, e.admin, "SELECT retention_days FROM quader.audit_policy"); got != 365 {
		t.Errorf("the runtime role changed the retention to %d", got)
	}
	out := logs.String()
	if !strings.Contains(out, "quader migrate") || !strings.Contains(out, `"level":"WARN"`) || !strings.Contains(out, "below 90") {
		t.Errorf("warnings = %s", out)
	}
}

func TestR_OPS_015_SingleRoleModeWritesTheRetentionAtStartUp(t *testing.T) {
	e := newEnv(t)
	store := audit.NewStore(e.open()) // the owner is the runtime role (H-39)
	if err := store.Prepare(context.Background(), 120, quiet); err != nil {
		t.Fatal(err)
	}
	if got := scalar[int](t, e.admin, "SELECT retention_days FROM quader.audit_policy"); got != 120 {
		t.Errorf("retention = %d, want 120", got)
	}
}

func TestR_OPS_015_MigrateWritesTheRetentionOnEveryRunAndAppliesIt(t *testing.T) {
	e := newEnv(t)
	run := func(days int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if _, err := postgres.Migrate(ctx, e.cfg, postgres.MigrateOptions{
			Instance: "it-migrate", Version: "0.1.0", Log: quiet, AuditRetentionDays: &days,
			Migrate: config.Migrate{AdvisoryLockWait: 20 * time.Second, DDLLockTimeout: 2 * time.Second, DDLLockRetries: 3},
		}); err != nil {
			t.Fatalf("migrate: %v", err)
		}
	}
	stored := func() int { return scalar[int](t, e.admin, "SELECT retention_days FROM quader.audit_policy") }

	run(0) // keep for ever
	mustExec(t, e.admin, "SELECT quader.audit_create_partitions('2025-01-15Z', '2025-04-02Z')")
	run(0)
	if stored() != 0 || partitions(t, e) != 8 {
		t.Fatalf("retention 0: stored %d, partitions %d (want 0 and 8)", stored(), partitions(t, e))
	}

	updated := scalar[time.Time](t, e.admin, "SELECT updated_at FROM quader.audit_policy")
	run(0)
	if again := scalar[time.Time](t, e.admin, "SELECT updated_at FROM quader.audit_policy"); !again.Equal(updated) {
		t.Error("an unchanged retention was written again")
	}

	run(30) // a changed value takes effect with the next migrate: the expired months go
	if stored() != 30 || partitions(t, e) != 4 {
		t.Fatalf("retention 30: stored %d, partitions %d (want 30 and 4)", stored(), partitions(t, e))
	}
}

// TestR_OPS_015_AWriterCreatesTheMissingPartitionOfItsEventAndStoresIt: the partitions of this month and the next are gone, as
// after months without the audit-retention task and without a restart. The runtime role's writer meets PostgreSQL's refusal
// (23514, no partition for the row), creates the partitions through audit_maintain_partitions() and stores the event instead
// of dropping it, and says so in its log. Integration tier, about 1 s (the database's migration); one event.
func TestR_OPS_015_AWriterCreatesTheMissingPartitionOfItsEventAndStoresIt(t *testing.T) {
	e := newMigratedEnv(t)
	mustExec(t, e.admin, "DROP TABLE quader.audit_event_"+currentMonth(t, e))
	mustExec(t, e.admin, `DO $$ BEGIN EXECUTE format('DROP TABLE quader.audit_event_%s',
		to_char(date_trunc('month', now() AT TIME ZONE 'UTC') + interval '1 month', 'YYYYMM')); END $$`)
	_, err := e.admin.Exec(context.Background(), `INSERT INTO quader.audit_event (id, occurred_at, action, category, outcome, actor_type)
		VALUES (gen_random_uuid(), now(), 'probe.thing.created', 'system', 'success', 'system')`)
	if !postgres.IsMissingPartition(err) {
		t.Fatalf("an insert without its partition fails with %v, which the writer does not take for a missing partition", err)
	}
	m, app := &metrics{}, &logBuf{}
	w, err := audit.New(audit.Options{
		DB: e.openWith(e.runtimeCfg()), Replica: "it-replica", Config: auditCfg(), Metrics: m, Log: quiet, AppLog: app.logger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	w.Start()
	w.Record(context.Background(), hit(1))
	fctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := w.Flush(fctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, e, "audit_event", "action = 'probe.hit.logged'"); n != 1 || m.dropped.Load() != 0 {
		t.Fatalf("rows = %d, dropped = %d; want the event stored", n, m.dropped.Load())
	}
	if !strings.Contains(app.String(), "audit-retention") {
		t.Errorf("the writer did not say that it created the partitions:\n%s", app.String())
	}
}

// TestR_OPS_015_EventsAtTheLastInstantOfAMonthAndTheFirstOfTheNextLandInTheirMonths: the partition bounds are UTC months, at
// the turn of a year and at the end of a leap February, whatever the session's time zone. Integration tier, milliseconds; four
// rows.
func TestR_OPS_015_EventsAtTheLastInstantOfAMonthAndTheFirstOfTheNextLandInTheirMonths(t *testing.T) {
	e := newEnv(t)
	mustExec(t, e.admin, "SET TIME ZONE 'Pacific/Kiritimati'")
	mustExec(t, e.admin, "SELECT quader.audit_create_partitions('2030-12-31T23:59:59Z', '2031-01-01T00:00:00Z')")
	mustExec(t, e.admin, "SELECT quader.audit_create_partitions('2028-02-29T23:59:59Z', '2028-03-01T00:00:00Z')")
	want := map[string]string{
		"2030-12-31T23:59:59.999999Z": "audit_event_203012", "2031-01-01T00:00:00Z": "audit_event_203101",
		"2028-02-29T23:59:59.999999Z": "audit_event_202802", "2028-03-01T00:00:00Z": "audit_event_202803",
	}
	for at, part := range want {
		got := scalar[string](t, e.admin, `INSERT INTO quader.audit_event (id, occurred_at, action, category, outcome, actor_type)
			VALUES (gen_random_uuid(), $1::text::timestamptz, 'probe.thing.created', 'system', 'success', 'system')
			RETURNING (SELECT c.relname::text FROM pg_class c WHERE c.oid = audit_event.tableoid)`, at)
		if got != part {
			t.Errorf("an event at %s landed in %s, want %s", at, got, part)
		}
	}
}
