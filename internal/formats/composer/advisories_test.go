package composer

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// fakeData is the scanning's data as the advisories' route reads it: the state of Packagist's data, its records by name and the names a
// claim makes internal; it records the names each query asked for.
type fakeData struct {
	formats.VulnerabilityData
	enabled, byDefault, complete bool
	records                      map[string][]advisory.Advisory
	internal                     map[string]bool
	asked                        [][]string
	// copies are the versions copied from an upstream the caller is served, copiesAsked the names of each read of them.
	copies      map[string][]string
	copiesAsked [][]string
}

func (d *fakeData) UpstreamVersions(_ context.Context, _ *formats.Request, _ formats.ID, names []string) (map[string][]string, error) {
	d.copiesAsked = append(d.copiesAsked, names)
	out := map[string][]string{}
	for _, n := range names {
		if d.copies[n] != nil {
			out[n] = d.copies[n]
		}
	}
	return out, nil
}

func (d *fakeData) Enabled() bool        { return d.enabled }
func (d *fakeData) LocalByDefault() bool { return d.enabled && d.byDefault }

func (d *fakeData) State(eco string) advisory.DataState {
	return advisory.DataState{Complete: d.complete && eco == advisoryEcosystem, Epoch: 7}
}

func (d *fakeData) CountAudit(formats.ID, string, string) {}

func (d *fakeData) InternalNames(_ context.Context, _ formats.ID, _ qname.Repo, names []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = d.internal[n]
	}
	return out, nil
}

func (d *fakeData) ForNames(_ context.Context, eco string, names []string) (map[string][]advisory.Advisory, error) {
	d.asked = append(d.asked, slices.Clone(names))
	out := map[string][]advisory.Advisory{}
	for _, n := range names {
		if eco == advisoryEcosystem && d.records[n] != nil {
			out[n] = d.records[n]
		}
	}
	return out, nil
}

// TestR_COMPOSER_021_TheModeFollowsTheSettingAndTheInstallation: composer.securityAdvisories local answers from Quader's data and needs
// vulnerabilities.enabled; left out it is local while the installation answers audits from its own data, else off.
func TestR_COMPOSER_021_TheModeFollowsTheSettingAndTheInstallation(t *testing.T) {
	for _, c := range []struct {
		doc                string
		enabled, byDefault bool
		want               string
	}{
		{`{}`, true, true, advisoriesLocal},
		{`{}`, true, false, advisoriesOff},
		{`{}`, false, true, advisoriesOff},
		{`{"composer":{"securityAdvisories":"local"}}`, true, false, advisoriesLocal},
		{`{"composer":{"securityAdvisories":"local"}}`, false, false, advisoriesOff},
		{`{"composer":{"securityAdvisories":"off"}}`, true, true, advisoriesOff},
		{`{"composer":{"securityAdvisories":"forward"}}`, true, true, advisoriesLocal}, // no such mode: the default
	} {
		d := &fakeData{enabled: c.enabled, byDefault: c.byDefault}
		if got := advisoriesModeOf(d, settingsOf([]byte(c.doc))); got != c.want {
			t.Errorf("%s, enabled %v, by default %v: %s, want %s", c.doc, c.enabled, c.byDefault, got, c.want)
		}
	}
}

// decoded reads a record of testdata/osv as the sync decodes it with the format's adapter. The two records are Drupal's, as OSV publishes
// them (fetched 2026-12-19; DrupalSecurityTeam/drupal-advisory-database, MIT), their details cut to the first sentence and their
// credits left out: DRUPAL-CORE-2018-001 of drupal/core in the plain ecosystem, whose versions[] repeat its range, and
// DRUPAL-CONTRIB-2021-004 of drupal/webform in the ecosystem of Drupal's registry, with two ranges of one version each.
func decoded(t *testing.T, file string, edit func(string) string) *osv.Record {
	t.Helper()
	b, err := os.ReadFile("testdata/osv/" + file)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		b = []byte(edit(string(b)))
	}
	rec, err := osv.Decode(b, advisoryEcosystem, &Format{})
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

