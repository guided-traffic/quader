package repodata

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The members in which an index or a shard names a place for its files (Q-CONDA-80): base_url of a classic index's info (CEP-15), url and
// urls of a record, which mamba takes from 2.10.0 on, and url of a wheel in the section v3, which rattler takes. An uploaded file brings
// none of them into an index (condapkg.AddressMember).
const (
	keyURL  = "url"
	keyURLs = "urls"
	// maxAddressName is the longest spelling of such a name in JSON: every character of base_url as \uXXXX.
	maxAddressName = 6 * len(keyBaseURL)
)

// AddressError says that a document names a place of its own for its files: Member, by its exact name as a client reads it, has a value
// other than "", null, [] or {}. A client would fetch from there and not from who served the document.
type AddressError struct {
	Member string
	// In says where the member stands: `the record of "a-1-0.conda"` or `its member "v3"`.
	In string
	// Value is the address, where the member is the info's base_url.
	Value string
}

func (e *AddressError) Error() string {
	s := strconv.Quote(e.Member)
	if e.Value != "" {
		s += " (" + strconv.Quote(shorten(e.Value)) + ")"
	}
	return s + " in " + e.In
}

// Where an address stands, for AddressError.In.
const (
	placeRecord = "the record of %q"
	placeMember = "its member %q"
)

// inPlace says in an *AddressError where it stands and passes every other error on.
func inPlace(err error, place, name string) error {
	if a, ok := errors.AsType[*AddressError](err); ok {
		a.In = fmt.Sprintf(place, shorten(name))
	}
	return err
}

// shorten cuts a text of an upstream for a refusal.
func shorten(s string) string {
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

// addressScan looks for an address (AddressError) in JSON it is fed in pieces of any size, without keeping them. A name is a text that a
// colon follows, wherever it stands, so what a reader takes for an object, and which of two members of a name it takes, changes nothing.
// Outside a text it takes only what JSON writes there: a reader that saw a text begin at another quote than this one would read other
// names (a backslash before a quote is one to simdjson, which mamba reads with, also outside a text).
type addressScan struct {
	in      scanState
	text    []byte // what the pieces before this one held of the open text, at most maxAddressName+1 bytes
	escaped bool   // the open text holds a backslash
	member  string // the name the last text was, "" for any other
	value   valueState
}

type scanState uint8

const (
	outside scanState = iota
	inText
	inEscape
)

// valueState is what of the value of an address member was read.
type valueState uint8

const (
	noValue    valueState = iota
	valueNext             // the colon was read
	valueText             // a text was opened
	valueClose            // an object or an array was opened: only its end may follow
)

// feed reads the next piece: an *AddressError at an address, whose In the caller sets, a refusal of what is no JSON.
func (s *addressScan) feed(p []byte) error {
	start := 0 // of the open text in p
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch s.in {
		case inEscape:
			s.in = inText
		case inText:
			switch c {
			case '\\':
				s.in, s.escaped = inEscape, true
			case '"':
				s.in = outside
				if err := s.endText(p[start:i]); err != nil {
					return err
				}
			}
		default:
			if !jsonOutside[c] {
				return syntax("a value")
			}
			if (s.member != "" || s.value != noValue) && !jsonSpace(c) {
				if err := s.follows(c); err != nil {
					return err
				}
			}
			if c == '"' {
				s.in, s.escaped, s.text, start = inText, false, s.text[:0], i+1
			}
		}
	}
	if s.in != outside && len(s.text) <= maxAddressName {
		s.text = append(s.text, p[start:min(len(p), start+maxAddressName+1)]...)
	}
	return nil
}

// endText ends a text whose last piece is tail.
func (s *addressScan) endText(tail []byte) error {
	raw := tail
	if len(s.text) > 0 {
		raw = append(s.text, tail[:min(len(tail), maxAddressName+1)]...)
		s.text = raw
	}
	if s.value == valueText {
		if len(raw) > 0 {
			return s.found()
		}
		s.value, s.member = noValue, ""
		return nil
	}
	s.member = ""
	if len(raw) > maxAddressName || !s.escaped && len(raw) != len(keyURL) && len(raw) != len(keyURLs) && len(raw) != len(keyBaseURL) {
		return nil
	}
	name := string(raw)
	if s.escaped {
		name = unescape(name)
	}
	if condapkg.AddressMember(name) {
		s.member = name
	}
	return nil
}

