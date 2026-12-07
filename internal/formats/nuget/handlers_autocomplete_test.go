package nuget

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
)

// Autocomplete (R-NUGET-011) over the fakes of the search: what the handler asks the store, what it
// renders, and how a remote forwards both forms to its upstream's autocomplete resource. The
// matching and the rank of the statements run against a database in test/integration/nuget
// (autocomplete_test.go).

func doAutocomplete(t *testing.T, h *formattest.Host, query string) *formattest.Response {
	t.Helper()
	return get(t, h, http.MethodGet, "v3/autocomplete", func(r *http.Request) { r.URL.RawQuery = query })
}

// autocompleteDoc is either answer; Total is nil when the document has no totalHits.
type autocompleteDoc struct {
	Total *int     `json:"totalHits"`
	Data  []string `json:"data"`
}

func decodeAutocomplete(t *testing.T, r *formattest.Response) autocompleteDoc {
	t.Helper()
	if r.Code != http.StatusOK {
		t.Fatalf("status %d: %s", r.Code, r.Body.String())
	}
	var d autocompleteDoc
	if err := json.Unmarshal(r.Body.Bytes(), &d); err != nil {
		t.Fatalf("%v: %s", err, r.Body.String())
	}
	if d.Data == nil {
		t.Fatalf("no data array: %s", r.Body.String())
	}
	return d
}

// fullVersion is a listed version whose full form carries build metadata.
func withFull(h rows.SearchHit, lower, full string) rows.SearchHit {
	for i := range h.Listed {
		if h.Listed[i].LowerVersion == lower {
			h.Listed[i].FullVersion = full
			h.Listed[i].IsSemver2 = true
		}
	}
	return h
}

// TestR_NUGET_011_TheQFormCompletesIDsWithTheWordsOfQ: q is split into words, each a term of the
// field name folded like an ID, which the store matches against the ID alone (Q-NUGET-172); the
// answer is totalHits and the IDs in the casing the packages show, in the store's order, never
// cached; HEAD answers the headers alone.
func TestR_NUGET_011_TheQFormCompletesIDsWithTheWordsOfQ(t *testing.T) {
	st := listOf(pkg("Acme.Widgets", "1.0.0"), pkg("Acme.Core", "2.0.0"))
	h := searchHost(t, st, allScope())
	r := doAutocomplete(t, h, "q=Acme.W+Tool&prerelease=true&take=5&packageType=Dependency")
	d := decodeAutocomplete(t, r)
	if d.Total == nil || *d.Total != 2 || !slices.Equal(d.Data, []string{"Acme.Widgets", "Acme.Core"}) {
		t.Fatalf("answer %s", r.Body.String())
	}
	if ct, cc := r.Header().Get("Content-Type"), r.Header().Get("Cache-Control"); !strings.HasPrefix(ct, "application/json") || cc != "no-store" {
		t.Errorf("Content-Type %q, Cache-Control %q", ct, cc)
	}
	q := st.calls()[0]
	want := []rows.SearchTerm{{Field: search.FieldName, Value: "acme.w"}, {Field: search.FieldName, Value: "tool"}}
	if !slices.Equal(q.Terms, want) || !q.Prerelease || q.SemVer2 || q.PackageType != "dependency" {
		t.Errorf("store query %+v", q)
	}
	head := get(t, h, http.MethodHead, "v3/autocomplete", func(r *http.Request) { r.URL.RawQuery = "q=acme" })
	if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
		t.Errorf("HEAD: %d, %d bytes, Content-Length %q", head.Code, head.Body.Len(), head.Header().Get("Content-Length"))
	}
	// An empty q lists every package; a word of the query syntax is a word, not a field.
	_ = decodeAutocomplete(t, doAutocomplete(t, h, ""))
	_ = decodeAutocomplete(t, doAutocomplete(t, h, "q=title:acme"))
	calls := st.calls()
	if n := len(calls); len(calls[n-3].Terms) != 0 || !slices.Equal(calls[n-1].Terms, []rows.SearchTerm{{Field: search.FieldName, Value: "title:acme"}}) {
		t.Errorf("empty q terms %+v, title:acme terms %+v", calls[n-3].Terms, calls[n-1].Terms)
	}
}

