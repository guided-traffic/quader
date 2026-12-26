package pubspec

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// The YAML module's tree is not the reference's everywhere (testdata/README.md). What the module's scanner makes of a scalar is put right
// here from the source, or the pubspec is refused.

// The YAML module ends a line at U+0085, U+2028 and U+2029, as YAML 1.1 has it; Quader reads them as characters like any other. So the
// module reads the document with three private-use characters in their place that the document does not hold, and unmask puts them back.
const (
	wideBreaks   = "\u0085\u2028\u2029"
	privateFirst = '\uE000'
	privateLast  = '\uF8FF'
)

// maskBreaks is doc with those characters replaced, and what puts them back into a scalar; nil where doc holds none.
func maskBreaks(doc []byte) ([]byte, *strings.Replacer, error) {
	s := string(doc)
	if !strings.ContainsAny(s, wideBreaks) {
		return doc, nil, nil
	}
	var used [privateLast - privateFirst + 1]bool
	for _, r := range s {
		if r >= privateFirst && r <= privateLast {
			used[r-privateFirst] = true
		}
	}
	mask, unmask := make([]string, 0, 6), make([]string, 0, 6)
	free := privateFirst
	for _, r := range wideBreaks {
		for free <= privateLast && used[free-privateFirst] {
			free++
		}
		if free > privateLast {
			return nil, nil, invalid("holds a line separator beside every private-use character")
		}
		mask, unmask = append(mask, string(r), string(free)), append(unmask, string(free), string(r))
		free++
	}
	return []byte(strings.NewReplacer(mask...).Replace(s)), strings.NewReplacer(unmask...), nil
}

// flowIndicators refuses the node n, written in a flow collection, beside an indicator that has two readings: a "-" alone, a "?" right
// before the node, and, where only a tag or an anchor stands for the key, a ":" right before the value.
func (w *writer) flowIndicators(n *yaml.Node) error {
	if plain(n) && n.Value == "-" {
		return invalid("line %d holds a - alone in a flow collection", n.Line)
	}
	if off, ok := w.src.offset(n.Line, n.Column); ok && off > 0 && w.src.b[off-1] == '?' {
		return invalid("line %d holds a ? without a space after it in a flow collection", n.Line)
	}
	if !plain(n) || n.Value != "" {
		return nil
	}
	t, err := w.tag(n)
	if err != nil {
		return err
	}
	if b := w.src.b; t.end >= 0 && t.end+1 < len(b) && b[t.end] == ':' && !isBlank(b[t.end+1]) && strings.IndexByte(",[]{}", b[t.end+1]) < 0 {
		return invalid("line %d holds a colon without a space after it in a flow collection", n.Line)
	}
	return nil
}

// blankLines is the text of a plain scalar over several lines: however many blank lines follow each other in it, one line break stays of
// them, where the YAML module writes one for each.
func blankLines(s string) string {
	for strings.Contains(s, "\n\n") {
		s = strings.ReplaceAll(s, "\n\n", "\n")
	}
	return s
}

// plain reports whether n is a scalar written without quotes and not as a block.
func plain(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode &&
		n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0
}

// flowKey reports whether the plain scalar n, an item or a key of a flow collection, is a key whose ":" stands right before a flow
// indicator, as in {a:, b:}. The YAML module takes that ":" into the scalar; Quader reads the key without it, its value null.
func (w *writer) flowKey(n *yaml.Node) (bool, error) {
	if !plain(n) || !strings.HasSuffix(n.Value, ":") {
		return false, nil
	}
	t, err := w.tag(n)
	if err != nil {
		return false, err
	}
	end := t.end + len(n.Value)
	if t.end < 0 || end >= len(w.src.b) || string(w.src.b[t.end:end]) != n.Value {
		return false, invalid("line %d holds a scalar that ends with a colon in a flow collection", n.Line)
	}
	if strings.IndexByte(",[]{}", w.src.b[end]) < 0 {
		return false, nil
	}
	w.keys[n] = struct{}{}
	return true, nil
}

// flowItem writes the item n of a flow sequence where it is such a key: a mapping of the key to null.
func (w *writer) flowItem(n *yaml.Node, depth int) (bool, error) {
	key, err := w.flowKey(n)
	if !key || err != nil {
		return false, err
	}
	if depth+1 > MaxDepth {
		return false, invalid("nests deeper than %d", MaxDepth)
	}
	if w.nodes += 3; w.nodes > MaxNodes {
		return false, invalid("holds more than %d YAML nodes", MaxNodes)
	}
	v, err := w.scalar(n)
	if err != nil {
		return false, err
	}
	if v.kind != kindString {
		return false, invalid("line %d holds a key that is not a string", n.Line)
	}
	w.out = append(w.out, '{')
	w.out = appendString(w.out, v.s)
	w.out = append(w.out, ":null}"...)
	return true, w.sized()
}

// flowValue refuses the value n of a flow mapping where it is such a key: a second ":" in one entry.
func (w *writer) flowValue(n *yaml.Node) error {
	key, err := w.flowKey(n)
	if key {
		return invalid("line %d holds a second colon in one entry of a flow collection", n.Line)
	}
	return err
}

// escapes refuses the double-quoted scalar n where it holds the escape \', which YAML does not know and the YAML module reads.
func (w *writer) escapes(n *yaml.Node, t tagInfo) error {
	if n.Style&yaml.DoubleQuotedStyle == 0 || t.end < 0 || t.end >= len(w.src.b) {
		return nil
	}
	for b := w.src.b[t.end+1:]; len(b) > 1 && b[0] != '"'; b = b[1:] {
		if b[0] == '\\' {
			if b[1] == '\'' {
				return invalid("line %d holds the escape \\' in a double-quoted scalar", n.Line)
			}
			b = b[1:]
		}
	}
	return nil
}

// endsWithTheFile reports whether the last line of the block scalar n, which its header does not strip, ends with the file instead of a
// line break. Quader ends that line as any other; the YAML module leaves the break out.
func (w *writer) endsWithTheFile(n *yaml.Node, t tagInfo) (bool, error) {
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0 || n.Value == "" || strings.HasSuffix(n.Value, "\n") {
		return false, nil
	}
	b := w.src.b
	if t.end < 0 || t.end >= len(b) || b[t.end] != '|' && b[t.end] != '>' {
		return false, invalid("line %d holds a block scalar Quader does not read", n.Line)
	}
	for _, c := range b[t.end+1:] {
		switch {
		case c == '-':
			return false, nil
		case c != '+' && !isDigit(c):
			return true, nil
		}
	}
	return true, nil
}