// TestR_COMPOSER_026_AnAdvisoryMeetsAPackageByItsNameInLowerCase is R-COMPOSER-026's unit criterion of the advisories: a record's name
// is matched in lower case and its versions in R-COMPOSER-004's order; a Drupal record of Drupal's registry is read under the module's
// name, and a record of another registry is left out.
func TestR_COMPOSER_026_AnAdvisoryMeetsAPackageByItsNameInLowerCase(t *testing.T) {
	f := &Format{}
	if f.Ecosystem() != "Packagist" {
		t.Errorf("Ecosystem = %q", f.Ecosystem())
	}
	for in, want := range map[string]string{"Drupal/Core": "drupal/core", "guzzlehttp/guzzle": "guzzlehttp/guzzle"} {
		if got, ok := f.AdvisoryName(in); !ok || got != want {
			t.Errorf("AdvisoryName(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "guzzle", "acme/hello.json", "acme/con"} {
		if got, ok := f.AdvisoryName(in); ok {
			t.Errorf("AdvisoryName(%q) = %q, want refused", in, got)
		}
	}
	for _, in := range []string{"v1.2.0", "8.4.5", "1.0.0-beta1", "6.x-dev"} {
		if got, ok := f.AdvisoryVersion(in); !ok || got != in {
			t.Errorf("AdvisoryVersion(%q) = %q, %v; want it as written", in, got, ok)
		}
	}
	for _, in := range []string{"", "1.0 as 2.0", "1.0@dev", " 1.0", "1.0,2.0", "not a version"} {
		if got, ok := f.AdvisoryVersion(in); ok {
			t.Errorf("AdvisoryVersion(%q) = %q, want refused", in, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want int
	}{{"v1.2.0", "1.2", 0}, {"1.0.0-RC1", "1.0.0", -1}, {"8.4.5", "8.4.10", -1}, {"2.0.0-p1", "2.0.0", 1}} {
		if got, err := f.CompareVersions(c.a, c.b); err != nil || got != c.want {
			t.Errorf("CompareVersions(%s, %s) = %d, %v; want %d", c.a, c.b, got, err, c.want)
		}
	}

	core := decoded(t, "DRUPAL-CORE-2018-001.json", nil)
	if len(core.Advisory.Affected) != 1 || core.Advisory.Affected[0].Name != "drupal/core" || core.Unevaluable != 0 {
		t.Fatalf("DRUPAL-CORE-2018-001: %+v, unevaluable %d", core.Advisory.Affected, core.Unevaluable)
	}
	webform := decoded(t, "DRUPAL-CONTRIB-2021-004.json", nil)
	if len(webform.Advisory.Affected) != 1 || webform.Advisory.Affected[0].Name != "drupal/webform" {
		t.Fatalf("DRUPAL-CONTRIB-2021-004 under Drupal's registry: %+v", webform.Advisory.Affected)
	}
	for _, c := range []struct {
		rec     *osv.Record
		version string
		want    bool
	}{
		{core, "8.4.4", true},
		{core, "v8.0.0", true},
		{core, "8.4.5", false},
		{core, "7.56", false},
		{webform, "5.24.0", true},
		{webform, "5.25.0", false},
		{webform, "6.0.0", true},
		{webform, "6.0.1", true},
		{webform, "6.0.2", false},
	} {
		if got := match.Affects(f, c.rec.Advisory.Affected[0], c.version).Affected; got != c.want {
			t.Errorf("%s %s: affected = %v, want %v", c.rec.Advisory.ID, c.version, got, c.want)
		}
	}
	list := advisory.Affected{Versions: []string{"1.2.0", "dev-main"}}
	for v, want := range map[string]bool{"v1.2.0": true, "1.2": true, "1.2.1": false, "dev-main": true, "dev-other": false} {
		if got := match.Affects(f, list, v).Affected; got != want {
			t.Errorf("a list of 1.2.0 and dev-main, %s: affected = %v, want %v", v, got, want)
		}
	}
	other := decoded(t, "DRUPAL-CONTRIB-2021-004.json", func(s string) string {
		return strings.Replace(s, `"Packagist:https://packages.drupal.org/8"`, `"Packagist:https://packages.drupal.org/7"`, 1)
	})
	if len(other.Advisory.Affected) != 0 || other.Unevaluable != 0 {
		t.Errorf("a record of Drupal 7's registry: %+v, unevaluable %d; want it left out", other.Advisory.Affected, other.Unevaluable)
	}
}

// fourRecords are the four kinds of record of R-COMPOSER-021's unit criterion, as the store returns them for their names: a GHSA record
// with a CVE alias and three ranges, Drupal's two records, a malicious record of every version, and a record of explicit versions.
func fourRecords(t *testing.T) map[string][]advisory.Advisory {
	t.Helper()
	pub := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	ev := func(k advisory.EventKind, v string) advisory.Event { return advisory.Event{Kind: k, Version: v} }
	ranges := func(events ...advisory.Event) advisory.Range {
		return advisory.Range{Type: advisory.RangeEcosystem, Events: events}
	}
	core := decoded(t, "DRUPAL-CORE-2018-001.json", nil).Advisory
	webform := decoded(t, "DRUPAL-CONTRIB-2021-004.json", nil).Advisory
	return map[string][]advisory.Advisory{
		"acme/http": {{
			ID: "GHSA-aaaa-bbbb-0001", CanonicalID: "GHSA-aaaa-bbbb-0001", Kind: advisory.KindVulnerability, Published: pub,
			Aliases: []string{"CVE-2026-0002", "CVE-2026-0001"}, Summary: "Header injection in acme/http", Severity: advisory.SeverityHigh,
			Affected: []advisory.Affected{{Name: "acme/http", Ranges: []advisory.Range{
				ranges(ev(advisory.EventIntroduced, "0"), ev(advisory.EventFixed, "1.4.2")),
				ranges(ev(advisory.EventIntroduced, "2.0.0"), ev(advisory.EventFixed, "2.1.1"), ev(advisory.EventIntroduced, "3.0.0-beta1")),
				ranges(ev(advisory.EventIntroduced, "1.9.0"), ev(advisory.EventLastAffected, "1.9.3")),
			}}},
		}},
		"drupal/core":    {core},
		"drupal/webform": {webform},
		"acme/evil": {{
			ID: "MAL-2026-0042", CanonicalID: "MAL-2026-0042", Kind: advisory.KindMalicious, Published: pub, Severity: advisory.SeverityCritical,
			Affected: []advisory.Affected{{Name: "acme/evil", EveryVersion: true, Ranges: []advisory.Range{ranges(ev(advisory.EventIntroduced, "0"))}}},
		}},
		"acme/listed": {{
			ID: "GHSA-aaaa-bbbb-0003", CanonicalID: "GHSA-aaaa-bbbb-0003", Kind: advisory.KindVulnerability, Published: pub,
			Summary: "Two broken releases", Severity: advisory.SeverityUnknown,
			Affected: []advisory.Affected{{Name: "acme/listed", Versions: []string{"1.0.3", "v1.1.0"}}},
		}},
	}
}

// TestR_COMPOSER_021_FourKindsOfRecordAreRenderedAsComposerReadsThem is R-COMPOSER-021's unit criterion: the members of each advisory
// in Packagist's order (the answer Packagist gave on 2026-12-19, trimmed to three of guzzlehttp/guzzle's advisories,
// testdata/packagist-security-advisories.json), the attribution, and each constraint matched by R-COMPOSER-004 as the record's ranges
// match the versions on both sides of each bound.
func TestR_COMPOSER_021_FourKindsOfRecordAreRenderedAsComposerReadsThem(t *testing.T) {
	recs := fourRecords(t)
	ask := []string{"acme/evil", "acme/http", "acme/listed", "acme/none", "drupal/core", "drupal/webform"}
	body, err := renderAdvisories("https://quader.example.com/api/composer/acme/php", ask, nil, recs)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Advisories map[string][]composerAdvisory `json:"advisories"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Advisories["acme/none"]; ok || len(got.Advisories) != 5 {
		t.Fatalf("names answered: %v", got.Advisories)
	}
	str := func(p *string) string {
		if p == nil {
			return "null"
		}
		return *p
	}
	for _, c := range []struct {
		name, id, title, versions, source, cve, severity, reported string
	}{
		{
			"acme/http", "GHSA-aaaa-bbbb-0001", "Header injection in acme/http", "<1.4.2 || >=2.0.0,<2.1.1 || >=3.0.0-beta1 || >=1.9.0,<=1.9.3",
			"GitHub Advisory Database", "CVE-2026-0001", "high", "2026-03-04 05:06:07",
		},
		{
			"drupal/core", "DRUPAL-CORE-2018-001", "DRUPAL-CORE-2018-001", ">=8.0.0,<8.4.5", "Drupal security advisories", "null", "null",
			"2018-02-21 17:10:55",
		},
		{
			"drupal/webform", "DRUPAL-CONTRIB-2021-004", "DRUPAL-CONTRIB-2021-004", "<5.25.0 || >=6.0.0,<=6.0.0 || >=6.0.1,<=6.0.1",
			"Drupal security advisories", "null", "null", "2021-03-03 16:49:33",
		},
		{"acme/evil", "MAL-2026-0042", "Malicious code in acme/evil", "*", "OpenSSF malicious-packages", "null", "critical", "2026-03-04 05:06:07"},
		{
			"acme/listed", "GHSA-aaaa-bbbb-0003", "Two broken releases", "==1.0.3 || ==v1.1.0", "GitHub Advisory Database", "null", "null",
			"2026-03-04 05:06:07",
		},
	} {
		list := got.Advisories[c.name]
		if len(list) != 1 {
			t.Fatalf("%s: %d advisories", c.name, len(list))
		}
		a := list[0]
		if a.AdvisoryID != c.id || a.RemoteID != c.id || a.PackageName != c.name || a.Title != c.title || a.AffectedVersions != c.versions ||
			a.Source != c.source || str(a.CVE) != c.cve || str(a.Severity) != c.severity || a.ReportedAt != c.reported ||
			a.ComposerRepository != "https://quader.example.com/api/composer/acme/php" ||
			len(a.Sources) != 1 || a.Sources[0] != (advisorySource{Name: c.source, RemoteID: c.id}) {
			t.Errorf("%s:\n got %+v", c.name, a)
		}
		if want := advisory.SourceOf(c.id).URL; strings.HasPrefix(c.id, "GHSA-") && a.Link != want {
			t.Errorf("%s: link %s, want %s", c.name, a.Link, want)
		}
	}
	if l := got.Advisories["drupal/core"][0].Link; l != "https://osv.dev/vulnerability/DRUPAL-CORE-2018-001" {
		t.Errorf("a Drupal record's link is R-VULN-017's url rule: %s", l)
	}

	// Each constraint is one Composer reads, and it holds exactly the versions the record's entries affect.
	for name, list := range got.Advisories {
		c, err := semver.ParseConstraints(list[0].AffectedVersions)
		if err != nil {
			t.Fatalf("%s: %q: %v", name, list[0].AffectedVersions, err)
		}
		for _, v := range []string{
			"0.1.0", "1.0.3", "1.4.1", "1.4.2", "1.8.9", "1.9.0", "1.9.3", "1.9.4", "1.99.0", "2.0.0", "2.1.0",
			"2.1.1", "2.9.9", "3.0.0-alpha1", "3.0.0-beta1", "3.2.0", "v1.1.0", "7.56", "8.0.0", "8.4.4", "8.4.5", "5.24.0", "5.25.0",
			"6.0.0", "6.0.1", "6.0.2",
		} {
			n, err := semver.Normalize(v)
			if err != nil {
				t.Fatal(err)
			}
			want := false
			for _, e := range recs[name][0].Affected {
				want = want || match.Affects(&Format{}, e, v).Affected
			}
			if got := semver.Satisfies(c, n); got != want {
				t.Errorf("%s %s: the constraint %q says %v, the record %v", name, v, list[0].AffectedVersions, got, want)
			}
		}
	}

	// The members and their order are Packagist's.
	keysOf := func(raw []byte) []string {
		dec := json.NewDecoder(bytes.NewReader(raw))
		var keys []string
		depth := 0
		for {
			tok, err := dec.Token()
			if err != nil {
				return keys
			}
			switch tok {
			case json.Delim('{'), json.Delim('['):
				depth++
			case json.Delim('}'), json.Delim(']'):
				depth--
			default:
				if s, ok := tok.(string); ok && depth == 1 && dec.More() {
					keys = append(keys, s)
					if err := dec.Decode(new(json.RawMessage)); err != nil {
						return keys
					}
				}
			}
		}
	}
	recorded, err := os.ReadFile("testdata/packagist-security-advisories.json")
	if err != nil {
		t.Fatal(err)
	}
	var live struct {
		Advisories map[string][]json.RawMessage `json:"advisories"`
	}
	if err := json.Unmarshal(recorded, &live); err != nil {
		t.Fatal(err)
	}
	ours, _ := json.Marshal(got.Advisories["acme/http"][0])
	for _, a := range live.Advisories["guzzlehttp/guzzle"] {
		if want, have := keysOf(a), keysOf(ours); !slices.Equal(want, have) {
			t.Errorf("the members %v, Packagist's %v", have, want)
		}
		var p composerAdvisory
		if err := json.Unmarshal(a, &p); err != nil {
			t.Fatal(err)
		}
		if _, err := semver.ParseConstraints(p.AffectedVersions); err != nil {
			t.Errorf("Packagist's %q: %v", p.AffectedVersions, err)
		}
		if _, err := time.Parse(reportedAtLayout, p.ReportedAt); err != nil {
			t.Errorf("Packagist's reportedAt %q: %v", p.ReportedAt, err)
		}
	}
}

// TestR_COMPOSER_021_TheRoutesAnswerFromQuadersData: the root document names the api-url while the data is complete and none while it is
// not; a POST of names answers the advisories of the public ones, withholds an internal one, ignores what is no name and asks the store
// once for the rest; the same names in another order answer the same bytes; a GET's query answers the same; off is 404, 1,001 names 413.
func TestR_COMPOSER_021_TheRoutesAnswerFromQuadersData(t *testing.T) {
	d := &fakeData{enabled: true, byDefault: true, records: fourRecords(t), internal: map[string]bool{"acme/listed": true}}
	o := hostOptions()
	o.Vulnerabilities = d
	h := formattest.NewHost(New(), o)
	// Composer's form: PHP's http_build_query numbers the fields, packages[0]=…&packages[1]=… (Composer 2.10.2, logged 2026-12-19).
	form := func(names ...string) []byte {
		var b strings.Builder
		for i, n := range names {
			if i > 0 {
				b.WriteByte('&')
			}
			b.WriteString("packages%5B" + strconv.Itoa(i) + "%5D=" + url.QueryEscape(n))
		}
		return []byte(b.String())
	}
	post := func(body []byte) *formattest.Response {
		t.Helper()
		r, err := send(h, http.MethodPost, pathAdvisories, body, func(r *http.Request) {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	root := func() map[string]json.RawMessage {
		t.Helper()
		r, err := send(h, http.MethodGet, FileRoot, nil)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("packages.json: %v %d %s", err, r.Code, r.Body)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(r.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	if m := root(); m["security-advisories"] != nil {
		t.Errorf("before the data is complete the root names %s", m["security-advisories"])
	}
	if r := post(form("acme/http")); r.Code != http.StatusServiceUnavailable {
		t.Errorf("before the data is complete: %d %s", r.Code, r.Body)
	}
	d.complete = true
	want := `{"metadata":false,"api-url":"` + formattest.DefaultBaseURL + `/api/composer/it/main/api/security-advisories"}`
	if got := string(root()["security-advisories"]); got != want {
		t.Errorf("security-advisories = %s, want %s", got, want)
	}

	r := post(form("acme/http", "acme/listed", "Not/A Name", "acme/http"))
	if r.Code != http.StatusOK || r.Header().Get("Content-Type") != "application/json" || r.Header().Get("Cache-Control") != "private, max-age=600" {
		t.Fatalf("%d %v %s", r.Code, r.Header(), r.Body)
	}
	var got struct {
		Advisories map[string][]composerAdvisory `json:"advisories"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Advisories) != 1 || len(got.Advisories["acme/http"]) != 1 || !slices.Equal(d.asked[0], []string{"acme/http"}) {
		t.Errorf("answer %+v, the store asked for %v; want acme/http alone, acme/listed withheld", got.Advisories, d.asked)
	}
	if again := post(form("acme/listed", "acme/http")); again.Code != http.StatusOK || !bytes.Equal(again.Body.Bytes(), r.Body.Bytes()) {
		t.Errorf("the same names in another order: %d %s", again.Code, again.Body)
	}
	g, err := send(h, http.MethodGet, pathAdvisories+"?packages%5B%5D=acme/http", nil)
	if err != nil || g.Code != http.StatusOK || !strings.Contains(g.Body.String(), `"GHSA-aaaa-bbbb-0001"`) {
		t.Errorf("GET: %v %d %s", err, g.Code, g.Body)
	}

	many := make([]string, maxAdvisoryNames+1)
	for i := range many {
		many[i] = "acme/p" + strings.Repeat("x", i%7)
	}
	if r := post(form(many...)); r.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("1,001 names: %d %s", r.Code, r.Body)
	}
	if r := post(bytes.Repeat([]byte("a"), maxAdvisoryBytes+1)); r.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a body over 256 KiB: %d", r.Code)
	}

	d.enabled = false
	if m := root(); m["security-advisories"] != nil {
		t.Errorf("with the scanning off the root names %s", m["security-advisories"])
	}
	if r := post(form("acme/http")); r.Code != http.StatusNotFound {
		t.Errorf("off: %d %s", r.Code, r.Body)
	}
}

// TestR_COMPOSER_021_AListOfSingleVersionsAdmitsTheseAlone: a constraint in the form of the answer, "==V" for each version, is one Composer's
// grammar reads (R-COMPOSER-004), and it holds the versions listed, in whatever spelling, and none between or beside them. Microseconds.
func TestR_COMPOSER_021_AListOfSingleVersionsAdmitsTheseAlone(t *testing.T) {
	c, err := semver.ParseConstraints("==1.0.3 || ==v1.1.0 || ==2.0.0-beta1 || ==dev-main")
	if err != nil {
		t.Fatal(err)
	}
	for v, want := range map[string]bool{
		"1.0.3": true, "1.0.3.0": true, "v1.0.3": true, "1.1.0": true, "2.0.0-beta1": true, "2.0.0-beta.1": true, "dev-main": true,
		"1.0.2": false, "1.0.4": false, "1.0.3.1": false, "1.0.3-RC1": false, "1.1.1": false, "2.0.0": false, "2.0.0-beta2": false, "dev-other": false,
	} {
		n, err := semver.Normalize(v)
		if err != nil {
			t.Fatal(err)
		}
		if got := semver.Satisfies(c, n); got != want {
			t.Errorf("%s: %v, want %v", v, got, want)
		}
	}
}

// TestR_COMPOSER_021_AClaimedNameAnswersForTheUpstreamsCopies: of a name a claim makes internal, the answer names the versions copied from an
// upstream that the advisory affects, one by one, in place of its range, which holds a version of the repository's own; without an affected
// copy the name is absent, and the copies are read for claimed names alone. In process, milliseconds.
func TestR_COMPOSER_021_AClaimedNameAnswersForTheUpstreamsCopies(t *testing.T) {
	d := &fakeData{
		enabled: true, byDefault: true, complete: true, records: fourRecords(t), internal: map[string]bool{"acme/http": true, "acme/evil": true},
		copies: map[string][]string{"acme/http": {"1.4.1", "1.4.2", "2.0.0"}, "acme/evil": {"dev-main"}},
	}
	o := hostOptions()
	o.Vulnerabilities = d
	h := formattest.NewHost(New(), o)
	answered := func(names string) map[string]string {
		t.Helper()
		r, err := send(h, http.MethodGet, pathAdvisories+"?"+names, nil)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%v %d %s", err, r.Code, r.Body)
		}
		var got struct {
			Advisories map[string][]composerAdvisory `json:"advisories"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for n, list := range got.Advisories {
			for _, a := range list {
				out[n] += a.AffectedVersions
			}
		}
		return out
	}
	want := map[string]string{"acme/http": "==1.4.1 || ==2.0.0", "acme/evil": "==dev-main", "acme/listed": "==1.0.3 || ==v1.1.0"}
	const all = "packages[]=acme/http&packages[]=acme/evil&packages[]=acme/listed"
	if got := answered(all); !maps.Equal(got, want) {
		t.Errorf("answered %v, want %v", got, want)
	}
	if len(d.copiesAsked) != 1 || !slices.Equal(d.copiesAsked[0], []string{"acme/evil", "acme/http"}) {
		t.Errorf("the copies were read for %v, want the two claimed names in one read", d.copiesAsked)
	}
	d.copies = map[string][]string{"acme/http": {"1.4.2"}}
	if got := answered(all); len(got) != 1 || got["acme/listed"] == "" {
		t.Errorf("without an affected copy: %v, want acme/listed alone", got)
	}
	d.copiesAsked = nil
	if answered("packages[]=acme/listed"); len(d.copiesAsked) != 0 {
		t.Errorf("a request without a claimed name read the copies of %v", d.copiesAsked)
	}
}

// TestR_COMPOSER_027_TheAdvisoriesWithholdANameTheEndpointHides: on an endpoint whose exposure rules hide a package, the advisories'
// answer withholds its name as the package's documents do, and asks the store for none of it; a name the rules let through is answered.
func TestR_COMPOSER_027_TheAdvisoriesWithholdANameTheEndpointHides(t *testing.T) {
	d := &fakeData{enabled: true, byDefault: true, complete: true, records: fourRecords(t)}
	o := hostOptions()
	o.Vulnerabilities = d
	h := formattest.NewHost(New(), o)
	h.UseEndpoint(t, formats.EndpointFacts{Name: "customers", Rules: true, ExposureFingerprint: "customers"}, authz.ExposureRuleInput{
		Name: "no-http", Enabled: true, Packages: authz.PatternLists{Exclude: []string{"acme/http"}}, Prereleases: true,
	})
	for _, c := range []struct {
		name string
		want int
	}{{"acme/http", 0}, {"acme/listed", 1}} {
		r, err := send(h, http.MethodGet, pathAdvisories+"?packages%5B%5D="+c.name, nil)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%s: %v %d %s", c.name, err, r.Code, r.Body)
		}
		var got struct {
			Advisories map[string][]composerAdvisory `json:"advisories"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Advisories[c.name]) != c.want {
			t.Errorf("%s on the endpoint: %d advisories, want %d (%s)", c.name, len(got.Advisories[c.name]), c.want, r.Body)
		}
	}
	if slices.ContainsFunc(d.asked, func(ns []string) bool { return slices.Contains(ns, "acme/http") }) {
		t.Errorf("the store was asked for the hidden name: %v", d.asked)
	}
}
