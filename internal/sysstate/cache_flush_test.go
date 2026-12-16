package sysstate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// Unit tests of the installation-wide cache flush (R-OPS-047): the listener a replica registers and the write side over fakes. That the
// entry reaches a second replica through the change log, and the negative invalidations through the Set, is TestR_OPS_047 of
// test/integration/proxy. Unit tier, milliseconds, no data.

// flushes reads quader_cache_flushes_total of one cache and reason.
func flushes(t *testing.T, reg *prometheus.Registry, name, reason string) float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "quader_cache_flushes_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["cache"] == name && labels["reason"] == reason {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func TestR_OPS_047_AFlushEntryEmptiesEveryCacheOnce(t *testing.T) {
	reg := prometheus.NewRegistry()
	caches, err := cache.NewRegistry(nil, reg)
	if err != nil {
		t.Fatal(err)
	}
	// Two caches of different areas: the flush is about every registered cache, not about the area that carries it.
	a := cache.Register(caches, "flush_test_a", cache.Options[string, int]{MaxEntries: 4, SafetyTTL: time.Hour, Areas: []string{cluster.AreaAuthz}})
	b := cache.Register(caches, "flush_test_b", cache.Options[string, int]{MaxEntries: 4, SafetyTTL: time.Hour})
	fill := func() {
		a.Set("k", 1)
		b.Set("k", 2)
	}
	l := NewFlushListener(caches)
	entry, _ := json.Marshal(flushPayload{Kind: FlushKind, ID: "f1"})

	t.Run("R-OPS-047 another kind or area flushes nothing", func(t *testing.T) {
		fill()
		l.ApplyChange(cluster.AreaCache, ChangeVersion, json.RawMessage(`{"kind":"system_state"}`))
		l.ApplyChange(cluster.AreaCache, ChangeVersion, json.RawMessage(`not json`))
		l.ApplyChange(cluster.AreaAuthz, 1, entry)
		l.FlushArea(cluster.AreaAuthz, cluster.FlushChangeLogGap)
		if a.Len() != 1 || b.Len() != 1 {
			t.Fatalf("entries after foreign changes: %d %d", a.Len(), b.Len())
		}
	})

	t.Run("R-OPS-047 the entry from the commit, the message and the poll flushes once, with the reason admin", func(t *testing.T) {
		for range 3 {
			l.ApplyChange(cluster.AreaCache, ChangeVersion, entry)
		}
		if a.Len() != 0 || b.Len() != 0 {
			t.Fatalf("entries after the flush: %d %d", a.Len(), b.Len())
		}
		for _, name := range []string{"flush_test_a", "flush_test_b"} {
			if got := flushes(t, reg, name, cache.ReasonAdmin); got != 1 {
				t.Errorf("quader_cache_flushes_total{cache=%q,reason=admin} = %v, want 1", name, got)
			}
		}
		fill()
		second, _ := json.Marshal(flushPayload{Kind: FlushKind, ID: "f2"})
		l.ApplyChange(cluster.AreaCache, ChangeVersion, second)
		if a.Len() != 0 || flushes(t, reg, "flush_test_a", cache.ReasonAdmin) != 2 {
			t.Fatalf("a second flush: %d entries, %v flushes", a.Len(), flushes(t, reg, "flush_test_a", cache.ReasonAdmin))
		}
	})

	t.Run("R-OPS-047 a resynchronised area cache may have hidden an entry, so every cache is flushed", func(t *testing.T) {
		fill()
		l.FlushArea(cluster.AreaCache, cluster.FlushChangeLogGap)
		if a.Len() != 0 || b.Len() != 0 || flushes(t, reg, "flush_test_b", cluster.FlushChangeLogGap) != 1 {
			t.Fatalf("after a gap: %d %d entries", a.Len(), b.Len())
		}
	})
}

// flushTx is a transaction of the fakes: it holds nothing.
type flushTx struct{}

func (flushTx) Before(func(context.Context, meta.Tx) error)               {}
func (flushTx) BeforeAt(meta.Stage, func(context.Context, meta.Tx) error) {}
func (flushTx) After(func())                                              {}
func (flushTx) OnRollback(func())                                         {}
func (flushTx) Value(any) any                                             { return nil }
func (flushTx) SetValue(any, any)                                         {}

// flushFakes records what the flush writes, each in the one transaction it ran.
type flushFakes struct {
	txs       int
	notes     []string
	negatives []string
	events    []audit.Event
	fail      error
}

func (f *flushFakes) InTx(_ context.Context, fn func(meta.Tx) error) error {
	f.txs++
	return fn(flushTx{})
}

