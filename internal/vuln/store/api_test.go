package store

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// TestR_VULN_020_TheFiltersFoldCaseInGo: the statements compare what the store folded (ha-and-helm.md Q-HA-511). A package name with
// a letter outside ASCII is found by the prefix and the text filter in either case, through package_fold and the pattern; the package
// filter keeps NuGet's rule for an ID, which folds ASCII letters only (R-NUGET-003).
func TestR_VULN_020_TheFiltersFoldCaseInGo(t *testing.T) {
	stored := PackageFold("Ölmann.Json")
	if stored != "ölmann.json" {
		t.Fatalf("PackageFold = %q", stored)
	}
	for _, typed := range []string{"ölmann", "ÖLMANN", "Ölmann"} {
		p := Filter{PackagePrefix: typed[:len(typed)-1], Q: typed}.listParams(Scope{})
		if !strings.HasPrefix(stored, p.PackagePrefix) {
			t.Errorf("prefix %q: %q does not begin %q", typed, p.PackagePrefix, stored)
		}
		if want := "%ölmann%"; p.QLike != want || !strings.Contains(stored, strings.Trim(p.QLike, "%")) {
			t.Errorf("q %q: LIKE pattern %q, want %q, a part of %q", typed, p.QLike, want, stored)
		}
		if want := textfold.Pattern("ölmann"); p.QPattern != want {
			t.Errorf("q %q: pattern %q, want %q, which finds the text in every case", typed, p.QPattern, want)
		}
	}
	p := Filter{Packages: []string{"Newtonsoft.Json", "Ölmann.Json", "ÖLMANN.JSON"}}.listParams(Scope{})
	if want := []string{"newtonsoft.json", "Ölmann.json", "Ölmann.json"}; !slices.Equal(p.NugetPackages, want) {
		t.Errorf("NuGet IDs %q, want %q: ASCII letters only", p.NugetPackages, want)
	}
	if !slices.Equal(p.Packages, []string{"Newtonsoft.Json", "Ölmann.Json", "ÖLMANN.JSON"}) {
		t.Errorf("exact names %q", p.Packages)
	}
	if p := (Filter{}).listParams(Scope{}); p.PackagePrefix != "" || p.QLike != "" || p.QPattern != "" || p.QWalk || p.QEach || len(p.NugetPackages) != 0 {
		t.Errorf("the zero filter filters: %+v", p)
	}
}

// TestR_VULN_020_ATextThatIsOneCVEAlsoSearchesTheUpstreamCVEs: a search text that is one CVE identifier, in any case and with blanks
// around it, is passed to the statement as that identifier in upper case, which it compares with the advisories' upstream CVEs exactly
// (Q-VULN-392); any other text passes nothing there and searches as before. Only the export asks for the upstream CVEs of each row.
func TestR_VULN_020_ATextThatIsOneCVEAlsoSearchesTheUpstreamCVEs(t *testing.T) {
	for typed, want := range map[string]string{
		"CVE-2024-26581": "CVE-2024-26581", " cve-2024-26581 ": "CVE-2024-26581", "Cve-2026-143146": "CVE-2026-143146",
		"CVE-2024": "", "2024-26581": "", "CVE-2024-123": "", "CVE-2024-26581 linux": "", "GHSA-aaaa-bbbb-cccc": "", "": "",
	} {
		p := Filter{Q: typed}.listParams(Scope{})
		if p.QCve != want {
			t.Errorf("q %q: q_cve %q, want %q", typed, p.QCve, want)
		}
		if p.WithUpstream {
			t.Errorf("q %q: a page reads the upstream CVEs", typed)
		}
	}
	if p := (Filter{Upstream: true}).listParams(Scope{}); !p.WithUpstream {
		t.Error("the export's filter does not read the upstream CVEs")
	}
}

