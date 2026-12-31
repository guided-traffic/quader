package pubspec

import (
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// The YAML module keeps a node's tag only when it is a specific one: it drops the non-specific "!", which makes loadYaml read a plain
// scalar as a string, and it reads some tags loadYaml refuses. So the tag is read where the node begins in the source, by the rules of
// Dart's scanner (Scanner._scanTag): "!<…>" is refused, as loadYaml refuses every verbatim tag; "!!<suffix>" is one of YAML's own
// tags; "!<handle>!<suffix>" needs a %TAG directive and is refused; "!" followed by anything else is the non-specific tag, since the
// scanner drops a primary handle's suffix.

// The kinds of tag a node carries.
const (
	tagNone = iota
	tagNonSpecific
	tagCore
)

type tagInfo struct {
	kind   int
	suffix string // the suffix of a tag of YAML's own, "int" of !!int
	end    int    // the offset of what follows the node's anchor and tag, -1 where the source does not hold the node
}

// tag reads the tag of n from the source, once per node.
func (w *writer) tag(n *yaml.Node) (tagInfo, error) {
	if t, ok := w.tags[n]; ok {
		return t, nil
	}
	t, err := w.readTag(n)
	if err == nil {
		w.tags[n] = t
	}
	return t, err
}

func (w *writer) readTag(n *yaml.Node) (tagInfo, error) {
	explicit := n.Style&yaml.TaggedStyle != 0
	off, ok := w.src.offset(n.Line, n.Column)
	if !ok {
		if explicit {
			return tagInfo{}, invalid("line %d holds a tag Quader does not read", n.Line)
		}
		return tagInfo{end: -1}, nil
	}
	t, err := w.src.props(off, n.Line)
	if err != nil {
		return tagInfo{}, err
	}
	if explicit && t.kind == tagNone {
		return tagInfo{}, invalid("line %d holds a tag Quader does not read", n.Line)
	}
	return t, nil
}

// source is the document indexed so that a node's line and column, which the YAML module counts in characters, find its bytes in a
// bounded number of steps: the character each line begins with, and the byte offset of every 64th character.
type source struct {
	b     []byte
	lines []int // the index of the character each line begins with
	every []int // the byte offset of character 64·i
	steps int   // the bytes opened and skipSpace stepped over
}

const sourceStep = 64

// newSource indexes the lines of b, which holds none of wideBreaks, by the line breaks the YAML module counts: CR LF, CR and LF.
func newSource(b []byte) *source {
	s := &source{b: b, lines: []int{0}}
	for i, n := 0, 0; i < len(b); n++ {
		if n%sourceStep == 0 {
			s.every = append(s.every, i)
		}
		r, size := utf8.DecodeRune(b[i:])
		i += size
		switch r {
		case '\r':
			if i < len(b) && b[i] == '\n' {
				i++
				if n++; n%sourceStep == 0 {
					s.every = append(s.every, i-1)
				}
			}
			s.lines = append(s.lines, n+1)
		case '\n':
			s.lines = append(s.lines, n+1)
		}
	}
	return s
}

// offset is the byte offset of the 1-based line and column.
func (s *source) offset(line, column int) (int, bool) {
	if line < 1 || line > len(s.lines) || column < 1 {
		return 0, false
	}
	n := s.lines[line-1] + column - 1
	if n/sourceStep >= len(s.every) {
		return 0, false
	}
	off := s.every[n/sourceStep]
	for range n % sourceStep {
		if off >= len(s.b) {
			return 0, false
		}
		_, size := utf8.DecodeRune(s.b[off:])
		off += size
	}
	return off, true
}

// props reads the anchor and the tag that may begin a node at off, in either order, and where they end.
func (s *source) props(off, line int) (tagInfo, error) {
	var t tagInfo
	for range 2 {
		if off >= len(s.b) {
			break
		}
		switch s.b[off] {
		case '&':
			var err error
			if off, err = s.anchorName(off+1, line); err != nil {
				return tagInfo{}, err
			}
		case '!':
			if t.kind != tagNone {
				return tagInfo{}, invalid("line %d holds two tags on one node", line)
			}
			var err error
			if t, off, err = s.scanTag(off, line); err != nil {
				return tagInfo{}, err
			}
		default:
			t.end = off
			return t, nil
		}
		off = s.skipSpace(off)
	}
	t.end = off
	return t, nil
}

// anchorName is the end of the name of an anchor or an alias that begins at off. Dart's scanner ends it at white space and at a flow
// indicator, the YAML module after its letters, digits, "-" and "_": a name with another character is refused.
func (s *source) anchorName(off, line int) (int, error) {
	for off < len(s.b) {
		switch c := s.b[off]; {
		case isBlank(c) || strings.IndexByte(",[]{}", c) >= 0:
			return off, nil
		case c != '-' && c != '_' && !isDigit(c) && (c|0x20 < 'a' || c|0x20 > 'z'):
			return 0, invalid("line %d holds the name of an anchor with a character Quader does not read in one", line)
		}
		off++
	}
	return off, nil
}

// scanTag reads the tag at off, which begins with "!", as Dart's scanner does; a tag that does not end before white space is
// refused, since the two scanners would end it at different characters (the YAML module takes "_", "!", "," and brackets into a tag).
func (s *source) scanTag(off, line int) (tagInfo, int, error) {
	b := s.b
	if off+1 < len(b) && b[off+1] == '<' {
		return tagInfo{}, 0, invalid("line %d holds a verbatim tag", line)
	}
	end := tagChars(b, off+1)
	t := tagInfo{kind: tagNonSpecific}
	if end < len(b) && b[end] == '!' {
		handle := string(b[off : end+1])
		start := end + 1
		end = tagChars(b, start)
		if handle != "!!" {
			return tagInfo{}, 0, invalid("line %d holds the tag handle %s, which needs a %%TAG directive", line, cut(handle))
		}
		t = tagInfo{kind: tagCore, suffix: string(b[start:end])}
		if strings.Contains(t.suffix, "%") {
			return tagInfo{}, 0, invalid("line %d holds an escaped tag", line)
		}
	}
	if end < len(b) && !isBlank(b[end]) {
		return tagInfo{}, 0, invalid("line %d holds a tag Quader does not read", line)
	}
	return t, end, nil
}

// tagChars is the end of the run of the characters Dart's scanner takes into a tag (Scanner._isTagChar) from off.
func tagChars(b []byte, off int) int {
	for off < len(b) {
		c := b[off]
		ok := c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte("-;/:@&=+$.~?*'()%", c) >= 0
		if !ok {
			break
		}
		off++
	}
	return off
}

// skipSpace skips white space, line breaks and comments.
func (s *source) skipSpace(off int) int {
	from := off
	defer func() { s.steps += off - from }()
	for off < len(s.b) {
		switch c := s.b[off]; {
		case isBlank(c):
			off++
		case c == '#':
			for off < len(s.b) && s.b[off] != '\n' && s.b[off] != '\r' {
				off++
			}
		default:
			return off
		}
	}
	return off
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
