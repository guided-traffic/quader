package nuget

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// listDocument is the document {"<list>":[entry, …]} of n entries.
func listDocument(list, entry string, n int) []byte {
	return []byte(`{"` + list + `":[` + strings.TrimSuffix(strings.Repeat(entry+",", n), ",") + `]}`)
}

// discoveryCase is a mirror whose upstream answers a catalog of one page, or a search.
func discoveryCase(page, search []byte) *fakeUpstream {
	f := newFakeUpstream(true, true)
	f.setCatalog([]catalogItem{{"Acme.A", "1.0.0", t1, false}})
	if page != nil {
		f.pages[fakeBase+"/catalog/page0.json"] = page
	}
	f.search = func(url.Values) (int, []byte) { return http.StatusOK, search }
	return f
}

// TestR_REPO_051_ADiscoveryDocumentIsReadWithinItsBound (Q-NUGET-66300): a catalog page or a search answer of more
// entries than Quader reads ends the pass at the entry after the bound, which the error names as Quader's own; one
// within it is read. The index' bound is the remote package's test. Unit, 5,001 items and as many hits of some 60 bytes, milliseconds.
func TestR_REPO_051_ADiscoveryDocumentIsReadWithinItsBound(t *testing.T) {
	item := `{"@type":"nuget:PackageDetails","commitTimeStamp":"` + t1 + `","nuget:id":"Acme.A"}`
	for _, c := range []struct {
		name   string
		method discover.Method
		bound  int
		answer func(n int) *fakeUpstream
	}{
		{"items of a page", discover.MethodFeed, remote.MaxCatalogItems, func(n int) *fakeUpstream { return discoveryCase(listDocument("items", item, n), nil) }},
		{"hits of a search", discover.MethodListing, remote.MaxCatalogItems, func(n int) *fakeUpstream { return discoveryCase(nil, listDocument("data", `{"id":"Acme.A"}`, n)) }},
	} {
		rq := discover.PageRequest{Method: c.method, Scope: admit("acme.")}
		if p, err := lister(t).MirrorNames(t.Context(), c.answer(c.bound), rq); err != nil || len(p.Names) != 1 {
			t.Errorf("%s: %d at the bound: %+v, %v", c.name, c.bound, p, err)
		}
		_, err := lister(t).MirrorNames(t.Context(), c.answer(c.bound+1), rq)
		e, ok := errs.As(err)
		if b, bounded := errs.BoundOf(err); !ok || e.Code != errs.CodeNuGetInvalidUpstreamDocument || !bounded || b.Limit != int64(c.bound) {
			t.Errorf("%s: one past the bound: %v (%+v), want the document refused at %d", c.name, err, b, c.bound)
		}
	}
}

// TestR_REPO_051_WhatAMirrorReadsOfAFeedIsCharged (R-ARCH-005 step 4): the index, the pages and a search answer are charged while they are
// read and given back with the answer of the call; a replica without room ends the call with server_busy, whichever document it is at.
// Unit, documents of a few hundred bytes, milliseconds.
func TestR_REPO_051_WhatAMirrorReadsOfAFeedIsCharged(t *testing.T) {
	for method, documents := range map[discover.Method]int{discover.MethodFeed: 2, discover.MethodListing: 1} {
		rq := discover.PageRequest{Method: method, Scope: admit("acme.")}
		f := discoveryCase(nil, listDocument("data", `{"id":"Acme.A"}`, 1))
		var l formattest.WorkLedger
		if p, err := lister(t).MirrorNames(l.In(t.Context()), f, rq); err != nil || len(p.Names) != 1 || l.Charged == 0 || l.Held != 0 {
			t.Errorf("%s: %+v, %v, charged %d and left %d, want a charge and none left", method, p, err, l.Charged, l.Held)
		}
		for grants := range documents {
			l := formattest.WorkLedger{Refuse: true, Grants: grants}
			_, err := lister(t).MirrorNames(l.In(t.Context()), f, rq)
			if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || l.Held != 0 {
				t.Errorf("%s without room after %d charges: %v, %d held, want server_busy and none", method, grants, err, l.Held)
			}
		}
	}
}