func (f *flushFakes) Notify(_ meta.Tx, area string, _ int, payload any) error {
	b, _ := json.Marshal(payload)
	f.notes = append(f.notes, area+" "+string(b))
	return nil
}

func (f *flushFakes) InvalidateNegativeEverywhereTx(_ context.Context, _ meta.Tx, actorID string) (int64, error) {
	f.negatives = append(f.negatives, actorID)
	return 12, f.fail
}

func (f *flushFakes) RecordTx(_ context.Context, _ meta.Tx, ev audit.Event) error {
	f.events = append(f.events, ev)
	return nil
}

func (f *flushFakes) Record(context.Context, audit.Event) {}

func TestR_OPS_047_TheFlushWritesWhatItIsAskedInOneTransaction(t *testing.T) {
	newFlush := func(t *testing.T) (*CacheFlush, *flushFakes) {
		t.Helper()
		f := &flushFakes{}
		cf, err := NewCacheFlush(CacheFlushOptions{Runner: f, Notifier: f, Negatives: f, Recorder: f})
		if err != nil {
			t.Fatal(err)
		}
		return cf, f
	}
	admin := Caller{Actor: audit.Actor{Kind: "user", ID: "0193f2c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Name: "root"}}

	t.Run("R-OPS-047 both parts: one entry, the negative invalidations and the event", func(t *testing.T) {
		cf, f := newFlush(t)
		got, err := cf.Flush(t.Context(), admin, FlushRequest{InProcess: true, Negative: true})
		if err != nil || got != (FlushResult{InProcess: true, NegativeRepositories: 12}) {
			t.Fatalf("%+v %v", got, err)
		}
		if f.txs != 1 || len(f.notes) != 1 || len(f.negatives) != 1 || len(f.events) != 1 {
			t.Fatalf("txs %d, notes %v, negatives %v, events %d", f.txs, f.notes, f.negatives, len(f.events))
		}
		var p flushPayload
		if area, body, _ := strings.Cut(f.notes[0], " "); area != cluster.AreaCache || json.Unmarshal([]byte(body), &p) != nil || p.Kind != FlushKind || p.ID == "" {
			t.Errorf("note %q", f.notes[0])
		}
		if f.negatives[0] != admin.Actor.ID {
			t.Errorf("negatives recorded as %q", f.negatives[0])
		}
		ev := f.events[0]
		if ev.Type != audit.EventCachesFlushed || ev.Actor != admin.Actor || string(ev.Details) != `{"inProcess":true,"negativeRepositories":12}` {
			t.Errorf("event %s %+v %s", ev.Type, ev.Actor, ev.Details)
		}
	})

	t.Run("R-OPS-047 negative false writes no invalidation and counts none", func(t *testing.T) {
		cf, f := newFlush(t)
		got, err := cf.Flush(t.Context(), admin, FlushRequest{InProcess: true})
		if err != nil || got != (FlushResult{InProcess: true}) || len(f.negatives) != 0 || string(f.events[0].Details) != `{"inProcess":true,"negativeRepositories":0}` {
			t.Fatalf("%+v %v %v", got, err, f.negatives)
		}
	})

	t.Run("R-OPS-047 inProcess false writes no entry", func(t *testing.T) {
		cf, f := newFlush(t)
		got, err := cf.Flush(t.Context(), admin, FlushRequest{Negative: true})
		if err != nil || got != (FlushResult{NegativeRepositories: 12}) || len(f.notes) != 0 {
			t.Fatalf("%+v %v %v", got, err, f.notes)
		}
	})

	t.Run("R-OPS-047 a request that drops nothing is refused at both members before a transaction", func(t *testing.T) {
		cf, f := newFlush(t)
		_, err := cf.Flush(t.Context(), admin, FlushRequest{})
		var e *errs.Error
		if !errors.As(err, &e) || e.Kind != errs.Invalid || len(e.Fields) != 2 || e.Fields[0].Pointer != "/inProcess" || e.Fields[1].Pointer != "/negative" {
			t.Fatalf("%v", err)
		}
		if f.txs != 0 {
			t.Fatalf("%d transactions", f.txs)
		}
	})

	t.Run("R-OPS-047 a failed invalidation fails the flush", func(t *testing.T) {
		cf, f := newFlush(t)
		f.fail = errors.New("boom")
		if _, err := cf.Flush(t.Context(), admin, FlushRequest{InProcess: true, Negative: true}); err == nil || len(f.events) != 0 {
			t.Fatalf("%v, %d events", err, len(f.events))
		}
	})
}
