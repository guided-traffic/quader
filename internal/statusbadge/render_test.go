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

// approved are the states of the sheet, by the sheet's names: every look the owner approved on 2027-01-01 (Q-VULN-14900), drawn once by
// the script of his sheet and once by this package. "v-na-queued" has the words of a state the installation tells only who signs in.
var approved = map[string]State{
	"v-s":            Vulnerabilities(Grade{Letter: "S", State: "checked"}),
	"v-a":            Vulnerabilities(Grade{Letter: "A", Open: Counts{Low: 4}, State: "checked"}),
	"v-b":            Vulnerabilities(Grade{Letter: "B", Open: Counts{Medium: 45}, State: "checked"}),
	"v-c":            Vulnerabilities(Grade{Letter: "C", Open: Counts{High: 120}, State: "checked"}),
	"v-d":            Vulnerabilities(Grade{Letter: "D", Open: Counts{Critical: 2}, State: "checked"}),
	"v-e":            Vulnerabilities(Grade{Letter: "E", Open: Counts{Critical: 13}, State: "checked"}),
	"v-eol":          Vulnerabilities(Grade{Letter: "C", EndOfLife: EndOfLifeOS, State: "checked"}),
	"v-na-queued":    {Check: CheckVulnerabilities, Grade: "N/A", Words: "N/A · Queued"},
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

// TestR_VULN_055_ThePicturesAreTheApprovedSheets: every state renders the approved sheet's bytes exactly, so a changed measure, colour
// or word is a changed sheet, which the owner approves. Microseconds per picture, the sheet's 23 pictures of about 2 KB.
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
		{Letter: "C", EndOfLife: EndOfLifeRuntime},
		{Letter: "D", Open: Counts{Critical: 5}},
		{Letter: "E", Open: Counts{Critical: 99999}},
	} {
		out = append(out, Vulnerabilities(g))
	}
	for _, st := range []string{"checked", "pending", "not_checked", "not_an_image", "no_packages", "format_not_scanned", "queued", "off_repository"} {
		out = append(out, Vulnerabilities(Grade{Letter: "N/A", State: st}))
	}
	for _, r := range looks.Malware {
		out = append(out, State{Check: CheckMalware, Tone: r.Tone, Words: r.Words})
	}
	for _, r := range looks.Signature {
		out = append(out, Signature(r.State, ""))
	}
	return out
}

