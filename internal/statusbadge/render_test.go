package statusbadge

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// approved are the states of the sheet the owner approved on 2026-12-01 (badge-b-gen.mjs), by the sheet's names. "v-na-outline" is the
// white N/A crest he chose ("NA weiß") with the sheet's sample words of a state the installation tells only who signs in; the sheet's
// "v-na-token" (the token's grey crest) was not chosen and is not drawn. "s-blocked" and "s-expired" came later (signatures.md
// Q-SIG-8370): the picture of "s-untrusted" with the reason's words.
var approved = map[string]State{
	"v-s":            Vulnerabilities(Grade{Letter: "S", State: "checked"}),
	"v-a":            Vulnerabilities(Grade{Letter: "A", Open: Counts{Low: 4}, State: "checked"}),
	"v-b":            Vulnerabilities(Grade{Letter: "B", Open: Counts{Medium: 45}, State: "checked"}),
	"v-c":            Vulnerabilities(Grade{Letter: "C", Open: Counts{High: 120}, State: "checked"}),
	"v-d":            Vulnerabilities(Grade{Letter: "D", Open: Counts{Critical: 2}, State: "checked"}),
	"v-e":            Vulnerabilities(Grade{Letter: "E", Open: Counts{Critical: 13}, State: "checked"}),
	"v-eol":          Vulnerabilities(Grade{Letter: "C", EndOfLife: EndOfLifeOS, State: "checked"}),
	"v-na-outline":   {Check: CheckVulnerabilities, Grade: "N/A", Words: "N/A · Queued"},
	"v-notfound":     NotFound(CheckVulnerabilities),
	"m-checked":      MalwareScan(Malware{State: "clean", Files: 1, Age: AgeCurrent}),
	"m-overdue":      MalwareScan(Malware{State: "clean", Files: 1, Age: AgeOverdue}),
	"m-malware":      MalwareScan(Malware{State: "infected", Files: 1}),
	"m-unchecked":    MalwareScan(Malware{State: "pending", Files: 1}),
	"m-notcheckable": MalwareScan(Malware{State: "failed", Files: 1}),
	"m-released":     MalwareScan(Malware{State: "infected", Files: 1, Released: true}),
	"m-notfound":     NotFound(CheckMalware),
	"s-public":       Signature("verified_public", ""),
	"s-internal":     Signature("verified_internal", ""),
	"s-untrusted":    Signature("untrusted", "signer_unknown"),
	"s-blocked":      Signature("untrusted", "signer_blocked"),
	"s-expired":      Signature("untrusted", "expired"),
	"s-invalid":      Signature("invalid", ""),
	"s-none":         Signature("", ""),
}

// TestR_VULN_055_ThePicturesAreTheApprovedSheets: every state the owner approved renders the approved sheet's bytes exactly (the
// drawing ported from its script to Go: the outlines placed with opentype.js's arithmetic, the numbers written as it wrote them).
// Microseconds per picture, the sheet's 23 pictures of about 1 to 2.5 KB.
func TestR_VULN_055_ThePicturesAreTheApprovedSheets(t *testing.T) {
	raw, err := os.ReadFile("testdata/approved-sheet.json")
	if err != nil {
		t.Fatal(err)
	}
	var sheet map[string]string
	if err := json.Unmarshal(raw, &sheet); err != nil {
		t.Fatal(err)
	}
	if len(sheet) != len(approved) {
		t.Fatalf("the sheet has %d pictures, the test names %d", len(sheet), len(approved))
	}
	for name, s := range approved {
		t.Run(name, func(t *testing.T) {
			got := string(Render(s).SVG)
			if want := sheet[name]; got != want {
				t.Errorf("the picture differs from the approved sheet at byte %d\n got: %s\nwant: %s", firstDiff(got, want), got, want)
			}
		})
	}
}