// TestR_VULN_020_ASearchTextReadsTheRecordsItMatchesFirst: a text with a trigram (three ASCII letters or digits in a row) is looked up
// in the advisory records before the list (VulnSearchRecords, Q-VULN-395), and up to SearchRecords of them go to the list as their
// distinct identifiers, ecosystems and keys; more, a text without a trigram, and a filter whose records were not read are walked
// testing the record of each finding (q_walk, q_each). The LIKE pattern escapes what LIKE would read as an operator, and the trigram
// pattern leaves out exactly the code points outside ASCII that share a class with an ASCII letter, the ones vuln_trgm_fold (00322)
// writes as k and s.
func TestR_VULN_020_ASearchTextReadsTheRecordsItMatchesFirst(t *testing.T) {
	for text, want := range map[string]bool{
		"": false, "ab": false, "öl": false, "ölm": false, "a-b-c": false, "σοφος": false, "1.0.0": false,
		"abc": true, "ölma": true, "ÖLMA": true, "CVE-2024-1": true, "pkg-4711": true, "pkg": true, "KAFKA": true, "ssh": true,
	} {
		if got := readsRecords(textfold.Fold(text)); got != want {
			t.Errorf("readsRecords(%q) = %v, want %v", text, got, want)
		}
	}
	var shared []rune
	for r := 'a'; r <= 'z'; r++ {
		for m := unicode.SimpleFold(r); m != r; m = unicode.SimpleFold(m) {
			if m > unicode.MaxASCII {
				shared = append(shared, m)
			}
		}
	}
	if want := []rune{'\u212a', '\u017f'}; !slices.Equal(shared, want) {
		t.Errorf("the code points outside ASCII in an ASCII letter's class are %U, want %U: vuln_trgm_fold and trgmPattern name these", shared, want)
	}
	if got, want := trgmPattern(textfold.Pattern("Sk")), `[\u0073\u0053][\u006b\u004b]`; got != want {
		t.Errorf("trigram pattern %q, want %q", got, want)
	}
	if p := (Filter{Q: "ab"}).listParams(Scope{}); !p.QWalk || !p.QEach || len(p.QIds) != 0 || p.QFound == nil || len(p.QFound) != 0 {
		t.Errorf("a text whose records were not read: q_walk %v, q_each %v, q_ids %q, q_found %q", p.QWalk, p.QEach, p.QIds, p.QFound)
	}
	if p := (Filter{Q: "50%_off\\"}).listParams(Scope{}); p.QLike != `%50\%\_off\\%` {
		t.Errorf("LIKE pattern %q", p.QLike)
	}
	got := textRecordsOf([]q.VulnSearchRecordsRow{
		{Ecosystem: "npm", CanonicalID: "GHSA-b"},
		{Ecosystem: "npm", CanonicalID: "GHSA-a"},
		{Ecosystem: "npm", CanonicalID: "GHSA-b"},
		{Ecosystem: "PyPI", CanonicalID: "GHSA-a"},
	})
	if want := []string{"GHSA-a", "GHSA-b"}; got.each || !slices.Equal(got.ids, want) {
		t.Errorf("ids %q (each %v), want %q", got.ids, got.each, want)
	}
	if want := []string{"PyPI", "npm"}; !slices.Equal(got.ecosystems, want) {
		t.Errorf("ecosystems %q, want %q", got.ecosystems, want)
	}
	if want := []string{"PyPI\x1fGHSA-a", "npm\x1fGHSA-a", "npm\x1fGHSA-b"}; !slices.Equal(got.keys, want) {
		t.Errorf("keys %q, want %q", got.keys, want)
	}
	if none := textRecordsOf(nil); none.each || none.ids == nil || len(none.ids) != 0 || none.keys == nil {
		t.Errorf("no record: %+v, want empty arrays and no q_each", none)
	}
	many := make([]q.VulnSearchRecordsRow, SearchRecords+1)
	for i := range many {
		many[i] = q.VulnSearchRecordsRow{Ecosystem: "npm", CanonicalID: "GHSA-" + strconv.Itoa(i)}
	}
	if got := textRecordsOf(many); !got.each || len(got.ids) != 0 {
		t.Errorf("%d records: each %v, %d ids; want q_each and none", len(many), got.each, len(got.ids))
	}
	if got := textRecordsOf(many[:SearchRecords]); got.each || len(got.ids) != SearchRecords {
		t.Errorf("%d records: each %v, %d ids; want them all", SearchRecords, got.each, len(got.ids))
	}
}