// TestR_VULN_055_EveryPictureIsAnInertImageOfItsWords: every state's SVG parses as XML, is an image named by its words (role, aria-label,
// title), holds only the elements of the drawing (no script, no foreign object, no reference outside itself, no event attribute, one
// filter that blurs and loads nothing), and
// its JSON is the badge service's document of the same words. A word that is no number, digit or word of the table never reaches it.
func TestR_VULN_055_EveryPictureIsAnInertImageOfItsWords(t *testing.T) {
	allowed := map[string]bool{
		"svg": true, "title": true, "rect": true, "g": true, "text": true, "linearGradient": true, "stop": true, "clipPath": true, "filter": true,
		"feGaussianBlur": true,
	}
	// The references of the drawing, each to an element of the picture itself: the clip, the gradient and the shadow's blur.
	inside := map[string]string{"url(#r)": "clip-path", "url(#s)": "fill", "url(#b)": "filter"}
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
					strings.Contains(v, "url(") && inside[v] != a.Name.Local {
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

// fieldRe reads the two fields of a picture: the label's width, the state's place, width and colour.
var fieldRe = regexp.MustCompile(`<rect width="([\d.]+)" height="20" fill="#555"/><rect x="([\d.]+)" width="([\d.]+)" height="20" fill="(#[0-9a-f]{6})"/>`)

// TestR_VULN_055_EveryStatesColour: the field of every state has the colour the owner approved, and the endpoint document names the same
// one, for N/A and "not found" too. Green (the grades S, A, B and the tone ok) stands only on a positive status: a grade that is good by
// Q-UI-370's exception, a clean check that is not overdue, a verified signature (Q-UI-96, Q-UI-1511).
func TestR_VULN_055_EveryStatesColour(t *testing.T) {
	const good, b, warn, d, bad, neutral = "#22863a", "#5a8a00", "#a87400", "#c8561c", "#c9372c", "#6e7781"
	grades := map[string]string{"S": good, "A": good, "B": b, "C": warn, "D": d, "E": bad, "N/A": neutral}
	rows := map[Check]map[string]string{
		CheckMalware: {
			"checked-current": good, "checked-older": good, "checked-due": good, "checked-overdue": warn, "checked": neutral, "malware": bad,
			"not-checkable": warn, "unchecked": neutral, "released": neutral,
		},
		CheckSignature: {
			"verified_public": good, "verified_internal": good, "untrusted": neutral, "untrusted-signer_blocked": neutral, "untrusted-expired": neutral,
			"invalid": bad, "none": neutral,
		},
	}
	check := func(name string, s State, want string) {
		t.Helper()
		p := Render(s)
		f := fieldRe.FindSubmatch(p.SVG)
		if f == nil || string(f[4]) != want {
			t.Errorf("%s: the field is not %s: %s", name, want, p.SVG)
		}
		if doc := `"color":"` + want[1:] + `"`; !bytes.Contains(p.JSON, []byte(doc)) {
			t.Errorf("%s: the document has no %s: %s", name, doc, p.JSON)
		}
	}
	for g, want := range grades {
		check(g, Vulnerabilities(Grade{Letter: g, State: "checked"}), want)
	}
	for c, table := range map[Check][]lookRow{CheckMalware: looks.Malware, CheckSignature: looks.Signature} {
		if len(table) != len(rows[c]) {
			t.Errorf("%s has %d states, the test names %d", c, len(table), len(rows[c]))
		}
		for _, r := range table {
			check(r.State, State{Check: c, Tone: r.Tone, Words: r.Words}, rows[c][r.State])
		}
	}
	for _, c := range Checks() {
		check("not found", NotFound(c), neutral)
	}
}

// TestR_VULN_055_TheTextFitsItsBox: every text and its two shadows have the text's Verdana width as their textLength and stand centred in
// their box, 5 px from the edges of the field: the field is as wide as its words, whatever font the viewer has.
func TestR_VULN_055_TheTextFitsItsBox(t *testing.T) {
	re := regexp.MustCompile(`<text x="(\d+)" textLength="(\d+)" y="1[45]0" [^>]*>([^<]*)</text>`)
	number := func(b []byte) float64 {
		v, err := strconv.ParseFloat(string(b), 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, s := range everyState() {
		svg := Render(s).SVG
		f, texts := fieldRe.FindSubmatch(svg), re.FindAllSubmatch(svg, -1)
		if f == nil || len(texts) != 6 {
			t.Fatalf("%q has %d texts: %s", s.Words, len(texts), svg)
		}
		label, left, right := number(f[1]), number(f[2]), number(f[3])
		if label != left || !bytes.HasPrefix(svg, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="`+num(r1(left+right))+`" height="20"`)) {
			t.Errorf("%q: the fields of %v and %v do not fill the picture: %s", s.Words, label, right, svg)
		}
		for i, text := range texts {
			words, from, to := s.Check.Label(), float64(labelX), left-textRoom
			if i >= 3 {
				words, from, to = s.Words, left+textRoom, left+right-textRoom
			}
			x, tl := number(text[1])/textScale, number(text[2])/textScale
			if string(text[3]) != words || math.Abs(tl-width(words)) > 0.001 || math.Abs(x-tl/2-from) > 0.06 || math.Abs(x+tl/2-to) > 0.06 {
				t.Errorf("%q: the text %q spans %.2f to %.2f, its box %.2f to %.2f", s.Words, text[3], x-tl/2, x+tl/2, from, to)
			}
		}
	}
}
