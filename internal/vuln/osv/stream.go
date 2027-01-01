package osv

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The bounds of a record read as a stream (R-VULN-004, Q-VULN-16500).
const (
	// MaxStream is the length, in bytes, above which a record is not read at all.
	MaxStream = 256 << 20
	// maxText cuts a string of the record as it is written, before anything decodes it: far above every text that is kept.
	maxText = 128 << 10
	// maxLiteral bounds a number or another bare literal.
	maxLiteral = 1 << 10
	// textRoom is what the members of a fixed number may take besides the names, ranges and versions: the texts, the references, the
	// severities and the weakness identifiers.
	textRoom = 2 << 20
	// maxListedVersions is the number of listed versions kept, half the values the decoder reads (jsonLimits).
	maxListedVersions = 1_000_000
	// maxID and maxEntry bound an identifier and an entry of references[] or severity[] as they are written: Decode keeps no longer one.
	maxID    = 1 << 10
	maxEntry = 16 << 10
)

// DecodeStream is [Decode] for a record of any length up to [MaxStream], read from r and never held whole: it copies the members Decode
// keeps into a reduced record, whose length is bounded, and decodes that. What it leaves out is what Decode drops as well (members
// it does not read, entries of other ecosystems, texts beyond their cut), with one exception: the listed versions of the
// affected entries are kept up to limit bytes, and what is beyond is left out and counted in [Record.LeftOut]. The names, the ranges and
// the lists of binaries are never cut: a record that holds more than limit bytes of them is rejected.
//
// A record that fails a rule of R-VULN-006 or a bound returns an error wrapping [ErrRejected]; an error of r comes back as it is.
func DecodeStream(r io.Reader, ecosystem string, ad match.Adapter, limit int64) (*Record, error) {
	src := newStreamSource(r)
	red := newReducer(src, ecosystem, ad, limit)
	if err := red.record(); err != nil {
		if src.err != nil && !errors.Is(src.err, io.EOF) {
			return nil, src.err
		}
		if errors.Is(err, ErrRejected) {
			return nil, err
		}
		return nil, reject("the record is not valid JSON of the expected shape: %v", err)
	}
	rec, err := Decode(red.out.Bytes(), ecosystem, ad)
	if err != nil {
		return nil, err
	}
	rec.LeftOut = red.leftOut
	copy(rec.SHA256[:], src.sum.Sum(nil))
	if rec.LeftOut > 0 {
		// Another limit keeps another part of the same bytes, so the digest that decides whether the stored row is current names it.
		rec.SHA256 = sha256.Sum256(binary.BigEndian.AppendUint64(rec.SHA256[:], uint64(limit))) //nolint:gosec // a configured size
	}
	return rec, nil
}

// streamSource is the record as the JSON decoder sees it: the bytes of r, hashed and counted, with every string cut to maxText and
// every run of white space cut to one character, so that no token is longer than a bound. What it cuts out of a string is not
// validated; the grammar of everything else is the decoder's to check.
type streamSource struct {
	r   *bufio.Reader
	sum hash.Hash
	n   int64
	// err ends the reads: an error of r, io.EOF included, or a crossed bound.
	err error

	inString bool
	cut      bool // the string is longer than maxText: what follows of it is left out
	escape   int  // the bytes that still belong to an escape sequence
	run      int  // the length of the string or literal so far
	space    bool
	depth    int
}

func newStreamSource(r io.Reader) *streamSource {
	return &streamSource{r: bufio.NewReaderSize(r, 64<<10), sum: sha256.New()}
}

// Read implements io.Reader.
func (s *streamSource) Read(p []byte) (int, error) {
	n := 0
	for n == 0 && s.err == nil && len(p) > 0 {
		m, err := s.r.Read(p)
		s.sum.Write(p[:m])
		if s.n += int64(m); s.n > MaxStream {
			s.err = reject("the record is larger than %d bytes", int64(MaxStream))
			return 0, s.err
		}
		if n, s.err = s.filter(p[:m]); s.err == nil {
			s.err = err
		}
	}
	if n > 0 {
		return n, nil
	}
	return 0, s.err
}

