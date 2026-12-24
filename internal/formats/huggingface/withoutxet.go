package huggingface

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

// withoutXet is the text of an info less every member named xetHash, at any depth, each with its comma; the rest stands as the upstream
// wrote it (R-HF-008, Q-HF-188). It is one pass that builds no value: it copies the text between the members it leaves out, and charges
// m for the copy. An info without such a member is returned itself.
func withoutXet(m *workmem.Meter, doc []byte) ([]byte, error) {
	// The options are what json.Unmarshal takes, with which readInfo read the document. The decoder reads a bytes.Buffer in place.
	c := xetCut{doc: doc, m: m, dec: jsontext.NewDecoder(bytes.NewBuffer(doc), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))}
	if err := c.value(); err != nil {
		return nil, err
	}
	if _, err := c.dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, notAnInfo(err)
	}
	if c.out == nil {
		return doc, nil
	}
	return append(c.out, doc[c.passed:]...), nil
}

func notAnInfo(cause error) error {
	return upstreamBroken("a model info that is no JSON document", errs.WithCause(cause))
}

// xetCut is the state of withoutXet: doc[:passed] is in out or left out.
type xetCut struct {
	doc, out []byte
	passed   int
	dec      *jsontext.Decoder
	m        *workmem.Meter
}

// token passes the next token.
func (c *xetCut) token() error {
	if _, err := c.dec.ReadToken(); err != nil {
		return notAnInfo(err)
	}
	return nil
}

// value passes the next value. Its recursion ends at the nesting readInfo bounded.
func (c *xetCut) value() error {
	switch c.dec.PeekKind() {
	case jsontext.KindBeginObject:
		return c.object()
	case jsontext.KindBeginArray:
		if err := c.token(); err != nil {
			return err
		}
		for c.dec.PeekKind() != jsontext.KindEndArray {
			if err := c.value(); err != nil {
				return err
			}
		}
	}
	return c.token()
}

// object passes the next object and leaves its xetHash members out.
//
//	{"a":1 , "xetHash":"0" , "b":2}   from the end of the value before to the member's own end
//	      └──────────────┘
//	{ "xetHash":"0" , "b":2}          before the first member that stays, up to that member's name
//	 └───────────────┘
func (c *xetCut) object() error {
	if err := c.token(); err != nil {
		return err
	}
	stays := false // a member before this one stays
	for c.dec.PeekKind() != jsontext.KindEndObject {
		before := int(c.dec.InputOffset())
		name := before + len(c.doc[before:]) - len(bytes.TrimLeft(c.doc[before:], " \t\r\n,"))
		if err := c.token(); err != nil {
			return err
		}
		if isXetHash(c.doc[name:c.dec.InputOffset()]) {
			if err := c.leaveOut(before); err != nil {
				return err
			}
			continue
		}
		if !stays && c.passed == before {
			c.passed = name
		}
		stays = true
		if err := c.value(); err != nil {
			return err
		}
	}
	return c.token()
}

// leaveOut passes the value of a member that is left out from the offset from on.
func (c *xetCut) leaveOut(from int) error {
	if err := c.dec.SkipValue(); err != nil {
		return notAnInfo(err)
	}
	if c.out == nil {
		if err := c.m.Add(int64(len(c.doc))); err != nil {
			return err
		}
		c.out = make([]byte, 0, len(c.doc))
	}
	c.out = append(c.out, c.doc[c.passed:from]...)
	c.passed = int(c.dec.InputOffset())
	return nil
}

// isXetHash reports whether a member's name, as the document spells it with its quotes, reads xetHash: written plainly or with escapes, of
// which the longest writes each letter as \u0078.
func isXetHash(raw []byte) bool {
	const name = "xetHash"
	if string(raw) == `"`+name+`"` {
		return true
	}
	if len(raw) > len(name)*len(`\u0078`)+2 || bytes.IndexByte(raw, '\\') < 0 {
		return false
	}
	read, err := jsontext.AppendUnquote(nil, raw)
	return err == nil && string(read) == name
}
