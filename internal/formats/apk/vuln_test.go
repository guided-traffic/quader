package apk

import (
	"os"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// alpineRecord reads testdata/osv/ALPINE-CVE-2026-143862.json as the sync decodes it with the format's adapter. The record is the one OSV
// published at https://osv-vulnerabilities.storage.googleapis.com/Alpine/ALPINE-CVE-2026-143862.json (fetched 2026-12-18, Alpine SecDB
// via osv.dev, CC-BY-SA 4.0), trimmed to the first sentence of its details and without its empty ecosystem_specific members: its three
// entries of proftpd in v3.23, v3.24 and v3.25, fixed in 1.3.9g-r0.
func alpineRecord(t *testing.T) *osv.Record {
	t.Helper()
	data, err := os.ReadFile("testdata/osv/ALPINE-CVE-2026-143862.json")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := osv.Decode(data, advisorykey.Ecosystem, &Format{})
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

// affectedIn is whether the record affects the package of the version in the directory, under the key the evaluation gives it.
func affectedIn(rec *osv.Record, dir, name, origin, v string) bool {
	key, ok := advisorykey.KeyOf("", dir, name, origin)
	if !ok {
		return false
	}
	for _, e := range rec.Advisory.Affected {
		if e.Name == key && match.Affects(&Format{}, e, v).Affected {
			return true
		}
	}
	return false
}

// TestR_APK_023_ARealAlpineRecordMatchesItsBranchBelowTheFixedVersion is R-APK-023's unit criterion: the record ALPINE-CVE-2026-143862
// matches proftpd 1.3.9f-r0 in v3.25/main/x86_64/ and not 1.3.9g-r0, nor any version in edge/main/x86_64/; a subpackage is matched by
// its origin.
func TestR_APK_023_ARealAlpineRecordMatchesItsBranchBelowTheFixedVersion(t *testing.T) {
	rec := alpineRecord(t)
	var names []string
	for _, e := range rec.Advisory.Affected {
		names = append(names, e.Name)
	}
	if len(names) != 3 || names[0] != "v3.23/proftpd" || names[2] != "v3.25/proftpd" || rec.Unevaluable != 0 {
		t.Fatalf("entries %v, unevaluable %d", names, rec.Unevaluable)
	}
	if got := rec.Advisory.Affected[2].Fixed; len(got) != 1 || got[0] != "1.3.9g-r0" {
		t.Errorf("fixed = %v", got)
	}
	for _, c := range []struct {
		dir, name, origin, version string
		want                       bool
	}{
		{"v3.25/main/x86_64", "proftpd", "proftpd", "1.3.9f-r0", true},
		{"v3.25/main/x86_64", "proftpd-mod_sql", "proftpd", "1.3.9f-r0", true},
		{"v3.25/main/x86_64", "proftpd", "proftpd", "1.3.9g-r0", false},
		{"v3.25/main/x86_64", "proftpd", "proftpd", "1.3.10_rc6-r0", false},
		{"v3.22/main/x86_64", "proftpd", "proftpd", "1.3.9f-r0", false},
		{"edge/main/x86_64", "proftpd", "proftpd", "1.3.9f-r0", false},
		{"edge/main/x86_64", "proftpd", "proftpd", "1.3.8-r0", false},
	} {
		if got := affectedIn(rec, c.dir, c.name, c.origin, c.version); got != c.want {
			t.Errorf("%s %s %s: affected = %v, want %v", c.dir, c.name, c.version, got, c.want)
		}
	}
}

// TestR_APK_023_TheAdapter (R-VULN-009, Q-APK-11): an entry of a branch is keyed by it, the plain ecosystem, "edge" and a name outside the
// grammar are refused; a remote of OpenWrt is in no ecosystem, every other repository in Alpine.
func TestR_APK_023_TheAdapter(t *testing.T) {
	f := &Format{}
	if f.Ecosystem() != "Alpine" || len(f.Ecosystems()) != 1 || f.Ecosystems()[0] != "Alpine" {
		t.Fatalf("ecosystems %q %v", f.Ecosystem(), f.Ecosystems())
	}
	if k, ok := f.AdvisoryQualifiedName("v3.25", "proftpd"); !ok || k != "v3.25/proftpd" {
		t.Errorf("AdvisoryQualifiedName = %q, %v", k, ok)
	}
	for _, c := range [][2]string{{"edge", "proftpd"}, {"v3.25", "-bad"}, {"v3.25", ""}} {
		if _, ok := f.AdvisoryQualifiedName(c[0], c[1]); ok {
			t.Errorf("AdvisoryQualifiedName(%q, %q) took it", c[0], c[1])
		}
	}
	if _, ok := f.AdvisoryName("proftpd"); ok {
		t.Error("an entry of the plain ecosystem names no branch and is taken")
	}
	if _, ok := f.AdvisoryVersion("1.0 beta"); ok {
		t.Error("a version outside the grammar is taken")
	}
	if _, err := f.CompareVersions("1.0", "x"); err == nil {
		t.Error("a version outside the grammar is ordered")
	}
	for _, c := range []struct {
		class formats.Class
		url   string
		want  string
	}{
		{formats.Local, "", "Alpine"},
		{formats.Remote, "https://cdn.alpinelinux.org/", "Alpine"},
		{formats.Remote, "https://downloads.openwrt.org/", ""},
	} {
		if got, named := f.RepositoryEcosystem(c.class, c.url, []byte(`{"rpm":{"distribution":"rocky"}}`)); got != c.want || named {
			t.Errorf("RepositoryEcosystem(%s, %q) = %q, want %q", c.class, c.url, got, c.want)
		}
	}
}

// TestR_VULN_009_ApkRangesAreEvaluatedInApksOrder is R-VULN-009's table of events in apk versions: the five shapes of the criterion against
// 30 versions, suffixes before the release (_rc) and after it (_p), letters and revisions included, written from the OSV schema's algorithm
// and apk's order (R-APK-005).
func TestR_VULN_009_ApkRangesAreEvaluatedInApksOrder(t *testing.T) {
	ev := func(kind advisory.EventKind, v string) advisory.Event { return advisory.Event{Kind: kind, Version: v} }
	rng := func(events ...advisory.Event) advisory.Range {
		return advisory.Range{Type: advisory.RangeEcosystem, Events: events}
	}
	in, fix, last, lim := advisory.EventIntroduced, advisory.EventFixed, advisory.EventLastAffected, advisory.EventLimit
	entries := map[string]advisory.Affected{
		"fixed":   {Ranges: []advisory.Range{rng(ev(in, "1.0.0"), ev(fix, "1.2.0"))}},
		"last":    {Ranges: []advisory.Range{rng(ev(in, "0"), ev(last, "2.0.0"))}},
		"limit":   {Ranges: []advisory.Range{rng(ev(in, "1.0.0"), ev(lim, "3.0.0"))}},
		"two":     {Ranges: []advisory.Range{rng(ev(in, "1.0.0"), ev(fix, "1.1.0")), rng(ev(in, "2.0.0"), ev(fix, "2.1.0-r1"))}},
		"listing": {Versions: []string{"1.1.0-r2", "2.0.0_p1"}},
	}
	// The expected result of each version for the entries in the order fixed, last, limit, two, listing.
	table := []struct {
		v    string
		want [5]bool
	}{
		{"0.9", [5]bool{false, true, false, false, false}},
		{"0.9.9_rc1", [5]bool{false, true, false, false, false}},
		{"1.0.0_rc1", [5]bool{false, true, false, false, false}},
		{"1.0.0", [5]bool{true, true, true, true, false}},
		{"1.0.0-r0", [5]bool{true, true, true, true, false}},
		{"1.0.0-r5", [5]bool{true, true, true, true, false}},
		{"1.0.0_p1", [5]bool{true, true, true, true, false}},
		{"1.0.0a", [5]bool{true, true, true, true, false}},
		{"1.0.1", [5]bool{true, true, true, true, false}},
		{"1.1.0_rc1", [5]bool{true, true, true, true, false}},
		{"1.1.0", [5]bool{true, true, true, false, false}},
		{"1.1.0-r2", [5]bool{true, true, true, false, true}},
		{"1.1.9", [5]bool{true, true, true, false, false}},
		{"1.2.0_alpha1", [5]bool{true, true, true, false, false}},
		{"1.2.0_beta2", [5]bool{true, true, true, false, false}},
		{"1.2.0_rc1", [5]bool{true, true, true, false, false}},
		{"1.2.0", [5]bool{false, true, true, false, false}},
		{"1.2.0-r1", [5]bool{false, true, true, false, false}},
		{"1.10.0", [5]bool{false, true, true, false, false}},
		{"2.0.0_rc1", [5]bool{false, true, true, false, false}},
		{"2.0.0", [5]bool{false, true, true, true, false}},
		{"2.0.0-r0", [5]bool{false, false, true, true, false}},
		{"2.0.0_p1", [5]bool{false, false, true, true, true}},
		{"2.1.0", [5]bool{false, false, true, true, false}},
		{"2.1.0-r0", [5]bool{false, false, true, true, false}},
		{"2.1.0-r1", [5]bool{false, false, true, false, false}},
		{"2.9.9", [5]bool{false, false, true, false, false}},
		{"3.0.0_rc1", [5]bool{false, false, true, false, false}},
		{"3.0.0", [5]bool{false, false, false, false, false}},
		{"10.0", [5]bool{false, false, false, false, false}},
	}
	order := []string{"fixed", "last", "limit", "two", "listing"}
	f := &Format{}
	for _, c := range table {
		for i, name := range order {
			res := match.Affects(f, entries[name], c.v)
			if res.Affected != c.want[i] || res.Unevaluable != 0 {
				t.Errorf("%s against %s: %+v, want affected %v", c.v, name, res, c.want[i])
			}
		}
	}
	if res := match.Affects(f, advisory.Affected{Ranges: []advisory.Range{rng(ev(in, "0"), ev(fix, "not-a-version"))}}, "1.0"); res.Affected ||
		res.Unevaluable != 1 {
		t.Errorf("a range with an event outside the grammar: %+v, want unevaluable", res)
	}
}
