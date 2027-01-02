package kv

import (
	"errors"
	"testing"
	"time"
)

// TestR_BAS_9350_AdditionsThatFailAreCountedAsDegraded: without a Valkey, or where the server refuses a command, the additions are an error,
// and only the second counts as a failure; an addition without a window or a number is none.
func TestR_BAS_9350_AdditionsThatFailAreCountedAsDegraded(t *testing.T) {
	add := WindowAdd{Measure: "bytes10m", ID: "0192f1c4-0000-7000-8000-0000000000b1", Index: 7, Window: 10 * time.Minute, N: 1}
	if _, _, err := NewWindowStore(nil).AddWindows(t.Context(), []WindowAdd{add}, nil); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("without a Valkey: %v, want ErrUnavailable", err)
	}
	cfg := standaloneCfg(standaloneServer(t, "valkey", "9.1.3").addr()) // knows no MULTI
	cfg.CommandTimeout = storeCommandTimeout
	v, reg := newTestValkey(t, cfg)
	eventually(t, "the connection", 5*time.Second, v.Available)
	s := NewWindowStore(v)
	if sums, values, err := s.AddWindows(t.Context(), nil, nil); err != nil || sums != nil || values != nil {
		t.Fatalf("nothing to add and to read: %v, %v, %v", sums, values, err)
	}
	for _, bad := range []WindowAdd{{Measure: "m", ID: "b", Window: time.Minute}, {Measure: "m", ID: "b", N: 1}, {Measure: "m", ID: "b", Index: -1, Window: time.Minute, N: 1}} {
		if _, _, err := s.AddWindows(t.Context(), []WindowAdd{add, bad}, nil); err == nil {
			t.Errorf("%+v was added", bad)
		}
	}
	if got := degradedCount(t, reg, MechanismBastionSigns); got != 0 {
		t.Fatalf("counted %v failures before one", got)
	}
	if _, _, err := s.AddWindows(t.Context(), []WindowAdd{add}, nil); err == nil {
		t.Fatal("the refused commands gave no error")
	}
	if got := degradedCount(t, reg, MechanismBastionSigns); got != 1 {
		t.Fatalf("counted %v failures, want 1", got)
	}
}
