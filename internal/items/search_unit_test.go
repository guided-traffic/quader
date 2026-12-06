package items

import (
	"context"
	"slices"
	"testing"
	"time"
)

// TestR_API_028_TheStepsOfASearch: a name in the order of relevance reads its rungs one statement each (a part from 3 characters, a
// similar name from 4); the order of the name and of the time read one statement whatever the text.
func TestR_API_028_TheStepsOfASearch(t *testing.T) {
	cases := []struct {
		sq   SearchQuery
		want []searchStep
	}{
		{SearchQuery{Text: "ab"}, []searchStep{{tier: 1}, {tier: 2}}},
		{SearchQuery{Text: "abc"}, []searchStep{{tier: 1}, {tier: 2}, {tier: 3}}},
		{SearchQuery{Text: "setup"}, []searchStep{{tier: 1}, {tier: 2}, {tier: 3}, {similar: true}}},
		{SearchQuery{Text: "team-a"}, []searchStep{{tier: 1}, {tier: 2}, {tier: 3}}}, // several words: no similar rung
		{SearchQuery{Text: "setup", Sort: SortName}, []searchStep{{tier: 9}}},
		{SearchQuery{Text: "setup", Sort: SortModified}, []searchStep{{tier: 9, byTime: true}}},
		{SearchQuery{}, []searchStep{{tier: 0}}},
		{SearchQuery{Sort: SortModified}, []searchStep{{tier: 0, byTime: true}}},
	}
	for _, c := range cases {
		if got := c.sq.steps(); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %+v", c.sq, got)
		}
	}
}

// TestR_API_028_ACursorReadsBack: the keys after a hit the caller sees name its step and its keys; a malformed or foreign cursor is
// refused before any statement.
func TestR_API_028_ACursorReadsBack(t *testing.T) {
	s := &Store{cursors: newProcessKeys()}
	steps := SearchQuery{Text: "setup"}.steps()
	at := time.Date(2026, 12, 6, 10, 0, 0, 123456000, time.UTC)
	h := Hit{ID: 42, NameFold: "settup.exe", ModifiedAt: at, score: 0.625, word: "settup", step: 3}
	step, pos, err := s.searchStart(context.Background(), nil, SearchQuery{Text: "setup", After: visibleKeys(h)}, steps, nil)
	if err != nil || step != 3 || pos == nil || pos.id != 42 || pos.name != "settup.exe" || pos.score != 0.625 || pos.word != "settup" || !pos.time.Equal(at) {
		t.Fatalf("%d %+v %v", step, pos, err)
	}
	step, pos, err = s.searchStart(context.Background(), nil, SearchQuery{Text: "setup", After: []string{"s", "2"}}, steps, nil)
	if err != nil || step != 2 || pos != nil {
		t.Fatalf("%d %+v %v", step, pos, err)
	}
	for _, bad := range [][]string{
		{"v", "9", "0", "x", "1", at.Format(time.RFC3339Nano)},
		{"v", "1"},
		{"x", "1"},
		{"h", "1", "nope"},
		{"h", "1", hiddenPosition + "42.process.AAAA"},
		{"h", "1", sealPosition(newProcessKeys(), 0, searchSealScope, 42)},
	} {
		if _, _, err := s.searchStart(context.Background(), nil, SearchQuery{Text: "setup", After: bad}, steps, nil); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}
