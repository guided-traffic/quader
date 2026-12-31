package imagescan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// The fixtures of testdata/grype were made by the real tools: alpine-3.12.cdx.json is the analysis `quader-grype analyse` wrote of the
// Alpine 3.12 fixture image (Syft v1.57.2), alpine-3.12.report.json the report its detector wrote of that analysis with the hint
// alpine:3.12.0, against Grype's database v6.1.10 built 2026-12-11 (Grype v0.122.1). The repository's word scan took two reference links
// and one CNA's CWE entries out of ten busybox matches; nothing a test reads changed.

// R-VULN-057, Q-VULN-16600, Q-VULN-64180: the analyser's version names the Grype, the Syft, the reader of the layers, the reader of an RPM
// database, the fingerprint of the further readers and the revision of Quader's settings the program reports; an answer without one of
// them, or one longer than the grammar allows, stops the analyser at its start and is never cut.
func TestR_VULN_057_GrypesAnalyserVersionNamesWhatMakesTheAnalysis(t *testing.T) {
	answer := func(grype, syft, stereoscope, rpmdb, readers, settings string) string {
		return `{"grype":"` + grype + `","syft":"` + syft + `","stereoscope":"` + stereoscope + `","rpmdb":"` + rpmdb + `","readers":"` + readers +
			`","settings":"` + settings + `","schema":"v6.1.10"}`
	}
	const pseudo = "1.58.1-0.20261216101112-abcdef123456"
	for name, tc := range map[string]struct{ answer, want, refused string }{
		"releases": {
			answer: answer("0.124.0", "1.58.0", "0.4.3", "0.2.2", "1a2b3c4d", "1"),
			want:   "0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1",
		},
		"pseudo-versions": {
			answer: answer(pseudo, pseudo, pseudo, "0.2.2", "1a2b3c4d", "12"),
			want:   pseudo + "+syft." + pseudo + ".stereoscope." + pseudo + ".rpmdb.0.2.2.readers.1a2b3c4d.settings.12",
		},
		"too long":            {answer: answer(strings.Repeat("1", 160), "1.58.0", "0.4.3", "0.2.2", "1a2b3c4d", "1"), refused: "at most 192"},
		"no Syft":             {answer: answer("0.124.0", "", "0.4.3", "0.2.2", "1a2b3c4d", "1"), refused: `Syft ""`},
		"no Grype":            {answer: answer("", "1.58.0", "0.4.3", "0.2.2", "1a2b3c4d", "1"), refused: `Grype ""`},
		"no stereoscope":      {answer: answer("0.124.0", "1.58.0", "", "0.2.2", "1a2b3c4d", "1"), refused: `stereoscope ""`},
		"no RPM database":     {answer: answer("0.124.0", "1.58.0", "0.4.3", "", "1a2b3c4d", "1"), refused: `go-rpmdb ""`},
		"no readers":          {answer: answer("0.124.0", "1.58.0", "0.4.3", "0.2.2", "", "1"), refused: `readers ""`},
		"no settings":         {answer: answer("0.124.0", "1.58.0", "0.4.3", "0.2.2", "1a2b3c4d", ""), refused: `settings ""`},
		"a directory's build": {answer: answer("0.124.0", "(devel)", "0.4.3", "0.2.2", "1a2b3c4d", "1"), refused: "(devel)"},
		"no JSON":             {answer: `grype 0.124.0`, refused: "reports no versions"},
	} {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "quader-grype")
			if err := os.WriteFile(bin, []byte("#!/bin/sh\necho '"+tc.answer+"'\n"), 0o700); err != nil { //nolint:gosec // an executable of the test
				t.Fatal(err)
			}
			g, err := NewGrype(t.Context(), bin, t.TempDir())
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("%v, want a refusal that names %s", err, tc.refused)
				}
				return
			}
			if err != nil || g.Version() != tc.want {
				t.Fatalf("%v %v, want %s", g, err, tc.want)
			}
		})
	}
}

