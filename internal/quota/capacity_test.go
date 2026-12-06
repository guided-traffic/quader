package quota

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_029_TheCapacityLevels: a declared level wins over the administrator's, the administrator's over the default (80 and 95),
// a stored level outside 1 to 100 is not used, and a warning level that does not stay below the refusal level is taken as it.
func TestR_STOR_029_TheCapacityLevels(t *testing.T) {
	cases := []struct {
		name        string
		warn, limit int
		raw         string
		want        Levels
	}{
		{"default", 0, 0, "", Levels{WarnPercent: 80, LimitPercent: 95}},
		{"the administrator's", 0, 0, `{"warnPercent":70,"limitPercent":90}`, Levels{WarnPercent: 70, LimitPercent: 90}},
		{"a stored level out of range", 0, 0, `{"warnPercent":0,"limitPercent":150}`, Levels{WarnPercent: 80, LimitPercent: 95}},
		{"declared over the administrator's", 85, 0, `{"warnPercent":70,"limitPercent":90}`, Levels{WarnPercent: 85, LimitPercent: 90, WarnDeclared: true}},
		{"both declared", 60, 75, `{"warnPercent":70,"limitPercent":90}`, Levels{WarnPercent: 60, LimitPercent: 75, WarnDeclared: true, LimitDeclared: true}},
		{"a refusal level declared below the default warning", 0, 70, "", Levels{WarnPercent: 70, LimitPercent: 70, LimitDeclared: true}},
	}
	for _, c := range cases {
		s := New(Options{DeclaredWarnPercent: c.warn, DeclaredLimitPercent: c.limit})
		if got := s.levelsFrom(c.raw); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestR_STOR_029_TheAdministratorsLevels: a write keeps what it leaves out, refuses a declared level it changes with 409
// managed_by_config, a level outside 1 to 100 and a warning level not below the refusal level with 422, and accepts the declared
// level sent back unchanged (a document read and sent back works).
func TestR_STOR_029_TheAdministratorsLevels(t *testing.T) {
	n := func(v int) *int { return &v }
	cur := Levels{WarnPercent: 80, LimitPercent: 95}
	s := New(Options{})
	if got, err := s.nextLevels(cur, n(70), nil); err != nil || got.WarnPercent != 70 || got.LimitPercent != 95 {
		t.Fatalf("warning 70: %+v %v", got, err)
	}
	for name, w := range map[string][2]*int{"a level of 0": {n(0), nil}, "above 100": {nil, n(101)}, "warning at the refusal": {n(95), nil}} {
		_, err := s.nextLevels(cur, w[0], w[1])
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation {
			t.Errorf("%s: %v, want 422", name, err)
		}
	}
	declared := Levels{WarnPercent: 80, LimitPercent: 90, LimitDeclared: true}
	if _, err := s.nextLevels(declared, nil, n(98)); err == nil {
		t.Fatal("a declared level was changed")
	} else if e, _ := errs.As(err); e.Code != errs.CodeManagedByConfig || e.Status() != http.StatusConflict {
		t.Fatalf("a declared level: %v, want 409 managed_by_config", err)
	}
	if got, err := s.nextLevels(declared, n(85), n(90)); err != nil || got.WarnPercent != 85 {
		t.Fatalf("the declared level sent back: %+v %v", got, err)
	}
}

// TestR_STOR_029_TheCapacityGuard: no stated capacity is no guard; the states by the levels; the refusal at the refusal level (also
// for a declared length that would cross it) names the system, the figures and who can change them, with no Retry-After.
func TestR_STOR_029_TheCapacityGuard(t *testing.T) {
	const gib = int64(1 << 30)
	lv := Levels{WarnPercent: 80, LimitPercent: 95}
	for _, c := range []struct {
		capacity, used int64
		want           string
	}{
		{0, 1 << 50, CapacityNone},
		{100 * gib, 79 * gib, CapacityOK},
		{100 * gib, 80 * gib, CapacityWarning},
		{100 * gib, 95 * gib, CapacityLimit},
		{100 * gib, 120 * gib, CapacityLimit},
	} {
		if got := (Capacity{Bytes: c.capacity, Used: c.used, Levels: lv}).State(); got != c.want {
			t.Errorf("%d of %d: %s, want %s", c.used, c.capacity, got, c.want)
		}
	}
	if _, over := decideCapacity(0, 1<<50, 95, 1<<40); over {
		t.Error("no capacity refused")
	}
	if _, over := decideCapacity(100*gib, 90*gib, 95, -1); over {
		t.Error("below the level with a length unknown refused")
	}
	if _, over := decideCapacity(100*gib, 90*gib, 95, 6*gib); !over {
		t.Error("a declared length that crosses the level was admitted")
	}
	e, _ := errs.As(CapacityExceeded(Capacity{Bytes: 100 * gib, Used: 96 * gib, Levels: lv}, -1))
	if e.Status() != http.StatusInsufficientStorage || e.Code != errs.CodeQuotaExceeded || e.RetryAfter != 0 {
		t.Fatalf("%d %s retry %v", e.Status(), e.Code, e.RetryAfter)
	}
	if e.Extensions["quota"] != "system" || e.Extensions["scope"] != "system" || e.Extensions["limitBytes"] != 95*gib ||
		e.Extensions["usedBytes"] != 96*gib {
		t.Fatalf("members %v", e.Extensions)
	}
	for _, want := range []string{"96.0 GiB", "95.0 GiB", "95 %", "100.0 GiB", "instance administrator"} {
		if !strings.Contains(e.Detail, want) {
			t.Errorf("the sentence %q does not name %q", e.Detail, want)
		}
	}
}
