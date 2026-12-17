package deb

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// TestR_DEB_010_TheNumbersOfARaisedSuiteAreTheRaisesOwn: the pre-commit step holds a raised suite's row to the commit, so the numbers a
// client waits on are the ones the raise returned, and only a suite it did not raise is read (Q-DEB-171). With every suite raised
// nothing is read: the queries are nil here, and a read would panic.
func TestR_DEB_010_TheNumbersOfARaisedSuiteAreTheRaisesOwn(t *testing.T) {
	raised := map[string]rows.SuiteSeq{
		"bookworm": {Suite: "bookworm", ChangeSeq: 7, PublishedSeq: 5},
		"stable":   {Suite: "stable", ChangeSeq: 3, PublishedSeq: 3},
	}
	got, err := seqsOf(context.Background(), nil, 1, []string{"bookworm", "stable"}, raised)
	if err != nil {
		t.Fatal(err)
	}
	want := []rows.SuiteSeq{raised["bookworm"], raised["stable"]}
	if !slices.Equal(got, want) {
		t.Fatalf("numbers %v, want %v in the order of the suites", got, want)
	}
}