// filter rewrites b in place and returns the length of what stays.
func (s *streamSource) filter(b []byte) (int, error) {
	n := 0
	keep := func(c byte) { b[n] = c; n++ }
	for _, c := range b {
		if s.inString {
			if s.text(c) {
				keep(c)
			}
			continue
		}
		switch c {
		case ' ', '\t', '\r', '\n':
			if !s.space {
				keep(' ')
			}
			s.space, s.run = true, 0
			continue
		case '"':
			s.inString, s.cut, s.run = true, false, 0
		case '{', '[':
			s.run = 0
			if s.depth++; s.depth > jsonLimits().JSONDepth {
				return n, reject("the record is nested deeper than %d levels", jsonLimits().JSONDepth)
			}
		case '}', ']':
			s.run = 0
			s.depth--
		case ',', ':':
			s.run = 0
		default:
			if s.run++; s.run > maxLiteral {
				return n, reject("the record holds a literal of more than %d bytes", maxLiteral)
			}
		}
		s.space = false
		keep(c)
	}
	return n, nil
}

// text takes one byte of a string and reports whether it stays: the string is cut at maxText, never inside an escape sequence.
func (s *streamSource) text(c byte) bool {
	s.run++
	switch {
	case s.escape > 0:
		if s.escape--; s.escape == 0 && c == 'u' {
			s.escape = 4
		}
	case c == '"':
		s.inString, s.run = false, 0
		return true
	default:
		s.cut = s.cut || s.run > maxText
		if c == '\\' {
			s.escape = 1
		}
	}
	return !s.cut
}

// reducer copies the members Decode reads from a stream into a reduced record.
type reducer struct {
	dec       *jsontext.Decoder
	out       bytes.Buffer
	ecosystem string
	// binaries is true when the format's adapter reads ecosystem_specific, notices when it is asked about notices, which reads related.
	binaries, notices bool
	limit             int64
	// versions are the bytes of the listed versions in out, listed their number and leftOut the number of those beyond the bound.
	versions        int64
	listed, leftOut int
}

func newReducer(r io.Reader, ecosystem string, ad match.Adapter, limit int64) *reducer {
	_, binaries := ad.(match.BinariesAdapter)
	_, notices := ad.(match.NoticeAdapter)
	return &reducer{
		dec:       jsontext.NewDecoder(r, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true)),
		ecosystem: ecosystem, binaries: binaries, notices: notices, limit: limit,
	}
}

// members are what is kept of an object, by name: each function copies the member's value.
type members map[string]func() error

// record copies the record and refuses what follows it.
func (r *reducer) record() error {
	ids := func(max int) func() error { return func() error { return r.list(max, r.within(maxID, r.value)) } }
	entries := func(max int, of members) func() error {
		return func() error { return r.list(max, r.within(maxEntry, func() error { return r.object(of) })) }
	}
	keep := members{
		"id": r.value, "schema_version": r.value, "modified": r.value, "published": r.value, "withdrawn": r.value,
		"summary": r.value, "details": r.value,
		// One more than Decode accepts, so that it still refuses the record.
		"aliases": ids(MaxAliases + 1), "upstream": ids(MaxUpstream + 1),
		"severity":   entries(maxSeverities, members{"type": r.value, "score": r.value}),
		"references": entries(MaxReferences, members{"type": r.value, "url": r.value}),
		"affected":   func() error { return r.list(MaxAffected+1, r.affected) },
		"database_specific": func() error {
			return r.object(members{"severity": r.value, "cwe_ids": ids(MaxCWEs), "license": r.text})
		},
	}
	if r.notices {
		keep["related"] = ids(MaxUpstream)
	}
	if err := r.object(keep); err != nil {
		return err
	}
	switch _, err := r.dec.ReadToken(); {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return err
	}
	return errors.New("the document holds data after its first value")
}

// affected copies one affected entry, and takes it back when it is of another ecosystem.
func (r *reducer) affected() error {
	start, versions, listed, leftOut := r.out.Len(), r.versions, r.listed, r.leftOut
	ecosystem := ""
	keep := members{
		"package": func() error {
			return r.object(members{"name": r.value, "ecosystem": func() error {
				at := r.out.Len()
				if err := r.value(); err != nil {
					return err
				}
				name, err := jsontext.AppendUnquote(nil, r.out.Bytes()[at:])
				ecosystem = string(name) // no string is no ecosystem; Decode refuses the record when it keeps the entry
				if err != nil {
					ecosystem = r.ecosystem
				}
				return nil
			}})
		},
		"ranges":   r.value,
		"versions": r.versionList,
	}
	if r.binaries {
		keep["ecosystem_specific"] = r.value
	}
	if err := r.object(keep); err != nil {
		return err
	}
	if ecosystem != r.ecosystem && !strings.HasPrefix(ecosystem, r.ecosystem+":") {
		r.out.Truncate(start)
		r.versions, r.listed, r.leftOut = versions, listed, leftOut
	}
	return nil
}

