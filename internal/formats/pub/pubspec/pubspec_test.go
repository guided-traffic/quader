package pubspec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// refusedHere are the documents of testdata/dartyaml.json with a JSON that Parse refuses: the YAML module refuses a %YAML 1.2 directive and
// a flow collection right after a key's colon, and it reads a few tags, the name of an anchor with another character than a letter, a digit,
// "-" or "_", and in a flow collection a "?" or a ":" without a space otherwise than Dart's scanner; a tag of a %TAG handle or with an
// escape is refused rather than resolved, and so is a key over several lines after a "?". Each is a refusal, never another JSON.
var refusedHere = map[string]string{
	"%YAML 1.2\n---\na: 1\n":                          "is not YAML",
	"a: !foo_bar y\n":                                 "holds a tag Quader does not read",
	"%TAG !e! tag:yaml.org,2002:\n---\na: !e!int 5\n": "needs a %TAG directive",
	"a: !!in%74 5\n":                                  "holds an escaped tag",
	"a: [!!str, 1]\n":                                 "holds a tag Quader does not read",
	"a: {b: !, c: 1}\n":                               "is not YAML",
	"a: &x!y 1\n":                                     "is not YAML",
	"a: {b:[1]}\n":                                    "is not YAML",
	"a: [?b]\n":                                       "holds a ? without a space",
	"a: {?b: 1}\n":                                    "holds a ? without a space",
	"a: [?\"b\"]\n":                                   "holds a ? without a space",
	"a: {!!str :b}\n":                                 "holds a colon without a space",
	"a: &x b\nc: [d, ?*x]\n":                          "holds a ? without a space",
	"a: [?#\n  b]\n":                                  "holds a ? without a space",
	"a: &x:y b\n":                                     "holds the name of an anchor",
	"a: {? b\n  c}\n":                                 "holds a key over several lines",
}

// R-PUB-004: every document of testdata/dartyaml.json, which loadYaml of the pinned Dart SDK's YAML reader and Dart's jsonEncode read
// (testdata/README.md), is written as the same JSON, byte for byte, where they make a mapping of it, and refused where they refuse it,
// make no mapping or make one JSON cannot hold: YAML's null, booleans and numbers by the loader's rules, the non-specific and
// YAML's own tags, keys, aliases, block scalars, flow collections, strings and numbers as jsonEncode writes them.
func TestR_PUB_004_ThePubspecAsDartReadsIt(t *testing.T) {
	b, err := os.ReadFile("testdata/dartyaml.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ YAML, JSON, Error string }
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 377 {
		t.Fatalf("%d cases", len(cases))
	}
	for _, c := range cases {
		_, w, err := convert([]byte(c.YAML))
		mapping := c.Error == "" && strings.HasPrefix(c.JSON, "{")
		switch why, refused := refusedHere[c.YAML]; {
		case refused:
			if err == nil || !strings.Contains(err.Error(), why) {
				t.Errorf("%q: %v, want a refusal that %s", c.YAML, err, why)
			}
		case mapping && err != nil:
			t.Errorf("%q: %v, want %s", c.YAML, err, c.JSON)
		case mapping && string(w.out) != c.JSON:
			t.Errorf("%q:\n got %s\nwant %s", c.YAML, w.out, c.JSON)
		case !mapping && err == nil:
			t.Errorf("%q: %s, want a refusal (Dart: %s%s)", c.YAML, w.out, c.JSON, c.Error)
		case !mapping && !isInvalid(err):
			t.Errorf("%q: %v, want pub_invalid_archive", c.YAML, err)
		}
	}
}

func isInvalid(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Code == errs.CodePubInvalidArchive && e.Status() == 422
}

// refused asserts that Parse refuses doc as pub_invalid_archive with a detail that holds want.
func refused(t *testing.T, name string, doc []byte, want string) {
	t.Helper()
	_, err := Parse(context.Background(), doc)
	if !isInvalid(err) || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: %v, want pub_invalid_archive with %q", name, err, want)
	}
}

func parsed(t *testing.T, name string, doc []byte) Pubspec {
	t.Helper()
	p, err := Parse(context.Background(), doc)
	if err != nil {
		t.Errorf("%s: %v", name, err)
	}
	return p
}

