package sysstate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
)

// fakeState is a StateReader whose maintenance mode the test sets.
type fakeState struct {
	mu  sync.Mutex
	m   Maintenance
	err error
}

func (f *fakeState) set(m Maintenance, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m, f.err = m, err
}

func (f *fakeState) Read(context.Context) (State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return State{Maintenance: f.m}, f.err
}

// lockedBuffer is a log sink the follower's loop and the test write and read at once.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// holdRecorder is the switch's Hold: it keeps the hold and sends every call on a channel.
type holdRecorder struct {
	mu    sync.Mutex
	held  bool
	calls chan bool
}

func (h *holdRecorder) Hold(on bool) bool {
	h.mu.Lock()
	changed := h.held != on
	h.held = on
	h.mu.Unlock()
	h.calls <- on
	return changed
}

// TestR_OPS_024_ReadOnlyWithoutCacheFillingHoldsTheFetchEpoch: the follower holds the epoch of the upstream fetches at start and on
// the poll's note while the mode is read-only with cache filling switched off, and releases it when the mode ends or cache filling is
// switched on; a failed read keeps the hold, and each change is logged once (Q-OPS-495). Unit tier, milliseconds, no data.
func TestR_OPS_024_ReadOnlyWithoutCacheFillingHoldsTheFetchEpoch(t *testing.T) {
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := &fakeState{m: Maintenance{Mode: ModeReadOnly}}
	h := &holdRecorder{calls: make(chan bool, 16)}
	var logs lockedBuffer
	f := NewMaintenanceFollower(MaintenanceFollowerOptions{
		Store: st, Hold: h.Hold, Caches: reg, Log: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err := f.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Stop(context.Background()) }()
	next := func(step string) bool {
		t.Helper()
		select {
		case on := <-h.calls:
			return on
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the follower did not read the mode", step)
			return false
		}
	}
	if !next("start") {
		t.Fatal("read-only without cache filling at start: the epoch is not held")
	}
	note := func(m Maintenance, err error) {
		st.set(m, err)
		payload, _ := json.Marshal(map[string]string{"kind": ChangeKind})
		reg.ApplyChange(cluster.AreaCache, ChangeVersion, payload)
	}
	note(Maintenance{Mode: ModeReadOnly, CacheFill: true}, nil)
	if next("cache filling on") {
		t.Fatal("read-only with cache filling holds the epoch")
	}
	note(Maintenance{Mode: ModeReadOnly}, nil)
	if !next("cache filling off") {
		t.Fatal("cache filling switched off again does not hold the epoch")
	}
	st.set(Maintenance{}, errors.New("the database is away"))
	f.Load(t.Context())
	select {
	case on := <-h.calls:
		t.Fatalf("a failed read told the switch %v", on)
	default:
	}
	note(Maintenance{Mode: ModeNormal}, nil)
	if next("normal") {
		t.Fatal("the mode's end does not release the epoch")
	}
	_ = f.Stop(context.Background()) // the loop's last line is written
	if !strings.Contains(logs.String(), "the maintenance mode was not read") {
		t.Errorf("a failed read is not logged:\n%s", logs.String())
	}
	if n := strings.Count(logs.String(), "upstream fetches running were cut"); n != 2 {
		t.Errorf("the hold is logged %d times, want 2 (start and cache filling off):\n%s", n, logs.String())
	}
}
