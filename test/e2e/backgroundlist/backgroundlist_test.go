package backgroundlist

import (
	"slices"
	"testing"
)

// TestR_HA_020_TheReportListsExactlyTheDeclaredBackgroundMigrations: unit tier, no data, under a millisecond.
func TestR_HA_020_TheReportListsExactlyTheDeclaredBackgroundMigrations(t *testing.T) {
	entry := func(name, state string) Entry { return Entry{Name: name, Release: "0.9.0", State: state} }
	for _, c := range []struct {
		name     string
		declared []string
		listed   []Entry
		waiting  []string
		err      string
	}{
		{name: "none declared, none listed"},
		{
			name: "none declared, one listed", listed: []Entry{entry("a", "succeeded")},
			err: "the report lists the background migration a, which the binary does not declare",
		},
		{
			name: "one declared, none listed", declared: []string{"a"},
			err: "the report does not list the background migration a, which the binary declares",
		},
		{name: "every declared one succeeded, in any order", declared: []string{"a", "b"}, listed: []Entry{entry("b", "succeeded"), entry("a", "succeeded")}},
		{
			name: "another one listed in the place of the declared one", declared: []string{"a"}, listed: []Entry{entry("b", "succeeded")},
			err: "the report lists the background migration b, which the binary does not declare\n" +
				"the report does not list the background migration a, which the binary declares",
		},
		{
			name: "one listed twice", declared: []string{"a"}, listed: []Entry{entry("a", "succeeded"), entry("a", "succeeded")},
			err: "the report lists the background migration a twice",
		},
		{
			name: "every state before the end waits", declared: []string{"a", "b", "c", "d"},
			listed:  []Entry{entry("a", "pending"), entry("b", "running"), entry("c", "succeeded"), entry("d", "paused")},
			waiting: []string{"a (pending)", "b (running)", "d (paused)"},
		},
		{
			name: "a failed one ends the wait for the others", declared: []string{"a", "b"}, listed: []Entry{entry("a", "running"), entry("b", "failed")},
			waiting: []string{"a (running)"}, err: "the background migration b failed",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			waiting, err := Check(c.declared, c.listed)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.err {
				t.Errorf("error %q, want %q", got, c.err)
			}
			if !slices.Equal(waiting, c.waiting) {
				t.Errorf("waiting for %v, want %v", waiting, c.waiting)
			}
		})
	}
}
