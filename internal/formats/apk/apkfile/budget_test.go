package apkfile

import (
	"errors"
	"testing"
	"unsafe"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// TestR_APK_015_WhatADecodeBuildsIsSpentInFull: what the decoders spend on a package, a dependency and a text covers the value twice, so
// a field added to one of them is spent too. Unit tier.
func TestR_APK_015_WhatADecodeBuildsIsSpentInFull(t *testing.T) {
	if n := int64(unsafe.Sizeof(Info{})); n > InfoSize || 2*n+3*MaxDigestBytes > InfoBytes {
		t.Errorf("a package takes %d bytes, %d are spent on one, %d on a decoded one", n, InfoSize, InfoBytes)
	}
	if n := 2 * int64(unsafe.Sizeof(version.Dependency{})); n > DependencyBytes {
		t.Errorf("a dependency takes %d bytes, %d are spent", n, DependencyBytes)
	}
	if n := 2 * int64(unsafe.Sizeof("")); n > TextBytes {
		t.Errorf("a text takes %d bytes, %d are spent", n, TextBytes)
	}
}

// TestR_APK_015_ABudgetIsSpentOnce: a budget charges what is spent, refuses what goes beyond it with 413 and the bound's key, charges
// nothing for that, and stays spent; an error of the charge is the budget's error from then on. Unit tier.
func TestR_APK_015_ABudgetIsSpentOnce(t *testing.T) {
	var charged int64
	b := NewBudget(100, func(n int64) error { charged += n; return nil })
	if err := b.Spend(100); err != nil {
		t.Fatal(err)
	}
	err := b.Spend(1)
	e, _ := errs.As(err)
	if e == nil || e.Status() != 413 || e.Bound == nil || e.Bound.Key != errs.BoundAPKDecodedBytes || charged != 100 {
		t.Errorf("one byte beyond the budget: %v, %d charged", err, charged)
	}
	if again := b.Spend(0); !errors.Is(again, err) {
		t.Errorf("a spent budget: %v", again)
	}
	if r := b.Refusal(errors.New("entry 7"), InvalidIndex); !errors.Is(r, err) {
		t.Errorf("a decode the budget ended says %v", r)
	}

	full := errors.New("no room")
	b = NewBudget(100, func(int64) error { return full })
	if err := b.Spend(1); !errors.Is(err, full) || !errors.Is(b.Spend(1), full) {
		t.Errorf("a refused charge: %v", err)
	}
}
