package app

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats"
	clamavformat "github.com/guided-traffic/quader/internal/formats/clamav"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// noReader is a runner that runs and reads nothing, as the restore's item store needs one (items.Runner).
type noReader struct{ noRunner }

func (noReader) Read(context.Context, func(q.DBTX) error) error { return nil }

// TestR_HA_054_ARestoreOrAReplayTakesOverNoHookOfTheProcess (Q-ARCH-1511): the item store of a restore and of the journal's replay
// (RestoreItems, ReplayContent; testenv's replay uses the latter) composes data ports over a session that ends with it and without a
// key ring; the process's hooks (the custody the creation hooks follow, Debian's, Terraform's, Ollama's and RPM's, every format's
// signing-key binding) keep following the replica's. BindReplayHooks, which the restore's commands call, binds only what the replay
// reaches: Debian's hook, Hex's hook of removed upstream keys (R-REPO-061) and the signing-key bindings, never the custody or a creation
// hook. Milliseconds; ports over a runner that runs nothing.
func TestR_HA_054_ARestoreOrAReplayTakesOverNoHookOfTheProcess(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	ports, custody, err := formatPorts(noRunner{}, audit.Nop{}, nil, jobs.NewQueue(jobs.QueueOptions{}), nil, formatConfigs{}, signaturePorts{},
		log, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := bindProcessHooks(ports, custody); err != nil {
		t.Fatal(err)
	}
	followed := func() []any {
		return []any{
			repokeys.Last(), debHook.store.Load(), terraformHook.store.Load(), ollamaHook.store.Load(), rpmHook.store.Load(), rubygemsHook.store.Load(),
			hexReplayHook.docs.Load(),
		}
	}
	bound := followed()
	// The replica's binding of Debian's keys, marked so that a takeover shows.
	deb, ok := repokeys.Declared(string(debformat.ID))
	if !ok {
		t.Fatal("deb declares no signing keys")
	}
	deb.Changed = func(context.Context, meta.Tx, int64) error { return nil }
	if err := repokeys.Bind(string(debformat.ID), deb); err != nil {
		t.Fatal(err)
	}
	marked := reflect.ValueOf(deb.Changed).Pointer()
	debChanged := func() uintptr {
		f, _ := repokeys.Declared(string(debformat.ID))
		return reflect.ValueOf(f.Changed).Pointer()
	}

	if _, err := RestoreItems(&config.Config{}, log)(ctx, noReader{}, audit.Nop{}); err != nil {
		t.Fatal(err)
	}
	if _, err := ReplayContent(&config.Config{}, log)(ctx, noReader{}, audit.Nop{}); err != nil {
		t.Fatal(err)
	}
	for i, got := range followed() {
		if got != bound[i] { // the same pointer, not an equal value
			t.Errorf("the restore's item store took over hook %d: %p, want %p", i, got, bound[i])
		}
	}
	if debChanged() != marked {
		t.Error("the restore's item store took over Debian's signing-key binding")
	}

	if err := BindReplayHooks(noRunner{}, audit.Nop{}, log); err != nil {
		t.Fatal(err)
	}
	after := followed()
	if after[1] == bound[1] {
		t.Error("BindReplayHooks left Debian's hook of removed keys on the replica's port")
	}
	for _, f := range actorsOf(reflect.ValueOf(after[1]), map[uintptr]bool{}) {
		if f != reflect.ValueOf(restoreActor).Pointer() {
			t.Error("Debian's hook of a replay records its events with the actor of a request")
		}
	}
	if after[6] == bound[6] {
		t.Error("BindReplayHooks bound no hook of Hex's removed upstream keys")
	}
	if debChanged() == marked {
		t.Error("BindReplayHooks left Debian's signing-key binding on the replica's port")
	}
	for _, i := range []int{0, 2, 3, 4} {
		if after[i] != bound[i] {
			t.Errorf("BindReplayHooks took over hook %d, which the replay never reaches: %p, want %p", i, after[i], bound[i])
		}
	}
}

// TestR_HA_054_TheReplaysQueueTakesTheIndexBuildOfEveryFormatWithKeys (Q-ARCH-1512): the replay of a key change or of a file's
// removal in the restore commands enqueues through jobs.DeclaredQueue, which writes only declared kinds. Every format that declares
// signing keys either queues nothing on a key change (Hex: KeysChanged returns before it reads the transaction) or builds an index whose
// kind the declared queue takes, so the replay of Debian, RPM and Alpine reaches EnqueueTx instead of a refusal. The statements run in
// test/integration/deblocal and rpmlocal. Milliseconds; ports over a runner that runs nothing.
func TestR_HA_054_TheReplaysQueueTakesTheIndexBuildOfEveryFormatWithKeys(t *testing.T) {
	ctx := context.Background()
	ports, _, err := formatPorts(noRunner{}, audit.Nop{}, nil, jobs.DeclaredQueue{}, nil, formatConfigs{}, signaturePorts{},
		slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	var built []string
	for _, d := range formats.Descriptors() {
		if d.SigningKeys == nil {
			continue
		}
		port, ok := ports[d.ID].(keyedPort)
		if !ok {
			t.Fatalf("%s declares signing keys and its port has no KeysChanged", d.ID)
		}
		if port.KeysChanged(ctx, nil, 1) == nil {
			continue // queues nothing
		}
		r, ok := ports[d.ID].(interface{ ReindexKind() string })
		if !ok {
			t.Errorf("%s reads the transaction on a key change and names no index kind", d.ID)
			continue
		}
		_, err := jobs.DeclaredQueue{}.Enqueue(ctx, nil, indexjob.Spec(r.ReindexKind(), 1, 0, indexjob.Args{}, nil, ""))
		if err == nil || errors.Is(err, jobs.ErrUnknownKind) {
			t.Errorf("%s: the replay's queue answers %v for %s, want EnqueueTx's need of a transaction", d.ID, err, r.ReindexKind())
		}
		built = append(built, string(d.ID))
	}
	slices.Sort(built)
	if !slices.Equal(built, []string{"apk", "deb", "rpm"}) {
		t.Errorf("the formats whose key change builds an index: %v, want apk, deb and rpm", built)
	}
}

// TestR_HA_054_EveryFormatsEventOfAReplayNamesTheRestore: no request stands behind a removal the replay repeats, so every data port of a
// restore that records an event records it as system:restore, never as an anonymous caller. Milliseconds; ports over a runner that runs
// nothing, read by their functions of the type of an actor.
func TestR_HA_054_EveryFormatsEventOfAReplayNamesTheRestore(t *testing.T) {
	ports, custody, err := formatPorts(noRunner{}, audit.Nop{}, nil, jobs.DeclaredQueue{}, nil, replayConfigs(), signaturePorts{},
		slog.New(slog.DiscardHandler), nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, port any) int {
		found := actorsOf(reflect.ValueOf(port), map[uintptr]bool{})
		for _, f := range found {
			if f != reflect.ValueOf(restoreActor).Pointer() {
				t.Errorf("%s records the events of a replay with the actor of a request", name)
			}
		}
		return len(found)
	}
	check("the custody of the signing keys", custody)
	for id, port := range ports {
		// ClamAV's mirror records no event of its own.
		if check(string(id), port) == 0 && id != clamavformat.ID {
			t.Errorf("no actor found in the port of %s", id)
		}
	}
	if a := restoreActor(t.Context()); a.Kind != "system" || a.Name != "restore" {
		t.Errorf("the restore's actor is %s:%s", a.Kind, a.Name)
	}
}

// actorsOf are the functions in v that give the actor of an event.
func actorsOf(v reflect.Value, seen map[uintptr]bool) []uintptr {
	switch v.Kind() {
	case reflect.Interface:
		return actorsOf(v.Elem(), seen)
	case reflect.Pointer:
		if v.IsNil() || seen[v.Pointer()] {
			return nil
		}
		seen[v.Pointer()] = true
		return actorsOf(v.Elem(), seen)
	case reflect.Struct:
		var out []uintptr
		for i := range v.NumField() {
			out = append(out, actorsOf(v.Field(i), seen)...)
		}
		return out
	case reflect.Func:
		if v.Type() == reflect.TypeFor[func(context.Context) audit.Actor]() && !v.IsNil() {
			return []uintptr{v.Pointer()}
		}
	}
	return nil
}
