package deb

import (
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
