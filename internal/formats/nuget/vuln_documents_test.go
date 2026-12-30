package nuget

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// scanning is the advisory data of a test: the formats.VulnerabilityData of a host that has wired the scanning, with a page
// cache that keeps a rendering per key and counts the renderings.
type scanning struct {
	formats.VulnerabilityData
	state     advisory.DataState
	enabled   bool
	byDefault bool
	advs      []advisory.Advisory
	internal  map[string]bool
	pageKey   string
	// reach stands for the claim holders the audited repository reaches; through records the repositories asked about.
	reach   string
	through []qname.Repo
	pages   map[string][]byte
	renders int
	counted []string
	// forNames counts the reads of the advisories of names (the registration entries, R-VULN-032).
	forNames int
	// copies are the versions copied from an upstream the caller is served, copiesAsked the names of each read of them.
	copies      map[string][]string
	copiesAsked [][]string
}

func (s *scanning) UpstreamVersions(_ context.Context, _ *formats.Request, _ formats.ID, names []string) (map[string][]string, error) {
	s.copiesAsked = append(s.copiesAsked, names)
	out := map[string][]string{}
	for _, n := range names {
		if s.copies[n] != nil {
			out[n] = s.copies[n]
		}
	}
	return out, nil
}

func newScanning(advs ...advisory.Advisory) *scanning {
	return &scanning{
		VulnerabilityData: formats.NoVulnerabilityData(), enabled: true, byDefault: true, advs: advs, internal: map[string]bool{},
		state:   advisory.DataState{Complete: true, SyncedAt: time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC), Epoch: 7},
		pageKey: "1.1", pages: map[string][]byte{},
	}
}

func (s *scanning) State(string) advisory.DataState { return s.state }
func (s *scanning) Enabled() bool                   { return s.enabled }
func (s *scanning) LocalByDefault() bool            { return s.enabled && s.byDefault }

func (s *scanning) CountAudit(id formats.ID, mode, outcome string) {
	s.counted = append(s.counted, string(id)+"/"+mode+"/"+outcome)
}

func (s *scanning) PageKey(_ context.Context, _ string, _ formats.ID, repo qname.Repo) (string, error) {
	s.through = append(s.through, repo)
	return strconv.FormatInt(s.state.Epoch, 10) + "." + s.pageKey + "/" + s.reach, nil
}

func (s *scanning) All(context.Context, string) ([]advisory.Advisory, error) {
	return s.advs, nil
}

func (s *scanning) ForNames(_ context.Context, _ string, names []string) (map[string][]advisory.Advisory, error) {
	s.forNames++
	out := map[string][]advisory.Advisory{}
	for _, n := range names {
		for _, a := range s.advs {
			for _, e := range a.Affected {
				if e.Name == n {
					out[n] = append(out[n], a)
					break
				}
			}
		}
	}
	return out, nil
}

func (s *scanning) InternalNames(_ context.Context, _ formats.ID, repo qname.Repo, names []string) (map[string]bool, error) {
	s.through = append(s.through, repo)
	out := map[string]bool{}
	for _, n := range names {
		if s.internal[n] {
			out[n] = true
		}
	}
	return out, nil
}

func (s *scanning) Page(ctx context.Context, key string, render func(context.Context) ([]byte, error)) ([]byte, error) {
	if b, ok := s.pages[key]; ok {
		return b, nil
	}
	s.renders++
	b, err := render(ctx)
	if err == nil {
		s.pages[key] = b
	}
	return b, err
}

func nugetAdvisory(id string, sev advisory.Severity, kind advisory.Kind, es ...advisory.Affected) advisory.Advisory {
	return advisory.Advisory{Ecosystem: "NuGet", ID: id, CanonicalID: id, Kind: kind, Severity: sev, Affected: es}
}

func rangeOf(events ...advisory.Event) advisory.Range {
	return advisory.Range{Type: advisory.RangeEcosystem, Events: events}
}

