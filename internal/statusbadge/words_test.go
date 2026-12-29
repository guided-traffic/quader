package statusbadge

import (
	"encoding/json"
	"encoding/xml"
	"html"
	"os"
	"regexp"
	"slices"
	"testing"
)

// TestR_VULN_055_TheWordsOfAGradeAreTheWebs: the badge's words of every case of the table grade-words.spec.ts holds gradeText to: the
// grade's rule is the web's, not a second one. Microseconds.
func TestR_VULN_055_TheWordsOfAGradeAreTheWebs(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/app/shared/vulnerability/grade-text.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Grade     string
			Open      struct{ Critical, High, Medium, Low, None, Unknown int }
			EndOfLife string `json:"endOfLife"`
			State     string
			Text      string
		}
	}
	if err := json.Unmarshal(raw, &table); err != nil || len(table.Cases) == 0 {
		t.Fatalf("the table: %v", err)
	}
	for _, c := range table.Cases {
		got := Vulnerabilities(Grade{Letter: c.Grade, Open: Counts(c.Open), EndOfLife: c.EndOfLife, State: c.State}).Words
		if got != c.Text {
			t.Errorf("%s %+v: %q, want %q", c.Grade, c.Open, got, c.Text)
		}
	}
}

// sourceUnits reads the application's translation source (web/src/locale/messages.xlf, which make web-i18n-check holds to the code):
// each unit's English text by its id.
func sourceUnits(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../web/src/locale/messages.xlf")
	if err != nil {
		t.Fatal(err)
	}
	type inner struct {
		XML string `xml:",innerxml"`
	}
	var doc struct {
		Units []struct {
			ID     string `xml:"id,attr"`
			Source inner  `xml:"segment>source"`
		} `xml:"file>unit"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	ph := regexp.MustCompile(`<ph [^>]*equiv="([^"]+)"[^>]*/>`)
	out := make(map[string]string, len(doc.Units))
	for _, u := range doc.Units {
		out[u.ID] = html.UnescapeString(ph.ReplaceAllString(u.Source.XML, "{$1}"))
	}
	return out
}

// TestR_VULN_055_EveryWordIsTheApplications: every word of the badge table is the application's own text of the same meaning, by its
// unit in the translation source: a word changed in the web fails here until looks.json follows. The symbols and tones of the states
// are held by status-badge-looks.spec.ts, which runs the web's own functions. Milliseconds, the translation source read once.
func TestR_VULN_055_EveryWordIsTheApplications(t *testing.T) {
	units := sourceUnits(t)
	g := looks.Grade
	want := map[string]string{
		"repo.content.col.vulnerabilities": looks.Labels[CheckVulnerabilities],
		"malware.col":                      looks.Labels[CheckMalware],
		"pkg.file.signature":               looks.Labels[CheckSignature],
		"vuln.grade.critical":              g.Critical,
		"vuln.grade.high":                  g.High,
		"vuln.grade.medium":                g.Medium,
		"vuln.grade.low":                   g.Low,
		"vuln.grade.unknown":               g.Unknown,
		"vuln.grade.low-or-unknown":        g.LowOrUnknown,
		"vuln.grade.text.eosl":             g.Eosl,
		"vuln.grade.text.runtime-eol":      g.RuntimeEol,
		"vuln.grade.text.clean":            g.Clean,
		"vuln.check.word.checked":          g.States["checked"],
		"vuln.check.word.pending":          g.States["pending"],
		"vuln.check.word.not-checked":      g.States["not_checked"],
		"vuln.check.word.not-an-image":     g.States["not_an_image"],
		"vuln.check.word.not-scanned":      g.States["format_not_scanned"],
		"sig.badge.verified-public":        rowNamed(looks.Signature, "verified_public").Words,
		"sig.badge.verified-internal":      rowNamed(looks.Signature, "verified_internal").Words,
		"sig.badge.untrusted":              rowNamed(looks.Signature, "untrusted").Words,
		"sig.badge.blocked":                rowNamed(looks.Signature, "untrusted-signer_blocked").Words,
		"sig.badge.expired":                rowNamed(looks.Signature, "untrusted-expired").Words,
		"sig.badge.invalid":                rowNamed(looks.Signature, "invalid").Words,
	}
	for id, w := range want {
		if got, ok := units[id]; !ok || got != w {
			t.Errorf("the unit %s says %q, the badge %q", id, got, w)
		}
	}
	// The malware scan's words are the short ones of the sheet the owner approved on 2026-12-01 beside the label "Malware scan", which
	// names the subject: the web's mark names it itself since the owner's "Option A" of 2026-12-06 ("No malware", api-and-ui.md
	// Q-UI-1708), and the badge keeps its approved pictures (TestR_VULN_055_ThePicturesAreTheApprovedSheets). The overdue class is the
	// word of a clean check and the web's phrase of its class (malware-mark.ts malwareAgePhrase).
	clean := rowNamed(looks.Malware, "checked").Words
	if got := rowNamed(looks.Malware, "checked-overdue").Words; got != clean+" · "+units["malware.mark.age.overdue"] {
		t.Errorf("the overdue words are %q", got)
	}
	for _, s := range []string{"checked-current", "checked-older", "checked-due"} {
		if got := rowNamed(looks.Malware, s).Words; got != clean {
			t.Errorf("%s says %q", s, got)
		}
	}
}

// TestR_VULN_055_EveryGlyphOfTheTableIsDrawn: drawing.json holds the outline of every glyph looks.json names and of no other, and the
// letters of every grade: a glyph changed in the table fails here until the drawing is generated again (make generate). The drawing
// names the versions of the fonts it was made from; they are the ones the web workspace pins, so a font that moved without a new
// drawing fails here too, also where the workspace's packages are not installed (the CI job generate).
func TestR_VULN_055_EveryGlyphOfTheTableIsDrawn(t *testing.T) {
	var named []string
	for _, r := range slices.Concat(looks.Malware, looks.Signature) {
		if r.Glyph != "" && !slices.Contains(named, r.Glyph) {
			named = append(named, r.Glyph)
		}
	}
	slices.Sort(named)
	var drawn []string
	for name := range drawing.Glyphs {
		drawn = append(drawn, name)
	}
	slices.Sort(drawn)
	if !slices.Equal(named, drawn) {
		t.Errorf("the table names %v, the drawing holds %v: run make generate", named, drawn)
	}
	for _, g := range []string{"S", "A", "B", "C", "D", "E", "N/A"} {
		if d, ok := drawing.Grades[g]; !ok || d.Letter == "" || d.Ink == "" {
			t.Errorf("the grade %s has no letter", g)
		}
	}
	raw, err := os.ReadFile("../../web/package-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		Packages map[string]struct{ Version string } `json:"packages"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	for pkg, v := range drawing.Sources {
		if got := lock.Packages["node_modules/"+pkg].Version; got != v {
			t.Errorf("the drawing was made from %s %s, the workspace pins %s: run make generate", pkg, v, got)
		}
	}
}