const head = "name: acme\nversion: 1.0.0\n"

// R-PUB-004: the identity and the environment are read from the pubspec; a pubspec without a name or a version as a string, or that is
// no mapping, is refused.
func TestR_PUB_004_TheIdentityIsThePubspecs(t *testing.T) {
	p := parsed(t, "a pubspec", []byte("\uFEFFname: acme_core\nversion: 1.2.3+4\nenvironment:\n  sdk: ^3.9.0\n  flutter: '>=3.35.0'\n"))
	if p.Name != "acme_core" || p.Version != "1.2.3+4" || p.SDK != "^3.9.0" || p.Flutter != ">=3.35.0" {
		t.Errorf("%+v", p)
	}
	if want := `{"name":"acme_core","version":"1.2.3+4","environment":{"sdk":"^3.9.0","flutter":">=3.35.0"}}`; string(p.JSON) != want {
		t.Errorf("%s", p.JSON)
	}
	if p := parsed(t, "an environment of no strings", []byte(head+"environment:\n  sdk: 3\n")); p.SDK != "" || p.Flutter != "" {
		t.Errorf("%+v", p)
	}
	for name, c := range map[string]struct{ doc, want string }{
		"no name":            {"version: 1.0.0\n", "names no name"},
		"no version":         {"name: acme\n", "names no version"},
		"a version number":   {"name: acme\nversion: 1.0\n", "has a version that is no string"},
		"an empty name":      {"name: ''\nversion: 1.0.0\n", "has a name that is no string"},
		"a list":             {"- name\n", "is not a mapping"},
		"nothing":            {"", "is not a mapping"},
		"a comment":          {"# nothing\n", "is not a mapping"},
		"two documents":      {head + "---\n" + head, "more than one YAML document"},
		"not YAML":           {"name: [acme\n", "is not YAML"},
		"a duplicate key":    {head + "name: other\n", `names the key "name" twice`},
		"a key not a string": {head + "1: x\n", "a key that is not a string"},
		".nan":               {head + "x: .nan\n", "no JSON form (NaN)"},
		"1e400":              {head + "x: 1e400\n", "no JSON form (Infinity)"},
		"!!binary":           {head + "x: !!binary aGk=\n", "which is no !!binary"},
		"!!int x":            {head + "x: !!int x\n", "which is no !!int"},
		"!!set":              {head + "x: !!set {a}\n", "the tag !!set on a mapping"},
		"a verbatim tag":     {head + "x: !<tag:yaml.org,2002:str> y\n", "verbatim tag"},
		"an unknown anchor":  {head + "x: *y\n", "is not YAML"},
		"not UTF-8":          {head + "x: \"\xff\"\n", "is not YAML"},
	} {
		refused(t, name, []byte(c.doc), c.want)
	}
}

// R-PUB-004: pubspec.yaml is read to MaxBytes; the scan of indicators refuses more than MaxNodes before a tree is built.
func TestR_PUB_004_TheSizeIsBounded(t *testing.T) {
	doc := []byte(head + "# ")
	doc = append(doc, strings.Repeat("x", MaxBytes-len(doc)-1)+"\n"...)
	parsed(t, "a pubspec of 256 KiB", doc)
	refused(t, "a pubspec of 256 KiB and a byte", append(doc, ' '), "is larger than 262144 bytes")
	refused(t, "more indicators than nodes", []byte(head+"# "+strings.Repeat(",", MaxNodes+1)), "more than 100000 YAML nodes")
}

