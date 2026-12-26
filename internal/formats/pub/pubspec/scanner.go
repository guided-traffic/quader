package pubspec

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// The YAML module's tree is not the reference's everywhere (testdata/README.md). What the module's scanner makes of a scalar is put right
// here from the source, or the pubspec is refused.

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
