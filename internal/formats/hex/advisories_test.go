package hex

import (
	"context"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// The two records of one vulnerability of plug (testdata/README.md).
const (
	eefPlug  = "EEF-CVE-2026-8468"
	ghsaPlug = "GHSA-468c-vq7p-gh64"
)

// osvRecord reads a record of testdata/osv as the import does, under the canonical identifier of its group.
func osvRecord(t *testing.T, id string) *osv.Record {
	t.Helper()
	b, err := os.ReadFile("testdata/osv/" + id + ".json")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := osv.Decode(b, advisoryEcosystem, &Format{})
	if err != nil {
		t.Fatal(err)
	}
	rec.Advisory.CanonicalID = ghsaPlug
	return rec
}

// fakeData is the scanning's data as the registry reads it: whether the installation answers from its own data, whether the Hex data is
// complete, the records by name and the names a claim makes internal.
type fakeData struct {
	formats.VulnerabilityData
	byDefault, complete bool
	records             map[string][]advisory.Advisory
	internal            map[string]bool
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

func (d *fakeData) LocalByDefault() bool { return d.byDefault }

func (d *fakeData) State(eco string) advisory.DataState {
	return advisory.DataState{Complete: d.complete && eco == advisoryEcosystem}
}

func (d *fakeData) InternalNames(_ context.Context, _ formats.ID, _ qname.Repo, names []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = d.internal[n]
	}
	return out, nil
}

func (d *fakeData) ForNames(_ context.Context, _ string, names []string) (map[string][]advisory.Advisory, error) {
	out := map[string][]advisory.Advisory{}
	for _, n := range names {
		if d.records[n] != nil {
			out[n] = d.records[n]
		}
	}
	return out, nil
}

// TestR_HEX_024_TheAdapterReadsTheRecordsOfBothSources: the adapter names the ecosystem Hex, takes a package by its name as written,
// hex.pm's older names included, and refuses one no repository could hold; a version without its minor or patch is filled with zeros, as
// one record of hex.pm's writes it, and versions compare in Elixir's order. The EEF's record of plug and GitHub's are read with every
// range evaluable and the entry without a package left out, every version a record lists is affected and each fixed one is not. Two
// records of 5 KB, milliseconds.
func TestR_HEX_024_TheAdapterReadsTheRecordsOfBothSources(t *testing.T) {
	f := &Format{}
	if f.Ecosystem() != "Hex" {
		t.Errorf("Ecosystem = %q", f.Ecosystem())
	}
	for in, want := range map[string]bool{"plug": true, "plug_cowboy": true, "addressBook": true, "": false, "a b": false, "plug/x": false} {
		if got, ok := f.AdvisoryName(in); ok != want || (ok && got != in) {
			t.Errorf("AdvisoryName(%q) = %q, %v", in, got, ok)
		}
	}
	for in, want := range map[string]string{
		"1.15.4": "1.15.4", "1.4.0-rc.0": "1.4.0-rc.0", "3.0": "3.0.0", "5": "5.0.0", "": "", "latest": "", "1.0-rc.1": "", "1.0.0.0": "", "v1.0.0": "",
	} {
		if got, ok := f.AdvisoryVersion(in); got != want || ok != (want != "") {
			t.Errorf("AdvisoryVersion(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if c, err := f.CompareVersions("1.4.0-rc.0", "1.4.0"); err != nil || c != -1 {
		t.Errorf("CompareVersions(1.4.0-rc.0, 1.4.0) = %d, %v", c, err)
	}
	if _, err := f.CompareVersions("1.4", "1.4.0"); err == nil {
		t.Error("CompareVersions takes 1.4")
	}

	for id, entries := range map[string]int{eefPlug: 1, ghsaPlug: 5} {
		rec := osvRecord(t, id)
		if len(rec.Advisory.Affected) != entries || rec.Unevaluable != 0 {
			t.Fatalf("%s: %d entries, %d unevaluable; want %d and none", id, len(rec.Advisory.Affected), rec.Unevaluable, entries)
		}
		for _, a := range rec.Advisory.Affected {
			e := match.Prepare(f, a)
			for _, v := range a.Versions {
				if !e.Affects(v).Affected {
					t.Errorf("%s: the listed version %s is not affected", id, v)
				}
			}
			for _, v := range a.Fixed {
				if e.Affects(v).Affected {
					t.Errorf("%s: the fixed version %s is affected", id, v)
				}
			}
		}
	}
	old := match.Prepare(f, advisory.Affected{Name: "puppetlabs-rabbitmq", Ranges: []advisory.Range{{Type: advisory.RangeSemver, Events: []advisory.Event{
		{Kind: advisory.EventIntroduced, Version: "3.0"}, {Kind: advisory.EventFixed, Version: "5.0"},
	}}}})
	if !old.Affects("4.1.0").Affected || old.Affects("5.0.0").Affected || old.Affects("4.1.0").Unevaluable != 0 {
		t.Error("a range of 3.0 to 5.0 is not read as 3.0.0 to 5.0.0")
	}
}

// plugHost is a host over the twin and the data, with four releases of plug and one of acme_tiny.
func plugHost(t *testing.T, d *fakeData) *formattest.Host {
	t.Helper()
	o := hostOptions()
	o.Vulnerabilities = d
	h := formattest.NewHost(New(), o)
	for _, v := range []string{"1.4.0-rc.0", "1.15.3", "1.15.4", "1.19.2"} {
		if err := seedRelease("plug", v)(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := seedRelease("acme_tiny", "0.1.0")(h); err != nil {
		t.Fatal(err)
	}
	return h
}

// registryOf reads plug's Package and its entry of Versions, verified with the repository's key.
func registryOf(t *testing.T, h *formattest.Host) (*registry.Package, registry.VersionsPackage) {
	t.Helper()
	payload := func(p string) []byte {
		r, err := get(h, p)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%s: %v %d %s", p, err, r.Code, r.Body)
		}
		b, err := registry.OpenRSA(r.Body.Bytes(), &testKey().PublicKey, registry.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pkg, err := registry.DecodePackage(payload("packages/plug"), registry.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	vs, err := registry.DecodeVersions(payload("versions"), registry.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(vs.Packages, func(p registry.VersionsPackage) bool { return p.Name == "plug" })
	if i < 0 || len(vs.Packages) != 2 {
		t.Fatalf("versions: %+v", vs.Packages)
	}
	return pkg, vs.Packages[i]
}

// TestR_HEX_024_APackageNamesTheAdvisoriesOfItsReleases: packages/plug carries the EEF's record and GitHub's of one vulnerability as one
// advisory with the fields Mix reads, and each release either of them affects its index, 1.4.0-rc.0 by the EEF's alone; a withdrawn record
// and one of a release the repository does not serve are left out, and versions names the affected releases. A name internal for the
// repository, data that is not complete and an installation that does not answer from its own data give none, in either resource. Five
// tarballs of 5 KB, about 0.05 s.
func TestR_HEX_024_APackageNamesTheAdvisoriesOfItsReleases(t *testing.T) {
	eef, ghsa := osvRecord(t, eefPlug).Advisory, osvRecord(t, ghsaPlug).Advisory
	withdrawn := ghsa
	withdrawn.ID, withdrawn.CanonicalID, withdrawn.Withdrawn = "GHSA-aaaa-aaaa-0901", "GHSA-aaaa-aaaa-0901", time.Unix(1, 0)
	unseen := advisory.Advisory{
		ID: "GHSA-aaaa-aaaa-0902", CanonicalID: "GHSA-aaaa-aaaa-0902", Affected: []advisory.Affected{{Name: "plug", Versions: []string{"1.0.0"}}},
	}
	records := map[string][]advisory.Advisory{"plug": {unseen, eef, withdrawn, ghsa}}

	pkg, listed := registryOf(t, plugHost(t, &fakeData{byDefault: true, complete: true, records: records}))
	if len(pkg.Advisories) != 1 {
		t.Fatalf("%d advisories, want 1: %+v", len(pkg.Advisories), pkg.Advisories)
	}
	a := pkg.Advisories[0]
	if a.ID != ghsaPlug || a.Summary != ghsa.Summary || a.HTMLURL != "https://github.com/advisories/"+ghsaPlug ||
		a.APIURL != "https://api.osv.dev/v1/vulns/"+ghsaPlug || !slices.Equal(a.Aliases, []string{"CVE-2026-8468", eefPlug}) {
		t.Errorf("the advisory %+v", a)
	}
	if a.Severity == nil || *a.Severity != registry.SeverityHigh || a.CVSSScore == nil || *a.CVSSScore != 8.2 {
		t.Errorf("severity %v, score %v; want high and 8.2, as hex.pm's own registry has them", a.Severity, a.CVSSScore)
	}
	var affected []string
	for _, r := range pkg.Releases {
		if slices.Equal(r.AdvisoryIndexes, []uint32{0}) {
			affected = append(affected, r.Version)
		} else if len(r.AdvisoryIndexes) != 0 {
			t.Errorf("%s has the indexes %v", r.Version, r.AdvisoryIndexes)
		}
	}
	if !slices.Equal(affected, []string{"1.4.0-rc.0", "1.15.3"}) || !slices.Equal(listed.WithAdvisories, []int32{0, 1}) {
		t.Errorf("affected %v, with_advisories %v; want 1.4.0-rc.0 and 1.15.3, the first two", affected, listed.WithAdvisories)
	}

	for name, d := range map[string]*fakeData{
		"an internal name":      {byDefault: true, complete: true, records: records, internal: map[string]bool{"plug": true}},
		"data not complete":     {byDefault: true, records: records},
		"no data of Quader's":   {complete: true, records: records},
		"no record of the name": {byDefault: true, complete: true},
	} {
		pkg, listed := registryOf(t, plugHost(t, d))
		if len(pkg.Advisories) != 0 || len(listed.WithAdvisories) != 0 || slices.ContainsFunc(pkg.Releases, func(r registry.Release) bool { return len(r.AdvisoryIndexes) != 0 }) {
			t.Errorf("%s: advisories %+v, with_advisories %v; want none", name, pkg.Advisories, listed.WithAdvisories)
		}
	}
}

// TestR_HEX_024_AClaimedNameAnswersForTheUpstreamsCopies: of a name internal for the repository, the release copied from an upstream alone
// has the advisory's index and is in with_advisories, beside a release of the repository's own that the advisory affects too; an advisory
// that affects no copy is left out. The copies are read once a message, and only for a claimed name with an advisory. Two hosts of five
// tarballs of 5 KB, about 0.03 s.
func TestR_HEX_024_AClaimedNameAnswersForTheUpstreamsCopies(t *testing.T) {
	records := map[string][]advisory.Advisory{"plug": {osvRecord(t, eefPlug).Advisory, osvRecord(t, ghsaPlug).Advisory}}
	d := &fakeData{
		byDefault: true, complete: true, records: records, internal: map[string]bool{"plug": true, "acme_tiny": true},
		copies: map[string][]string{"plug": {"1.15.3", "1.19.2"}},
	}
	pkg, listed := registryOf(t, plugHost(t, d))
	if len(pkg.Advisories) != 1 {
		t.Fatalf("%d advisories, want 1: %+v", len(pkg.Advisories), pkg.Advisories)
	}
	for _, r := range pkg.Releases {
		if want := r.Version == "1.15.3"; (len(r.AdvisoryIndexes) != 0) != want {
			t.Errorf("%s has the indexes %v, want one: %v", r.Version, r.AdvisoryIndexes, want)
		}
	}
	if !slices.Equal(listed.WithAdvisories, []int32{1}) {
		t.Errorf("with_advisories %v, want 1.15.3 alone, the second", listed.WithAdvisories)
	}
	if len(d.copiesAsked) != 2 || !slices.Equal(d.copiesAsked[0], []string{"plug"}) || !slices.Equal(d.copiesAsked[1], []string{"plug"}) {
		t.Errorf("the copies were read for %v, want plug once for each of the two messages", d.copiesAsked)
	}

	d.copies = map[string][]string{"plug": {"1.19.2"}}
	if pkg, listed := registryOf(t, plugHost(t, d)); len(pkg.Advisories) != 0 || len(listed.WithAdvisories) != 0 {
		t.Errorf("no copy is affected: %+v, %v", pkg.Advisories, listed.WithAdvisories)
	}
}

// TestR_HEX_024_AnAdvisoryWithoutASummaryOrAScoreStillReads: Hex's schema requires an advisory's summary, so a record without one is
// named by its identifier, a malicious one by what it is; a level or a score the record does not have is left out, and an identifier
// outside GitHub's database is linked at osv.dev. In process, microseconds.
func TestR_HEX_024_AnAdvisoryWithoutASummaryOrAScoreStillReads(t *testing.T) {
	a := renderAdvisory("plug", advisoryGroup{{ID: "EEF-CVE-2026-9003", CanonicalID: "CVE-2026-9003", Severity: advisory.SeverityUnknown}})
	if a.Summary != "EEF-CVE-2026-9003" || a.HTMLURL != "https://osv.dev/vulnerability/EEF-CVE-2026-9003" || a.Severity != nil || a.CVSSScore != nil ||
		!slices.Equal(a.Aliases, []string{"CVE-2026-9003"}) {
		t.Errorf("%+v", a)
	}
	if m := renderAdvisory("plug", advisoryGroup{{ID: "MAL-2026-9003", CanonicalID: "MAL-2026-9003", Kind: advisory.KindMalicious}}); m.Summary != "Malicious code in plug" {
		t.Errorf("a malicious record's summary %q", m.Summary)
	}
}
