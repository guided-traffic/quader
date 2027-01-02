package jobs

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// demoRescan is a kind declared as a package declares one, at initialisation (Q-ARCH-1392).
var demoRescan = DeclareKind("demo-rescan", KindSpec{DedupMode: Exclusive})

// TestR_ARCH_016_EnqueueTxWritesTheRowEnqueueWrites: the insert of EnqueueTx, which takes a declared kind, is the one Enqueue builds
// from a registry that holds the kind, whatever the declaration leaves unset (Q-HA-180, Q-ARCH-1392). The statements run against
// PostgreSQL in test/integration/backup. Unit, milliseconds, no data.
func TestR_ARCH_016_EnqueueTxWritesTheRowEnqueueWrites(t *testing.T) {
	r := NewRegistry()
	r.Register(demoRescan, noop)
	qu := NewQueue(QueueOptions{Registry: r})
	e := EnqueueSpec{Kind: "demo-rescan", Args: map[string]int{"n": 1}, DedupKey: "demo-rescan:7", TargetKind: "repository", TargetKey: "web/x", Delay: 3 * time.Second}

	fromQueue, _, err := qu.params(e)
	if err != nil {
		t.Fatal(err)
	}
	fromKind, err := paramsFor(demoRescan.Spec(), e)
	if err != nil {
		t.Fatal(err)
	}
	if fromQueue.ID == "" || fromKind.ID == "" {
		t.Fatal("a row has an ID")
	}
	fromQueue.ID, fromKind.ID = "", ""
	if fromQueue != fromKind {
		t.Errorf("rows differ:\n queue %+v\n kind  %+v", fromQueue, fromKind)
	}
	if fromKind.Queue != "default" || fromKind.MaxAttempts != 10 || fromKind.Priority != 100 || fromKind.DedupMode != string(Exclusive) {
		t.Errorf("defaults not applied: %+v", fromKind)
	}

	t.Run("a key on a kind without a dedup mode is refused as Enqueue refuses it", func(t *testing.T) {
		_, err := paramsFor(normalize(KindSpec{}), EnqueueSpec{Kind: "plain", DedupKey: "k"})
		if err == nil || !strings.Contains(err.Error(), "no dedup mode") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a priority of the request overrides the kind's", func(t *testing.T) {
		p, err := paramsFor(normalize(KindSpec{Priority: 5}), EnqueueSpec{Kind: "k", Priority: 2})
		if err != nil || p.Priority != 2 {
			t.Fatalf("priority = %d, %v", p.Priority, err)
		}
	})
	t.Run("EnqueueTx takes a declared kind under its own name only", func(t *testing.T) {
		ctx := context.Background()
		if _, err := EnqueueTx(ctx, nil, Kind{}, EnqueueSpec{Kind: "demo-rescan"}); err == nil || !strings.Contains(err.Error(), "DeclareKind") {
			t.Errorf("a kind not declared: %v", err)
		}
		if _, err := EnqueueTx(ctx, nil, demoRescan, EnqueueSpec{Kind: "other"}); err == nil || !strings.Contains(err.Error(), "declared kind") {
			t.Errorf("another kind's name: %v", err)
		}
	})
}

