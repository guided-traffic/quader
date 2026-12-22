package app

import (
	"context"
	"log/slog"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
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
// reaches: Debian's hook and the signing-key bindings, never the custody or a creation hook. Milliseconds; ports over a runner that
// runs nothing.
func TestR_HA_054_ARestoreOrAReplayTakesOverNoHookOfTheProcess(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	ports, custody, err := formatPorts(noRunner{}, audit.Nop{}, nil, jobs.NewQueue(jobs.QueueOptions{}), nil, formatConfigs{}, signaturePorts{},
		log, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := bindProcessHooks(ports, custody); err != nil {
		t.Fatal(err)
	}
	followed := func() []any {
		return []any{repokeys.Last(), debHook.store.Load(), terraformHook.store.Load(), ollamaHook.store.Load(), rpmHook.store.Load()}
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
	if debChanged() == marked {
		t.Error("BindReplayHooks left Debian's signing-key binding on the replica's port")
	}
	for _, i := range []int{0, 2, 3, 4} {
		if after[i] != bound[i] {
			t.Errorf("BindReplayHooks took over hook %d, which the replay never reaches: %p, want %p", i, after[i], bound[i])
		}
	}
}