// TestR_NUGET_011_TheQueryIsBoundedAsASearchIs: q of more than 1,024 bytes or more than 16 words,
// and a skip beyond the bound, are 400; an invalid package type matches nothing.
func TestR_NUGET_011_TheQueryIsBoundedAsASearchIs(t *testing.T) {
	st := listOf(pkg("Acme.Widgets", "1.0.0"))
	h := searchHost(t, st, allScope())
	for _, q := range []string{"q=" + strings.Repeat("a", 1025), "q=" + strings.Repeat("a+", 17), "skip=1000000"} {
		if r := doAutocomplete(t, h, q); r.Code != http.StatusBadRequest {
			t.Errorf("%.40s: status %d", q, r.Code)
		}
	}
	if d := decodeAutocomplete(t, doAutocomplete(t, h, "q=acme&packageType=no%20type")); len(d.Data) != 0 || *d.Total != 0 {
		t.Errorf("an invalid package type: %+v", d)
	}
}

// TestR_NUGET_011_TheIDFormListsTheListedVersionsAscendingInTheirFullForm: id asks the store for the
// one package (packageid, one hit) under the request's filters; the answer is data alone, the full
// versions with build metadata, ascending; an unknown ID and a text that is no ID are an empty list,
// and the latter asks no store.
func TestR_NUGET_011_TheIDFormListsTheListedVersionsAscendingInTheirFullForm(t *testing.T) {
	st := listOf(withFull(pkg("Acme.Widgets", "1.0.0", "1.1.0-ci.5", "2.0.0"), "1.1.0-ci.5", "1.1.0-ci.5+sha.abc"))
	h := searchHost(t, st, allScope())
	r := doAutocomplete(t, h, "id=ACME.Widgets&prerelease=true&semVerLevel=2.0.0&skip=99999999&take=x")
	d := decodeAutocomplete(t, r)
	if d.Total != nil || !slices.Equal(d.Data, []string{"1.0.0", "1.1.0-ci.5+sha.abc", "2.0.0"}) {
		t.Fatalf("answer %s", r.Body.String())
	}
	q := st.calls()[len(st.calls())-1]
	if !slices.Equal(q.Terms, []rows.SearchTerm{{Field: search.FieldPackageID, Value: "acme.widgets"}}) || !q.Prerelease || !q.SemVer2 || q.Limit != 1 {
		t.Errorf("store query %+v", q)
	}
	empty := searchHost(t, listOf(), allScope())
	if d := decodeAutocomplete(t, doAutocomplete(t, empty, "id=Nope.Nothing")); len(d.Data) != 0 {
		t.Errorf("an unknown ID: %v", d.Data)
	}
	n := len(st.calls())
	if d := decodeAutocomplete(t, doAutocomplete(t, h, "id=no%20id%21")); len(d.Data) != 0 || len(st.calls()) != n {
		t.Errorf("a text that is no ID: %v after %d store calls", d.Data, len(st.calls())-n)
	}
}

// TestR_NUGET_011_ARowLevelCallerSeesOnlyWhatItMayRead: both forms are decided per version as the
// search is (R-AUTHZ-016): a package of which the caller reads no version is no completion, and the
// id form lists the readable versions alone.
func TestR_NUGET_011_ARowLevelCallerSeesOnlyWhatItMayRead(t *testing.T) {
	st := listOf(pkg("Acme.Core", "1.0.0", "2.0.0"), pkg("Acme.Widgets", "1.0.0"))
	scope := scopeFake{shape: formats.ReadRows, may: func(p, v string) bool { return p == "acme.core" && v != "2.0.0" }}
	h := searchHost(t, st, scope)
	if d := decodeAutocomplete(t, doAutocomplete(t, h, "q=acme")); *d.Total != 1 || !slices.Equal(d.Data, []string{"Acme.Core"}) {
		t.Errorf("q form: %+v", d)
	}
	if d := decodeAutocomplete(t, doAutocomplete(t, h, "id=acme.core")); !slices.Equal(d.Data, []string{"1.0.0"}) {
		t.Errorf("id form: %v", d.Data)
	}
}