// versionList copies the listed versions of an entry as far as the bound reaches. The first one is always kept, with the names and
// ranges: an entry that lists versions is never read as one that lists none.
func (r *reducer) versionList() error {
	first := true
	return r.list(-1, func() error {
		if first {
			first = false
			return r.value()
		}
		at := r.out.Len()
		if err := r.value(); err != nil {
			return err
		}
		n := int64(r.out.Len()-at) + 1
		if r.versions+n > r.limit || r.listed >= maxListedVersions {
			r.out.Truncate(at)
			r.leftOut++
			return nil
		}
		r.versions += n
		r.listed++
		return nil
	})
}

// within copies an element of a list with each and takes it back when it is longer than max bytes.
func (r *reducer) within(max int, each func() error) func() error {
	return func() error {
		at := r.out.Len()
		if err := each(); err != nil {
			return err
		}
		if r.out.Len()-at > max {
			r.out.Truncate(at)
		}
		return nil
	}
}

// object copies the named members of an object and skips the others; a value of another kind is copied for Decode to judge.
func (r *reducer) object(keep members) error {
	if r.dec.PeekKind() != jsontext.KindBeginObject {
		return r.value()
	}
	if _, err := r.dec.ReadToken(); err != nil {
		return err
	}
	r.out.WriteByte('{')
	first := true
	for r.dec.PeekKind() != jsontext.KindEndObject {
		tok, err := r.dec.ReadToken()
		if err != nil {
			return err
		}
		name := tok.String()
		copyValue, ok := keep[name]
		if !ok {
			if err := r.dec.SkipValue(); err != nil {
				return err
			}
			continue
		}
		if !first {
			r.out.WriteByte(',')
		}
		first = false
		fmt.Fprintf(&r.out, "%q:", name)
		if err := copyValue(); err != nil {
			return err
		}
	}
	return r.end('}')
}

// list copies the first max elements of an array with each, all of them for a negative max, and skips the others. An element that each
// takes back leaves no comma. A value of another kind is copied for Decode to judge.
func (r *reducer) list(max int, each func() error) error {
	if r.dec.PeekKind() != jsontext.KindBeginArray {
		return r.value()
	}
	if _, err := r.dec.ReadToken(); err != nil {
		return err
	}
	r.out.WriteByte('[')
	open := r.out.Len()
	for n := 0; r.dec.PeekKind() != jsontext.KindEndArray; {
		if max >= 0 && n >= max {
			if err := r.dec.SkipValue(); err != nil {
				return err
			}
			continue
		}
		comma := r.out.Len()
		if comma > open {
			r.out.WriteByte(',')
		}
		at := r.out.Len()
		if err := each(); err != nil {
			return err
		}
		if r.out.Len() == at {
			r.out.Truncate(comma)
			continue
		}
		n++
	}
	return r.end(']')
}

// value copies a value whole, token by token.
func (r *reducer) value() error {
	switch r.dec.PeekKind() {
	case jsontext.KindBeginObject:
		if _, err := r.dec.ReadToken(); err != nil {
			return err
		}
		r.out.WriteByte('{')
		for first := true; r.dec.PeekKind() != jsontext.KindEndObject; first = false {
			if !first {
				r.out.WriteByte(',')
			}
			if err := r.scalar(); err != nil {
				return err
			}
			r.out.WriteByte(':')
			if err := r.value(); err != nil {
				return err
			}
		}
		return r.end('}')
	case jsontext.KindBeginArray:
		return r.list(-1, r.value)
	}
	return r.scalar()
}

// text copies a string and writes null for a value of another kind, which it skips.
func (r *reducer) text() error {
	if r.dec.PeekKind() == jsontext.KindString {
		return r.scalar()
	}
	r.out.WriteString("null")
	return r.dec.SkipValue()
}

// scalar copies a string, a number or a literal as it is written, within the bound of what is kept.
func (r *reducer) scalar() error {
	v, err := r.dec.ReadValue()
	if err != nil {
		return err
	}
	r.out.Write(v)
	if int64(r.out.Len())-r.versions > r.limit+textRoom {
		return reject("the names and ranges it holds are larger than %d bytes", r.limit)
	}
	return nil
}

// end reads the end of an object or array.
func (r *reducer) end(c byte) error {
	if _, err := r.dec.ReadToken(); err != nil {
		return err
	}
	r.out.WriteByte(c)
	return nil
}