func introduced(v string) advisory.Event {
	return advisory.Event{Kind: advisory.EventIntroduced, Version: v}
}

func fixedAt(v string) advisory.Event { return advisory.Event{Kind: advisory.EventFixed, Version: v} }

func lastAffected(v string) advisory.Event {
	return advisory.Event{Kind: advisory.EventLastAffected, Version: v}
}

func vulnHost(t *testing.T, class formats.Class, config string, data formats.VulnerabilityData) *formattest.Host {
	t.Helper()
	h := newHost(t, formattest.HostOptions{Class: class, Vulnerabilities: data})
	h.Repo().Config = []byte(config)
	return h
}

type serviceIndexDoc struct {
	Resources []struct {
		ID   string `json:"@id"`
		Type string `json:"@type"`
	} `json:"resources"`
}

func listsVulnerabilityInfo(t *testing.T, r *formattest.Response) bool {
	t.Helper()
	var doc serviceIndexDoc
	if err := json.Unmarshal(r.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, res := range doc.Resources {
		if res.Type == "VulnerabilityInfo/6.7.0" {
			if res.ID != feedOfMain+"vulnerabilities/index.json" {
				t.Errorf("@id %s", res.ID)
			}
			return true
		}
	}
	return false
}

// TestR_VULN_018_TheServiceIndexListsVulnerabilityInfo: every class lists the resource while the mode is local and the NuGet
// data is complete, and the index's ETag covers that state, so that a client's cached index gains the entry (R-NUGET-002).
func TestR_VULN_018_TheServiceIndexListsVulnerabilityInfo(t *testing.T) {
	for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
		t.Run(string(class), func(t *testing.T) {
			data := newScanning()
			h := vulnHost(t, class, `{}`, data)
			if !listsVulnerabilityInfo(t, get(t, h, http.MethodGet, "v3/index.json")) {
				t.Fatal("the entry is not listed while the data is complete")
			}
		})
	}
	data := newScanning()
	data.state = advisory.DataState{}
	h := vulnHost(t, formats.Local, `{}`, data)
	without := get(t, h, http.MethodGet, "v3/index.json")
	if listsVulnerabilityInfo(t, without) {
		t.Error("the entry is listed while the data is not complete")
	}
	data.state = advisory.DataState{Complete: true, SyncedAt: time.Now(), Epoch: 1}
	with := get(t, h, http.MethodGet, "v3/index.json")
	if !listsVulnerabilityInfo(t, with) {
		t.Error("the entry is not listed once the data is complete")
	}
	if with.Header().Get("ETag") == without.Header().Get("ETag") {
		t.Error("the ETag does not cover whether the entry is listed")
	}
	cached := get(t, h, http.MethodGet, "v3/index.json", func(r *http.Request) { r.Header.Set("If-None-Match", without.Header().Get("ETag")) })
	if cached.Code != http.StatusOK {
		t.Errorf("a client's cached index without the entry got %d", cached.Code)
	}
	for _, c := range []struct{ name, config string }{
		{"mode off", `{"nuget":{"vulnerabilityInfo":"off"}}`},
		{"mode local with the scanning disabled", `{"nuget":{"vulnerabilityInfo":"local"}}`},
	} {
		d := newScanning()
		d.enabled = c.name != "mode local with the scanning disabled"
		if got := listsVulnerabilityInfo(t, get(t, vulnHost(t, formats.Remote, c.config, d), http.MethodGet, "v3/index.json")); got {
			t.Errorf("%s lists the entry", c.name)
		}
	}
	// A host that has not wired the scanning, and an installation whose default is not local, keep the index as it was.
	d := newScanning()
	d.byDefault = false
	if listsVulnerabilityInfo(t, get(t, vulnHost(t, formats.Remote, `{}`, d), http.MethodGet, "v3/index.json")) {
		t.Error("the entry is listed where the default is not local")
	}
	if listsVulnerabilityInfo(t, get(t, newHost(t, formattest.HostOptions{}), http.MethodGet, "v3/index.json")) {
		t.Error("the entry is listed by a host without the scanning")
	}
}

