package index

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Reading an index chart by chart (Q-HELM-3810). The YAML module builds a tree of the whole document before it hands over a node, 11 to 14
// times the document's bytes [V-live], which for an index of 128 MiB is more than a replica has. An index in the form Helm, and every tool
// that writes one through Helm's library, gives it is cut at the lines its charts start at, and a batch of charts is parsed at a time:
//
//	apiVersion: v1          ┐
//	entries:                │ frame: the document with a marker in place of its charts
//	  nginx:        ┐       │
//	  - name: nginx │ batch, a marker behind it
//	    …           ┘       │
//	generated: …            ┘
//
// A cut could fall into a text that only looks like a chart's line (a quoted text whose next line is not indented). The marker shows that
// it did not: it is a key of the charts' own indentation, and it comes back as the last key of its batch only where the YAML module stood
// between two charts at the batch's end, which is where it stands there in the whole document. Where a marker does not come back, or a
// batch does not parse (a text cut in two, an alias of another batch's anchor), the index is not in this form and is read whole.

// marker is the key behind a batch, and in place of the charts in the frame.
const marker = "quader-end-of-batch"

// errForm says that an index is not in the form that is read chart by chart.
var errForm = errors.New("index: not in the form that is read chart by chart")

// pieces is an index cut at its charts.
type pieces struct {
	// indent is the charts' indentation.
	indent int
	// head is the document to the line `entries:`, with it; tail is what follows the charts.
	head, tail []byte
	batches    [][]byte
}

// cut cuts an index into batches of charts of at least batch bytes, the last one aside; ok is false for one in another form.
func cut(doc []byte, batch int) (p pieces, ok bool) {
	at := entriesEnd(doc)
	if at < 0 {
		return p, false
	}
	p.head = doc[:at]
	start := at
	for at < len(doc) {
		line := lineAt(doc, at)
		next := at + len(line)
		text := bytes.TrimLeft(line, " ")
		indent := len(line) - len(text)
		switch {
		case len(bytes.TrimSpace(text)) == 0 || text[0] == '#':
		case p.indent == 0:
			if indent == 0 || !startsKey(text[0]) {
				return p, false // no charts, or a list
			}
			p.indent = indent
		case indent > p.indent || indent == p.indent && isItem(text):
		case indent < p.indent:
			p.batches, p.tail = append(p.batches, doc[start:at]), doc[at:]
			return p, true
		case !startsKey(text[0]):
			return p, false
		case at-start >= batch:
			p.batches = append(p.batches, doc[start:at])
			start = at
		}
		at = next
	}
	p.batches = append(p.batches, doc[start:])
	return p, p.indent > 0
}

// entriesEnd is where the line `entries:` of an index ends, -1 where none is written alone on its line.
func entriesEnd(doc []byte) int {
	for at := 0; at < len(doc); {
		line := lineAt(doc, at)
		at += len(line)
		if string(bytes.TrimRight(line, " \t\r\n")) == "entries:" {
			return at
		}
	}
	return -1
}

// lineAt is the line of doc that starts at at, with its line break.
func lineAt(doc []byte, at int) []byte {
	if n := bytes.IndexByte(doc[at:], '\n'); n >= 0 {
		return doc[at : at+n+1]
	}
	return doc[at:]
}

// isItem reports whether a line's text is an item of a list, which Helm writes at its chart's own indentation.
func isItem(text []byte) bool {
	return text[0] == '-' && (len(text) == 1 || strings.IndexByte(" \t\r\n", text[1]) >= 0)
}

// startsKey reports whether c starts a key as Helm writes a chart's name: no indicator of YAML, such as the `:` that gives the line before
// it a value, a merge key or an anchor.
func startsKey(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '"' || c == '\'' || c == '_'
}

// largest is the bytes of the largest piece that is parsed at once.
func (p *pieces) largest() int {
	n := len(p.head) + len(p.tail)
	for _, b := range p.batches {
		n = max(n, len(b))
	}
	return n
}

// mark is the marker's line, after a line break where the text before it ends without one.
func (p *pieces) mark(before []byte) string {
	line := strings.Repeat(" ", p.indent) + marker + ": 0\n"
	if len(before) > 0 && before[len(before)-1] != '\n' {
		return "\n" + line
	}
	return line
}

// frame is the document with the marker alone in place of its charts.
func (p *pieces) frame() (*yaml.Node, error) {
	return tree(bytes.NewReader(p.head), strings.NewReader(p.mark(p.head)), bytes.NewReader(p.tail))
}

// batch is the mapping of the charts of a batch, without its marker.
func (p *pieces) batch(b []byte) (*yaml.Node, error) {
	n, err := tree(bytes.NewReader(b), strings.NewReader(p.mark(b)))
	if err != nil || !unmark(n) {
		return nil, errForm
	}
	return n, nil
}

// tree is the root node of the document the readers hold together.
func tree(parts ...io.Reader) (*yaml.Node, error) {
	var root yaml.Node
	if yaml.NewDecoder(io.MultiReader(parts...)).Decode(&root) != nil || len(root.Content) == 0 {
		return nil, errForm
	}
	return root.Content[0], nil
}

// unmark takes the marker off the end of a mapping; false where it is not there.
func unmark(n *yaml.Node) bool {
	last := len(n.Content) - 2
	if n.Kind != yaml.MappingNode || last < 0 || n.Content[last].Kind != yaml.ScalarNode || n.Content[last].Value != marker {
		return false
	}
	n.Content = n.Content[:last]
	return true
}
