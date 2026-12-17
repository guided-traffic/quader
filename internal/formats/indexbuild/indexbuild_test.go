package indexbuild

import (
	"errors"
	"testing"
	"time"
)

// R-REPO-081: an index's time trails the database clock by 60 s, follows the previous one by a second, waits for a key and never runs
// ahead of the database time minus 59 s.
func TestR_REPO_081_PickDate(t *testing.T) {
	now := time.Date(2026, 11, 8, 10, 0, 30, 400_000_000, time.UTC)
	at := func(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
	prev := func(s string) *time.Time { v := at(s); return &v }
	for _, tc := range []struct {
		name     string
		prev     *time.Time
		earliest time.Time
		date     string
		wait     time.Duration
	}{
		{"first build", nil, time.Time{}, "2026-11-08T09:59:30Z", 0},
		{"after an earlier build", prev("2026-11-08T09:59:10Z"), time.Time{}, "2026-11-08T09:59:30Z", 0},
		{"a build a second ago", prev("2026-11-08T09:59:30Z"), time.Time{}, "2026-11-08T09:59:31Z", 0},
		{"many builds: wait for the clock", prev("2026-11-08T09:59:31Z"), time.Time{}, "2026-11-08T09:59:32Z", 600 * time.Millisecond},
		{"a young key", nil, at("2026-11-08T09:59:31Z"), "2026-11-08T09:59:31Z", 0},
		{"a key bound within a second", nil, at("2026-11-08T09:59:30.5Z"), "2026-11-08T09:59:31Z", 0},
		{"a key that cannot sign yet waits", nil, at("2026-11-08T10:00:00Z"), "2026-11-08T10:00:00Z", 28*time.Second + 600*time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, w := PickDate(now, tc.prev, tc.earliest)
			if !d.Equal(at(tc.date)) || w != tc.wait {
				t.Errorf("= %s, wait %s; want %s, wait %s", d.Format(time.RFC3339), w, tc.date, tc.wait)
			}
		})
	}
}

// R-REPO-081: the current generation, the superseded ones for the keep time and the newest three of the rest stay, in any input order.
func TestR_REPO_081_Retain(t *testing.T) {
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	old, recent := now.Add(-3*time.Hour), now.Add(-5*time.Minute)
	gen := func(n int64, sup *time.Time) Generation { return Generation{Number: n, SupersededAt: sup} }
	numbers := func(gs []Generation) (out []int64) {
		for _, g := range gs {
			out = append(out, g.Number)
		}
		return out
	}
	for _, tc := range []struct {
		name          string
		gens          []Generation
		kept, dropped []int64
	}{
		{"the newest three old ones and the recent one stay", []Generation{gen(6, nil), gen(2, &old), gen(4, &old), gen(1, &old), gen(5, &recent), gen(3, &old)}, []int64{3, 4, 5, 6}, []int64{1, 2}},
		{"recent ones beyond three stay for the keep time", []Generation{gen(1, &recent), gen(2, &recent), gen(3, &recent), gen(4, &recent), gen(5, nil)}, []int64{1, 2, 3, 4, 5}, nil},
		{"a first generation alone", []Generation{gen(1, nil)}, []int64{1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kept, dropped := Retain(tc.gens, now, time.Hour)
			if k, d := numbers(kept), numbers(dropped); !equal(k, tc.kept) || !equal(d, tc.dropped) {
				t.Errorf("kept %v dropped %v; want %v and %v", k, d, tc.kept, tc.dropped)
			}
		})
	}
}

// R-API-090: the wait list names units and change numbers; a unit may be a path or empty, and a list that does not parse or names more
// than 64 units is refused.
func TestR_API_090_ParseWaitFor(t *testing.T) {
	got, err := ParseWaitFor("stable:42, el10/x86_64:7,,:3")
	if err != nil {
		t.Fatal(err)
	}
	want := []WaitTarget{{"stable", 42}, {"el10/x86_64", 7}, {"", 3}}
	if len(got) != len(want) {
		t.Fatalf("= %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %v, want %v", i, got[i], want[i])
		}
	}
	for _, bad := range []string{"stable", "stable:", "stable:-1", "stable:x"} {
		if _, err := ParseWaitFor(bad); !errors.Is(err, ErrWaitFor) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	many := ""
	for i := 0; i <= MaxWaitFor; i++ {
		many += "s:1,"
	}
	if _, err := ParseWaitFor(many); !errors.Is(err, ErrWaitForTooMany) {
		t.Errorf("65 units: %v", err)
	}
}

func equal(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
