package pub

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// fakeData is the scanning's data as the listing and the advisories' route read it: whether the installation answers from its own data,
// whether the Pub data is complete, the records by name as ForNames returns them and the names a claim makes internal.
type fakeData struct {
	formats.VulnerabilityData
	byDefault, complete bool
	records             map[string][]advisory.Advisory
	internal            map[string]bool
	copies              map[string][]string // of an internal name, the versions that are an upstream's
	counted             []string
}

func (d *fakeData) Enabled() bool        { return d.byDefault }
func (d *fakeData) LocalByDefault() bool { return d.byDefault }

func (d *fakeData) State(eco string) advisory.DataState {
	return advisory.DataState{Complete: d.complete && eco == advisoryEcosystem}
}

func (d *fakeData) CountAudit(_ formats.ID, mode, outcome string) {
	d.counted = append(d.counted, mode+"/"+outcome)
}

func (d *fakeData) InternalNames(_ context.Context, _ formats.ID, _ qname.Repo, names []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = d.internal[n]
	}
	return out, nil
}

func (d *fakeData) UpstreamVersions(_ context.Context, _ *formats.Request, _ formats.ID, names []string) (map[string][]string, error) {
	out := map[string][]string{}
	for _, n := range names {
		if vs := d.copies[n]; len(vs) > 0 {
			out[n] = vs
		}
	}
	return out, nil
}

func (d *fakeData) ForNames(_ context.Context, eco string, names []string) (map[string][]advisory.Advisory, error) {
	out := map[string][]advisory.Advisory{}
	for _, n := range names {
		for _, a := range d.records[n] {
			if eco == advisoryEcosystem && !a.IsWithdrawn() { // the store leaves a withdrawn record out
				out[n] = append(out[n], a)
			}
		}
	}
	return out, nil
}

// at is a time of the records.
func at(day int) time.Time { return time.Date(2026, 11, day, 8, 0, 0, 0, time.UTC) }

// record is a GHSA record of a name with one affected entry.
func record(id, name string, modified time.Time, e advisory.Affected) advisory.Advisory {
	e.Name = name
	return advisory.Advisory{
		Ecosystem: advisoryEcosystem, ID: id, CanonicalID: id, Modified: modified, Published: at(1), Summary: id + " of " + name,
		Details: "Details of " + id + ".", Affected: []advisory.Affected{e},
	}
}

// before is an ECOSYSTEM range from "0" to the fixed version.
func before(fixed string) []advisory.Range {
	return []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{
		{Kind: advisory.EventIntroduced, Version: "0"}, {Kind: advisory.EventFixed, Version: fixed},
	}}}
}

// testHour is the hour of the clock of formatAt's format in the tests that read an advisories' time.
var testHour = time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

// formatAt is the format with a clock that stands at a time: the time of the advisories, and with it a listing's ETag, goes by the hour.
func formatAt(now time.Time) *Format {
	f := New()
	f.now = func() time.Time { return now }
	return f
}

// kitAdvisories is the scanning's data of the kit's host: one record of acme_core and one of the remote's package, each before 2.0.0, so that
// the listing of every content case names advisoriesUpdated and the advisories' route answers 200.
func kitAdvisories() *fakeData {
	return &fakeData{byDefault: true, complete: true, records: map[string][]advisory.Advisory{
		"acme_core": {record("GHSA-kit0-kit0-0001", "acme_core", at(10), advisory.Affected{Ranges: before("2.0.0")})},
		kitPackage:  {record("GHSA-kit0-kit0-0002", kitPackage, at(10), advisory.Affected{Ranges: before("2.0.0")})},
	}}
}

