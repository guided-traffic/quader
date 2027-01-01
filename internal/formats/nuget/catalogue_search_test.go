package nuget

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_NUGET_035_ASearchTakesTheHitsItAskedFor (Q-NUGET-66300): of an answer with more hits than were asked for the search takes those,
// whatever the others are, and the next page begins behind them, also in a feed that answers all it has to every page; an answer that is no search result is refused. Unit, three hits of some
// 100 bytes, milliseconds.
func TestR_NUGET_035_ASearchTakesTheHitsItAskedFor(t *testing.T) {
	answer := `{"totalHits":9,"data":[
		{"id":"Acme.A","version":"1.0.0","description":"One","tags":["a","b"],"totalDownloads":7,"verified":true},
		{"id":"Acme.B","version":"2.0.0","tags":"c d","deprecation":{"reasons":["Legacy"]}},
		{"id":["no","text"]}]}`
	f := newFakeUpstream(true, true)
	f.search = func(url.Values) (int, []byte) { return http.StatusOK, []byte(answer) }
	search := func(ctx context.Context) (discover.SearchPage, error) {
		return remoteAdapter{}.Search(ctx, f, discover.SearchQuery{Text: "acme", Limit: 2})
	}
	p := formattest.CheckSearchAnswer(t, search, "acme.a", "acme.b")
	if p.Total != 9 || p.Done || discover.Offset(p.Cursor) != 2 {
		t.Errorf("the page is %+v, want nine in all and the next page behind the two", p)
	}
	if h := p.Hits[0]; h.Description != "One" || h.Latest != "1.0.0" || len(h.Keywords) != 2 || h.Downloads == nil || *h.Downloads != 7 ||
		len(h.Flags) != 1 || h.Flags[0] != "verified" {
		t.Errorf("the first hit is %+v", h)
	}
	if h := p.Hits[1]; len(h.Keywords) != 2 || len(h.Flags) != 1 || h.Flags[0] != "deprecated" {
		t.Errorf("the second hit is %+v", h)
	}
	// A feed of static files answers every package whatever take and skip say: a page is its part of them.
	answer = `{"totalHits":5,"data":[{"id":"Acme.A"},{"id":"Acme.B"},{"id":"Acme.C"},{"id":"Acme.D"},{"id":"Acme.E"}]}`
	var got []string
	q := discover.SearchQuery{Text: "acme", Limit: 2}
	for range 3 {
		p, err := remoteAdapter{}.Search(t.Context(), f, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range p.Hits {
			got = append(got, h.Name)
		}
		q.Cursor = p.Cursor
	}
	if want := []string{"acme.a", "acme.b", "acme.c", "acme.d", "acme.e"}; !slices.Equal(got, want) || q.Cursor != nil {
		t.Errorf("the pages of a feed of static files: %q, a next one %s, want %q and none", got, q.Cursor, want)
	}
	for _, answer = range []string{`[]`, `{"data":{}}`, `{"data":[{"id":1}]}`, `{"data":[]} x`, `{"data":[`} {
		if _, err := search(t.Context()); codeOfErr(err) != errs.CodeNuGetInvalidUpstreamDocument {
			t.Errorf("the answer %s: %v, want it refused", answer, err)
		}
	}
	answer = `{"totalHits":0,"data":null}`
	if p, err := search(t.Context()); err != nil || !p.Done || len(p.Hits) != 0 {
		t.Errorf("an answer without hits: %+v, %v", p, err)
	}
}