func firstDiff(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// everyState is every state a badge can say, with a few counts.
func everyState() []State {
	out := []State{NotFound(CheckVulnerabilities), NotFound(CheckMalware), NotFound(CheckSignature)}
	for _, g := range []Grade{
		{Letter: "S"},
		{Letter: "A", Open: Counts{Low: 1}},
		{Letter: "A", Open: Counts{Unknown: 3}},
		{Letter: "B", Open: Counts{Low: 9, Unknown: 4}},
		{Letter: "B", Open: Counts{Medium: 1}},
		{Letter: "C", Open: Counts{High: 1145}},
		{Letter: "C", EndOfLife: EndOfLifeOS},
		{Letter: "D", Open: Counts{Critical: 5}},
		{Letter: "E", Open: Counts{Critical: 99999}},
	} {
		out = append(out, Vulnerabilities(g))
	}
	for _, st := range []string{"checked", "pending", "not_checked", "not_an_image", "format_not_scanned", "queued", "off_repository"} {
		out = append(out, Vulnerabilities(Grade{Letter: "N/A", State: st}))
	}
	for _, r := range looks.Malware {
		out = append(out, State{Check: CheckMalware, Glyph: r.Glyph, Tone: r.Tone, Words: r.Words})
	}
	for _, r := range looks.Signature {
		out = append(out, Signature(r.State, ""))
	}
	return out
}

// TestR_VULN_055_EveryPictureIsAnInertImageOfItsWords: every state's SVG parses as XML, is an image named by its words (role, aria-label,
// title), holds only the elements of the drawing (no script, no foreign object, no reference outside itself, no event attribute), and
// its JSON is the badge service's document of the same words. A word that is no number, digit or word of the table never reaches it.
func TestR_VULN_055_EveryPictureIsAnInertImageOfItsWords(t *testing.T) {
	allowed := map[string]bool{"svg": true, "title": true, "path": true, "rect": true, "g": true, "text": true, "defs": true, "linearGradient": true, "stop": true}
	for _, s := range everyState() {
		p := Render(s)
		d := xml.NewDecoder(bytes.NewReader(p.SVG))
		for {
			tok, err := d.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("%q: %v", s.Words, err)
			}
			se, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			if !allowed[se.Name.Local] {
				t.Errorf("%q holds <%s>", s.Words, se.Name.Local)
			}
			for _, a := range se.Attr {
				v := a.Value
				if strings.HasPrefix(strings.ToLower(a.Name.Local), "on") || a.Name.Local == "href" || strings.Contains(v, "://") && a.Name.Local != "xmlns" ||
					strings.Contains(v, "url(") && v != "url(#f)" && v != "url(#r)" {
					t.Errorf("%q: the attribute %s=%q", s.Words, a.Name.Local, v)
				}
			}
		}
		name := s.Check.Label() + ": " + s.Words
		if !bytes.Contains(p.SVG, []byte(`role="img" aria-label="`+name+`"><title>`+name+`</title>`)) {
			t.Errorf("%q is not an image named by its words: %s", s.Words, p.SVG)
		}
		var doc map[string]any
		if err := json.Unmarshal(p.JSON, &doc); err != nil || doc["schemaVersion"] != 1.0 || doc["label"] != s.Check.Label() || doc["message"] != s.Words ||
			!regexp.MustCompile(`^[0-9a-f]{6}$`).MatchString(doc["color"].(string)) {
			t.Errorf("%q: the document %s", s.Words, p.JSON)
		}
	}
}

// TestR_VULN_055_TheBytesOfAStateAreTheSameForEveryPackage: a picture is a function of its state alone, so a kept picture serves every
// package in that state, and its tag is a strong tag of its bytes.
func TestR_VULN_055_TheBytesOfAStateAreTheSameForEveryPackage(t *testing.T) {
	seen := map[string]State{}
	for _, s := range everyState() {
		a, b := Render(s), Render(s)
		if !bytes.Equal(a.SVG, b.SVG) || a.SVGETag != b.SVGETag || a.JSONETag != b.JSONETag {
			t.Errorf("%q renders differently twice", s.Words)
		}
		if other, dup := seen[a.SVGETag]; dup && other != s {
			t.Errorf("%+v and %+v share a picture", other, s)
		}
		seen[a.SVGETag] = s
	}
}

