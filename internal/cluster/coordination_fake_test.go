package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/meta"
)

// fakeBus is a Bus that records what is published and delivers to subscribers.
type fakeBus struct {
	mu        sync.Mutex
	available bool
	published []string // "<channel> <message>"
	handlers  map[string][]kv.Handler
	degraded  []string
	subbed    []func(bool)
}

func newFakeBus() *fakeBus { return &fakeBus{available: true, handlers: map[string][]kv.Handler{}} }

func (b *fakeBus) Available() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.available }
func (b *fakeBus) setAvailable(v bool) {
	b.mu.Lock()
	b.available = v
	b.mu.Unlock()
}

// The fake's channel names follow the real ones under the keyspace "test".
const (
	fakeChangeChannel = "quader:test:inv:v1"
	fakeSignalChannel = "quader:test:sig:v1:"
)

func (b *fakeBus) publish(name, msg string) error {
	b.mu.Lock()
	b.published = append(b.published, name+" "+msg)
	hs := append([]kv.Handler(nil), b.handlers[name]...)
	b.mu.Unlock()
	for _, h := range hs {
		h(kv.Message{Channel: name, Payload: msg})
	}
	return nil
}

func (b *fakeBus) subscribe(name string, h kv.Handler) (func(), error) {
	b.mu.Lock()
	b.handlers[name] = append(b.handlers[name], h)
	b.mu.Unlock()
	return func() {}, nil
}

func (b *fakeBus) PublishChange(_ context.Context, msg string) error {
	return b.publish(fakeChangeChannel, msg)
}

func (b *fakeBus) SubscribeChanges(_ context.Context, h kv.Handler) (func(), error) {
	return b.subscribe(fakeChangeChannel, h)
}

func (b *fakeBus) PublishSignal(_ context.Context, area, msg string) error {
	return b.publish(fakeSignalChannel+area, msg)
}

func (b *fakeBus) SubscribeSignals(_ context.Context, area string, h kv.Handler) (func(), error) {
	return b.subscribe(fakeSignalChannel+area, h)
}

func (b *fakeBus) OnSubscribed(fn func(bool)) {
	b.mu.Lock()
	b.subbed = append(b.subbed, fn)
	b.mu.Unlock()
}

func (b *fakeBus) CountDegraded(m string) {
	b.mu.Lock()
	b.degraded = append(b.degraded, m)
	b.mu.Unlock()
}
func (b *fakeBus) count() int { b.mu.Lock(); defer b.mu.Unlock(); return len(b.published) }

// fakeTx is a meta.Tx that runs hooks like the runner. The statements of Notify
// are recorded by fakeChangeSQL (changelog_notify_test.go).
type fakeTx struct {
	meta.TxState // the value slot and OnRollback
	mu           sync.Mutex
	stmts        []string
	epochs       map[string]int64
	before       []fakeHook
	after        []func()
}

// fakeHook is a pre-commit hook with its stage.
type fakeHook struct {
	stage meta.Stage
	fn    func(context.Context, meta.Tx) error
}

func newFakeTx(epochs map[string]int64) *fakeTx { return &fakeTx{epochs: epochs} }

func (t *fakeTx) Before(fn func(context.Context, meta.Tx) error) { t.BeforeAt(meta.StageWork, fn) }
func (t *fakeTx) BeforeAt(stage meta.Stage, fn func(context.Context, meta.Tx) error) {
	t.before = append(t.before, fakeHook{stage: stage, fn: fn})
}
func (t *fakeTx) After(fn func()) { t.after = append(t.after, fn) }

// commit runs the hooks as the postgres runner does: stage by stage, in registration order within a stage.
func (t *fakeTx) commit(ctx context.Context) error {
	for stage := meta.StageWork; stage <= meta.StageChangeLog; stage++ {
		for i := 0; i < len(t.before); i++ {
			if t.before[i].stage != stage {
				continue
			}
			if err := t.before[i].fn(ctx, t); err != nil {
				return err
			}
		}
	}
	for _, f := range t.after {
		f()
	}
	return nil
}

// recordingListener collects applied changes and flushes.
type recordingListener struct {
	mu      sync.Mutex
	changes []string
	flushes []string
}

func (l *recordingListener) ApplyChange(area string, version int, payload json.RawMessage) {
	l.mu.Lock()
	l.changes = append(l.changes, area+":"+string(payload))
	l.mu.Unlock()
}

func (l *recordingListener) FlushArea(area, reason string) {
	l.mu.Lock()
	l.flushes = append(l.flushes, area+":"+reason)
	l.mu.Unlock()
}

func (l *recordingListener) snapshot() (changes, flushes []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.changes...), append([]string(nil), l.flushes...)
}

func waitFor(t *testing.T, what string, within time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s did not happen within %s", what, within)
}

// nopDB is a q.DBTX for tests that never reach the database.
type nopDB struct{}

func (nopDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("no database in this test")
}

func (nopDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return nil, errors.New("no database in this test")
}
func (nopDB) QueryRow(context.Context, string, ...interface{}) pgx.Row { return errRow{} }

type errRow struct{}

func (errRow) Scan(...any) error { return errors.New("no database in this test") }

// gather reads one series of a counter family by label pairs.
func gather(t *testing.T, reg *prometheus.Registry, name string, kv ...string) float64 {
	t.Helper()
	fams, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fams {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			ok := true
			for i := 0; i < len(kv); i += 2 {
				found := false
				for _, l := range m.GetLabel() {
					if l.GetName() == kv[i] && l.GetValue() == kv[i+1] {
						found = true
					}
				}
				ok = ok && found
			}
			if ok {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func expectPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", what)
		}
	}()
	fn()
}
