package osv_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// numericAdapter is a format whose versions are dotted integers: enough to tell an evaluable range from one that is not.
type numericAdapter struct{}

func (numericAdapter) Ecosystem() string { return "npm" }

func (numericAdapter) AdvisoryName(n string) (string, bool) {
	return strings.ToLower(n), n != "" && !strings.ContainsAny(n, " \t")
}

func (numericAdapter) AdvisoryVersion(v string) (string, bool) {
	for _, p := range strings.Split(v, ".") {
		if _, err := strconv.Atoi(p); err != nil {
			return v, false
		}
	}
	return v, v != ""
}

func (a numericAdapter) CompareVersions(x, y string) (int, error) {
	xs, ys := strings.Split(x, "."), strings.Split(y, ".")
	for i := range max(len(xs), len(ys)) {
		xi, yi := 0, 0
		var err error
		if i < len(xs) {
			if xi, err = strconv.Atoi(xs[i]); err != nil {
				return 0, err
			}
		}
		if i < len(ys) {
			if yi, err = strconv.Atoi(ys[i]); err != nil {
				return 0, err
			}
		}
		if xi != yi {
			if xi < yi {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

func decode(t *testing.T, body string) *osv.Record {
	t.Helper()
	r, err := osv.Decode([]byte(body), "npm", numericAdapter{})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	return r
}

func rejected(t *testing.T, body string) {
	t.Helper()
	_, err := osv.Decode([]byte(body), "npm", numericAdapter{})
	if !errors.Is(err, osv.ErrRejected) {
		t.Fatalf("Decode = %v, want a rejection", err)
	}
}

const base = `"id":"GHSA-aaaa-aaaa-0001","modified":"2026-10-01T00:00:00Z"`

// R-VULN-007: the example vectors of the CVSS 3.1 and 4.0 specification documents and the scores published there. The 3.1
// vectors are the examples of the 3.1 specification's examples document (first.org/cvss/v3.1/examples); the 4.0 vectors are
// the extremes the 4.0 specification fixes, a 9.3 base score for full impact on the vulnerable system and none on the
// subsequent systems, and the official calculator's 10.0 and 0.0.
func TestR_VULN_007_SpecExampleVectors(t *testing.T) {
	for _, tt := range []struct {
		vector  string
		version string
		score   float64
		level   advisory.Severity
	}{
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N", "3.1", 6.1, advisory.SeverityMedium},
		{"CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:C/C:L/I:L/A:N", "3.1", 6.4, advisory.SeverityMedium},
		{"CVSS:3.1/AV:N/AC:H/PR:N/UI:R/S:U/C:L/I:N/A:N", "3.1", 3.1, advisory.SeverityLow},
		{"CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:C/C:H/I:H/A:H", "3.1", 9.9, advisory.SeverityCritical},
		{"CVSS:3.1/AV:L/AC:L/PR:H/UI:N/S:U/C:L/I:L/A:L", "3.1", 4.2, advisory.SeverityMedium},
		{"CVSS:3.1/AV:N/AC:L/PR:L/UI:N/S:U/C:H/I:H/A:H", "3.1", 8.8, advisory.SeverityHigh},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N", "3.1", 7.5, advisory.SeverityHigh},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "3.1", 9.8, advisory.SeverityCritical},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:C/C:N/I:H/A:N", "3.1", 8.6, advisory.SeverityHigh},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:C/C:H/I:H/A:H", "3.1", 10.0, advisory.SeverityCritical},
		{"CVSS:3.1/AV:L/AC:L/PR:N/UI:R/S:U/C:H/I:H/A:N", "3.1", 7.1, advisory.SeverityHigh},
		{"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:N", "3.1", 0.0, advisory.SeverityNone},
		{"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N", "4.0", 9.3, advisory.SeverityCritical},
		{"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:H/SI:H/SA:H", "4.0", 10.0, advisory.SeverityCritical},
		{"CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:N/VI:N/VA:N/SC:N/SI:N/SA:N", "4.0", 0.0, advisory.SeverityNone},
		{"CVSS:3.0/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "3.0", 9.8, advisory.SeverityCritical},
		{"AV:N/AC:L/Au:N/C:P/I:P/A:P", "2.0", 7.5, advisory.SeverityHigh},
	} {
		t.Run(tt.vector, func(t *testing.T) {
			v, err := osv.ScoreVector(tt.vector)
			if err != nil {
				t.Fatal(err)
			}
			if v.Version != tt.version || v.Score != tt.score || v.Level != tt.level {
				t.Fatalf("got %s %.1f %s, want %s %.1f %s", v.Version, v.Score, v.Level, tt.version, tt.score, tt.level)
			}
		})
	}
	for _, bad := range []string{"", "CVSS:3.1/AV:N", "CVSS:9.9/AV:N", "not a vector", "CVSS:4.0/AV:N/AC:L", strings.Repeat("A", 600)} {
		if _, err := osv.ScoreVector(bad); !errors.Is(err, osv.ErrVector) {
			t.Errorf("ScoreVector(%.20q) = %v, want ErrVector", bad, err)
		}
	}
}

// R-VULN-007: the rules in order.
func TestR_VULN_007_Severity(t *testing.T) {
	const v40, v31 = "CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N", "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N"
	t.Run("the newest CVSS version decides", func(t *testing.T) {
		r := decode(t, `{`+base+`,"severity":[{"type":"CVSS_V3","score":"`+v31+`"},{"type":"CVSS_V4","score":"`+v40+`"}]}`)
		a := r.Advisory
		if a.Severity != advisory.SeverityCritical || a.SeveritySource != advisory.SourceCVSS || a.CVSS.Version != "4.0" || a.CVSS.Score != 9.3 {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("a vector that does not parse is skipped and the next older version tried", func(t *testing.T) {
		r := decode(t, `{`+base+`,"severity":[{"type":"CVSS_V4","score":"CVSS:4.0/AV:N"},{"type":"CVSS_V3","score":"`+v31+`"}]}`)
		if a := r.Advisory; a.CVSS.Version != "3.1" || a.CVSS.Score != 7.5 || a.Severity != advisory.SeverityHigh {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("the qualitative field is a fallback", func(t *testing.T) {
		r := decode(t, `{`+base+`,"database_specific":{"severity":"MODERATE"}}`)
		if a := r.Advisory; a.Severity != advisory.SeverityMedium || a.SeveritySource != advisory.SourceAdvisory || a.CVSS.Present() {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("neither is unknown", func(t *testing.T) {
		r := decode(t, `{`+base+`}`)
		if a := r.Advisory; a.Severity != advisory.SeverityUnknown || a.SeveritySource != advisory.SourceNone {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("a malicious record is critical without a score", func(t *testing.T) {
		r := decode(t, `{"id":"MAL-2026-1","modified":"2026-10-01T00:00:00Z","severity":[{"type":"CVSS_V3","score":"`+v31+`"}]}`)
		a := r.Advisory
		if a.Kind != advisory.KindMalicious || a.Severity != advisory.SeverityCritical || a.SeveritySource != advisory.SourceMalicious || a.CVSS.Present() {
			t.Fatalf("got %+v", a)
		}
	})
	t.Run("an alias with a vector decides when the canonical record has none, the highest level winning", func(t *testing.T) {
		own := osv.Own{Level: advisory.SeverityMedium, Source: advisory.SourceAdvisory}
		lo := osv.Own{Level: advisory.SeverityLow, Source: advisory.SourceCVSS, CVSS: advisory.CVSS{Version: "3.1", Vector: "x", Score: 3.1}}
		hi := osv.Own{Level: advisory.SeverityHigh, Source: advisory.SourceCVSS, CVSS: advisory.CVSS{Version: "3.1", Vector: "y", Score: 7.5}}
		none := osv.Own{Level: advisory.SeverityUnknown, Source: advisory.SourceNone}
		if got := osv.Decide(own, []osv.Own{lo, none, hi}); got != hi {
			t.Fatalf("got %+v", got)
		}
		if got := osv.Decide(own, []osv.Own{none}); got != own {
			t.Fatalf("no alias vector: got %+v", got)
		}
		own.Source, own.CVSS = advisory.SourceCVSS, lo.CVSS
		if got := osv.Decide(own, []osv.Own{hi}); got != own {
			t.Fatalf("the canonical vector stands: got %+v", got)
		}
		mal := osv.Own{Level: advisory.SeverityCritical, Source: advisory.SourceMalicious}
		if got := osv.Decide(mal, []osv.Own{hi}); got != mal {
			t.Fatalf("malicious stands: got %+v", got)
		}
	})
}

// R-VULN-006: the validation and normalization rules.
func TestR_VULN_006_Validation(t *testing.T) {
	t.Run("an identifier that does not satisfy the rule is rejected", func(t *testing.T) {
		for _, id := range []string{"../x", "", "-lead", "a b", strings.Repeat("a", 129), "a/b"} {
			rejected(t, fmt.Sprintf(`{"id":%q,"modified":"2026-10-01T00:00:00Z"}`, id))
		}
	})
	t.Run("modified, withdrawn and the schema version", func(t *testing.T) {
		rejected(t, `{"id":"A-1","modified":"not-a-timestamp"}`)
		rejected(t, `{"id":"A-1"}`)
		rejected(t, `{"id":"A-1","modified":"2026-10-01T00:00:00Z","withdrawn":"yesterday"}`)
		rejected(t, `{"id":"A-1","modified":"2026-10-01T00:00:00Z","schema_version":"2.0.0"}`)
		decode(t, `{"id":"A-1","modified":"2026-10-01T00:00:00Z","schema_version":"1.7.0"}`)
		decode(t, `{"id":"A-1","modified":"2026-10-01T00:00:00.123456Z"}`)
	})
	t.Run("a record that is not JSON of the shape is rejected", func(t *testing.T) {
		rejected(t, `not json`)
		rejected(t, `{"id":"A-1","modified":"2026-10-01T00:00:00Z","affected":"x"}`)
		rejected(t, `{"id":"A-1","modified":"2026-10-01T00:00:00Z"} {"a":1}`)
		rejected(t, `{"id":"A-1","modified":"2026-10-01T00:00:00Z","affected":[{"package":{"ecosystem":"npm","name":"a"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0","fixed":"1"}]}]}]}`)
		rejected(t, `{"a":`+strings.Repeat("[", 100)+strings.Repeat("]", 100)+`}`)
	})
	t.Run("the texts are cut on a character boundary and cleaned", func(t *testing.T) {
		details := strings.Repeat("ä", 100<<10) // two bytes each
		r := decode(t, `{`+base+`,"summary":"a\u0000b\u001bc\td\ne","details":"`+details+`"}`)
		a := r.Advisory
		if a.Summary != "abc\td\ne" {
			t.Fatalf("summary = %q", a.Summary)
		}
		if len(a.Details) != osv.MaxDetails || strings.ContainsRune(a.Details, '�') {
			t.Fatalf("details has %d bytes", len(a.Details))
		}
		r = decode(t, `{`+base+`,"summary":"`+strings.Repeat("x", 4096)+`"}`)
		if len(r.Advisory.Summary) != osv.MaxSummary {
			t.Fatalf("summary has %d bytes", len(r.Advisory.Summary))
		}
	})
	t.Run("references keep at most 64 entries with an http or https URL", func(t *testing.T) {
		var refs []string
		for i := range 80 {
			refs = append(refs, fmt.Sprintf(`{"type":"WEB","url":"https://example.org/%d"}`, i))
		}
		refs = append(refs, `{"type":"WEB","url":"javascript:alert(1)"}`, `{"type":"WEB","url":"ftp://example.org/x"}`, `{"type":"WEB","url":"//example.org/x"}`)
		r := decode(t, `{`+base+`,"references":[{"type":"WEB","url":"javascript:alert(1)"},{"type":"ADVISORY","url":"http://example.org/a"},`+strings.Join(refs, ",")+`]}`)
		got := r.Advisory.References
		if len(got) != osv.MaxReferences || got[0].URL != "http://example.org/a" {
			t.Fatalf("%d references, first %+v", len(got), got[0])
		}
		for _, g := range got {
			if !strings.HasPrefix(g.URL, "http") {
				t.Fatalf("kept %q", g.URL)
			}
		}
	})
	t.Run("kind, aliases, withdrawn and cwe", func(t *testing.T) {
		r := decode(t, `{"id":"GHSA-aaaa-bbbb-cccc","modified":"2026-10-01T00:00:00Z","withdrawn":"2026-10-02T00:00:00Z","published":"2026-09-01T00:00:00Z",`+
			`"aliases":["CVE-2026-0001","CVE-2026-0001","GHSA-aaaa-bbbb-cccc","bad alias","../x"],"database_specific":{"cwe_ids":["CWE-79","nope","CWE-79","CWE-1321"]}}`)
		a := r.Advisory
		if a.Kind != advisory.KindVulnerability || !a.IsWithdrawn() || a.Published.IsZero() {
			t.Fatalf("got %+v", a)
		}
		if fmt.Sprint(a.Aliases) != "[CVE-2026-0001]" || fmt.Sprint(a.CWEIDs) != "[CWE-79 CWE-1321]" {
			t.Fatalf("aliases %v cwe %v", a.Aliases, a.CWEIDs)
		}
		if a.CanonicalID != a.ID {
			t.Fatalf("canonical before the group is known: %q", a.CanonicalID)
		}
		if !a.Modified.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("modified %v", a.Modified)
		}
		if decode(t, `{"id":"MAL-2026-1","modified":"2026-10-01T00:00:00Z"}`).Advisory.Kind != advisory.KindMalicious {
			t.Fatal("MAL- is not malicious")
		}
	})
	t.Run("the digest is that of the record as received", func(t *testing.T) {
		a := decode(t, `{`+base+`}`)
		b := decode(t, `{`+base+` }`)
		if a.SHA256 == b.SHA256 {
			t.Fatal("two byte strings, one digest")
		}
	})
}

// R-VULN-006: affected entries.
func TestR_VULN_006_Affected(t *testing.T) {
	t.Run("entries of another ecosystem are ignored, names normalized, a refused name dropped and counted", func(t *testing.T) {
		r := decode(t, `{`+base+`,"affected":[`+
			`{"package":{"ecosystem":"PyPI","name":"x"},"versions":["1.0.0"]},`+
			`{"package":{"ecosystem":"npm","name":"Left-Pad"},"versions":["1.0.0"]},`+
			`{"package":{"ecosystem":"npm","name":"bad name"},"versions":["1.0.0"]}]}`)
		if len(r.Advisory.Affected) != 1 || r.Advisory.Affected[0].Name != "left-pad" || r.Unevaluable != 1 {
			t.Fatalf("got %+v, unevaluable %d", r.Advisory.Affected, r.Unevaluable)
		}
	})
	t.Run("ranges, fixed, versions and every_version", func(t *testing.T) {
		r := decode(t, `{`+base+`,"affected":[`+
			`{"package":{"ecosystem":"npm","name":"a"},"ranges":[{"type":"SEMVER","events":[{"introduced":"1.0.0"},{"fixed":"1.0.1"}]},{"type":"GIT","events":[{"introduced":"abc"}]}],"versions":["1.0.0","1.0.0","x"]},`+
			`{"package":{"ecosystem":"npm","name":"b"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}]},`+
			`{"package":{"ecosystem":"npm","name":"c"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"}]}],"versions":["1.0.0"]},`+
			`{"package":{"ecosystem":"npm","name":"d"}}]}`)
		aff := r.Advisory.Affected
		if len(aff) != 3 || r.Unevaluable != 0 {
			t.Fatalf("got %d entries, unevaluable %d", len(aff), r.Unevaluable)
		}
		a := aff[0]
		if len(a.Ranges) != 1 || a.Ranges[0].Type != advisory.RangeSemver || fmt.Sprint(a.Versions) != "[1.0.0]" || fmt.Sprint(a.Fixed) != "[1.0.1]" || a.EveryVersion {
			t.Fatalf("entry a: %+v", a)
		}
		if !aff[1].EveryVersion || aff[2].EveryVersion {
			t.Fatalf("every_version: b %v, c %v", aff[1].EveryVersion, aff[2].EveryVersion)
		}
	})
	t.Run("a range with a version the format cannot parse is stored and counted", func(t *testing.T) {
		r := decode(t, `{`+base+`,"affected":[{"package":{"ecosystem":"npm","name":"a"},"ranges":[{"type":"SEMVER","events":[{"introduced":"1.0.0"},{"fixed":"not-a-version"}]}],"versions":["2.0.0"]}]}`)
		if r.Unevaluable != 1 || len(r.Advisory.Affected) != 1 || fmt.Sprint(r.Advisory.Affected[0].Versions) != "[2.0.0]" {
			t.Fatalf("unevaluable %d, %+v", r.Unevaluable, r.Advisory.Affected)
		}
	})
	t.Run("a record that lists too many entries is rejected", func(t *testing.T) {
		one := `{"package":{"ecosystem":"npm","name":"a"},"versions":["1.0.0"]}`
		rejected(t, `{`+base+`,"affected":[`+strings.Repeat(one+",", osv.MaxAffected)+one+`]}`)
	})
}

// R-VULN-009, R-VULN-006: a version is inside a range's limits when it is below any of them, "*" is infinity, and a stored range
// holds at most one limit.
func TestR_VULN_009_AVersionIsBelowAnyLimitOfARange(t *testing.T) {
	for _, tt := range []struct {
		name, events  string
		affected, not []string
		stored        int // events of the stored range
		every         bool
		unevaluable   int
	}{
		{"two limits", `{"introduced":"0"},{"limit":"1.0.0"},{"limit":"2.0.0"}`, []string{"0.5.0", "1.5.0"}, []string{"2.0.0"}, 2, false, 0},
		{"two limits, the highest first", `{"limit":"2.0.0"},{"limit":"1.0.0"},{"introduced":"0"}`, []string{"0.5.0", "1.5.0"}, []string{"2.0.0"}, 2, false, 0},
		{"no limit", `{"introduced":"1.0.0"},{"limit":"*"}`, []string{"1.0.0", "9.0.0"}, []string{"0.9.0"}, 1, false, 0},
		{"no limit beside a number", `{"introduced":"1.0.0"},{"limit":"2.0.0"},{"limit":"*"}`, []string{"9.0.0"}, []string{"0.9.0"}, 1, false, 0},
		{"every version", `{"introduced":"0"},{"limit":"*"}`, []string{"9.0.0"}, nil, 1, true, 0},
		{"a limit that does not parse", `{"introduced":"0"},{"limit":"1.0.0"},{"limit":"x"}`, nil, []string{"0.5.0"}, 3, false, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := decode(t, `{`+base+`,"affected":[{"package":{"ecosystem":"npm","name":"a"},"ranges":[{"type":"SEMVER","events":[`+tt.events+`]}]}]}`)
			aff := r.Advisory.Affected[0]
			if len(aff.Ranges) != 1 || len(aff.Ranges[0].Events) != tt.stored || aff.EveryVersion != tt.every || r.Unevaluable != tt.unevaluable {
				t.Errorf("stored %+v, every version %v, unevaluable %d", aff.Ranges, aff.EveryVersion, r.Unevaluable)
			}
			for _, v := range tt.affected {
				if res := match.Affects(numericAdapter{}, aff, v); !res.Affected || res.Unevaluable != 0 {
					t.Errorf("%s: %+v, want affected", v, res)
				}
			}
			for _, v := range tt.not {
				if match.Affects(numericAdapter{}, aff, v).Affected {
					t.Errorf("%s is affected", v)
				}
			}
		})
	}
}

// releaseAdapter is a format whose advisories name a package in a release (match.QualifiedAdapter): release "1" only.
type releaseAdapter struct{ numericAdapter }

func (releaseAdapter) Ecosystem() string { return "Debian" }

func (releaseAdapter) AdvisoryName(string) (string, bool) { return "", false }

func (a releaseAdapter) AdvisoryQualifiedName(qualifier, name string) (string, bool) {
	n, ok := a.numericAdapter.AdvisoryName(name)
	if qualifier != "1" || !ok {
		return "", false
	}
	return "one/" + n, true
}

// R-VULN-009, Q-DEB-149: an entry of a release ("Debian:1") is kept under the key the adapter gives it; an entry of a release the format
// does not know is left out uncounted, an entry of the plain ecosystem the format refuses is counted, and an adapter without the
// qualified part takes no entry of a release.
func TestR_VULN_009_AnEntryOfAReleaseIsKeyedByTheAdapter(t *testing.T) {
	body := `{` + base + `,"affected":[` +
		`{"package":{"ecosystem":"Debian:1","name":"Foo"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1.2"}]}]},` +
		`{"package":{"ecosystem":"Debian:2","name":"foo"},"versions":["1.0"]},` +
		`{"package":{"ecosystem":"Debian","name":"foo"},"versions":["1.0"]},` +
		`{"package":{"ecosystem":"Debian:1:extra","name":"foo"},"versions":["1.0"]},` +
		`{"package":{"ecosystem":"npm","name":"foo"},"versions":["1.0"]}]}`
	r, err := osv.Decode([]byte(body), "Debian", releaseAdapter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Advisory.Affected) != 1 || r.Advisory.Affected[0].Name != "one/foo" || fmt.Sprint(r.Advisory.Affected[0].Fixed) != "[1.2]" || r.Unevaluable != 1 {
		t.Fatalf("got %+v, unevaluable %d", r.Advisory.Affected, r.Unevaluable)
	}
	plain, err := osv.Decode([]byte(body), "Debian", numericAdapter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.Advisory.Affected) != 1 || plain.Advisory.Affected[0].Name != "foo" {
		t.Fatalf("an adapter without releases: %+v", plain.Advisory.Affected)
	}
}

// binariesAdapter is a release adapter whose entries list binary packages (match.BinariesAdapter): "binaries" of ecosystem_specific as
// name=version texts.
type binariesAdapter struct{ releaseAdapter }

func (binariesAdapter) AdvisoryBinaries(_ string, specific []byte) ([]match.Binary, bool) {
	var e struct{ Binaries []string }
	if err := json.Unmarshal(specific, &e); err != nil {
		return nil, true
	}
	var out []match.Binary
	for _, b := range e.Binaries {
		name, fixed, _ := strings.Cut(b, "=")
		out = append(out, match.Binary{Name: name, Fixed: fixed})
	}
	return out, true
}

// R-VULN-006, R-VULN-009, Q-RPM-13830: the binaries an entry lists take the entry's place, each once however often the record repeats it,
// and the bound of a record counts them after the repeats are gone; an entry without a list, one whose range says something else than "all
// before a fixed version", and a binary whose version does not parse are counted as unevaluable.
func TestR_VULN_009_TheBinariesAnEntryListsAreItsEntries(t *testing.T) {
	const fixed = `"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"9"}]}]`
	entry := func(ranges, list string) string {
		return `{"package":{"ecosystem":"Debian:1","name":"src"},` + ranges + `,"ecosystem_specific":{"binaries":[` + list + `]}}`
	}
	decode := func(entries ...string) (*osv.Record, error) {
		return osv.Decode([]byte(`{`+base+`,"affected":[`+strings.Join(entries, ",")+`]}`), "Debian", binariesAdapter{})
	}
	r, err := decode(
		entry(fixed, `"foo=1.2","bar=2.0"`), entry(fixed, `"foo=1.2","bar=2.0"`), entry(fixed, `"foo=x"`),
		entry(`"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"1"},{"fixed":"9"}]}]`, `"baz=1.2"`),
		`{"package":{"ecosystem":"Debian:1","name":"src"},`+fixed+`}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, a := range r.Advisory.Affected {
		got += fmt.Sprint(a.Name, a.Ranges, a.Fixed, a.EveryVersion, ";")
	}
	if want := "one/foo[{ECOSYSTEM [{introduced 0} {fixed 1.2}]}] [1.2] false;one/bar[{ECOSYSTEM [{introduced 0} {fixed 2.0}]}] [2.0] false;"; got != want || r.Unevaluable != 3 {
		t.Errorf("got %s, unevaluable %d; want %s, 3", got, r.Unevaluable, want)
	}

	list := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `,"p%d=1.2"`, i)
		}
		return b.String()[1:]
	}
	half := entry(fixed, list(osv.MaxAffected))
	if r, err := decode(half, half); err != nil || len(r.Advisory.Affected) != osv.MaxAffected {
		t.Errorf("a list repeated under two source packages: %v", err)
	}
	if _, err := decode(half, entry(fixed, `"one-more=1.2"`)); !errors.Is(err, osv.ErrRejected) {
		t.Errorf("a record of more binaries than the bound: %v", err)
	}
}

// R-VULN-008: the catalog.
func TestR_VULN_008_DecodeKEV(t *testing.T) {
	good := `{"title":"x","vulnerabilities":[` +
		`{"cveID":"CVE-2026-0001","dateAdded":"2026-02-03","dueDate":"2026-03-01","knownRansomwareCampaignUse":"Known"},` +
		`{"cveID":"CVE-2021-44228","dateAdded":"2021-12-10"},` +
		`{"cveID":"CVE-2026-0001","dateAdded":"2026-01-01"}]}`
	es, err := osv.DecodeKEV([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 || es[0].CVE != "CVE-2026-0001" || es[0].DateAdded.Format("2006-01-02") != "2026-01-01" {
		t.Fatalf("got %+v", es)
	}
	if es[1].DueDate.IsZero() != true || es[0].Ransomware != "Known" && es[0].Ransomware != "" {
		t.Fatalf("got %+v", es)
	}
	for name, body := range map[string]string{
		"no array":     `{"title":"x"}`,
		"bad id":       `{"vulnerabilities":[{"cveID":"CVE-26-1","dateAdded":"2026-01-01"}]}`,
		"20 digits":    `{"vulnerabilities":[{"cveID":"CVE-2026-` + strings.Repeat("1", 20) + `","dateAdded":"2026-01-01"}]}`,
		"bad date":     `{"vulnerabilities":[{"cveID":"CVE-2026-0001","dateAdded":"01/02/2026"}]}`,
		"bad due date": `{"vulnerabilities":[{"cveID":"CVE-2026-0001","dateAdded":"2026-01-01","dueDate":"soon"}]}`,
		"not json":     `<html>`,
		"too many":     `{"vulnerabilities":[` + strings.Repeat(`{"cveID":"CVE-2026-0001","dateAdded":"2026-01-01"},`, osv.MaxKEVEntries) + `{"cveID":"CVE-2026-0002","dateAdded":"2026-01-01"}]}`,
	} {
		if _, err := osv.DecodeKEV([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := osv.DecodeKEV(make([]byte, osv.MaxKEVBytes+1)); err == nil {
		t.Error("an oversized catalog was accepted")
	}
	if es, err := osv.DecodeKEV([]byte(`{"vulnerabilities":[{"cveID":"CVE-2026-` + strings.Repeat("1", 19) + `","dateAdded":"2026-01-01"}]}`)); err != nil || len(es) != 1 {
		t.Errorf("19 digits: %v %v", es, err)
	}
	if es, err := osv.DecodeKEV([]byte(`{"vulnerabilities":[]}`)); err != nil || len(es) != 0 {
		t.Errorf("an empty catalog: %v %v", es, err)
	}
}

// R-VULN-006: the license a RustSec record states is kept; a value of another kind states none and refuses no record, whole or read as a
// stream; and nothing is kept of another source's.
func TestR_VULN_006_TheLicenseOfARustSecRecordIsKept(t *testing.T) {
	for _, c := range []struct{ id, license, want string }{
		{"RUSTSEC-2023-0001", `"CC0-1.0"`, "CC0-1.0"},
		{"RUSTSEC-2023-0001", `null`, ""},
		{"RUSTSEC-2023-0001", `{"name":["CC0-1.0"]}`, ""},
		{"GHSA-aaaa-aaaa-0001", `"CC-BY-4.0"`, ""},
	} {
		body := `{"id":"` + c.id + `","modified":"2026-10-01T00:00:00Z","database_specific":{"license":` + c.license + `,"severity":"HIGH"}}`
		stream, err := osv.DecodeStream(strings.NewReader(body), "npm", numericAdapter{}, streamLimit)
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		for how, r := range map[string]*osv.Record{"whole": decode(t, body), "as a stream": stream} {
			if r.License != c.want || r.Advisory.Severity != advisory.SeverityHigh {
				t.Errorf("%s read %s: license %q, severity %s, want %q and high", body, how, r.License, r.Advisory.Severity, c.want)
			}
		}
	}
}

// R-VULN-008, R-VULN-030 (Q-VULN-391): the distributions' advisories name their CVEs in upstream[], not in aliases[]. The decoder keeps
// the CVE identifiers of upstream[] as the names the known-exploited flag and the EPSS score are read for; a CVE that is also an alias
// is kept once, as an alias; related[] is no source of them, so a record that names a CVE only there carries none. The records are trimmed
// real ones of 2026-12-18 (RLSA-2019:1152, RLSA-2024:10218, ALBA-2019:3621, DLA-0001-1).
func TestR_VULN_008_TheUpstreamCVEsOfARecordAreKeptAndItsRelatedOnesAreNot(t *testing.T) {
	decodeIn := func(t *testing.T, body string) *osv.Record {
		t.Helper()
		r, err := osv.Decode([]byte(body), "Rocky Linux", numericAdapter{})
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}
		return r
	}
	for _, c := range []struct{ name, body, want string }{
		{
			"a Rocky Linux record with its CVE in upstream", `{"schema_version":"1.7.3","id":"RLSA-2019:1152","modified":"2026-02-04T14:15:12.340873Z",` +
				`"upstream":["CVE-2019-10906"],"summary":"Important: python-jinja2 security update","affected":[{"package":{"name":"python-jinja2",` +
				`"ecosystem":"Rocky Linux:8"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"0:2.10.1-2.el8_0"}]}]}]}`,
			"[CVE-2019-10906]",
		},
		{"a Rocky Linux record with its CVE in related only", `{"id":"RLSA-2024:10218","modified":"2026-02-05T14:49:34.380507Z",` +
			`"related":["CVE-2024-45321"],"summary":"Moderate: perl-App-cpanminus security update"}`, "[]"},
		{"an AlmaLinux record with the same CVE in both", `{"id":"ALBA-2019:3621","modified":"2026-10-29T11:00:30.982851502Z",` +
			`"related":["CVE-2019-18224"],"upstream":["CVE-2019-18224"]}`, "[CVE-2019-18224]"},
		{"a Debian record whose upstream names Debian's own record of the CVE", `{"id":"DLA-0001-1","modified":"2026-10-01T00:00:00Z",` +
			`"upstream":["CVE-2014-3466","DEBIAN-CVE-2014-3466","CVE-2014-3466"]}`, "[CVE-2014-3466]"},
		{"an upstream CVE that is also an alias", `{"id":"GHSA-aaaa-aaaa-0002","modified":"2026-10-01T00:00:00Z",` +
			`"aliases":["CVE-2026-0002"],"upstream":["CVE-2026-0002","CVE-2026-0003"]}`, "[CVE-2026-0003]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := decodeIn(t, c.body)
			if got := fmt.Sprint(r.Upstream); got != c.want {
				t.Fatalf("upstream %s, want %s", got, c.want)
			}
			if strings.Contains(c.body, `"related"`) && len(r.Advisory.Aliases) != 0 {
				t.Fatalf("related read as aliases: %v", r.Advisory.Aliases)
			}
		})
	}
	t.Run("a record above the bound is rejected", func(t *testing.T) {
		ids := make([]string, osv.MaxUpstream+1)
		for i := range ids {
			ids[i] = fmt.Sprintf(`"CVE-2026-%05d"`, i)
		}
		rejected(t, `{`+base+`,"upstream":[`+strings.Join(ids, ",")+`]}`)
	})
}
