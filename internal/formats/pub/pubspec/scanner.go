package pubspec

import (
	"bytes"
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
	if at := w.opened(n); at >= 0 && !isBlank(w.src.b[at+1]) {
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

// flowColon refuses the key k of a flow mapping whose ":" Dart's scanner does not take for the key's: after an alias, or after a quoted key
// that a "?" opens, a ":" without a space after it; after a plain key that a "?" opens, a ":" on a later line. A key is read once.
func (w *writer) flowColon(k *yaml.Node) error {
	if _, ok := w.colon[k]; ok {
		return nil
	}
	b := w.src.b
	off, ok := w.src.offset(k.Line, k.Column)
	if !ok || k.Kind != yaml.AliasNode && (k.Kind != yaml.ScalarNode || w.opened(k) < 0) {
		return nil
	}
	w.colon[k] = struct{}{} // a refusal ends the walk
	var end int
	if k.Kind == yaml.AliasNode {
		end = off + 1 + len(k.Value)
	} else {
		t, err := w.tag(k)
		if err != nil {
			return err
		}
		if end = t.end + len(k.Value); plain(k) && (end > len(b) || string(b[t.end:end]) != k.Value) {
			return invalid("line %d holds a key over several lines after a ? in a flow collection", k.Line)
		}
		if !plain(k) {
			end = quoted(b, t.end)
		}
	}
	colon := w.src.skipSpace(end)
	switch {
	case colon >= len(b) || b[colon] != ':':
		return nil
	case plain(k):
		if bytes.ContainsAny(b[end:colon], "\r\n") {
			return invalid("line %d holds a key after a ? in a flow collection, its colon on a later line", k.Line)
		}
	case colon+1 < len(b) && !isBlank(b[colon+1]) && strings.IndexByte(",[]{}", b[colon+1]) < 0:
		return invalid("line %d holds a colon without a space after it in a flow collection", k.Line)
	}
	return nil
}

// quoted is the end of the quoted scalar that begins at off.
func quoted(b []byte, off int) int {
	q := b[off]
	for off++; off < len(b); off++ {
		switch {
		case q == '"' && b[off] == '\\':
			off++
		case b[off] == q && q == '\'' && off+1 < len(b) && b[off+1] == q:
			off++
		case b[off] == q:
			return off + 1
		}
	}
	return len(b)
}

// opened is source.opened of the node n, read once; -1 where the source does not hold the node.
func (w *writer) opened(n *yaml.Node) int {
	at, ok := w.opens[n]
	if !ok {
		at = -1
		if off, held := w.src.offset(n.Line, n.Column); held {
			at = w.src.opened(off)
		}
		w.opens[n] = at
	}
	return at
}

// opened is the offset of the "?" that opens the key at off of a flow collection, -1 for none: between the two stand only white space and
// comments, of which the YAML module begins one right after the "?" too.
func (s *source) opened(off int) int {
	b, from := s.b, off
	defer func() { s.steps += from - off }()
	for above := false; ; off-- {
		end := off
		for off > 0 && isBlank(b[off-1]) {
			off--
		}
		if at := off - 1; at >= 0 && b[at] == '?' && (at == 0 || isBlank(b[at-1]) || strings.IndexByte(",[{", b[at-1]) >= 0) {
			return at
		}
		if above = above || bytes.ContainsAny(b[off:end], "\r\n"); !above {
			return -1
		}
		// A "#" of the line above may begin a comment, or stand in a quoted scalar, before which no such "?" is found.
		for off > 0 && b[off-1] != '\n' && b[off-1] != '\r' && (b[off-1] != '#' || off > 1 && !isBlank(b[off-2]) && b[off-2] != '?') {
			off--
		}
		if off == 0 || b[off-1] != '#' {
			return -1
		}
	}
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
