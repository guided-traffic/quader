package quota

import (
	"context"
	"testing"
	"time"
)

// R-REPO-054: a pass leaves the clients a tenth of the upstream's limit, and waits for the renewal the answer names, else for a tenth of
// the window. Unit, no data.
func TestR_REPO_054_AQuotaIsLowAtATenthOfTheLimit(t *testing.T) {
	for _, c := range []struct {
		name string
		q    Quota
		low  bool
		wait time.Duration
		ok   bool
	}{
		{"more than a tenth", Quota{Limit: 10800, Remaining: 1081}, false, 0, false},
		{"a tenth", Quota{Limit: 10800, Remaining: 1080, Reset: time.Minute, Window: time.Hour}, true, time.Minute, true},
		{"a tenth of a window that moves", Quota{Limit: 100, Remaining: 10, Window: 6 * time.Hour}, true, 36 * time.Minute, true},
		{"a limit below ten with one left", Quota{Limit: 5, Remaining: 1}, false, 0, false},
		{"a limit below ten that is used up", Quota{Limit: 5}, true, 0, false},
		{"one left of a limit not named", Quota{Remaining: 1}, false, 0, false},
		{"none left of a limit not named", Quota{}, true, 0, false},
	} {
		if got := c.q.Low(); got != c.low {
			t.Errorf("%s: low %v", c.name, got)
		}
		if d, ok := c.q.Wait(); d != c.wait || ok != c.ok {
			t.Errorf("%s: wait %s, %v, want %s, %v", c.name, d, ok, c.wait, c.ok)
		}
	}
}

// R-REPO-054: of the answers to one request the one that asks for the most patience counts, else the last; a request nobody reads the
// quotas of notes none. Unit, no data.
func TestR_REPO_054_TheTightestQuotaOfARequestCounts(t *testing.T) {
	plenty, later := Quota{Limit: 100, Remaining: 90}, Quota{Limit: 100, Remaining: 80}
	short, long := Quota{Limit: 100, Remaining: 9, Reset: time.Second}, Quota{Limit: 100, Remaining: 10, Reset: time.Minute}
	for _, c := range []struct {
		name  string
		noted []Quota
		want  Quota
	}{
		{"the last of two with enough left", []Quota{plenty, later}, later},
		{"a low one before one with enough left", []Quota{short, plenty}, short},
		{"a low one after one with enough left", []Quota{plenty, short}, short},
		{"the longer wait of two low ones", []Quota{long, short}, long},
		{"the longer wait of two low ones, noted last", []Quota{short, long}, long},
	} {
		var s Notes
		ctx := With(context.Background(), &s)
		if _, ok := s.Tightest(); ok || !Noted(ctx) {
			t.Errorf("%s: a request without an answer has a quota, or nobody reads it", c.name)
		}
		for _, q := range c.noted {
			Note(ctx, q)
		}
		if got, ok := s.Tightest(); !ok || got != c.want {
			t.Errorf("%s: %+v, %v, want %+v", c.name, got, ok, c.want)
		}
	}
	if Noted(context.Background()) {
		t.Error("a request outside a pass is read for its quota")
	}
	Note(context.Background(), plenty)
}
