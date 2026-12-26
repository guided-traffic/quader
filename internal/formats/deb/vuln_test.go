package deb

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	vmatch "github.com/guided-traffic/quader/internal/vuln/match"
)

// R-VULN-009, Q-DEB-149: an entry of Debian's advisories names a source package in a release by the release's number; the adapter keys
// it by the release's codename, and refuses a release it does not know, a name outside the grammar and the plain ecosystem.
func TestR_VULN_009_DebianAnEntryIsKeyedByItsReleaseAndSourcePackage(t *testing.T) {
	f := &Format{}
	for _, c := range []struct {
		qualifier, name, want string
		ok                    bool
	}{
		{"12", "openssl", "bookworm/openssl", true},
		{"11", "glibc", "bullseye/glibc", true},
		{"99", "openssl", "", false},
		{"12", "Open_SSL", "", false},
		{"12", "", "", false},
	} {
		got, ok := f.AdvisoryQualifiedName(c.qualifier, c.name)
		if got != c.want || ok != c.ok {
			t.Errorf("AdvisoryQualifiedName(%q, %q) = %q, %v; want %q, %v", c.qualifier, c.name, got, ok, c.want, c.ok)
		}
	}
	if _, ok := f.AdvisoryName("openssl"); ok {
		t.Error("an entry of the plain ecosystem names no release and is taken")
	}
	if _, ok := f.AdvisoryVersion("not a version"); ok {
		t.Error("a version outside the grammar is taken")
	}
}

// R-VULN-009, Q-DEB-149: a stored package file, read from its control data, is evaluated against a Debian range by its source version in
// dpkg's order: the epoch first, "~" before everything (a security upload of a stable release), the revision compared as a number.
func TestR_VULN_009_DebianARangeIsEvaluatedOnTheSourceVersionInDpkgOrder(t *testing.T) {
	fixed := func(v string) advisory.Affected {
		return advisory.Affected{Ranges: []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{
			{Kind: advisory.EventIntroduced, Version: "0"}, {Kind: advisory.EventFixed, Version: v},
		}}}}
	}
	lists := func(v string) advisory.Affected { return advisory.Affected{Versions: []string{v}} }
	for _, c := range []struct {
		name, control string
		entry         advisory.Affected
		affected      bool
	}{
		{
			"a binary is judged by its source's version, before the tilde fix",
			"Package: libssl3\nVersion: 3.0.11-1~deb12u2+b1\nSource: openssl (3.0.11-1~deb12u1)\nArchitecture: amd64\n",
			fixed("3.0.11-1~deb12u2"), true,
		},
		{
			"the fixed security upload",
			"Package: libssl3\nVersion: 3.0.11-1~deb12u2\nSource: openssl\nArchitecture: amd64\n",
			fixed("3.0.11-1~deb12u2"), false,
		},
		{
			"the version without the tilde sorts after the tilde fix",
			"Package: openssl\nVersion: 3.0.11-1\nArchitecture: amd64\n",
			fixed("3.0.11-1~deb12u2"), false,
		},
		{
			"a version without an epoch is below an epoch's fix",
			"Package: foo\nVersion: 2.5-1\nArchitecture: all\n",
			fixed("1:2.0-1"), true,
		},
		{
			"the epoch's fix itself",
			"Package: foo\nVersion: 1:2.0-1\nArchitecture: all\n",
			fixed("1:2.0-1"), false,
		},
		{
			"a revision is a number: 10 after 3",
			"Package: bar\nVersion: 1.2-10\nArchitecture: all\n",
			fixed("1.2-3"), false,
		},
		{
			"a revision below the fix",
			"Package: bar\nVersion: 1.2-2\nArchitecture: all\n",
			fixed("1.2-3"), true,
		},
		{
			"a listed version with the epoch 0 written",
			"Package: bar\nVersion: 1.2-2\nArchitecture: all\n",
			lists("0:1.2-2"), true,
		},
		{
			"a listed version of another epoch",
			"Package: bar\nVersion: 1.2-2\nArchitecture: all\n",
			lists("1:1.2-2"), false,
		},
	} {
		p, err := control.NewReader(strings.NewReader(c.control), false).Next()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		keys := advisorykey.Keys(p.Value("Package"), p.Value("Version"), p.Value("Source"), []string{"bookworm-security"})
		if len(keys) != 1 {
			t.Fatalf("%s: keys %v", c.name, keys)
		}
		res := vmatch.Affects(&Format{}, c.entry, keys[0].Version)
		if res.Affected != c.affected || res.Unevaluable != 0 {
			t.Errorf("%s: %s under %s: %+v, want affected %v", c.name, keys[0].Version, keys[0].Name, res, c.affected)
		}
	}
}

// R-VULN-009, Q-DEB-149: the records of OSV's Debian export as osv.dev publishes them (testdata/osv, one record of each release from
// woody to forky, fetched from https://osv-vulnerabilities.storage.googleapis.com/Debian/<id>.json on 2026-12-10, CC-BY 4.0) name their
// releases by the numbers the adapter knows: every entry is keyed, and where the record's purl names the release by its codename the key
// names the same one. Debian 15 (duke) has no record yet; OSV's converter numbers a release by Debian's distro-info-data, which gives duke 15,
// and leaves out sid, which has no number.
func TestR_VULN_009_DebianTheReleasesOfOSVsRecordsAreKeyed(t *testing.T) {
	f := &Format{}
	files, err := filepath.Glob(filepath.Join("testdata", "osv", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the records: %v, %d files", err, len(files))
	}
	distro := regexp.MustCompile(`[?&]distro=([a-z]+)(?:&|$)`)
	var seen []string
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var rec struct {
			Affected []struct {
				Package struct{ Ecosystem, Name, Purl string } `json:"package"`
			} `json:"affected"`
		}
		if err := json.Unmarshal(b, &rec); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for _, a := range rec.Affected {
			base, qualifier, ok := strings.Cut(a.Package.Ecosystem, ":")
			if !ok || base != advisorykey.Ecosystem {
				t.Fatalf("%s: ecosystem %q is no release of Debian", file, a.Package.Ecosystem)
			}
			key, ok := f.AdvisoryQualifiedName(qualifier, a.Package.Name)
			if !ok {
				t.Errorf("%s: %s %s is not keyed", file, a.Package.Ecosystem, a.Package.Name)
				continue
			}
			code, _, _ := advisorykey.SplitKey(key)
			if m := distro.FindStringSubmatch(a.Package.Purl); m != nil && m[1] != code {
				t.Errorf("%s: %s is keyed %q, its purl names %q", file, a.Package.Ecosystem, code, m[1])
			}
			if !slices.Contains(seen, qualifier) {
				seen = append(seen, qualifier)
			}
		}
	}
	want := []string{"3.0", "3.1", "4.0", "5.0", "6.0", "7", "8", "9", "10", "11", "12", "13", "14"}
	slices.Sort(seen)
	slices.Sort(want)
	if !slices.Equal(seen, want) {
		t.Errorf("the records name %v, want every release from 3.0 to 14 once", seen)
	}
	if code, ok := advisorykey.ReleaseOf("15"); !ok || code != "duke" {
		t.Errorf("ReleaseOf(15) = %q, %v; distro-info-data names duke 15", code, ok)
	}
	if _, ok := advisorykey.ReleaseOf("sid"); ok {
		t.Error("sid is keyed; OSV gives it no number")
	}
}