// TestR_VULN_018_TheIndexHasOneEntry is the document at <feed>/vulnerabilities/index.json.
func TestR_VULN_018_TheIndexHasOneEntry(t *testing.T) {
	data := newScanning()
	h := vulnHost(t, formats.Remote, `{}`, data)
	r := get(t, h, http.MethodGet, "v3/vulnerabilities/index.json")
	if r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	want := `[{"@name":"quader","@id":"` + feedOfMain + `vulnerabilities/quader.json","@updated":"2026-11-03T12:00:00Z","comment":"Advisory data mirrored by Quader"}]`
	if r.Body.String() != want {
		t.Errorf("body %s", r.Body)
	}
	if cc := r.Header().Get("Cache-Control"); cc != "private, max-age=1800" || !strings.HasPrefix(r.Header().Get("ETag"), `W/"`) {
		t.Errorf("headers %v", r.Header())
	}
	data.state.Epoch++
	if get(t, h, http.MethodGet, "v3/vulnerabilities/index.json").Header().Get("ETag") == r.Header().Get("ETag") {
		t.Error("the ETag does not follow the data epoch")
	}
}

// TestR_VULN_018_ThePage renders the advisories of the data: the lower-case ID, the severity numbers, the url rule, the
// intervals, the withheld internal name.
func TestR_VULN_018_ThePage(t *testing.T) {
	json1 := nugetAdvisory("GHSA-aaaa-aaaa-0101", advisory.SeverityHigh, advisory.KindVulnerability,
		advisory.Affected{Name: "Newtonsoft.Json", Ranges: []advisory.Range{rangeOf(introduced("13.0.1"), fixedAt("13.0.3"))}})
	json1.Aliases = []string{"CVE-2026-9"}
	mal := nugetAdvisory("MAL-2026-1301", advisory.SeverityNone, advisory.KindMalicious,
		advisory.Affected{Name: "Contoso.Json.Codecs", Versions: []string{"1.0.0"}})
	util := nugetAdvisory("GHSA-aaaa-aaaa-0102", advisory.SeverityMedium, advisory.KindVulnerability,
		advisory.Affected{Name: "Contoso.Util", Ranges: []advisory.Range{rangeOf(introduced("0"), lastAffected("2.0.0"))}})
	all := nugetAdvisory("GHSA-aaaa-aaaa-0200", advisory.SeverityUnknown, advisory.KindVulnerability,
		advisory.Affected{Name: "Everything", EveryVersion: true})
	low := nugetAdvisory("GHSA-aaaa-aaaa-0201", advisory.SeverityLow, advisory.KindVulnerability,
		advisory.Affected{Name: "Lowly", Ranges: []advisory.Range{rangeOf(introduced("1.0.0"), fixedAt("1.5.0"), introduced("2.0.0"))}},
		advisory.Affected{Name: "Lowly", Ranges: []advisory.Range{rangeOf(introduced("0"), fixedAt("0.5.0"))}},
	)
	crit := nugetAdvisory("GHSA-aaaa-aaaa-0202", advisory.SeverityCritical, advisory.KindVulnerability,
		advisory.Affected{Name: "Bad.Range", Ranges: []advisory.Range{rangeOf(introduced("1.0.0"), fixedAt("not-a-version"))}},
		advisory.Affected{Name: "Bad.Range", Ranges: []advisory.Range{{Type: "GIT", Events: []advisory.Event{introduced("0")}}}},
		advisory.Affected{Name: "Dup", Versions: []string{"1.0.0.0"}},
		advisory.Affected{Name: "Dup", Versions: []string{"1.0.0"}},
	)
	data := newScanning(json1, mal, util, all, low, crit)
	data.internal["Contoso.Util"] = true
	h := vulnHost(t, formats.Local, `{}`, data)
	r := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
	if r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	var page map[string][]vulnEntry
	if err := json.Unmarshal(r.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	want := map[string][]vulnEntry{
		"newtonsoft.json":     {{2, "https://github.com/advisories/GHSA-aaaa-aaaa-0101", "[13.0.1, 13.0.3)"}},
		"contoso.json.codecs": {{3, "https://osv.dev/vulnerability/MAL-2026-1301", "[1.0.0]"}},
		"everything":          {{2, "https://github.com/advisories/GHSA-aaaa-aaaa-0200", "(, )"}},
		"lowly": {
			{0, "https://github.com/advisories/GHSA-aaaa-aaaa-0201", "[1.0.0, 1.5.0)"},
			{0, "https://github.com/advisories/GHSA-aaaa-aaaa-0201", "[2.0.0, )"},
			{0, "https://github.com/advisories/GHSA-aaaa-aaaa-0201", "(, 0.5.0)"},
		},
		"dup": {{3, "https://github.com/advisories/GHSA-aaaa-aaaa-0202", "[1.0.0]"}},
	}
	if len(page) != len(want) {
		t.Errorf("names %v, want %d", page, len(want))
	}
	for id, w := range want {
		got := page[id]
		if len(got) != len(w) {
			t.Errorf("%s: %+v, want %+v", id, got, w)
			continue
		}
		for i := range w {
			if got[i] != w[i] {
				t.Errorf("%s[%d]: %+v, want %+v", id, i, got[i], w[i])
			}
		}
	}
	if _, ok := page["contoso.util"]; ok {
		t.Error("an internal name is on the page")
	}
	if _, ok := page["bad.range"]; ok {
		t.Error("a range that cannot be evaluated is on the page")
	}
	if r.Header().Get("Cache-Control") != "private, max-age=1800" {
		t.Errorf("Cache-Control %q", r.Header().Get("Cache-Control"))
	}
}

// TestR_VULN_018_ThePageNamesTheUpstreamsCopiesUnderAClaim: of a claimed name the page has "[V]" for each version copied from an upstream that
// the caller may read and an advisory affects, and no range. The set is part of the page's key and validator: a caller with another set gets
// neither the first one's page nor its 304, one with the same set shares the page, and one without a copy the page every other caller
// gets. In process, milliseconds.
func TestR_VULN_018_ThePageNamesTheUpstreamsCopiesUnderAClaim(t *testing.T) {
	data := newScanning(
		nugetAdvisory("GHSA-aaaa-aaaa-0101", advisory.SeverityHigh, advisory.KindVulnerability,
			advisory.Affected{Name: "acme.util", Ranges: []advisory.Range{rangeOf(introduced("0"), fixedAt("2.0.0"))}},
			advisory.Affected{Name: "acme.util", Versions: []string{"1.0.0"}}),
		nugetAdvisory("GHSA-aaaa-aaaa-0102", advisory.SeverityLow, advisory.KindVulnerability, advisory.Affected{Name: "open.tool", EveryVersion: true}),
	)
	data.internal["acme.util"] = true
	h := vulnHost(t, formats.Local, `{}`, data)
	page := func(copies map[string][]string, etag string) (int, string, string) {
		t.Helper()
		data.copies = copies
		r := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json", func(r *http.Request) { r.Header.Set("If-None-Match", etag) })
		return r.Code, r.Header().Get("ETag"), r.Body.String()
	}
	const (
		open = `"open.tool":[{"severity":0,"url":"https://github.com/advisories/GHSA-aaaa-aaaa-0102","versions":"(, )"}]`
		one  = `{"severity":2,"url":"https://github.com/advisories/GHSA-aaaa-aaaa-0101","versions":"[1.0.0]"}`
		two  = `{"severity":2,"url":"https://github.com/advisories/GHSA-aaaa-aaaa-0101","versions":"[1.5.0]"}`
	)
	_, none, body := page(nil, "")
	if body != "{"+open+"}" {
		t.Errorf("without a copy: %s", body)
	}
	_, first, body := page(map[string][]string{"acme.util": {"1.0.0", "1.5.0", "2.0.0"}}, none)
	if want := `{"acme.util":[` + one + `,` + two + `],` + open + `}`; body != want {
		t.Errorf("with three copies:\n%s\nwant\n%s", body, want)
	}
	code, second, body := page(map[string][]string{"acme.util": {"1.0.0"}}, first)
	if want := `{"acme.util":[` + one + `],` + open + `}`; code != http.StatusOK || body != want {
		t.Errorf("a caller of one copy, with the validator of three: %d\n%s\nwant\n%s", code, body, want)
	}
	if none == first || first == second || none == second {
		t.Errorf("the validators %s, %s and %s of three sets", none, first, second)
	}
	renders := data.renders
	if code, _, _ := page(map[string][]string{"acme.util": {"1.0.0"}}, second); code != http.StatusNotModified {
		t.Errorf("the same set again: %d, want 304", code)
	}
	if _, again, body := page(map[string][]string{"acme.util": {"1.0.0"}}, ""); again != second || !strings.Contains(body, one) || data.renders != renders {
		t.Errorf("another caller of the same set: ETag %s, %d renderings more", again, data.renders-renders)
	}
	if n := len(data.copiesAsked); n != 5 || len(data.copiesAsked[0]) != 1 || data.copiesAsked[0][0] != "acme.util" {
		t.Errorf("the copies were read for %v, want acme.util once a request", data.copiesAsked)
	}
	delete(data.internal, "acme.util")
	data.state.Epoch++
	if _, _, body := page(nil, ""); !strings.Contains(body, `"versions":"(, 2.0.0)"`) || len(data.copiesAsked) != 5 {
		t.Errorf("without a claim: %s, and the copies were read for %v", body, data.copiesAsked)
	}
}

// TestR_VULN_018_ACopyNoAdvisoryTouchesMakesNoPageOfItsOwn: callers whose sets of copies differ only by versions no advisory affects share
// the page and its validator, and one whose copies are all of that kind shares the page of a caller without a copy. In process, two
// advisories, milliseconds.
func TestR_VULN_018_ACopyNoAdvisoryTouchesMakesNoPageOfItsOwn(t *testing.T) {
	data := newScanning(
		nugetAdvisory("GHSA-aaaa-aaaa-0101", advisory.SeverityHigh, advisory.KindVulnerability,
			advisory.Affected{Name: "acme.util", Ranges: []advisory.Range{rangeOf(introduced("0"), fixedAt("2.0.0"))}}),
		nugetAdvisory("GHSA-aaaa-aaaa-0102", advisory.SeverityLow, advisory.KindVulnerability,
			advisory.Affected{Name: "acme.core", Versions: []string{"1.0.0"}}),
	)
	data.internal["acme.util"], data.internal["acme.core"] = true, true
	h := vulnHost(t, formats.Local, `{}`, data)
	page := func(copies map[string][]string) (etag, body string) {
		t.Helper()
		data.copies = copies
		r := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
		return r.Header().Get("ETag"), r.Body.String()
	}
	none, bare := page(nil)
	one, body := page(map[string][]string{"acme.util": {"1.0.0"}})
	if one == none || body == bare {
		t.Fatalf("a copy an advisory affects changed nothing: %s", body)
	}
	renders := data.renders
	if etag, got := page(map[string][]string{"acme.util": {"1.0.0", "2.0.0"}, "acme.core": {"3.0.0"}}); etag != one || got != body {
		t.Errorf("with two copies more that nothing affects: ETag %s and %s, want %s and %s", etag, got, one, body)
	}
	if etag, got := page(map[string][]string{"acme.core": {"3.0.0"}}); etag != none || got != bare {
		t.Errorf("with a copy nothing affects alone: ETag %s and %s, want %s and %s", etag, got, none, bare)
	}
	if data.renders != renders {
		t.Errorf("%d renderings more, want none", data.renders-renders)
	}
}

// TestR_VULN_018_ThePageIsCachedAndValidated: the second request is a cache hit, a matching validator is a 304, and an epoch
// that moves changes the ETag and the page that is rendered.
func TestR_VULN_018_ThePageIsCachedAndValidated(t *testing.T) {
	adv := nugetAdvisory("GHSA-aaaa-aaaa-0101", advisory.SeverityHigh, advisory.KindVulnerability, advisory.Affected{Name: "Pkg", EveryVersion: true})
	data := newScanning(adv)
	h := vulnHost(t, formats.Remote, `{}`, data)
	first := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
	second := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
	if data.renders != 1 || first.Body.String() != second.Body.String() {
		t.Errorf("rendered %d times", data.renders)
	}
	etag := first.Header().Get("ETag")
	cond := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json", func(r *http.Request) { r.Header.Set("If-None-Match", etag) })
	if cond.Code != http.StatusNotModified || cond.Body.Len() != 0 || cond.Header().Get("ETag") != etag || cond.Header().Get("Cache-Control") != "private, max-age=1800" {
		t.Errorf("conditional: %d %v", cond.Code, cond.Header())
	}
	if head := get(t, h, http.MethodHead, "v3/vulnerabilities/quader.json"); head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
		t.Errorf("HEAD: %d", head.Code)
	}

	// The page is one per set of claim holders the repository reaches (R-VULN-010): another repository that reaches the same
	// holders has the same validator, and the key is asked for the repository the request addresses.
	other := vulnHost(t, formats.Local, `{}`, data)
	if get(t, other, http.MethodGet, "v3/vulnerabilities/quader.json").Header().Get("ETag") != etag {
		t.Error("two repositories that reach the same holders have two validators for one page")
	}
	if n := len(data.through); n == 0 || data.through[n-1] != other.Repo().Name {
		t.Errorf("the page key was asked through %v, want %s", data.through, other.Repo().Name)
	}

	for _, change := range []struct {
		name string
		do   func()
	}{
		{"a data epoch", func() { data.state.Epoch++ }},
		{"a claims or repo_config epoch", func() { data.pageKey = "2.1" }},
		{"the holders the repository reaches", func() { data.reach = "7" }},
	} {
		prev := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json").Header().Get("ETag")
		change.do()
		r := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
		if r.Header().Get("ETag") == prev {
			t.Errorf("%s keeps the ETag", change.name)
		}
		if again := get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json", func(q *http.Request) { q.Header.Set("If-None-Match", prev) }); again.Code != 200 {
			t.Errorf("%s: the old validator got %d", change.name, again.Code)
		}
	}
	if data.renders != 4 {
		t.Errorf("rendered %d times, want one per page key", data.renders)
	}
}

