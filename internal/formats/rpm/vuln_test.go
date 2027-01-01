package rpm

import (
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// decodeFixture reads a record of testdata/osv as the sync decodes it with the format's adapter. The fixtures are records OSV published,
// fetched on 2026-12-18 from https://api.osv.dev/v1/query (RLSA-2026:100662 of `Rocky Linux:9`, ALSA-2026:A009 of `AlmaLinux:9`) and
// trimmed to the fields the tests read: identifiers, dates, the licence, one reference and the entries of kernel and kernel-core. The two
// of `openSUSE` (openSUSE-SU-2026:10001-1, whole, and SUSE-SU-2024:1079-2, one entry of another product and the references cut) are of
// OSV's archive of 2026-12-25; SUSE publishes them, under CC-BY 4.0.
func decodeFixture(t *testing.T, file, ecosystem string) *osv.Record {
	t.Helper()
	data, err := os.ReadFile("testdata/osv/" + file)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := osv.Decode(data, ecosystem, &Format{})
	if err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
	return rec
}

// affects is whether the record's entry of the key affects the stored <EVR>, under the key the evaluation gives the stored package.
func affects(t *testing.T, rec *osv.Record, name, evr string) bool {
	t.Helper()
	key, ok := advisorykey.KeyOf(name, evr)
	if !ok {
		return false
	}
	for _, e := range rec.Advisory.Affected {
		if e.Name == key && match.Affects(&Format{}, e, evr).Affected {
			return true
		}
	}
	return false
}

// TestR_RPM_027_ARockyAdvisoryMatchesAPackageOfItsReleaseBelowTheFixedVersion is R-RPM-027's unit criterion: an advisory of
// `Rocky Linux:9` for kernel-core matches the stored kernel-core 0:5.14.0-503.el9 below its fixed version, and neither its fixed version
// nor kernel-core 0:6.12.0-55.el10 of another release.
func TestR_RPM_027_ARockyAdvisoryMatchesAPackageOfItsReleaseBelowTheFixedVersion(t *testing.T) {
	rec := decodeFixture(t, "RLSA-2026_100662.json", advisorykey.RockyLinux)
	if len(rec.Advisory.Affected) != 1 || rec.Advisory.Affected[0].Name != "9/kernel-core" || rec.Unevaluable != 0 {
		t.Fatalf("entries %+v, unevaluable %d", rec.Advisory.Affected, rec.Unevaluable)
	}
	// Rocky Linux writes the epoch; the stored form leaves an epoch of 0 out.
	if got := rec.Advisory.Affected[0].Fixed; len(got) != 1 || got[0] != "5.14.0-741.24.1.el9_9" {
		t.Errorf("fixed = %v", got)
	}
	for _, c := range []struct {
		evr  string
		want bool
	}{
		{"5.14.0-503.el9", true},
		{"0:5.14.0-503.el9", true},
		{"5.14.0-741.24.1.el9_9", false},
		{"6.12.0-55.el10", false},
	} {
		if got := affects(t, rec, "kernel-core", versionOf(c.evr)); got != c.want {
			t.Errorf("kernel-core %s affected = %v, want %v", c.evr, got, c.want)
		}
	}
}

// versionOf is the stored form of an <EVR>.
func versionOf(evr string) string { v, _ := versionCanon{}.Canonical(evr); return v }

// TestR_RPM_027_AnAlmaLinuxAdvisoryWithoutEpochMeetsTheStoredVersion: AlmaLinux writes no epoch of 0; its entries of a release are keyed alike.
func TestR_RPM_027_AnAlmaLinuxAdvisoryWithoutEpochMeetsTheStoredVersion(t *testing.T) {
	rec := decodeFixture(t, "ALSA-2026_A009.json", advisorykey.AlmaLinux)
	if !affects(t, rec, "kernel-core", "5.14.0-503.el9") || affects(t, rec, "kernel-core", "5.14.0-611.54.6.el9_7") ||
		!affects(t, rec, "kernel", "5.14.0-611.54.5.el9_7") {
		t.Errorf("AlmaLinux's entries of release 9: %+v", rec.Advisory.Affected)
	}
}

// TestR_RPM_027_ARockyRecordWithACutEpochMatches (Q-RPM-100050): OSV's records of Rocky Linux name an epoch of two digits by its last
// digit (RLSA-2026:93925 says 2 of bind's 32). That spelling and the whole epoch give one answer, and only for Rocky Linux. Unit,
// microseconds, two records of 300 bytes.
func TestR_RPM_027_ARockyRecordWithACutEpochMatches(t *testing.T) {
	rocky := (&Format{}).AdapterOf(advisorykey.RockyLinux)
	for _, fixed := range []string{"2:9.11.36-18.el8_10", "32:9.11.36-18.el8_10"} {
		rec, err := osv.Decode([]byte(`{"id":"RLSA-2026:93925","modified":"2026-11-13T12:00:00Z","affected":[{"package":{"ecosystem":"Rocky Linux:8",
			"name":"bind"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"`+fixed+`"}]}]}]}`), advisorykey.RockyLinux, &Format{})
		if err != nil {
			t.Fatal(err)
		}
		for evr, want := range map[string]bool{"32:9.11.36-16.el8_10.16": true, "32:9.11.36-18.el8_10": false, "32:9.11.36-19.el8_10": false} {
			key, ok := advisorykey.KeyOf("bind", evr)
			got := false
			for _, e := range rec.Advisory.Affected {
				got = got || e.Name == key && match.Affects(rocky, e, versionOf(evr)).Affected
			}
			if !ok || got != want {
				t.Errorf("bind %s, fixed in %s: affected = %v (%v), want %v", evr, fixed, got, ok, want)
			}
		}
	}
	if c, err := rocky.CompareVersions("2:9.11.36-18.el8_10", "32:9.11.36-16.el8_10.16"); err != nil || c <= 0 {
		t.Errorf("Rocky Linux: 2: against 32: = %d, %v; want the later release above, whichever side is cut", c, err)
	}
	if _, err := rocky.CompareVersions("10:1-1.el8", ""); err == nil {
		t.Error("Rocky Linux: no version has an order")
	}
	// AlmaLinux's records name the whole epoch: 32: is above 2:.
	if c, err := (&Format{}).AdapterOf(advisorykey.AlmaLinux).CompareVersions("32:9.11.36-16.el8_10.16", "2:9.11.36-18.el8_10"); err != nil || c <= 0 {
		t.Errorf("AlmaLinux: 32: against 2: = %d, %v; want above", c, err)
	}
	if got := rocky.(match.FixedShower).FixedFor("32:9.11.36-16.el8_10.16", "2:9.11.36-18.el8_10"); got != "32:9.11.36-18.el8_10" {
		t.Errorf("shown fixed version = %q", got)
	}
}

// TestR_RPM_027_AnAlmaLinuxModuleBuildIsMatched: AlmaLinux writes a module build as .module_el8 (ALSA-2026:100747, nginx:1.24). An older
// build of the name is affected, the fixed build is not; a build of another stream below it is, which is the gap H-5284. Unit,
// microseconds, one record of 300 bytes.
func TestR_RPM_027_AnAlmaLinuxModuleBuildIsMatched(t *testing.T) {
	rec, err := osv.Decode([]byte(`{"id":"ALSA-2026:100747","modified":"2026-12-01T12:00:00Z","affected":[{"package":{"ecosystem":"AlmaLinux:8",
		"name":"nginx"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},
		{"fixed":"1:1.24.0-3.module_el8.10.0+4384+8a1ec6ac.9.alma.2"}]}]}]}`), advisorykey.AlmaLinux, &Format{})
	if err != nil {
		t.Fatal(err)
	}
	for evr, want := range map[string]bool{
		"1:1.24.0-3.module_el8.10.0+4182+ca797750.1.alma.1": true,  // an older build of the stream
		"1:1.24.0-3.module_el8.10.0+4384+8a1ec6ac.9.alma.2": false, // the fix
		"1:1.20.1-1.module_el8.10.0+4178+777e1f0f.1.alma.2": true,  // nginx:1.20, another stream
	} {
		if got := affects(t, rec, "nginx", evr); got != want {
			t.Errorf("nginx %s: affected = %v, want %v", evr, got, want)
		}
	}
	for ecosystem, want := range map[string]bool{advisorykey.RockyLinux: true, advisorykey.AlmaLinux: true, advisorykey.OpenSUSE: false} {
		if x, ok := (&Format{}).AdapterOf(ecosystem).(match.ExactFix); ok != want || ok && !x.FixIsABuild() {
			t.Errorf("%s: a fixed version names one build: %v, want %v", ecosystem, ok, want)
		}
	}
}

// TestR_RPM_027_AnAlmaLinuxBugFixRecordWithoutACVEAffectsNothing (Q-RPM-100120): AlmaLinux's database holds its bug-fix (ALBA) and
// enhancement (ALEA) errata too. One that names no CVE states no vulnerability and keeps no entry; one that names a CVE, and every ALSA, is
// an advisory. Read whole and as a stream. Unit, microseconds, records of 300 bytes.
func TestR_RPM_027_AnAlmaLinuxBugFixRecordWithoutACVEAffectsNothing(t *testing.T) {
	for _, c := range []struct {
		id, named string
		entries   int
	}{
		{"ALBA-2021:4408", ``, 0},
		{"ALEA-2021:4408", ``, 0},
		{"ALBA-2021:4408", `"upstream":["CVE-2021-36084"],`, 1},
		{"ALEA-2021:4408", `"upstream":["CVE-2021-36084"],`, 1},
		{"ALBA-2021:4408", `"aliases":["CVE-2021-36084"],`, 1},
		{"ALBA-2021:4408", `"related":["CVE-2021-36084"],`, 1},
		{"ALEA-2021:4408", `"related":["CVE-2021-36084"],`, 1},
		{"ALBA-2021:4408", `"related":["ALSA-2021:4409"],`, 0},
		{"ALBA-2021:4408", `"related":[7],`, 0}, // a member of another kind refuses no record
		{"ALBA-2021:4408", `"related":{"a":1},`, 0},
		{"ALSA-2021:4408", ``, 1},
	} {
		record := `{"id":"` + c.id + `","modified":"2026-12-01T12:00:00Z","summary":"libsepol bug fix and enhancement update",` + c.named +
			`"affected":[{"package":{"ecosystem":"AlmaLinux:8","name":"libsepol"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},
			{"fixed":"2.9-3.el8"}]}]}]}`
		whole, err := osv.Decode([]byte(record), advisorykey.AlmaLinux, &Format{})
		if err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
		stream, err := osv.DecodeStream(strings.NewReader(record), advisorykey.AlmaLinux, &Format{}, 1<<20)
		if err != nil {
			t.Fatalf("%s as a stream: %v", c.id, err)
		}
		for _, rec := range []*osv.Record{whole, stream} {
			if got := len(rec.Advisory.Affected); got != c.entries || rec.Unevaluable != 0 {
				t.Errorf("%s %s: %d entries, %d unevaluable; want %d, 0", c.id, c.named, got, rec.Unevaluable, c.entries)
			}
			if rec.Advisory.ID != c.id || rec.Advisory.Summary == "" {
				t.Errorf("%s: the record itself is not kept: %+v", c.id, rec.Advisory)
			}
		}
	}
	// openSUSE's recommended updates stay advisories: SUSE publishes of that class what fixes a vulnerability.
	if (&Format{}).IsNotice(advisorykey.OpenSUSE, "openSUSE-RU-2026:20010-1", false) || (&Format{}).IsNotice(advisorykey.RockyLinux, "ALBA-2021:4408", false) {
		t.Error("a record outside AlmaLinux's two classes is a notice")
	}
}

// TestR_RPM_027_ARepositoryIsMatchedInTheEcosystemItsSettingsOrItsUpstreamName (Q-RPM-85340): the distribution of the settings decides in a
// local and a remote repository, then a remote's host; a repository neither names is in none, and a virtual one has no setting. An entry of
// the plain ecosystem and one of a qualifier that is no release are refused.
func TestR_RPM_027_ARepositoryIsMatchedInTheEcosystemItsSettingsOrItsUpstreamName(t *testing.T) {
	f := &Format{}
	const mirror = "https://mirror.example/rocky/"
	for _, c := range []struct {
		class        formats.Class
		url, setting string
		want         string
		named        bool
	}{
		{formats.Remote, "https://dl.rockylinux.org/pub/rocky/", "", advisorykey.RockyLinux, false},
		{formats.Remote, "https://DL.RockyLinux.org/vault/rocky/", "", advisorykey.RockyLinux, false},
		{formats.Remote, "https://repo.almalinux.org/almalinux/", "", advisorykey.AlmaLinux, false},
		{formats.Remote, "https://downloadcontentcdn.opensuse.org/", "", advisorykey.OpenSUSE, false},
		{formats.Remote, "https://download.opensuse.org/update/leap/15.6/oss/", "", advisorykey.OpenSUSE, false},
		{formats.Remote, "https://dl.fedoraproject.org/pub/epel/", "", "", false},
		{formats.Remote, mirror, "", "", false},
		{formats.Remote, mirror, "rocky", advisorykey.RockyLinux, true},
		{formats.Remote, "https://repo.almalinux.org/almalinux/", "rocky", advisorykey.RockyLinux, true},
		{formats.Remote, "https://repo.almalinux.org/almalinux/", "alma", advisorykey.AlmaLinux, true},
		{formats.Remote, "https://repo.almalinux.org/almalinux/", "debian", advisorykey.AlmaLinux, false},
		{formats.Local, "", "", "", false},
		{formats.Local, "", "rocky", advisorykey.RockyLinux, true},
		{formats.Local, "", "alma", advisorykey.AlmaLinux, true},
		{formats.Local, "", "opensuse", advisorykey.OpenSUSE, true},
		{formats.Virtual, "", "rocky", "", false},
	} {
		doc := `{"rpm":{"distribution":null}}`
		if c.setting != "" {
			doc = `{"rpm":{"distribution":"` + c.setting + `"}}`
		}
		if got, named := f.RepositoryEcosystem(c.class, c.url, []byte(doc)); got != c.want || named != c.named {
			t.Errorf("RepositoryEcosystem(%s, %s, %s) = %q, %v, want %q, %v", c.class, c.url, doc, got, named, c.want, c.named)
		}
	}
	if eco := f.Ecosystems(); len(eco) != 3 || eco[0] != f.Ecosystem() || eco[1] != advisorykey.AlmaLinux || eco[2] != advisorykey.OpenSUSE {
		t.Errorf("Ecosystems = %v", eco)
	}
	if _, ok := f.AdvisoryName("kernel-core"); ok {
		t.Error("an entry of the plain ecosystem names no release and is refused")
	}
	for _, q := range []string{"", "9.4", "el9", "0", "Leap", "Leap 15", "Leap 15.6 NonFree", "tumbleweed"} {
		if got, ok := f.AdvisoryQualifiedName(q, "kernel-core"); ok {
			t.Errorf("AdvisoryQualifiedName(%q) = %q, want refused", q, got)
		}
	}
	if got, ok := f.AdvisoryQualifiedName("10", "openssl-libs"); !ok || got != "10/openssl-libs" {
		t.Errorf("AdvisoryQualifiedName(10) = %q, %v", got, ok)
	}
	if c, err := f.CompareVersions("1:1.0-1.el9", "2.0-1.el9"); err != nil || c != 1 {
		t.Errorf("an epoch orders first: %d, %v", c, err)
	}
}

// TestR_RPM_027_TheFormShowsTheDistributionAHostNames: the settings schema lists for the field the distribution of every host that names one
// (x-quader-host-defaults), the presets' among them, and no other, so the form shows what the matching goes by.
func TestR_RPM_027_TheFormShowsTheDistributionAHostNames(t *testing.T) {
	d := (&Format{}).Descriptor()
	var schema struct {
		Properties map[string]struct {
			Hosts map[string]string `json:"x-quader-host-defaults"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(d.SettingsSchema, &schema); err != nil {
		t.Fatal(err)
	}
	hosts := schema.Properties["distribution"].Hosts
	for host, distribution := range hosts {
		if eco := advisorykey.EcosystemOfUpstream("https://" + host + "/"); eco == "" || eco != advisorykey.EcosystemOfDistribution(distribution) {
			t.Errorf("the form shows %s for %s, which is matched in %q", distribution, host, eco)
		}
	}
	for _, p := range d.UpstreamPresets {
		u, err := url.Parse(p.URL)
		if err != nil {
			t.Fatal(err)
		}
		if got := advisorykey.EcosystemOfDistribution(hosts[u.Hostname()]); got != advisorykey.EcosystemOfUpstream(p.URL) {
			t.Errorf("the form shows %q for the preset %s, which is matched in %q", got, p.ID, advisorykey.EcosystemOfUpstream(p.URL))
		}
	}
}

// TestR_RPM_027_AnOpenSUSEAdvisoryNamesTheBinariesOfItsUpdate (Q-RPM-13830): a record of openSUSE names source packages and lists the
// update's binary packages under each; every binary is one entry of its release, affected below its own version, however often the record
// lists it, and an entry of another product of SUSE is left out.
func TestR_RPM_027_AnOpenSUSEAdvisoryNamesTheBinariesOfItsUpdate(t *testing.T) {
	const upstream, path = "https://downloadcontentcdn.opensuse.org/", "update/leap/15.6/sle/noarch/p.rpm"
	rec := decodeFixture(t, "SUSE-SU-2024_1079-2.json", advisorykey.OpenSUSE)
	fixed := map[string]string{}
	for _, e := range rec.Advisory.Affected {
		if fixed[e.Name] != "" || len(e.Fixed) != 1 {
			t.Fatalf("entries %+v", rec.Advisory.Affected)
		}
		fixed[e.Name] = e.Fixed[0]
	}
	if want := map[string]string{
		"Leap 15.6/netty": "4.1.108-150200.4.23.1", "Leap 15.6/netty-javadoc": "4.1.108-150200.4.23.1", "Leap 15.6/netty-poms": "4.1.108-150200.4.23.1",
		"Leap 15.6/netty-tcnative": "2.0.65-150200.3.19.1", "Leap 15.6/netty-tcnative-javadoc": "2.0.65-150200.3.19.1",
	}; !maps.Equal(fixed, want) || rec.Unevaluable != 0 {
		t.Fatalf("entries %v, unevaluable %d; want %v", fixed, rec.Unevaluable, want)
	}
	if rec.Own.Level != "unknown" {
		t.Errorf("severity %q of a record that states none", rec.Own.Level)
	}
	for _, c := range []struct {
		name, evr string
		want      bool
	}{
		{"netty-tcnative-javadoc", "2.0.61-150200.3.16.1", true},
		{"netty-tcnative-javadoc", "2.0.65-150200.3.19.1", false},
		{"netty-poms", "2.0.65-150200.3.19.1", true}, // below its own version, not the other source package's
		// The record states no epoch, so a package's is left out: compared with it, every build would be newer than the fixed one.
		{"netty", "1:4.1.107-150200.4.20.1", true},
		{"netty", "1:4.1.108-150200.4.23.1", false},
	} {
		key, version, ok := advisorykey.KeyIn(advisorykey.OpenSUSE, upstream, path, c.name, c.evr)
		got := false
		for _, e := range rec.Advisory.Affected {
			got = got || e.Name == key && match.Affects(&Format{}, e, version).Affected
		}
		if !ok || got != c.want {
			t.Errorf("%s %s affected = %v (%v), want %v", c.name, c.evr, got, ok, c.want)
		}
	}
	if rec := decodeFixture(t, "openSUSE-SU-2026_10001-1.json", advisorykey.OpenSUSE); len(rec.Advisory.Affected) != 4 ||
		rec.Advisory.Affected[0].Name != "Tumbleweed/dirmngr" {
		t.Errorf("a record of Tumbleweed: %+v", rec.Advisory.Affected)
	}
	for _, specific := range []string{"", `{}`, `{"binaries":[]}`, `{"binaries":"x"}`} {
		if list, listed := (&Format{}).AdvisoryBinaries(advisorykey.OpenSUSE, []byte(specific)); !listed || len(list) != 0 {
			t.Errorf("AdvisoryBinaries(%s) = %v, %v", specific, list, listed)
		}
	}
	if _, listed := (&Format{}).AdvisoryBinaries(advisorykey.RockyLinux, []byte(`{"binaries":[{"a":"1-1"}]}`)); listed {
		t.Error("an entry of Rocky Linux names the binary package itself")
	}
}