// TestR_NUGET_011_AVirtualRepositoryMergesItsMembersCompletions: the IDs of the members are merged
// as a search's results are (R-NUGET-018): the ID that equals the word first, then member by member,
// each package once; the id form lists the union of the members' versions, ascending.
func TestR_NUGET_011_AVirtualRepositoryMergesItsMembersCompletions(t *testing.T) {
	res := &mergeResolver{}
	h, _ := virtualSearchHost(t, 0, []formats.PlannedMember{
		memberAt(11, "first", formats.TierLocal, 0), memberAt(12, "second", formats.TierLocal, 1),
	}, map[int64][]rows.SearchHit{
		11: {pkg("Acme.Alpha", "1.0.0"), pkg("Acme.Widgets", "1.0.0", "2.0.0")},
		12: {pkg("Acme.Widgets", "2.0.0", "3.0.0"), pkg("Acme.Gamma", "1.0.0")},
	}, res)
	d := decodeAutocomplete(t, doAutocomplete(t, h, "q=acme.widgets"))
	if want := []string{"Acme.Widgets", "Acme.Alpha", "Acme.Gamma"}; !slices.Equal(d.Data, want) || *d.Total != 3 {
		t.Errorf("q form: %v (%d), want %v", d.Data, *d.Total, want)
	}
	// The fake evaluates no term: the members of the id form hold the one package.
	h, _ = virtualSearchHost(t, 0, []formats.PlannedMember{
		memberAt(11, "first", formats.TierLocal, 0), memberAt(12, "second", formats.TierLocal, 1),
	}, map[int64][]rows.SearchHit{
		11: {pkg("Acme.Widgets", "1.0.0", "2.0.0")},
		12: {pkg("Acme.Widgets", "2.0.0", "3.0.0")},
	}, &mergeResolver{})
	v := decodeAutocomplete(t, doAutocomplete(t, h, "id=acme.widgets"))
	if want := []string{"1.0.0", "2.0.0", "3.0.0"}; !slices.Equal(v.Data, want) {
		t.Errorf("id form: %v, want %v", v.Data, want)
	}
}

// TestR_NUGET_011_ARemoteForwardsBothFormsToTheUpstreamsAutocomplete: the q form goes to the
// upstream's autocomplete resource with the words and the page; an ID that is no ID, or that a claim
// keeps away from the remote, is removed and totalHits reduced. The id form goes with id and the
// filters, and the versions an upstream returns beyond the request's filters are dropped.
func TestR_NUGET_011_ARemoteForwardsBothFormsToTheUpstreamsAutocomplete(t *testing.T) {
	fw := newForwarding(t, authz.Subject{}, pkg("Acme.Cached", "1.0.0"))
	fw.res.keeps = func(term string) bool { return term == "contoso.secret" }
	fw.answer = `{"totalHits":40,"data":["Newtonsoft.Json","Contoso.Secret","no id!",17]}`
	d := decodeAutocomplete(t, doAutocomplete(t, fw.h, "q=Newton+json&take=4&prerelease=true"))
	if !slices.Equal(d.Data, []string{"Newtonsoft.Json"}) || *d.Total != 37 {
		t.Errorf("q form: %v (%d), want [Newtonsoft.Json] (37)", d.Data, *d.Total)
	}
	q := fw.asked()[0]
	if q.Path.Path != "v3/autocomplete" || q.Params.Get("q") != "newton json" || q.Params.Get("take") != "4" || q.Params.Get("prerelease") != "true" {
		t.Errorf("upstream query %s %v", q.Path.Path, q.Params)
	}

	fw.answer = `{"data":["1.0.0","2.0.0-beta.1","3.0.0+build.7","not a version"]}`
	v := decodeAutocomplete(t, doAutocomplete(t, fw.h, "id=Newtonsoft.Json"))
	if !slices.Equal(v.Data, []string{"1.0.0"}) || v.Total != nil {
		t.Errorf("id form without pre-release and SemVer 2.0.0: %+v", v)
	}
	v = decodeAutocomplete(t, doAutocomplete(t, fw.h, "id=Newtonsoft.Json&prerelease=true&semVerLevel=2.0.0"))
	if want := []string{"1.0.0", "2.0.0-beta.1", "3.0.0+build.7"}; !slices.Equal(v.Data, want) {
		t.Errorf("id form: %v, want %v", v.Data, want)
	}
	last := fw.asked()[len(fw.asked())-1]
	if want := (url.Values{"id": {"newtonsoft.json"}, "prerelease": {"true"}, "semVerLevel": {"2.0.0"}}); last.Params.Encode() != want.Encode() {
		t.Errorf("upstream query %v, want %v", last.Params, want)
	}
}