// advisoriesHost is a host over the twin and the data, with the versions of acme_core published.
func advisoriesHost(t *testing.T, d *fakeData, versions ...string) *formattest.Host {
	t.Helper()
	o := hostOptions()
	o.Vulnerabilities = d
	h := formattest.NewHost(formatAt(testHour.Add(20*time.Minute)), o)
	for _, v := range versions {
		if err := published(pubtest.Spec{Name: "acme_core", Version: v})(h); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// answer is the advisories' answer as dart pub reads it.
type answer struct {
	Advisories []struct {
		ID       string   `json:"id"`
		Summary  string   `json:"summary"`
		Details  string   `json:"details"`
		Aliases  []string `json:"aliases"`
		Modified string   `json:"modified"`
		Affected []struct {
			Package struct {
				Ecosystem string `json:"ecosystem"`
				Name      string `json:"name"`
			} `json:"package"`
			Ranges   []json.RawMessage `json:"ranges"`
			Versions []string          `json:"versions"`
		} `json:"affected"`
		DatabaseSpecific struct {
			PubDisplayURL string `json:"pub_display_url"`
		} `json:"database_specific"`
	} `json:"advisories"`
	AdvisoriesUpdated string `json:"advisoriesUpdated"`
}

// listingUpdated is the advisoriesUpdated of acme_core's listing, "" for none.
func listingUpdated(t *testing.T, h *formattest.Host) string {
	t.Helper()
	r, err := send(h, http.MethodGet, "api/packages/acme_core", nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("listing: %v %d %s", err, r.Code, r.Body)
	}
	var l struct {
		AdvisoriesUpdated string `json:"advisoriesUpdated"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	return l.AdvisoriesUpdated
}

// advisoriesOfCore is the advisories' answer of acme_core and its status.
func advisoriesOfCore(t *testing.T, h *formattest.Host) (answer, int) {
	t.Helper()
	r, err := send(h, http.MethodGet, "api/packages/acme_core/advisories", nil)
	if err != nil {
		t.Fatal(err)
	}
	var a answer
	if r.Code == http.StatusOK {
		if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil {
			t.Fatalf("%v: %s", err, r.Body)
		}
	}
	return a, r.Code
}

// TestR_PUB_020_TheAdvisoriesAreRenderedFromQuadersRecords is R-PUB-020's unit criterion: a record of ranges alone reaches the client
// through the served versions its range affects, a record of versions alone keeps its list, both joined in pub's order; a withdrawn
// record is left out; an alias group is one advisory; the display URL is GitHub's for a GitHub record and OSV's otherwise. Five archives of about 400 bytes, milliseconds.
func TestR_PUB_020_TheAdvisoriesAreRenderedFromQuadersRecords(t *testing.T) {
	ranges := record("GHSA-pub0-pub0-0001", "acme_core", at(10), advisory.Affected{Ranges: before("1.0.1")})
	listed := record("OSV-2026-77", "acme_core", at(12), advisory.Affected{Versions: []string{"0.9.0", "1.0.0"}})
	aliased := record("GHSA-pub0-pub0-0003", "acme_core", at(11), advisory.Affected{Versions: []string{"2.0.0"}})
	cve := record("CVE-2026-5555", "acme_core", at(14), advisory.Affected{Versions: []string{"2.0.0"}})
	cve.CanonicalID, cve.Aliases = aliased.ID, []string{aliased.ID}
	withdrawn := record("GHSA-pub0-pub0-0009", "acme_core", at(20), advisory.Affected{Ranges: before("9.0.0")})
	withdrawn.Withdrawn = at(21)
	d := &fakeData{byDefault: true, complete: true, records: map[string][]advisory.Advisory{
		"acme_core": {ranges, listed, aliased, cve, withdrawn},
	}}
	h := advisoriesHost(t, d, "1.0.0", "1.0.0-dev.1", "1.0.0+1", "1.0.1", "2.0.0")
	a, code := advisoriesOfCore(t, h)
	if code != http.StatusOK {
		t.Fatalf("advisories: %d", code)
	}
	byID := map[string]int{}
	for i, x := range a.Advisories {
		byID[x.ID] = i
	}
	if len(a.Advisories) != 3 || a.Advisories[0].ID != aliased.ID {
		t.Fatalf("advisories %+v; want three, the alias group (modified last) first, the withdrawn record left out", a.Advisories)
	}
	r := a.Advisories[byID[ranges.ID]]
	if v := r.Affected[0].Versions; !slices.Equal(v, []string{"1.0.0-dev.1", "1.0.0", "1.0.0+1"}) || len(r.Affected[0].Ranges) != 1 {
		t.Errorf("a record of ranges alone names %v with %d ranges; want the served versions before 1.0.1 in pub's order", v, len(r.Affected[0].Ranges))
	}
	if r.Affected[0].Package.Ecosystem != "Pub" || r.Affected[0].Package.Name != "acme_core" || r.Summary == "" || r.Details == "" {
		t.Errorf("the record's members %+v", r)
	}
	if r.DatabaseSpecific.PubDisplayURL != "https://github.com/advisories/"+ranges.ID {
		t.Errorf("a GitHub record's page is %q", r.DatabaseSpecific.PubDisplayURL)
	}
	l := a.Advisories[byID[listed.ID]]
	if v := l.Affected[0].Versions; !slices.Equal(v, []string{"0.9.0", "1.0.0"}) || len(l.Affected[0].Ranges) != 0 {
		t.Errorf("a record of versions alone names %v; want its own list", v)
	}
	if l.DatabaseSpecific.PubDisplayURL != "https://osv.dev/vulnerability/"+listed.ID {
		t.Errorf("another record's page is %q", l.DatabaseSpecific.PubDisplayURL)
	}
	g := a.Advisories[byID[aliased.ID]]
	if !slices.Equal(g.Aliases, []string{cve.ID}) || len(g.Affected) != 2 || g.Modified != timeText(at(14)) {
		t.Errorf("the alias group %+v; want one advisory under the canonical id, the CVE as its alias, the newer modified", g)
	}
}

// TestR_PUB_020_TheTimeIsTheHourWheneverThereIsAnAdvisory: advisoriesUpdated is the start of the hour of the request, the same in the
// listing and in the answer, so that within an hour nothing moves it and in a later hour a client asks again, whatever changed the answer:
// a version that comes under a range, a name that stops being internal, a copy that went, a withdrawal, another offset of the clock. A name
// of which no record is served has no time (Q-PUB-43620). Two archives of about 400 bytes per case, milliseconds.
func TestR_PUB_020_TheTimeIsTheHourWheneverThereIsAnAdvisory(t *testing.T) {
	ranged := record("GHSA-pub0-pub0-0001", "acme_core", at(10), advisory.Affected{Ranges: before("2.0.0")})
	listed := record("GHSA-pub0-pub0-0002", "acme_core", at(12), advisory.Affected{Versions: []string{"1.0.0"}})
	gone := listed
	gone.Withdrawn = at(13)
	publish := func(h *formattest.Host, _ *fakeData) error {
		return published(pubtest.Spec{Name: "acme_core", Version: "1.0.1"})(h)
	}
	for name, c := range map[string]struct {
		records  []advisory.Advisory
		internal bool
		copies   []string
		change   func(h *formattest.Host, d *fakeData) error
		versions string // of the first advisory, after the change
	}{
		"a version under a range": {records: []advisory.Advisory{ranged}, change: publish, versions: "1.0.0 1.0.1"},
		"a name no longer internal": {
			records: []advisory.Advisory{ranged}, internal: true, copies: []string{"1.0.0"},
			change: func(_ *formattest.Host, d *fakeData) error { d.internal = nil; return nil }, versions: "1.0.0",
		},
		"a copy that went": {
			records: []advisory.Advisory{ranged}, internal: true, copies: []string{"0.9.0", "1.0.0"},
			change: func(_ *formattest.Host, d *fakeData) error { d.copies["acme_core"] = []string{"1.0.0"}; return nil }, versions: "1.0.0",
		},
		"a withdrawal": {
			records: []advisory.Advisory{ranged, listed},
			change: func(_ *formattest.Host, d *fakeData) error {
				d.records["acme_core"] = []advisory.Advisory{ranged, gone}
				return nil
			}, versions: "1.0.0",
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := &fakeData{
				byDefault: true, complete: true, records: map[string][]advisory.Advisory{"acme_core": c.records},
				internal: map[string]bool{"acme_core": c.internal}, copies: map[string][]string{"acme_core": c.copies},
			}
			h := advisoriesHost(t, d, "1.0.0")
			read := func(now time.Time) (string, answer) {
				t.Helper()
				h.Format().(*Format).now = func() time.Time { return now }
				a, code := advisoriesOfCore(t, h)
				if l := listingUpdated(t, h); code != http.StatusOK || l == "" || l != a.AdvisoriesUpdated {
					t.Fatalf("the answer %d of %q, the listing of %q", code, a.AdvisoriesUpdated, l)
				}
				return a.AdvisoriesUpdated, a
			}
			first, _ := read(testHour.Add(20 * time.Minute))
			if err := c.change(h, d); err != nil {
				t.Fatal(err)
			}
			within, _ := read(testHour.Add(40 * time.Minute).In(time.FixedZone("", 90*60)))
			later, a := read(testHour.Add(65 * time.Minute))
			if first != timeText(testHour) || within != first || later != timeText(testHour.Add(time.Hour)) {
				t.Errorf("at 10:20 %s, after the change at 10:40 %s and at 11:05 %s; want the start of each hour", first, within, later)
			}
			if got := strings.Join(a.Advisories[len(a.Advisories)-1].Affected[0].Versions, " "); got != c.versions {
				t.Errorf("the answer names %s, want %s", got, c.versions)
			}
		})
	}

	h := advisoriesHost(t, &fakeData{byDefault: true, complete: true, records: map[string][]advisory.Advisory{"acme_core": {gone}}}, "1.0.0")
	if got := listingUpdated(t, h); got != "" {
		t.Errorf("a name whose every record is withdrawn names %q", got)
	}
}

// TestR_PUB_020_TheAnswerNamesTheCanonicalVersion: a record's list and a record's range both reach a version whose pubspec, or whose
// upstream's listing, writes it with a leading zero, and the answer names its canonical form, the one the client compares (Q-PUB-61).
// Two archives of about 400 bytes and a listing, milliseconds.
func TestR_PUB_020_TheAnswerNamesTheCanonicalVersion(t *testing.T) {
	records := func(name string) *fakeData {
		return &fakeData{byDefault: true, complete: true, records: map[string][]advisory.Advisory{name: {
			record("GHSA-pub0-pub0-0001", name, at(10), advisory.Affected{Ranges: before("0.0.2")}),
			record("GHSA-pub0-pub0-0002", name, at(12), advisory.Affected{Versions: []string{"0.0.1"}}),
		}}}
	}
	o := hostOptions()
	up := kitRemote("0.0.01", "0.0.2")
	o.Class, o.RemoteURL, o.Remote, o.Vulnerabilities = formats.Remote, kitUpstream, up, records(kitPackage)
	for what, c := range map[string]struct {
		h    *formattest.Host
		name string
	}{
		"a local":                              {advisoriesHost(t, records("acme_core"), "0.0.01", "0.0.2"), "acme_core"},
		"a remote whose listing writes 0.0.01": {formattest.NewHost(New(), o), kitPackage},
	} {
		r, err := send(c.h, http.MethodGet, listingPath(c.name)+"/"+segAdvisories, nil)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%s: %v %v", what, r, err)
		}
		var a answer
		if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || len(a.Advisories) != 2 {
			t.Fatalf("%s: %v, want two advisories: %s", what, err, r.Body)
		}
		for _, x := range a.Advisories {
			if v := x.Affected[0].Versions; !slices.Equal(v, []string{"0.0.1"}) {
				t.Errorf("%s: %s names %v, want 0.0.1", what, x.ID, v)
			}
		}
	}
}

// TestR_PUB_020_NoAdvisoriesWithoutTheDataOrForAnInternalName: the listing names no advisoriesUpdated and the route answers 404 while the
// installation does not answer from its own data, while the Pub data is not complete, and for a name a claim makes internal; each answer
// is counted. One archive of about 400 bytes per case, milliseconds.
func TestR_PUB_020_NoAdvisoriesWithoutTheDataOrForAnInternalName(t *testing.T) {
	recs := map[string][]advisory.Advisory{"acme_core": {record("GHSA-pub0-pub0-0001", "acme_core", at(10), advisory.Affected{Ranges: before("2.0.0")})}}
	for name, d := range map[string]*fakeData{
		"the data off":           {complete: true, records: recs},
		"the data not complete":  {byDefault: true, records: recs},
		"a claimed name":         {byDefault: true, complete: true, records: recs, internal: map[string]bool{"acme_core": true}},
		"a name without records": {byDefault: true, complete: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := advisoriesHost(t, d, "1.0.0")
			if u := listingUpdated(t, h); u != "" {
				t.Errorf("the listing names advisoriesUpdated %q", u)
			}
			if _, code := advisoriesOfCore(t, h); code != http.StatusNotFound {
				t.Errorf("the advisories answer %d, want 404", code)
			}
			if len(d.counted) != 1 || (d.counted[0] != "local/refused" && d.counted[0] != "disabled/refused") {
				t.Errorf("counted %v", d.counted)
			}
		})
	}
}

// TestR_PUB_020_AClaimedNameAnswersForTheUpstreamsCopies: of a name a claim makes internal the listing dates and the answer holds the
// advisories that affect a version copied from an upstream, with these versions alone and no range; an advisory that affects none of them
// counts nowhere, and without one the listing names no time and the route answers 404. Two archives of about 400 bytes per case,
// milliseconds.
func TestR_PUB_020_AClaimedNameAnswersForTheUpstreamsCopies(t *testing.T) {
	both := record("GHSA-pub0-pub0-0001", "acme_core", at(10), advisory.Affected{Ranges: before("9.0.0"), Versions: []string{"2.0.0"}})
	own := record("GHSA-pub0-pub0-0002", "acme_core", at(12), advisory.Affected{Versions: []string{"2.0.0"}})
	for name, c := range map[string]struct {
		records []advisory.Advisory
		copies  []string
		want    string // the time of the listing and of the answer, "" for none
	}{
		"an advisory of both versions":     {[]advisory.Advisory{both, own}, []string{"1.0.0"}, timeText(testHour)},
		"an advisory of the own one alone": {[]advisory.Advisory{own}, []string{"1.0.0"}, ""},
		"no version is an upstream's":      {[]advisory.Advisory{both, own}, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := advisoriesHost(t, &fakeData{
				byDefault: true, complete: true, records: map[string][]advisory.Advisory{"acme_core": c.records},
				internal: map[string]bool{"acme_core": true}, copies: map[string][]string{"acme_core": c.copies},
			}, "1.0.0", "2.0.0")
			a, code := advisoriesOfCore(t, h)
			if got := listingUpdated(t, h); got != c.want || a.AdvisoriesUpdated != c.want {
				t.Errorf("the listing names %q and the answer %q, want %q", got, a.AdvisoriesUpdated, c.want)
			}
			if c.want == "" {
				if code != http.StatusNotFound {
					t.Errorf("the advisories answer %d, want 404", code)
				}
				return
			}
			if len(a.Advisories) != 1 || a.Advisories[0].ID != both.ID || len(a.Advisories[0].Affected) != 1 {
				t.Fatalf("advisories %+v; want the one that affects the copy", a.Advisories)
			}
			if e := a.Advisories[0].Affected[0]; !slices.Equal(e.Versions, []string{"1.0.0"}) || len(e.Ranges) != 0 {
				t.Errorf("it names %v with %d ranges; want 1.0.0 alone", e.Versions, len(e.Ranges))
			}
		})
	}
}