// TestR_VULN_055_NoGreenOutsideAPositiveStatus: green (the grades S, A, B and the tone ok) stands only on a positive status: a grade
// that is good by Q-UI-370's exception, a clean check that is not overdue, a verified signature (Q-UI-96, Q-UI-1511).
func TestR_VULN_055_NoGreenOutsideAPositiveStatus(t *testing.T) {
	positive := map[string]bool{"Checked": true, "Verified · public": true, "Verified · internal": true}
	for _, s := range everyState() {
		green := s.Tone == ToneOK || s.Grade == "S" || s.Grade == "A" || s.Grade == "B"
		ok := positive[s.Words] && s.Tone == ToneOK || s.Grade == "S" || s.Grade == "A" || s.Grade == "B"
		if green && !ok {
			t.Errorf("%q is green", s.Words)
		}
	}
}

// TestR_VULN_055_TheTextFitsItsBox: every text's textLength is its Verdana width, and the light field ends 7 px after the message: the
// box is as wide as its words, whatever font the viewer has.
func TestR_VULN_055_TheTextFitsItsBox(t *testing.T) {
	re := regexp.MustCompile(`<text x="([\d.]+)" y="14" fill="#[0-9a-f]{6}" textLength="([\d.]+)">([^<]*)</text>`)
	wre := regexp.MustCompile(`^<svg xmlns="http://www.w3.org/2000/svg" width="([\d.]+)"`)
	for _, s := range everyState() {
		svg := string(Render(s).SVG)
		texts := re.FindAllStringSubmatch(svg, -1)
		if len(texts) != 2 {
			t.Fatalf("%q has %d texts", s.Words, len(texts))
		}
		x, _ := strconv.ParseFloat(texts[1][1], 64)
		tl, _ := strconv.ParseFloat(texts[1][2], 64)
		w, _ := strconv.ParseFloat(wre.FindStringSubmatch(svg)[1], 64)
		if math.Abs(x+tl+7-w) > 0.15 || tl <= 0 {
			t.Errorf("%q: the message ends at %.1f in a picture %.1f wide", s.Words, x+tl, w)
		}
	}
}

// TestR_VULN_055_EverySymbolIsAsTallAsTheCrest: every glyph a state draws is as tall as the crest's visible box (92 % of 16 px, 14.72 px)
// within a tenth of a pixel and centred on the crest's centre, measured on the outline's bounding box; the crest's box is read from its
// path (y 4 to 96 of 100).
func TestR_VULN_055_EverySymbolIsAsTallAsTheCrest(t *testing.T) {
	ys := numbersOf(drawing.Crest.Path, 1)
	top, bottom := slicesMin(ys), slicesMax(ys)
	if (bottom-top)/100 != crestBox.h || (top+bottom)/200 != crestBox.cy {
		t.Fatalf("the crest's path spans y %v to %v, the box says %v and %v", top, bottom, crestBox.h, crestBox.cy)
	}
	want := symbolSize * crestBox.h
	for name := range drawing.Glyphs {
		var b strings.Builder
		writeGlyph(&b, name, 0, 0, symbolSize, "#000000")
		d := regexp.MustCompile(`d="([^"]+)"`).FindStringSubmatch(b.String())[1]
		gy := numbersOf(d, 1)
		lo, hi := slicesMin(gy), slicesMax(gy)
		if math.Abs(hi-lo-want) > 0.1 || math.Abs((lo+hi)/2-symbolSize*crestBox.cy) > 0.1 {
			t.Errorf("%s spans y %.2f to %.2f (%.2f high), the crest %.2f high centred at %.2f", name, lo, hi, hi-lo, want, symbolSize*crestBox.cy)
		}
	}
}

// numbersOf reads a path's coordinates, every second one from the first (0: x, 1: y). The control points of a curve are counted: they
// lie inside the hull of an outline's extremes for these glyphs, so the box is the outline's within the rounding.
func numbersOf(d string, which int) []float64 {
	var out []float64
	for _, seg := range regexp.MustCompile(`[MLQCZ][^MLQCZ]*`).FindAllString(d, -1) {
		nums := regexp.MustCompile(`-?[\d.]+`).FindAllString(seg[1:], -1)
		for i := which; i < len(nums); i += 2 {
			v, _ := strconv.ParseFloat(nums[i], 64)
			out = append(out, v)
		}
	}
	return out
}

func slicesMin(v []float64) float64 {
	m := math.Inf(1)
	for _, x := range v {
		m = math.Min(m, x)
	}
	return m
}

func slicesMax(v []float64) float64 {
	m := math.Inf(-1)
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}