// TestR_VULN_018_WhereTheDocumentsAreNotServed: 404 where the repository does not serve quader's data, 503 before the NuGet
// data is complete.
func TestR_VULN_018_WhereTheDocumentsAreNotServed(t *testing.T) {
	for _, path := range []string{"v3/vulnerabilities/index.json", "v3/vulnerabilities/quader.json"} {
		off := vulnHost(t, formats.Remote, `{"nuget":{"vulnerabilityInfo":"off"}}`, newScanning())
		if r := get(t, off, http.MethodGet, path); r.Code != http.StatusNotFound {
			t.Errorf("%s in mode off: %d", path, r.Code)
		}
		if r := get(t, newHost(t, formattest.HostOptions{}), http.MethodGet, path); r.Code != http.StatusNotFound {
			t.Errorf("%s without the scanning: %d", path, r.Code)
		}
		data := newScanning()
		data.state = advisory.DataState{}
		r := get(t, vulnHost(t, formats.Remote, `{}`, data), http.MethodGet, path)
		if r.Code != http.StatusServiceUnavailable || !strings.Contains(r.Body.String(), errs.CodeVulnerabilityDataUnavailable) {
			t.Errorf("%s before the data is complete: %d %s", path, r.Code, r.Body)
		}
	}
}

// TestR_VULN_024_ThePageRequestsAreCounted: a request of the page, the data of NuGet's audit, is counted in
// quader_vuln_audit_requests_total with format nuget and mode local, by outcome; the index is discovery and not counted.
func TestR_VULN_024_ThePageRequestsAreCounted(t *testing.T) {
	data := newScanning()
	h := vulnHost(t, formats.Remote, `{}`, data)
	get(t, h, http.MethodGet, "v3/vulnerabilities/index.json")
	get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
	data.state = advisory.DataState{}
	get(t, h, http.MethodGet, "v3/vulnerabilities/quader.json")
	get(t, vulnHost(t, formats.Remote, `{"nuget":{"vulnerabilityInfo":"off"}}`, data), http.MethodGet, "v3/vulnerabilities/quader.json")
	want := []string{"nuget/local/ok", "nuget/local/unavailable", "nuget/local/refused"}
	if strings.Join(data.counted, ",") != strings.Join(want, ",") {
		t.Errorf("counted %v, want %v", data.counted, want)
	}
}

