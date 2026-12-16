package docssearch

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestR_AGENT_018_FuseOrdersByWeightedReciprocalRank: a chunk's score is the sum of weight / (60 + rank) over the rankings that
// hold it; the name ranking's weight 2 puts the chunk that holds the name first although the vector ranks it third, a chunk both
// rankings hold beats one only the vector ranks first, and a tie falls to the lower id.
func TestR_AGENT_018_FuseOrdersByWeightedReciprocalRank(t *testing.T) {
	vector := Ranked{IDs: []int64{10, 11, 12, 13}, Weight: VectorWeight}
	names := Ranked{IDs: []int64{12, 11}, Weight: NameWeight}
	// 12: 2/61 + 1/63; 11: 2/62 + 1/62; 10: 1/61; 13: 1/64.
	if got, want := Fuse(vector, names), []int64{12, 11, 10, 13}; !slices.Equal(got, want) {
		t.Errorf("fused %v, want %v", got, want)
	}
	if got, want := Fuse(vector, Ranked{}), []int64{10, 11, 12, 13}; !slices.Equal(got, want) {
		t.Errorf("without names %v, want the vector's order %v", got, want)
	}
	if got, want := Fuse(Ranked{IDs: []int64{7}, Weight: 1}, Ranked{IDs: []int64{3}, Weight: 1}), []int64{3, 7}; !slices.Equal(got, want) {
		t.Errorf("a tie gave %v, want %v", got, want)
	}
}

// TestR_AGENT_018_NamesAreFlagsKeysCodesAndHeaders: the words of a query that the name ranking searches are command-line flags,
// words with an underscore or a dot between letters or digits, and X- headers, each once and without the punctuation around them;
// plain words and hyphenated German compounds are none.
func TestR_AGENT_018_NamesAreFlagsKeysCodesAndHeaders(t *testing.T) {
	for q, want := range map[string][]string{
		"What does the error code managed_by_config mean?":           {"managed_by_config"},
		"Wofür ist highAvailability.enforce im Helm-Chart?":          {"highAvailability.enforce"},
		"When do I need the --key-ring flag, or `--key-ring`?":       {"--key-ring"},
		"Was macht der Header X-Quader-Replica?":                     {"X-Quader-Replica"},
		"How do I set QUADER_DATABASE_POOL_MAX_CONNS.":               {"QUADER_DATABASE_POOL_MAX_CONNS"},
		"Wie ändere ich die Upstream-URL eines Remote-Repositories?": nil,
		"How do I configure npm to install packages?":                nil,
	} {
		if got := Names(q); !slices.Equal(got, want) {
			t.Errorf("Names(%q) = %q, want %q", q, got, want)
		}
	}
	if got := Names(strings.Repeat("a_b c_d e_f g_h i_j k_l m_n o_p q_r ", 2)); len(got) != MaxNames {
		t.Errorf("%d names, at most %d", len(got), MaxNames)
	}
}

// TestR_AGENT_018_SearchArgumentsAndSnippetsAreBounded: a query of 1 to 512 characters and a limit of 1 to 10 (5 when left out)
// pass, anything else is ErrInvalidArgument; a snippet is the text's white space collapsed and at most 600 characters, cut at a word
// with an ellipsis.
func TestR_AGENT_018_SearchArgumentsAndSnippetsAreBounded(t *testing.T) {
	for _, c := range []struct {
		args SearchArgs
		want int
	}{
		{SearchArgs{Query: "token"}, DefaultLimit},
		{SearchArgs{Query: "token", Limit: 1}, 1},
		{SearchArgs{Query: strings.Repeat("ä", MaxQueryChars), Limit: MaxLimit}, MaxLimit},
	} {
		if got, err := checkSearch(c.args); err != nil || got != c.want {
			t.Errorf("%d characters, limit %d: %d, %v", utf8.RuneCountInString(c.args.Query), c.args.Limit, got, err)
		}
	}
	for _, a := range []SearchArgs{
		{Query: ""},
		{Query: "  \n"},
		{Query: strings.Repeat("a", MaxQueryChars+1)},
		{Query: "a", Limit: -1},
		{Query: "a", Limit: MaxLimit + 1},
		{Query: "\xff"},
	} {
		if _, err := checkSearch(a); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%q, limit %d: %v, want ErrInvalidArgument", a.Query, a.Limit, err)
		}
	}
	if got := Snippet("a  table\n| cell |\n"); got != "a table | cell |" {
		t.Errorf("snippet %q", got)
	}
	long := strings.Repeat("Wörter ", 200)
	got := Snippet(long)
	if n := utf8.RuneCountInString(got); n > MaxSnippetChars || n < MaxSnippetChars-10 || !strings.HasSuffix(got, "Wörter…") {
		t.Errorf("a snippet of %d characters: %q", n, got)
	}
}

// TestR_AGENT_018_ALongPageIsCutAtAHeading: read_page's Markdown is at most 64 KiB; a longer page is cut before the last heading
// that leaves room for the closing line, which names the sections left out with their anchors; a section without a heading to cut
// at is cut at a blank line and says how much of it was left out.
func TestR_AGENT_018_ALongPageIsCutAtAHeading(t *testing.T) {
	var b strings.Builder
	var sections []Section
	b.WriteString("# Reference\n\nAll keys.\n\n")
	for i := range 40 {
		start := b.Len()
		fmt.Fprintf(&b, "## Key %d\n\n%s\n\n", i, strings.Repeat("text ", 400))
		sections = append(sections, Section{Anchor: fmt.Sprintf("key-%d", i), Heading: fmt.Sprintf("Key %d", i), Level: 2, Start: start})
	}
	md := b.String()
	for i := range sections {
		sections[i].End = len(md)
		if i+1 < len(sections) {
			sections[i].End = sections[i+1].Start
		}
	}
	if got := Cut(md, sections[3].Start, sections[3].End, sections); got != md[sections[3].Start:sections[3].End] {
		t.Error("a section under the bound was changed")
	}
	got := Cut(md, 0, len(md), sections)
	if len(got) > MaxPageBytes {
		t.Fatalf("%d bytes, more than %d", len(got), MaxPageBytes)
	}
	body, note, ok := strings.Cut(got, "\n\n> Left out")
	if !ok || !strings.HasPrefix(md, body) {
		t.Fatalf("no closing line, or the text before it is not the page's start: %q", got[len(got)-200:])
	}
	next := sections[strings.Count(body, "\n## ")]
	if !strings.HasPrefix(md[len(body):], "\n\n## "+next.Heading) || !strings.Contains(note, `"`+next.Heading+`" (#`+next.Anchor+`)`) ||
		!strings.Contains(note, `"Key 39" (#key-39)`) {
		t.Errorf("cut before %q, the note %q", next.Heading, note)
	}

	huge := "## Huge\n\n" + strings.Repeat(strings.Repeat("word ", 20)+"\n\n", 1000)
	got = Cut(huge, 0, len(huge), []Section{{Anchor: "huge", Heading: "Huge", Level: 2, Start: 0, End: len(huge)}})
	if len(got) > MaxPageBytes || !strings.Contains(got, "> Left out: the rest of this section") {
		t.Errorf("%d bytes, ending %q", len(got), got[len(got)-120:])
	}
}