// TestR_REPO_051_AnUnreadableEntryOfAFeedEndsThePass: a page of the index or an item whose commit is at no time ends the pass whatever
// the cursor is, and a record of a type this format does not read is passed with its commit. Unit, one entry each, microseconds.
func TestR_REPO_051_AnUnreadableEntryOfAFeedEndsThePass(t *testing.T) {
	since := []byte(`{"commit":"` + t2 + `"}`)
	rq := discover.PageRequest{Method: discover.MethodFeed, Kind: discover.PassIncremental, Since: since, Scope: admit("acme.")}
	pageURL := fakeBase + "/catalog/page0.json"
	for want, f := range map[string]*fakeUpstream{
		"A page of the upstream's catalog index has a commitTimeStamp that is no time.": func() *fakeUpstream {
			f := discoveryCase(nil, nil)
			f.pages[fakeCatLog] = []byte(`{"items":[{"@id":"` + pageURL + `","commitTimeStamp":"` + t3 + `"},{"@id":"` + pageURL + `","commitTimeStamp":"then"}]}`)
			return f
		}(),
		"A page of the upstream's catalog index names an address that cannot be used: it is no absolute http or https address": func() *fakeUpstream {
			f := discoveryCase(nil, nil)
			f.pages[fakeCatLog] = []byte(`{"items":[{"@id":"page0.json","commitTimeStamp":"` + t1 + `"}]}`)
			return f
		}(),
		"An item of the upstream's catalog page has a commitTimeStamp that is no time.": func() *fakeUpstream {
			f := discoveryCase([]byte(`{"items":[{"commitTimeStamp":"then"}]}`), nil)
			f.pages[fakeCatLog] = []byte(`{"items":[{"@id":"` + pageURL + `","commitTimeStamp":"` + t3 + `"}]}`)
			return f
		}(),
	} {
		_, err := lister(t).MirrorNames(t.Context(), f, rq)
		if e, ok := errs.As(err); !ok || e.Detail != want {
			t.Errorf("the pass ended with %v, want %q", err, want)
		}
	}
	foreign := discoveryCase([]byte(`{"items":[{"@type":["x:Other"],"commitTimeStamp":"`+t3+`","nuget:id":"Acme.B"}]}`), nil)
	foreign.pages[fakeCatLog] = []byte(`{"items":[{"@id":"` + pageURL + `","commitTimeStamp":"` + t3 + `"}]}`)
	if p, err := lister(t).MirrorNames(t.Context(), foreign, rq); err != nil || len(p.Names) != 0 || string(p.Cursor) != `{"commit":"`+t3+`"}` {
		t.Errorf("a page of a foreign record: %+v, %v, want its commit passed and no name", p, err)
	}
}

// TestR_REPO_051_AListingOfAFeedThatAnswersEverythingAtOnce (Q-NUGET-66300): a feed served as static files answers every package whatever
// take and skip say. Its listing ends with every name, each once, whether one call takes them all or several take a part each; so does one
// whose search reports no count, and one that changes between two calls ends too. Unit, 1,001 packages of some 20 bytes, an answer for each call, milliseconds.
func TestR_REPO_051_AListingOfAFeedThatAnswersEverythingAtOnce(t *testing.T) {
	for _, c := range []struct{ packages, total, limit, calls int }{
		{searchTake + 1, searchTake + 1, 5000, 1},
		{searchTake + 1, searchTake + 1, 400, 3},
		{searchTake + 1, 0, 400, 3},
		{700, 700, 400, 2},
	} {
		f := newFakeUpstream(false, true)
		ids := make([]string, c.packages)
		for i := range ids {
			ids[i] = `{"id":"Acme.P` + strconv.Itoa(i) + `"}`
		}
		body := []byte(`{"totalHits":` + strconv.Itoa(c.total) + `,"data":[` + strings.Join(ids, ",") + `]}`)
		f.search = func(url.Values) (int, []byte) { return http.StatusOK, body }
		pages := walk(t, lister(t), f, discover.PageRequest{Method: discover.MethodListing, Scope: admit("acme."), Limit: c.limit})
		seen, n := map[string]bool{}, 0
		for _, p := range pages {
			for _, name := range p.Names {
				seen[name] = true
				n++
			}
		}
		last := pages[len(pages)-1]
		if len(seen) != c.packages || n != c.packages || len(pages) != c.calls || last.Truncated || last.Note != "" {
			t.Errorf("%+v: %d names, %d of them different, in %d calls, the last truncated %v (%s)", c, n, len(seen), len(pages), last.Truncated, last.Note)
		}
	}
	f, calls := newFakeUpstream(false, true), 0
	f.search = func(url.Values) (int, []byte) {
		if calls++; calls == 1 {
			return http.StatusOK, []byte(`{"totalHits":3,"data":[{"id":"Acme.B"},{"id":"Acme.C"},{"id":"Acme.D"}]}`)
		}
		return http.StatusOK, []byte(`{"totalHits":4,"data":[{"id":"no ID"},{"id":"Acme.B"},{"id":"Acme.C"},{"id":"Acme.D"}]}`)
	}
	walk(t, lister(t), f, discover.PageRequest{Method: discover.MethodListing, Scope: admit("acme."), Limit: 1})
}