func readGrypeFixture(t *testing.T) Detection {
	t.Helper()
	f, err := os.Open("testdata/grype/alpine-3.12.report.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	det, err := ParseGrypeReport(f, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return det
}

func advisoryOf(t *testing.T, det Detection, id string) Advisory {
	t.Helper()
	for _, a := range det.Advisories {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no advisory %s in %d", id, len(det.Advisories))
	return Advisory{}
}

func TestR_VULN_057_GrypesReportOfTheAlpineFixtureIsReadIntoTheFindingModel(t *testing.T) {
	det := readGrypeFixture(t)
	if det.OSFamily != "alpine" || det.OSName != "3.12.0" {
		t.Fatalf("distribution %q %q", det.OSFamily, det.OSName)
	}
	if len(det.Advisories) != 21 {
		t.Fatalf("%d advisories, want the report's 21 matches", len(det.Advisories))
	}
	for i := 1; i < len(det.Advisories); i++ {
		if det.Advisories[i-1].ID >= det.Advisories[i].ID {
			t.Fatalf("advisories not sorted: %s before %s", det.Advisories[i-1].ID, det.Advisories[i].ID)
		}
	}

	// A match of the distribution's own data: its severity and source, NVD's primary score, the fix.
	z := advisoryOf(t, det, "CVE-2022-37434")
	if z.Severity != advisory.SeverityCritical || z.SeveritySource != "alpine" {
		t.Fatalf("severity %v from %q", z.Severity, z.SeveritySource)
	}
	if z.CVSSScore != 9.8 || z.CVSSVersion != "3.1" || !strings.HasPrefix(z.CVSSVector, "CVSS:3.1/") {
		t.Fatalf("cvss %v %q %q", z.CVSSScore, z.CVSSVersion, z.CVSSVector)
	}
	if z.Description == "" || z.Title == "" || len(z.References) == 0 {
		t.Fatalf("text %q, references %v", z.Description, z.References)
	}
	want := Component{Type: "apk", Class: "os-pkgs", Name: "zlib", Version: "1.2.11-r3", FixedVersion: "1.2.12-r2", FixState: "fixed"}
	if len(z.Components) != 1 || z.Components[0] != want {
		t.Fatalf("components %+v", z.Components)
	}

	// A match of NVD's data by the package's CPE: no fix known, the primary score before a secondary higher one.
	m := advisoryOf(t, det, "CVE-2025-26519")
	if m.SeveritySource != "nvd" || m.CVSSScore != 7 {
		t.Fatalf("source %q, score %v", m.SeveritySource, m.CVSSScore)
	}
	if c := m.Components[0]; c.FixedVersion != "" || c.FixState != "" || c.Name != "musl" {
		t.Fatalf("component %+v", c)
	}
	// Only a secondary score: it is taken.
	if s := advisoryOf(t, det, "CVE-2026-40200"); s.CVSSScore != 8.1 {
		t.Fatalf("score %v", s.CVSSScore)
	}
}

func TestR_VULN_057_GrypesFixStatesAliasesAndLanguagePackagesAreKept(t *testing.T) {
	rep := `{"descriptor":{"name":"grype"},"distro":{"name":"debian","version":"12"},"matches":[
	 {"vulnerability":{"id":"CVE-2024-1","namespace":"debian:distro:debian:12","severity":"Negligible","fix":{"versions":[],"state":"wont-fix"},
	   "cvss":[{"type":"Secondary","version":"2.0","vector":"AV:N","metrics":{"baseScore":5}},{"type":"Secondary","version":"3.0","vector":"CVSS:3.0/AV:N","metrics":{"baseScore":4}}]},
	  "artifact":{"name":"libc6","version":"2.36-9","type":"deb"}},
	 {"vulnerability":{"id":"CVE-2024-2","namespace":"debian:distro:debian:12","severity":"Medium","fix":{"versions":["1.1"],"state":"not-fixed"}},
	  "artifact":{"name":"curl","version":"1.0","type":"deb"}},
	 {"vulnerability":{"id":"CVE-2024-3","namespace":"github:language:java","severity":"High","fix":{"versions":["2.17.1"],"state":"fixed"},
	   "cwes":[{"cwe":"CWE-502"},{"cwe":"not a cwe"}]},
	  "relatedVulnerabilities":[{"id":"GHSA-jfh8-c2jp-5v3q","description":"Remote code execution.\nMore."},{"id":"CVE-2024-3","description":"The NVD text.","cvss":[{"type":"Primary","version":"3.1","vector":"CVSS:3.1/AV:N","metrics":{"baseScore":10}}]}],
	  "artifact":{"name":"log4j-core","version":"2.14.1","type":"java-archive","locations":[{"path":"/app/lib/log4j-core.jar"}]}},
	 {"vulnerability":{"id":"bad id with spaces","severity":"High"},"artifact":{"name":"x","type":"deb"}}
	]}`
	det, err := ParseGrypeReport(strings.NewReader(rep), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if len(det.Advisories) != 3 {
		t.Fatalf("%d advisories: a malformed identifier is dropped, the rest kept", len(det.Advisories))
	}
	w := advisoryOf(t, det, "CVE-2024-1")
	if w.Severity != advisory.SeverityLow || w.Components[0].FixState != "wont-fix" || w.Components[0].FixedVersion != "" {
		t.Fatalf("wont-fix advisory %+v", w)
	}
	if w.CVSSScore != 4 || w.CVSSVersion != "3.0" {
		t.Fatalf("the newest version among secondary scores: %v %q", w.CVSSScore, w.CVSSVersion)
	}
	if n := advisoryOf(t, det, "CVE-2024-2"); n.Components[0].FixState != "not-fixed" || n.Components[0].FixedVersion != "" {
		t.Fatalf("a version without a fix is no fixed version: %+v", n.Components[0])
	}
	j := advisoryOf(t, det, "CVE-2024-3")
	if len(j.Aliases) != 1 || j.Aliases[0] != "GHSA-jfh8-c2jp-5v3q" {
		t.Fatalf("aliases %v", j.Aliases)
	}
	if j.Description != "The NVD text." || j.CVSSScore != 10 {
		t.Fatalf("the related entry of the same identifier fills text and score: %q %v", j.Description, j.CVSSScore)
	}
	if len(j.CWEs) != 1 || j.CWEs[0] != "CWE-502" || j.SeveritySource != "github" {
		t.Fatalf("cwes %v, source %q", j.CWEs, j.SeveritySource)
	}
	want := Component{Type: "java-archive", Class: "lang-pkgs", Name: "log4j-core", Version: "2.14.1", FixedVersion: "2.17.1", FixState: "fixed", Path: "/app/lib/log4j-core.jar"}
	if j.Components[0] != want {
		t.Fatalf("component %+v", j.Components[0])
	}
}

func TestR_VULN_057_WhatIsNotAReportOfGrypeIsRefused(t *testing.T) {
	for name, doc := range map[string]string{
		"trivy's report":  `{"SchemaVersion":2,"Results":[]}`,
		"not json":        `not json`,
		"two documents":   `{"descriptor":{"name":"grype"}} {}`,
		"over the bound":  `{"descriptor":{"name":"grype"},"matches":[]` + strings.Repeat(" ", 200) + `}`,
		"another program": `{"descriptor":{"name":"other"},"matches":[]}`,
	} {
		if _, err := ParseGrypeReport(strings.NewReader(doc), 100); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestR_VULN_057_TheDistroHintIsTheAnalysisOperatingSystem(t *testing.T) {
	hint, err := DistroHintFile("testdata/grype/alpine-3.12.cdx.json")
	if err != nil {
		t.Fatal(err)
	}
	if hint != "alpine:3.12.0" {
		t.Fatalf("hint %q", hint)
	}
	for name, doc := range map[string]string{
		"no operating system":   `{"bomFormat":"CycloneDX","components":[{"type":"library","name":"busybox","version":"1.31.1-r19"}]}`,
		"a name off grammar":    `{"components":[{"type":"operating-system","name":"alpine linux","version":"3.12.0"}]}`,
		"a version off grammar": `{"components":[{"type":"operating-system","name":"alpine","version":"3.12;rm"}]}`,
	} {
		hint, err := DistroHint(strings.NewReader(doc), 1<<20)
		if err != nil || hint != "" {
			t.Errorf("%s: hint %q, err %v", name, hint, err)
		}
	}
	if hint, err := DistroHint(strings.NewReader(`{"metadata":{"component":{"type":"operating-system","name":"debian","version":"12"}}}`), 1<<20); err != nil || hint != "debian:12" {
		t.Fatalf("the metadata's component: %q %v", hint, err)
	}
	if _, err := DistroHint(strings.NewReader(`not json`), 1<<20); err == nil {
		t.Fatal("not json gave a hint")
	}
}

func TestR_VULN_057_TrivysStatusIsTheSameFixState(t *testing.T) {
	for status, want := range map[string]string{
		"fixed": "fixed", "affected": "not-fixed", "fix_deferred": "not-fixed", "under_investigation": "not-fixed",
		"will_not_fix": "wont-fix", "end_of_life": "", "": "",
	} {
		if got := trivyFixState(status); got != want {
			t.Errorf("%q: %q, want %q", status, got, want)
		}
	}
}