// unescape is the text raw spells in JSON, "" for one JSON does not know, which no reader takes for a name.
func unescape(raw string) string {
	var out string
	if json.Unmarshal([]byte(`"`+raw+`"`), &out) != nil {
		return ""
	}
	return out
}

// follows reads c, the first byte that is not white space after a text that is an address's name, or inside such a member.
func (s *addressScan) follows(c byte) error {
	switch s.value {
	case noValue:
		if c == ':' {
			s.value = valueNext
		} else {
			s.member = ""
		}
		return nil
	case valueNext:
		switch c {
		case '"':
			s.value = valueText
			return nil
		case '[', '{':
			s.value = valueClose
			return nil
		case 'n': // null
			s.value, s.member = noValue, ""
			return nil
		}
	case valueClose:
		if c == ']' || c == '}' {
			s.value, s.member = noValue, ""
			return nil
		}
	}
	return s.found()
}

func (s *addressScan) found() error { return &AddressError{Member: s.member} }

func jsonSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// jsonOutside are the bytes JSON writes outside a text.
var jsonOutside = func() (t [256]bool) {
	for c := range 256 {
		b := byte(c)
		t[c] = literalByte(b) || jsonSpace(b)
	}
	for _, c := range []byte(`{}[]:,"`) {
		t[c] = true
	}
	return t
}()

// jsonEmpty is whether raw, a JSON value without white space, names no address.
func jsonEmpty(raw json.RawMessage) bool {
	switch string(raw) {
	case `""`, `null`, `[]`, `{}`:
		return true
	}
	return false
}

// Address returns an *AddressError where a record of the shard, or a member of a later CEP, names a place of its own for its files, and a
// refusal of what is no MessagePack Quader reads.
func (s Shard) Address() error {
	for _, sec := range []struct {
		place string
		recs  []ShardRecord
	}{{placeRecord, s.Packages}, {placeRecord, s.Conda}, {placeMember, s.other}} {
		for _, m := range sec.recs {
			r, err := untrusted.NewMsgpackReader(m.Raw, untrusted.Limits{})
			if err != nil {
				return err
			}
			if sec.place == placeMember && condapkg.AddressMember(m.File) {
				err = addressValue(r, m.File)
			} else {
				err = walkMsgpack(r)
			}
			if err != nil {
				return inPlace(err, sec.place, m.File)
			}
		}
	}
	return nil
}

// walkMsgpack reads the next value of r, whose depth its check bounded, and looks for an address at any depth of it.
func walkMsgpack(r *untrusted.MsgpackReader) error {
	t, err := r.Peek()
	if err != nil {
		return err
	}
	switch t {
	case untrusted.MsgpackArray:
		n, err := r.ReadArrayHeader()
		for ; err == nil && n > 0; n-- {
			err = walkMsgpack(r)
		}
		return err
	case untrusted.MsgpackMap:
		n, err := r.ReadMapHeader()
		for ; err == nil && n > 0; n-- {
			err = walkMember(r)
		}
		return err
	}
	_, err = r.Skip()
	return err
}

// walkMember reads a map's next key and value. A name written as binary is read as one.
func walkMember(r *untrusted.MsgpackReader) error {
	t, err := r.Peek()
	if err != nil {
		return err
	}
	var name string
	switch t {
	case untrusted.MsgpackString:
		name, err = r.ReadString()
	case untrusted.MsgpackBin:
		var b []byte
		b, err = r.ReadBin()
		name = string(b)
	default:
		err = walkMsgpack(r)
	}
	switch {
	case err != nil:
		return err
	case condapkg.AddressMember(name):
		return addressValue(r, name)
	}
	return walkMsgpack(r)
}

// addressValue reads the value of the address member name: nil and an empty text, binary, array or map name no address.
func addressValue(r *untrusted.MsgpackReader, name string) error {
	t, err := r.Peek()
	n := 1
	switch {
	case err != nil:
	case t == untrusted.MsgpackNil:
		n = 0
		_, err = r.Skip()
	case t == untrusted.MsgpackString:
		var s string
		s, err = r.ReadString()
		n = len(s)
	case t == untrusted.MsgpackBin:
		var b []byte
		b, err = r.ReadBin()
		n = len(b)
	case t == untrusted.MsgpackArray:
		n, err = r.ReadArrayHeader()
	case t == untrusted.MsgpackMap:
		n, err = r.ReadMapHeader()
	}
	if err == nil && n > 0 {
		return &AddressError{Member: name}
	}
	return err
}