// R-PUB-004: the tree holds at most MaxNodes nodes, an alias counted as the nodes it stands for. The edge is reached with aliases, so
// the YAML module builds a tree of a few thousand nodes.
func TestR_PUB_004_TheNodesAreBounded(t *testing.T) {
	doc := func(pad int) []byte {
		return []byte(head + "a: &a [" + strings.TrimSuffix(strings.Repeat("1,", 1500), ",") + "]\nl: [" +
			strings.TrimSuffix(strings.Repeat("*a,", MaxAliasUses), ",") + "]\np: [" + strings.TrimSuffix(strings.Repeat("1,", pad), ",") + "]\n")
	}
	_, w, err := convert(doc(0))
	if err != nil {
		t.Fatal(err)
	}
	pad := MaxNodes - w.nodes // each item of p is one node more
	if _, w, err := convert(doc(pad)); err != nil || w.nodes != MaxNodes {
		t.Errorf("100,000 nodes: %v", err)
	}
	refused(t, "100,001 nodes", doc(pad+1), "more than 100000 YAML nodes")
	// The laughs: each anchor is used ten times, and each level stands for ten of the one before.
	var b strings.Builder
	b.WriteString(head + "a0: &a0 [x, x, x, x, x, x, x, x, x, x]\n")
	for i := 1; i < 9; i++ {
		fmt.Fprintf(&b, "a%d: &a%d [%s]\n", i, i, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*a%d, ", i-1), 10), ", "))
	}
	refused(t, "the laughs", []byte(b.String()), `uses the anchor "a0" more than 64 times`)
}

func nested(depth int) []byte {
	return []byte(head + "d: " + strings.Repeat("[", depth-1) + strings.Repeat("]", depth-1) + "\n")
}

// R-PUB-004: mappings and sequences nest at most MaxDepth deep, the pubspec's own mapping the first.
func TestR_PUB_004_TheDepthIsBounded(t *testing.T) {
	parsed(t, "a depth of 32", nested(MaxDepth))
	refused(t, "a depth of 33", nested(MaxDepth+1), "nests deeper than 32")
	refused(t, "a depth of 40", nested(40), "nests deeper than 32")
	refused(t, "an anchor in itself", []byte(head+"a: &a [*a]\n"), `uses the anchor "a" within the collection it stands on`)
	refused(t, "a key of its own at the bound", []byte(head+"d: "+strings.Repeat("[", MaxDepth-1)+"b:"+strings.Repeat("]", MaxDepth-1)+"\n"),
		"nests deeper than 32")
}

// R-PUB-004: an anchor is used at most MaxAliasUses times.
func TestR_PUB_004_AliasesAreBounded(t *testing.T) {
	uses := func(n int) []byte {
		return []byte(head + "a: &a x\nl: [" + strings.TrimSuffix(strings.Repeat("*a, ", n), ", ") + "]\n")
	}
	p := parsed(t, "64 uses", uses(MaxAliasUses))
	if !strings.HasSuffix(string(p.JSON), `"l":[`+strings.TrimSuffix(strings.Repeat(`"x",`, MaxAliasUses), ",")+"]}") {
		t.Errorf("%s", p.JSON)
	}
	refused(t, "65 uses", uses(MaxAliasUses+1), `uses the anchor "a" more than 64 times`)
	refused(t, "65 uses as keys", []byte(head+"k: &k key\nl: ["+strings.TrimSuffix(strings.Repeat("{*k : 1}, ", MaxAliasUses+1), ", ")+"]\n"),
		"more than 64 times")
}

// R-PUB-004: a scalar, a key included, holds at most MaxScalarBytes bytes.
func TestR_PUB_004_ScalarsAreBounded(t *testing.T) {
	long := strings.Repeat("x", MaxScalarBytes)
	parsed(t, "a scalar of 64 KiB", []byte(head+"s: "+long+"\n"))
	refused(t, "a scalar of 64 KiB and a byte", []byte(head+"s: "+long+"x\n"), "a scalar longer than 65536 bytes")
	refused(t, "a key of 64 KiB and a byte", []byte(head+"? "+long+"x\n: s\n"), "a scalar longer than 65536 bytes")
}

// R-PUB-004: the JSON holds at most MaxJSONBytes bytes; aliases of one long scalar reach it from a small pubspec.
func TestR_PUB_004_TheJSONIsBounded(t *testing.T) {
	doc := func(pad int) []byte {
		return []byte(head + "s: &s " + strings.Repeat("x", 60<<10) + "\nl: [" + strings.TrimSuffix(strings.Repeat("*s, ", 16), ", ") +
			"]\np: y" + strings.Repeat("y", pad) + "\n")
	}
	_, w, err := convert(doc(0))
	if err != nil {
		t.Fatal(err)
	}
	pad := MaxJSONBytes - len(w.out)
	if p := parsed(t, "a JSON of 1 MiB", doc(pad)); len(p.JSON) != MaxJSONBytes {
		t.Errorf("%d bytes of JSON", len(p.JSON))
	}
	refused(t, "a JSON of 1 MiB and a byte", doc(pad+1), "more than 1048576 bytes as JSON")
}

// R-PUB-004: a line separator is a character of the pubspec, not a line's end: it is read back whatever else the document holds, and
// refused where every character that could stand in for it is used.
func TestR_PUB_004_ALineSeparatorIsACharacter(t *testing.T) {
	var all strings.Builder
	for r := privateFirst; r <= privateLast; r++ {
		all.WriteRune(r)
	}
	private := all.String()
	three := strings.TrimSuffix(private, "\uF8FD\uF8FE\uF8FF")
	p := parsed(t, "three characters free", []byte(head+"d: "+three+"\u0085\u2028\u2029x\n"))
	if want := `{"name":"acme","version":"1.0.0","d":"` + three + "\u0085\u2028\u2029x\"}"; string(p.JSON) != want {
		t.Errorf("%q", p.JSON)
	}
	refused(t, "none free", []byte(head+"d: "+private+"\u2028\n"), "every private-use character")
}

type charger struct {
	n        int64
	released bool
	err      error
}

func (c *charger) ChargeWork(_ context.Context, n int64) (func(), error) {
	c.n = n
	return func() { c.released = true }, c.err
}

// R-PUB-004: the tree's cost is charged to the request's memory guard and released after the read; a refusal of the guard passes
// through.
func TestR_PUB_004_TheTreeIsCharged(t *testing.T) {
	c := &charger{}
	doc := []byte(head + "l: [1, 2]\n")
	if _, err := Parse(workmem.With(context.Background(), c), doc); err != nil {
		t.Fatal(err)
	}
	if c.n != ParseCost(len(doc), yamlscan.Indicators(doc)) || !c.released {
		t.Errorf("charged %d, released %v", c.n, c.released)
	}
	refusal := errs.E(errs.Unavailable, "memory", "no room")
	if _, err := Parse(workmem.With(context.Background(), &charger{err: refusal}), doc); !errors.Is(err, refusal) {
		t.Errorf("%v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Parse(ctx, doc); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended context: %v", err)
	}
}

// R-PUB-004: whatever the bytes, Parse answers a pubspec with JSON or pub_invalid_archive, and never panics.
func FuzzR_PUB_004_Parse(f *testing.F) {
	f.Add([]byte(head + "x: [! 1, !!str 2, &a {b: *a}]\n"))
	f.Add([]byte(head + "x: !!float 1\n"))
	f.Add([]byte(head + "? !!int\n: 0o-7\n"))
	f.Add([]byte(head + "x: {a:, b :, ? c, d: [e:]}\ny: &y >+\n  \u2028\"\\'"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		p, err := Parse(context.Background(), doc)
		if err != nil {
			if !isInvalid(err) {
				t.Fatalf("%v", err)
			}
			return
		}
		if !json.Valid(p.JSON) || len(p.JSON) > MaxJSONBytes {
			t.Fatalf("%q", p.JSON)
		}
	})
}

// TestR_PUB_004_TheScannersRulesReadThePartsOfANodeOnce: what stands before a node of a flow collection, and between a key and its ":", is
// read once, however often aliases repeat the node. In process, two documents of under 4 KiB; it counts bytes and measures no time.
func TestR_PUB_004_TheScannersRulesReadThePartsOfANodeOnce(t *testing.T) {
	comments := "\n" + strings.Repeat("# a comment\n", 100)
	uses := func(anchor string) string {
		return "[" + strings.TrimSuffix(strings.Repeat("*"+anchor+", ", MaxAliasUses-1), ", ") + "]\n"
	}
	for what, node := range map[string]string{
		"an item":           comments + " b",
		"a key and its ':'": `? "b" ` + comments + " : c",
	} {
		doc := "x: &x [&y [" + node + "]]\ny: " + uses("x") + "z: " + uses("y")
		_, w, err := convert([]byte(doc))
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if w.src.steps < len(comments) || w.src.steps > 4*len(doc) {
			t.Errorf("%s: %d bytes stepped over in a document of %d, want at most four times as many", what, w.src.steps, len(doc))
		}
	}
}
