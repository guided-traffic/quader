package vsx

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// TestR_VSX_030_TheOrderOfASearch orders one set of hits by relevance (the exact ID, the IDs that begin with the text, the rest by ID), by
// date, by display name and by publisher, each in the direction asked and by ID between equals.
func TestR_VSX_030_TheOrderOfASearch(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	hits := []rows.Hit{
		{Folded: "zeta.go", DisplayName: "acme.go helper", PublishedAt: day(3)},
		{Folded: "acme.go-extra", DisplayName: "Zed", PublishedAt: day(1)},
		{Folded: "acme.go", DisplayName: "Go", PublishedAt: day(2)},
		{Folded: "acme.base", DisplayName: "go base", PublishedAt: day(2)},
	}
	for _, c := range []struct {
		name  string
		text  string
		by    hitOrder
		order query.SortOrder
		want  []string
	}{
		{"by relevance", " Acme.Go", byRelevance, query.DefaultOrder, []string{"acme.go", "acme.go-extra", "acme.base", "zeta.go"}},
		{"by relevance without a text", "", byRelevance, query.DefaultOrder, []string{"acme.base", "acme.go", "acme.go-extra", "zeta.go"}},
		{"the newest first", "", byDate, query.DefaultOrder, []string{"zeta.go", "acme.base", "acme.go", "acme.go-extra"}},
		{"the oldest first", "", byDate, query.Ascending, []string{"acme.go-extra", "acme.base", "acme.go", "zeta.go"}},
		{"by display name", "", byDisplayName, query.DefaultOrder, []string{"zeta.go", "acme.go", "acme.base", "acme.go-extra"}},
		{"by publisher, descending", "", byPublisher, query.Descending, []string{"zeta.go", "acme.base", "acme.go", "acme.go-extra"}},
	} {
		got := slices.Clone(hits)
		orderHits(got, c.text, c.by, c.order)
		var ids []string
		for _, h := range got {
			ids = append(ids, h.Folded)
		}
		if !slices.Equal(ids, c.want) {
			t.Errorf("%s: %v, want %v", c.name, ids, c.want)
		}
	}
}

// TestR_VSX_010_ASearchPastItsHitsIsAnEmptyPage answers the largest offset a search takes with no hit and the count of them all.
func TestR_VSX_010_ASearchPastItsHitsIsAnEmptyPage(t *testing.T) {
	for _, hits := range [][]rows.Hit{nil, {{Folded: "acme.base"}, {Folded: "acme.go"}, {Folded: "zeta.go"}}} {
		if got, total := (localSearch{offset: math.MaxInt32, size: searchSize}).page(hits); len(got) != 0 || total != len(hits) {
			t.Errorf("%d hits: %v of %d, want an empty page of them all", len(hits), got, total)
		}
	}
}
