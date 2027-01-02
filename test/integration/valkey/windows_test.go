//go:build integration

package valkey

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_9350_ReplicasAddUpWhatABastionTakes: two replicas add to the windows of two registrations in one round trip each and read the
// sums of both; a counter's name and its life of two windows are R-ARCH-030's, and a later addition does not prolong it. What was added to a
// window that is over is read back beside the additions to the next one, and a counter nobody added to reads 0 and is not made by it.
func TestR_BAS_9350_ReplicasAddUpWhatABastionTakes(t *testing.T) {
	v := testenv.ValkeyConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ks := randHex(8)
	a, b := newClientIn(t, stackConfig(t, 2*time.Second), ks), newClientIn(t, stackConfig(t, 2*time.Second), ks)
	waitAvailable(t, a)
	waitAvailable(t, b)
	const one, two = "0192f1c4-0000-7000-8000-0000000000b1", "0192f1c4-0000-7000-8000-0000000000b2"
	adds := func(n int64) []kv.WindowAdd {
		return []kv.WindowAdd{
			{Measure: "anon5m", ID: one, Index: 5, Window: 5 * time.Minute, N: n},
			{Measure: "anon1h", ID: one, Index: 5, Window: time.Hour, N: 2 * n},
			{Measure: "anon5m", ID: two, Index: 5, Window: 5 * time.Minute, N: 1},
		}
	}
	for i, step := range []struct {
		c    *client
		n    int64
		want []int64
	}{{a, 10, []int64{10, 20, 1}}, {b, 5, []int64{15, 30, 2}}, {a, 1, []int64{16, 32, 3}}} {
		got, none, err := kv.NewWindowStore(step.c.Valkey).AddWindows(ctx, adds(step.n), nil)
		if err != nil || !slices.Equal(got, step.want) || len(none) != 0 {
			t.Fatalf("step %d: %v, %v, want %v", i, got, err, step.want)
		}
		if i == 0 {
			time.Sleep(50 * time.Millisecond) // the life of the counters runs
		}
	}
	admin := adminAt(t, v, a.Status().Primary)
	for measure, life := range map[string]time.Duration{"anon5m": 10 * time.Minute, "anon1h": 2 * time.Hour} {
		key := runPrefix + strings.ToLower(ks[:12]) + ":bsign:v1:" + measure + ":" + one + ":5"
		if _, found := getKey(ctx, t, admin, key); !found {
			t.Fatalf("no key %s", key)
		}
		if d := pttl(ctx, t, admin, key); d <= life-10*time.Second || d > life-50*time.Millisecond {
			t.Fatalf("PTTL of %s = %s, want what is left of %s since the first addition", key, d, life)
		}
	}

	next := []kv.WindowAdd{{Measure: "anon5m", ID: one, Index: 6, Window: 5 * time.Minute, N: 4}}
	over := []kv.WindowRead{{Measure: "anon5m", ID: one, Index: 5}, {Measure: "anon5m", ID: one, Index: 4}, {Measure: "anon5m", ID: one, Index: 6}}
	sums, values, err := kv.NewWindowStore(b.Valkey).AddWindows(ctx, next, over)
	if err != nil || !slices.Equal(sums, []int64{4}) || !slices.Equal(values, []int64{16, 0, 4}) {
		t.Fatalf("added %v and read %v, %v, want 4 and 16, 0, 4", sums, values, err)
	}
	if sums, values, err = kv.NewWindowStore(a.Valkey).AddWindows(ctx, nil, over[:2]); err != nil || len(sums) != 0 || !slices.Equal(values, []int64{16, 0}) {
		t.Fatalf("read alone %v, %v, want 16 and 0", values, err)
	}
	if _, found := getKey(ctx, t, admin, runPrefix+strings.ToLower(ks[:12])+":bsign:v1:anon5m:"+one+":4"); found {
		t.Fatal("a read made a counter")
	}
}
