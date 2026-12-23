package yamlscan

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// R-GEMS-004 and R-PUB-004: the scan counts every byte that may begin a node, at the end of the document and inside strings and
// comments too.
func TestR_GEMS_004_TheScanCountsTheBytesThatMayBeginANode(t *testing.T) {
	for _, c := range []struct {
		doc  string
		want int
	}{
		{"", 0},
		// an indicator at the end
		{"-", 1},
		{"?", 1},
		{"a:", 1},
		// before white space
		{"a: b", 1},
		{"a:\tb", 1},
		{"a:\r\n", 1},
		{"- a\n- b", 2},
		{"? a\n: b", 2},
		// not before white space or the end
		{"-a", 0},
		{"a:b", 0},
		{"?x", 0},
		// ":" before a flow indicator, but not "-" and "?"
		{"{a:[b]}", 3},
		{"a:}", 1},
		{"a:,", 2},
		{"a:]", 1},
		{"-[", 1},
		{"?,", 1},
		{"-}", 0},
		// before YAML's other line breaks: next line, line separator, paragraph separator
		{"-\u0085-\u2028?\u2029a:\u2028", 4},
		{"-\u00a0-\u2027:é", 0},
		// a text in UTF-16, which the YAML module reads too, counts every byte
		{"\xff\xfe-\x00\n\x00", 6},
		{"\xfe\xff\x00-\x00\n", 6},
		// every ",", "[" and "{"
		{"[a,b]", 2},
		{"{a: b}", 2},
		{"a: [" + strings.Repeat("x,", 9) + "x]", 11},
		// strings and comments are counted
		{`"a, b: c"`, 2},
		{"'[x]'", 1},
		{"# a, b: c", 2},
	} {
		if got := Indicators([]byte(c.doc)); got != c.want {
			t.Errorf("Indicators(%q) = %d, want %d", c.doc, got, c.want)
		}
	}
}

// R-GEMS-004 and R-PUB-004: the YAML module builds at most NodesPerIndicator nodes per indicator besides the root, and the charge is
// above the document's size.
func TestR_GEMS_004_TheTreeIsBoundedByTheScan(t *testing.T) {
	for _, doc := range []string{
		"-", "a:", "[a: b]", "{a: b}", "? a\n: b", "- - - x", `["a":b]`, "{a: [b, {c: d}]}", "a: &x [1]\nb: *x",
		"-\u2028-\u0085-\u2029", "a:\u2028b:\u0085", "\xff\xfe-\x00\n\x00-\x00\n\x00", "\xfe\xff\x00-\x00\n\x00-\x00\n",
	} {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(doc), &n); err != nil {
			t.Fatalf("%q: %v", doc, err)
		}
		nodes := count(&n) - 1 // the document node holds no byte of its own
		if limit := NodesPerIndicator*Indicators([]byte(doc)) + 1; nodes > limit {
			t.Errorf("%q: %d nodes, the scan allows %d", doc, nodes, limit)
		}
		if cost := TreeCost(len(doc), Indicators([]byte(doc))); cost < int64(nodes)*NodeBytes+int64(len(doc)) {
			t.Errorf("%q: charged %d for %d nodes", doc, cost, nodes)
		}
	}
}

func count(n *yaml.Node) int {
	c := 1
	for _, k := range n.Content {
		c += count(k)
	}
	return c
}
