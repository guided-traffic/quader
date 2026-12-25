//go:build integration

package valkey

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// TestR_REPO_3270_TwoReplicasTakeTheTurnsOfOneHost: the script hands out the turns the arithmetic of the code does, whichever replica asks:
// 200 asks alternating between two clients answer as the memory of one replica does. A clock of the test, no wait; some 200 round trips.
func TestR_REPO_3270_TwoReplicasTakeTheTurnsOfOneHost(t *testing.T) {
	ks := randHex(8)
	a, b := newClientIn(t, stackConfig(t, 2*time.Second), ks), newClientIn(t, stackConfig(t, 2*time.Second), ks)
	waitAvailable(t, a)
	waitAvailable(t, b)
	shared := []*kv.Pace{kv.NewPace(a.Valkey, nil), kv.NewPace(b.Valkey, nil)}
	memory := kv.NewPace(nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	rnd := rand.New(rand.NewPCG(3, 270)) //nolint:gosec // G404: a repeatable arrival pattern
	now, taken := time.Now().Truncate(time.Microsecond), 0
	for i := range 200 {
		now = now.Add(time.Duration(rnd.Int64N(int64(6 * time.Second))).Truncate(time.Microsecond))
		ask := kv.PaceAsk{
			Host: "registry.example.com:443", PerMinute: []int{15, 40}[rnd.IntN(2)], Now: now,
			MaxWait: time.Duration(rnd.IntN(3)) * 5 * time.Second, Spare: rnd.IntN(4) == 0,
		}
		got, err := shared[i%2].Take(ctx, ask)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := memory.Take(ctx, ask)
		if got != want {
			t.Fatalf("ask %d %+v: %+v, want %+v", i, ask, got, want)
		}
		if got.Taken {
			taken++
		}
	}
	if taken < 50 || taken > 190 {
		t.Errorf("%d of 200 asks took a turn: the pattern met no full or no empty bucket", taken)
	}
	for _, c := range []*client{a, b} {
		if n := metric(t, c.Reg, "quader_valkey_degraded_total", "upstream_pace"); n != 0 {
			t.Errorf("%v asks were answered without Valkey", n)
		}
	}
}
