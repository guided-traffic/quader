package evaluate

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-010, Q-VULN-384: the claimed-name matches the commit hook inserted with its reads are kept only when they are the ones the
// claims rule decides: the one name evaluated, with exactly the advisories and kinds the evaluation read. Anything else is undone.
func TestR_VULN_010_TheClaimedMatchesSentWithTheReadsAreKeptOnlyWhereTheRuleAgrees(t *testing.T) {
	got := store.ClaimedForItem{
		Name:     "@acme/ui",
		Live:     map[string]advisory.Kind{"MAL-1": advisory.KindMalicious, "GHSA-2": advisory.KindVulnerability},
		Inserted: map[string]bool{"MAL-1": true},
	}
	both := []claimedMatch{
		{name: "@acme/ui", id: "GHSA-2", kind: advisory.KindVulnerability},
		{name: "@acme/ui", id: "MAL-1", kind: advisory.KindMalicious},
	}
	for _, tc := range []struct {
		why     string
		names   []string
		matches []claimedMatch
		want    bool
	}{
		{"the same name, advisories and kinds", []string{"@acme/ui"}, both, true},
		{"another name", []string{"@acme/web"}, both, false},
		{"more than one name", []string{"@acme/ui", "@acme/web"}, both, false},
		{"an advisory the rule does not keep", []string{"@acme/ui"}, both[:1], false},
		{"an advisory the write does not hold", []string{"@acme/ui"}, append(both[:1:1], claimedMatch{name: "@acme/ui", id: "GHSA-3", kind: advisory.KindVulnerability}), false},
		{"another kind", []string{"@acme/ui"}, []claimedMatch{both[0], {name: "@acme/ui", id: "MAL-1", kind: advisory.KindVulnerability}}, false},
		{"no match where the write holds some", []string{"@acme/ui"}, nil, false},
	} {
		w := &claimedWrite{got: got}
		if ok := w.agrees(tc.names, tc.matches); ok != tc.want {
			t.Errorf("%s: agrees = %v, want %v", tc.why, ok, tc.want)
		}
	}
	none := &claimedWrite{got: store.ClaimedForItem{Name: "left-pad", Live: map[string]advisory.Kind{}}}
	if !none.agrees([]string{"left-pad"}, nil) {
		t.Error("a claimed name without advisories does not agree with no match")
	}
	if step := none.undo(context.Background(), "npm"); step != nil || !none.settled {
		t.Errorf("a write that inserted nothing: undo step %v, settled %v; want none, settled", step != nil, none.settled)
	}
	w := &claimedWrite{got: got}
	if step := w.undo(context.Background(), "npm"); step == nil || !w.settled {
		t.Errorf("a write that inserted a row: undo step %v, settled %v; want a step, settled", step != nil, w.settled)
	}
}