// TestR_ARCH_016_ARegistryTakesADeclaredKindOnlyWithItsDeclaration: a registry refuses a declared kind's name with any member of the spec
// other than the declaration's, the handler and the hook aside, so a job that a caller writes without the registry (EnqueueTx) or through a registry
// of its own carries the attempts, the queue, the mode and the priority every registration of the kind has; the override of the
// attempts at a registration, which gave the jobs a wake-up wrote ten attempts where the registration said three, panics at start-up
// (Q-ARCH-1392). Unit, milliseconds, no data.
func TestR_ARCH_016_ARegistryTakesADeclaredKindOnlyWithItsDeclaration(t *testing.T) {
	k := DeclareKind("demo-declared", KindSpec{Queue: "malware", DedupMode: Coalesce, MaxAttempts: 3})
	r := NewRegistry()
	r.Register(k, noop)
	if got, ok := r.Kind("demo-declared"); !ok || !sameSpec(got, k.Spec()) || got.Handler == nil {
		t.Fatalf("registered %+v, %v; declared %+v", got, ok, k.Spec())
	}
	same := k.Spec()
	same.Handler = noop
	NewRegistry().RegisterKind("demo-declared", same) // the declaration's spec under the plain registration passes

	override := k.Spec()
	override.Handler, override.MaxAttempts = noop, 10
	mustPanic(t, "the declared kind with other attempts", func() { NewRegistry().RegisterKind("demo-declared", override) })

	// Every member but the handler and the hook is compared, of Waits that there is one, so a member added to KindSpec fails here until sameSpec compares it.
	typ := reflect.TypeFor[KindSpec]()
	for i := range typ.NumField() {
		f := typ.Field(i)
		if f.Name == "Handler" || f.Name == "Reaped" {
			continue
		}
		other := k.Spec()
		v := reflect.ValueOf(&other).Elem().Field(i)
		switch v.Kind() {
		case reflect.String:
			v.SetString(v.String() + "-other")
		case reflect.Int, reflect.Int64:
			v.SetInt(v.Int() + 1)
		case reflect.Bool:
			v.SetBool(!v.Bool())
		case reflect.Func:
			v.Set(reflect.ValueOf(func(error) Wait { return Wait{} })) // KindSpec.Waits, which the declaration lacks
		default:
			t.Fatalf("KindSpec.%s of kind %s: teach this test and sameSpec the member", f.Name, v.Kind())
		}
		if sameSpec(k.Spec(), other) {
			t.Errorf("sameSpec ignores KindSpec.%s", f.Name)
		}
	}

	t.Run("a second declaration of the name with another spec panics, with the same spec it is the same kind", func(t *testing.T) {
		if again := DeclareKind("demo-declared", KindSpec{Queue: "malware", DedupMode: Coalesce, MaxAttempts: 3}); again.Name() != k.Name() || !sameSpec(again.Spec(), k.Spec()) {
			t.Errorf("again = %+v, want %+v", again, k)
		}
		mustPanic(t, "a second declaration with other attempts", func() {
			DeclareKind("demo-declared", KindSpec{Queue: "malware", DedupMode: Coalesce})
		})
	})
	t.Run("a declaration is checked as a registration is, and carries no handler", func(t *testing.T) {
		mustPanic(t, "a handler", func() { DeclareKind("demo-handler", KindSpec{Handler: noop}) })
		mustPanic(t, "a hook", func() { DeclareKind("demo-hook", KindSpec{Reaped: func(context.Context, Job) {}}) })
		mustPanic(t, "an invalid name", func() { DeclareKind("Bad Name", KindSpec{}) })
		mustPanic(t, "an unknown dedup mode", func() { DeclareKind("demo-mode", KindSpec{DedupMode: "sometimes"}) })
		mustPanic(t, "fewer than one attempt", func() { DeclareKind("demo-attempts", KindSpec{MaxAttempts: -1}) })
	})
	t.Run("Declared lists the declarations by name", func(t *testing.T) {
		var names []string
		for _, d := range Declared() {
			names = append(names, d.Name())
		}
		if !slices.IsSorted(names) || !slices.Contains(names, "demo-declared") || !slices.Contains(names, "demo-rescan") {
			t.Errorf("Declared() = %v", names)
		}
	})
}

// TestR_ARCH_016_ADeclaredQueueEnqueuesOnlyADeclaredKind: the queue of a process without a registry (the restore commands' replay,
// Q-ARCH-1512) hands a declared kind to EnqueueTx, which writes the row the replica's Enqueue writes, and refuses a kind only a
// registry knows with ErrUnknownKind, before it touches the transaction. The statements run against PostgreSQL in
// test/integration/deblocal. Unit, milliseconds, no data.
func TestR_ARCH_016_ADeclaredQueueEnqueuesOnlyADeclaredKind(t *testing.T) {
	ctx := context.Background()
	var q DeclaredQueue
	if _, err := q.Enqueue(ctx, nil, EnqueueSpec{Kind: "demo-registered-only"}); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("a kind that is not declared: %v, want ErrUnknownKind", err)
	}
	if _, err := q.Enqueue(ctx, nil, EnqueueSpec{}); !errors.Is(err, ErrUnknownKind) {
		t.Errorf("no kind: %v, want ErrUnknownKind", err)
	}
	// A declared kind reaches EnqueueTx, whose first need is a transaction of internal/meta/postgres.
	if _, err := q.Enqueue(ctx, nil, EnqueueSpec{Kind: demoRescan.Name()}); err == nil || errors.Is(err, ErrUnknownKind) ||
		!strings.Contains(err.Error(), "EnqueueTx needs a transaction") {
		t.Errorf("a declared kind: %v, want EnqueueTx's refusal of a transaction that is not PostgreSQL's", err)
	}
	if _, _, err := q.Running(ctx, nil, "index:1"); err == nil || !strings.Contains(err.Error(), "Running needs a transaction") {
		t.Errorf("Running outside a PostgreSQL transaction: %v", err)
	}
}
