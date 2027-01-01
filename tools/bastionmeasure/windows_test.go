package main

import (
	"testing"
	"time"
)

// TestSlidingSums: ten made-up records, four within one minute and six an hour later, the last one still running for ten seconds.
func TestSlidingSums(t *testing.T) {
	zero := time.Unix(1_800_000_000, 0)
	at := func(s, ms float64, path string) rec {
		return rec{Time: zero.Add(time.Duration((s*1000 + ms) * float64(time.Millisecond))), DurationMS: ms, Path: path}
	}
	rs := []rec{
		at(0, 100, "/api/npm/p/a/x"), at(20, 100, "/v2/p/b/x/manifests/1"), at(40, 100, "/files/p/c/x"), at(59, 100, "/api/npm/p/a/y"),
		at(3600, 100, "/api/npm/p/d/x"), at(3600, 100, "/api/npm/p/d/y"), at(3659, 100, "/api/npm/p/d/x"), at(3660, 100, "/api/npm/p/e/x"),
		at(3661, 100, "/api/npm/p/e/x"), at(3662, 10_000, "/api/npm/p/f/x?q=1"),
	}
	var evs []event
	for _, r := range rs {
		evs = append(evs, event{r.start(), 1})
	}
	for _, c := range []struct {
		width time.Duration
		want  float64
	}{{time.Minute, 4}, {2 * time.Minute, 6}, {time.Hour, 6}, {2 * time.Hour, 10}} {
		if got := busiestWindow(evs, c.width); got != c.want {
			t.Errorf("busiest window of %s: %v, want %v", c.width, got, c.want)
		}
	}
	// The hour from 20 s on holds b, c, a and d; a name counts once however often it is asked for.
	if got := mostNames(rs, func(r rec) string { return repoOf(r.Path) }, time.Hour); got != 4 {
		t.Errorf("names in an hour: %d, want 4", got)
	}
	// In progress at a whole second: the nine short ones at their start, the long one at ten; the busiest minute holds 3 + 10.
	if got, want := busiestMean(rs, time.Minute)*60, 13.0; got < want-1e-6 || got > want+1e-6 {
		t.Errorf("sum of the busiest minute's seconds: %v, want %v", got, want)
	}
}