// TestR_NUGET_011_ARemoteAnswersFromItsCacheWhereItMayNotForward: a withheld word and an upstream
// failure leave the cache-only answer, as for a search (R-NUGET-016); the withheld query is counted
// and never sent.
func TestR_NUGET_011_ARemoteAnswersFromItsCacheWhereItMayNotForward(t *testing.T) {
	fw := newForwarding(t, authz.Subject{}, pkg("Acme.Cached", "1.0.0"))
	fw.res.keeps = func(term string) bool { return term == "acme" }
	if d := decodeAutocomplete(t, doAutocomplete(t, fw.h, "q=acme")); !slices.Equal(d.Data, []string{"Acme.Cached"}) || len(fw.asked()) != 0 {
		t.Errorf("withheld: %v after %d upstream queries", d.Data, len(fw.asked()))
	}
	if got := counted(t, fw.metrics, "quader_nuget_search_withheld_total"); got != 1 {
		t.Errorf("withheld counted %v", got)
	}
	fw.err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "502 from the upstream")
	if d := decodeAutocomplete(t, doAutocomplete(t, fw.h, "q=json")); !slices.Equal(d.Data, []string{"Acme.Cached"}) {
		t.Errorf("upstream failure: %v", d.Data)
	}
}

// TestR_NUGET_011_TheQuerySeamMapsAutocompleteToTheUpstreamsResource: the path v3/autocomplete is
// sent to the upstream's SearchAutocompleteService with the parameters sorted; an upstream that
// announces none is a 404 of the seam, which the format answers from the cache.
func TestR_NUGET_011_TheQuerySeamMapsAutocompleteToTheUpstreamsResource(t *testing.T) {
	a := New().Remote()
	d, err := remote.ParseDiscovery([]byte(`{"resources":[{"@id":"https://h.test/c/","@type":"PackageBaseAddress/3.0.0"},
		{"@id":"https://h.test/r/","@type":"RegistrationsBaseUrl"},{"@id":"https://s.test/autocomplete/","@type":"SearchAutocompleteService/3.5.0"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	q := formats.Query{Path: formats.Path{Path: "v3/autocomplete"}, Params: url.Values{"take": {"5"}, "q": {"json"}}}
	req, err := a.UpstreamQuery(context.Background(), formats.RemoteContext{Discovery: d}, q)
	if err != nil || req.URL.String() != "https://s.test/autocomplete?q=json&take=5" {
		t.Fatalf("%v %v", req, err)
	}
	_, err = a.UpstreamQuery(context.Background(), testDiscovery(t), q)
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || !strings.Contains(e.Detail, "autocomplete") {
		t.Errorf("an upstream without an autocomplete resource: %v", err)
	}
}
