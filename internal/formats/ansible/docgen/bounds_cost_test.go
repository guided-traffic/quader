package docgen

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// TestR_ANS_051_ManyFragmentsOfOneEntryMergeInLinearTime: an entry can name thousands of different fragments, each an attribute of one file.
// Every merge copied what the entry held so far, so 4,000 fragments of a few bytes took 1.6 s. The test compares 250 with 2,000 (growth),
// 150 KiB of source.
func TestR_ANS_051_ManyFragmentsOfOneEntryMergeInLinearTime(t *testing.T) {
	run := func(n int) func() {
		var src, names strings.Builder
		src.WriteString("class ModuleDocFragment:\n")
		for i := range n {
			fmt.Fprintf(&src, "    A%d = '{options: {o%d: }, attributes: {a%d: }, notes: [n], requirements: [r%d]}'\n", i, i, i, i)
			fmt.Fprintf(&names, "acme.tools.f.a%d,", i)
		}
		mod := "DOCUMENTATION = '''\nmodule: m\nextends_documentation_fragment: [" + names.String() + "]\n'''\n"
		return func() {
			g := NewGenerator(t.Context(), DefaultLimits())
			for _, m := range []Member{{"plugins/doc_fragments/f.py", []byte(src.String())}, {"plugins/modules/m.py", []byte(mod)}} {
				if _, ok := g.Wants(m.Path, int64(len(m.Body))); !ok {
					t.Fatalf("%s is not wanted", m.Path)
				}
				g.Add(m)
			}
			if set, err := g.Build("", "acme.tools"); err != nil || len(set.Warnings) != 0 || !strings.Contains(string(set.Entries[1].Doc), fmt.Sprintf(`"name":"o%d"`, n-1)) {
				t.Fatalf("the last fragment is not merged: %v", set.Warnings)
			}
		}
	}
	growth(t, "the fragments of an entry", run(2_000/growthFactor), run(2_000))
}

// TestR_ANS_053_AURLWithTrailingParenthesesConvertsInLinearTime: the parentheses of a URL were counted again for each one stripped from its
// end: 256 KiB took 1.4 s, sixteen times as long for four times the input. 16 KiB against 128 KiB.
func TestR_ANS_053_AURLWithTrailingParenthesesConvertsInLinearTime(t *testing.T) {
	text := func(n int) string { return "http://a" + strings.Repeat(")", n) }
	small, big := text(128<<10/growthFactor), text(128<<10)
	growth(t, "a URL with trailing parentheses", func() { mdInline(small) }, func() { mdInline(big) })
	for in, want := range map[string]string{
		"http://a)))":             "http://a",
		"http://a/b_(c))).":       "http://a/b_(c)",
		"http://a/(b)).,)":        "http://a/(b)",
		"http://a/((b)":           "http://a/((b)",
		"https://a/x?y=(z)!) and": "https://a/x?y=(z)",
	} {
		if got := bareURL(in); got != want {
			t.Errorf("bareURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR_ANS_053_ACutChangelogKeepsItsValidPrefixInLinearTime: a changelog past the bound is cut to its valid UTF-8 prefix, whose search
// read the text again for each byte it dropped. 16 KiB against 128 KiB, the invalid byte in the middle, where that cost most.
func TestR_ANS_053_ACutChangelogKeepsItsValidPrefixInLinearTime(t *testing.T) {
	text := func(n int) []byte { return []byte(strings.Repeat("a", n/2) + "\xff" + strings.Repeat("a", n/2)) }
	small, big := text(128<<10/growthFactor), text(128<<10)
	growth(t, "the valid prefix", func() { validPrefix(small) }, func() { validPrefix(big) })
	for in, want := range map[string]string{
		"": "", "aä€": "aä€", "aä\xe2\x82": "aä", "a\xffb": "a", "\xff": "", "a\ufffdb": "a\ufffdb",
	} {
		if got := validPrefix([]byte(in)); got != want {
			t.Errorf("validPrefix(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestR_ANS_034_YAMLDenserThanItsNodeBoundIsRefusedBeforeItIsParsed: the texts are no valid YAML, so the refusal of the bound, not the
// parser's, shows that no tree was built. Prose with more punctuation than nodes stays readable. 80 KiB at most.
func TestR_ANS_034_YAMLDenserThanItsNodeBoundIsRefusedBeforeItIsParsed(t *testing.T) {
	if _, err := newRoom(t.Context()).parseYAMLWithin("["+strings.Repeat(",", 20), 10); !errors.Is(err, errYAMLRefused) {
		t.Errorf("21 indicators under a bound of 10 nodes: %v", err)
	}
	if _, err := newRoom(t.Context()).parseYAMLWithin("["+strings.Repeat(",", 19), 10); err == nil || errors.Is(err, errYAMLRefused) {
		t.Errorf("20 indicators under a bound of 10 nodes were not left to the parser: %v", err)
	}
	if _, err := newRoom(t.Context()).parseYAMLExpanded("[" + strings.Repeat(",", 2*maxYAMLNodes)); !errors.Is(err, errYAMLRefused) {
		t.Errorf("argument specs past the bound: %v", err)
	}
	if n, err := newRoom(t.Context()).parseYAMLWithin("a: one, two, three, four, five, six, seven, eight, nine, ten, eleven", 10); err != nil || text(member(n, "a")) == "" {
		t.Errorf("prose was refused: %v", err)
	}
}