// TestR_NUGET_023_TheModeAndItsDefault: nuget.vulnerabilityInfo takes local, upstream and off; left out it is local while the
// installation answers audits from its own data, else upstream on a remote or virtual repository and off on a local one; upstream
// on a local repository, which the schema refuses, and local while the scanning is disabled are off (R-VULN-018, Q-VULN-44).
func TestR_NUGET_023_TheModeAndItsDefault(t *testing.T) {
	for _, mode := range []string{VulnInfoLocal, VulnInfoUpstream, VulnInfoOff} {
		if got := settingsOf([]byte(`{"nuget":{"vulnerabilityInfo":"` + mode + `"}}`)).VulnerabilityInfo; got != mode {
			t.Errorf("%s read as %q", mode, got)
		}
	}
	if got := settingsOf([]byte(`{"nuget":{"vulnerabilityInfo":"forward"}}`)).VulnerabilityInfo; got != "" {
		t.Errorf("a value that is no mode read as %q", got)
	}
	on := newScanning
	osvOff := func() *scanning { s := newScanning(); s.byDefault = false; return s }
	disabled := func() *scanning { s := newScanning(); s.enabled = false; return s }
	for _, c := range []struct {
		d      *scanning
		class  formats.Class
		cfg    string
		want   string
		reason string
	}{
		{on(), formats.Local, `{}`, VulnInfoLocal, "the default of a local repository while the scanning is on"},
		{on(), formats.Remote, `{}`, VulnInfoLocal, "the default of a remote repository while the scanning is on"},
		{osvOff(), formats.Local, `{}`, VulnInfoOff, "the default of a local repository while the OSV source is off"},
		{osvOff(), formats.Remote, `{}`, VulnInfoUpstream, "the default of a remote repository while the OSV source is off"},
		{disabled(), formats.Virtual, `{}`, VulnInfoUpstream, "the default of a virtual repository while the scanning is disabled"},
		{osvOff(), formats.Local, `{"nuget":{"vulnerabilityInfo":"local"}}`, VulnInfoLocal, "local set"},
		{disabled(), formats.Local, `{"nuget":{"vulnerabilityInfo":"local"}}`, VulnInfoOff, "local while the scanning is disabled"},
		{on(), formats.Remote, `{"nuget":{"vulnerabilityInfo":"upstream"}}`, VulnInfoUpstream, "upstream set on a remote repository"},
		{on(), formats.Local, `{"nuget":{"vulnerabilityInfo":"upstream"}}`, VulnInfoOff, "upstream on a local repository"},
		{osvOff(), formats.Virtual, `{"nuget":{"vulnerabilityInfo":"off"}}`, VulnInfoOff, "off set"},
	} {
		if got := vulnInfoModeOf(c.d, settingsOf([]byte(c.cfg)), c.class); got != c.want {
			t.Errorf("%s: %q, want %q", c.reason, got, c.want)
		}
	}
}
