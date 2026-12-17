package crate

import "fmt"

// The bounds a Cargo.toml is scanned for before it is parsed (Q-CARGO-31). BurntSushi/toml keeps the whole path of every key it reads,
// so its work grows with the nesting of inline tables and the parts of dotted keys, not with the bytes alone: 24 KiB of nested inline
// tables cost it 1.8 GB of allocations. A manifest cargo package writes nests two levels and has keys of up to five parts.
const (
	// MaxTOMLDepth bounds the arrays and inline tables open at one point.
	MaxTOMLDepth = 32
	// MaxKeyParts bounds the parts of one dotted key or table header.
	MaxKeyParts = 32
	// MaxKeyPathParts bounds the sum, over every key of the document, of the parts of its whole path: the header's, the keys of the
	// inline tables around it and its own.
	MaxKeyPathParts = 1 << 15
)

// frame is an array or an inline table open in a value.
type frame struct {
	inline bool
	parts  int // the parts it adds to the path of the keys inside it
}

// tomlScan follows a TOML document's keys, strings, comments, arrays and inline tables without parsing its values, so that a document
// past the bounds is refused in one linear pass before the parser runs. It errs toward counting more: an array counts as a part of
// the path of what it holds.
type tomlScan struct {
	data   []byte
	stack  []frame
	inPath int  // the parts the open frames add
	header int  // the parts of the current table header
	cost   int  // the sum of the paths of the keys so far
	inKey  bool // at a key, not a value
	begun  bool // the current key has a character
	parts  int  // the parts of the current key
	last   int  // the parts of the last key, which an inline table that is its value adds
}

func checkTOML(data []byte) error {
	s := tomlScan{data: data, inKey: true, parts: 1, last: 1}
	return s.run()
}

func (s *tomlScan) run() error {
	for i := 0; i < len(s.data); i++ {
		var err error
		switch c := s.data[i]; c {
		case '#':
			for i+1 < len(s.data) && s.data[i+1] != '\n' {
				i++
			}
		case '"', '\'':
			i = s.skipString(i)
			s.begun = s.begun || s.inKey
		case '\n':
			if len(s.stack) == 0 {
				s.inKey, s.begun, s.parts = true, false, 1
			}
		case '=':
			err = s.assign()
		case '.':
			if s.inKey {
				if s.parts++; s.parts > MaxKeyParts {
					err = fmt.Errorf("has a key of more than %d parts", MaxKeyParts)
				}
			}
		case '[':
			if s.inKey && !s.begun && len(s.stack) == 0 {
				i, err = s.tableHeader(i)
			} else if !s.inKey {
				err = s.open(frame{parts: 1})
			}
		case '{':
			if !s.inKey {
				err = s.open(frame{inline: true, parts: s.last})
			}
		case ']', '}':
			s.close()
		case ',':
			s.inKey = len(s.stack) > 0 && s.stack[len(s.stack)-1].inline
			s.begun, s.parts, s.last = false, 1, 1
		case ' ', '\t', '\r':
		default:
			s.begun = s.begun || s.inKey
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// assign ends a key: its path is the header's parts, the open frames' and its own.
func (s *tomlScan) assign() error {
	if !s.inKey {
		return nil
	}
	if s.cost += s.header + s.inPath + s.parts; s.cost > MaxKeyPathParts {
		return fmt.Errorf("has keys whose paths have more than %d parts in all", MaxKeyPathParts)
	}
	s.last, s.inKey, s.begun, s.parts = s.parts, false, false, 1
	return nil
}

func (s *tomlScan) open(f frame) error {
	if len(s.stack) == MaxTOMLDepth {
		return fmt.Errorf("nests arrays and inline tables deeper than %d levels", MaxTOMLDepth)
	}
	s.stack = append(s.stack, f)
	s.inPath += f.parts
	s.last = 1
	if f.inline {
		s.inKey, s.begun, s.parts = true, false, 1
	}
	return nil
}

func (s *tomlScan) close() {
	if len(s.stack) == 0 {
		return
	}
	s.inPath -= s.stack[len(s.stack)-1].parts
	s.stack = s.stack[:len(s.stack)-1]
	s.inKey, s.begun, s.last = false, false, 1
}

// tableHeader reads a header [a.b] or [[a.b]] from its first bracket and returns the index of its last.
func (s *tomlScan) tableHeader(i int) (int, error) {
	parts := 1
	j := i + 1
	for ; j < len(s.data); j++ {
		switch s.data[j] {
		case '"', '\'':
			j = s.skipString(j)
		case '.':
			parts++
		case ']', '\n':
			if s.data[j] == ']' && j+1 < len(s.data) && s.data[j+1] == ']' {
				j++
			}
			return s.endHeader(j, parts)
		}
	}
	return s.endHeader(j, parts)
}

func (s *tomlScan) endHeader(j, parts int) (int, error) {
	if parts > MaxKeyParts {
		return j, fmt.Errorf("has a table header of more than %d parts", MaxKeyParts)
	}
	s.header = parts
	if s.cost += parts; s.cost > MaxKeyPathParts {
		return j, fmt.Errorf("has keys whose paths have more than %d parts in all", MaxKeyPathParts)
	}
	s.inKey = false
	return j, nil
}

// skipString returns the index of the last byte of the string that starts at i: a basic or literal string, on one line or, with
// three quotes, on several, whose end may hold one or two more quotes than its delimiter (TOML 1.0). An unterminated string ends the
// scan at its line's end or the document's; the parser refuses it there.
func (s *tomlScan) skipString(i int) int {
	q, d := s.data[i], s.data
	if i+2 < len(d) && d[i+1] == q && d[i+2] == q {
		for j := i + 3; j < len(d); j++ {
			switch {
			case q == '"' && d[j] == '\\':
				j++
			case d[j] == q && j+2 < len(d) && d[j+1] == q && d[j+2] == q:
				end := j + 2
				for extra := 0; extra < 2 && end+1 < len(d) && d[end+1] == q; extra++ {
					end++
				}
				return end
			}
		}
		return len(d)
	}
	for j := i + 1; j < len(d); j++ {
		switch {
		case q == '"' && d[j] == '\\':
			j++
		case d[j] == q:
			return j
		case d[j] == '\n':
			return j - 1
		}
	}
	return len(d)
}
