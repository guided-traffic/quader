package kv

import (
	"context"
	"math/rand/v2"
	"strconv"
	"testing"
	"time"
)

var paceStart = time.UnixMicro(1_700_000_000_000_000)

func take(t *testing.T, p *Pace, a PaceAsk) PaceTurn {
	t.Helper()
	turn, err := p.Take(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

// mostIn returns the most starts that any 60 seconds hold, the starts in order.
func mostIn(starts []time.Duration) int {
	most, from := 0, 0
	for i, s := range starts {
		for s-starts[from] >= time.Minute {
			from++
		}
		most = max(most, i-from+1)
	}
	return most
}

func TestR_REPO_3270_NoMinuteHoldsMoreThanTheValue(t *testing.T) {
	for _, values := range [][]int{{1}, {2}, {3}, {15}, {600}, {60000}, {15, 4}, {600, 2}, {2, 1}} {
		name, limit := "", 0
		for _, v := range values {
			name, limit = name+" "+strconv.Itoa(v), max(limit, v)
		}
		t.Run("values"+name, func(t *testing.T) {
			for seed := range uint64(8) {
				rnd := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // G404: a repeatable arrival pattern
				p := NewPace(nil, nil)
				var starts []time.Duration
				at := time.Duration(0)
				for range min(12*limit, 20000) + 40 {
					// Bursts and pauses around the value's own rate, so the pattern meets a full and an empty bucket.
					if rnd.IntN(3) > 0 {
						at += time.Duration(rnd.Int64N(int64(3 * time.Minute / time.Duration(limit))))
					}
					if rnd.IntN(4*limit) == 0 {
						at += time.Duration(rnd.Int64N(int64(2 * time.Minute)))
					}
					at = at.Truncate(time.Microsecond) // the state's unit
					turn := take(t, p, PaceAsk{
						Host: "h", PerMinute: values[rnd.IntN(len(values))], Now: paceStart.Add(at),
						MaxWait: time.Duration(rnd.IntN(3)) * 10 * time.Second, Spare: rnd.IntN(5) == 0,
					})
					if turn.Taken {
						starts = append(starts, at+turn.Wait)
					}
				}
				if len(starts) < 5 {
					t.Fatalf("seed %d: %d starts, too few to judge", seed, len(starts))
				}
				sortDurations(starts)
				if most := mostIn(starts); most > limit {
					t.Fatalf("seed %d: %d requests start within 60 s, want at most %d", seed, most, limit)
				}
			}
		})
	}
}

func sortDurations(d []time.Duration) {
	for i := 1; i < len(d); i++ { // nearly sorted already: only the waits move a start behind a later one
		for j := i; j > 0 && d[j] < d[j-1]; j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
}

func TestR_REPO_3270_AThirdStartsAtOnceAndTheRestIsSpread(t *testing.T) {
	for _, c := range []struct {
		value, atOnce int
		then          time.Duration
	}{{1, 1, time.Minute}, {2, 1, time.Minute}, {3, 1, 30 * time.Second}, {15, 5, 6 * time.Second}, {600, 200, 150 * time.Millisecond}} {
		p := NewPace(nil, nil)
		ask := PaceAsk{Host: "h", PerMinute: c.value, Now: paceStart}
		for i := range c.atOnce {
			if turn := take(t, p, ask); !turn.Taken || turn.Wait != 0 {
				t.Fatalf("value %d: request %d of a rested host = %+v, want at once", c.value, i+1, turn)
			}
		}
		if turn := take(t, p, ask); turn.Taken || turn.Wait != c.then {
			t.Errorf("value %d: the request after them = %+v, want none before %s", c.value, turn, c.then)
		}
		// A request that takes no turn leaves no trace: the one that waits long enough gets the turn it was shown.
		ask.MaxWait = c.then
		if turn := take(t, p, ask); !turn.Taken || turn.Wait != c.then {
			t.Errorf("value %d: a request that waits = %+v, want the turn after %s", c.value, turn, c.then)
		}
	}
}

func TestR_REPO_3270_ABackgroundRequestLeavesAClientsTurn(t *testing.T) {
	p := NewPace(nil, nil)
	bg := PaceAsk{Host: "h", PerMinute: 15, Now: paceStart, Spare: true}
	n := 0
	for take(t, p, bg).Taken {
		n++
	}
	if n != 4 {
		t.Errorf("%d background requests started at once, want one fewer than the 5 of clients", n)
	}
	if turn := take(t, p, PaceAsk{Host: "h", PerMinute: 15, Now: paceStart}); !turn.Taken || turn.Wait != 0 {
		t.Errorf("the client's request after them = %+v, want at once", turn)
	}
	// A value whose turns come one by one gives a background request the turn no client took for a whole interval.
	client := PaceAsk{Host: "slow", PerMinute: 2, Now: paceStart}
	take(t, p, client)
	bg = PaceAsk{Host: "slow", PerMinute: 2, Now: paceStart.Add(time.Minute), Spare: true}
	if turn := take(t, p, bg); turn.Taken || turn.Wait != time.Minute {
		t.Errorf("a background request when the turn comes free = %+v, want it left to a client for another minute", turn)
	}
	bg.Now = paceStart.Add(2 * time.Minute)
	if turn := take(t, p, bg); !turn.Taken {
		t.Errorf("a background request after an interval without a client = %+v, want taken", turn)
	}
}

func TestR_REPO_3270_HostsAreApartAndAReplicaWithoutValkeyTakesItsPart(t *testing.T) {
	replicas := 4
	p := NewPace(nil, func() int { return replicas })
	atOnce := func(host string, value int) (n int) {
		for take(t, p, PaceAsk{Host: host, PerMinute: value, Now: paceStart}).Taken {
			n++
		}
		return n
	}
	if n := atOnce("a", 60); n != 5 {
		t.Errorf("%d at once of 60 a minute on one of 4 replicas, want the 5 of its 15", n)
	}
	if n := atOnce("b", 60); n != 5 {
		t.Errorf("%d at once on another host, want its own 5", n)
	}
	if n := atOnce("c", 2); n != 1 {
		t.Errorf("%d at once of 2 a minute on one of 4 replicas, want at least one", n)
	}
}
