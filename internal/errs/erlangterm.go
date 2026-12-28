package errs

import (
	"encoding/binary"
	"errors"
	"math"
)

// ErlangContentType is the media type of the error shape erlang-term, the type of a Hex repository's API (formats/hex.md R-HEX-008).
const ErlangContentType = "application/vnd.hex+erlang"

// The tags of the Erlang external term format an error's term is made of. The format hex reads and writes terms of every kind with a
// package of its own; an error is one flat map, and a Bastion imports no format (bastion.md R-BAS-001).
const (
	termVersion  = 131
	termSmallInt = 97
	termInt      = 98
	termBinary   = 109
	termMap      = 116
)

// ErlangTerm is the body of the error shape erlang-term (bastion.md R-BAS-095): #{<<"message">> => <<detail>>, <<"status">> => status},
// byte for byte what the format hex answers with the same two.
func ErlangTerm(status int, detail string) []byte {
	b := make([]byte, 0, len(detail)+40)
	b = append(b, termVersion, termMap, 0, 0, 0, 2)
	b = appendTermBinary(b, "message")
	b = appendTermBinary(b, detail)
	b = appendTermBinary(b, "status")
	if status >= 0 && status <= math.MaxUint8 {
		return append(b, termSmallInt, byte(status))
	}
	return binary.BigEndian.AppendUint32(append(b, termInt), uint32(int32(status))) //nolint:gosec // an HTTP status
}

func appendTermBinary(b []byte, s string) []byte {
	return append(binary.BigEndian.AppendUint32(append(b, termBinary), uint32(len(s))), s...) //nolint:gosec // a sentence
}

var errNoErlangTerm = errors.New(`the body is no Erlang term of a map with a binary "message", which Mix prints, and an integer "status"`)

// readErlangTerm reads the term of the shape erlang-term: a map with the binary "message" and the integer "status". Other keys, such
// as the "errors" of a refused publish, are read over.
func readErlangTerm(body []byte) (Shaped, error) {
	r := termReader{b: body}
	if r.u8() != termVersion || r.u8() != termMap {
		return Shaped{}, errNoErlangTerm
	}
	detail, status := "", false
	for n := r.u32(); n > 0 && !r.bad; n-- {
		key, _ := r.value(0)
		val, integer := r.value(0)
		switch key {
		case "message":
			detail = val
		case "status":
			status = integer
		}
	}
	if r.bad || len(r.b) > 0 || detail == "" || !status {
		return Shaped{}, errNoErlangTerm
	}
	return Shaped{Detail: detail}, nil
}

// termReader reads the front of b; bad is set once a read went past its end or met another tag.
type termReader struct {
	b   []byte
	bad bool
}

func (r *termReader) take(n uint32) []byte {
	if r.bad || uint64(n) > uint64(len(r.b)) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *termReader) u8() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *termReader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

// value reads a binary, whose text it returns, an integer or a map of such values, three deep at most.
func (r *termReader) value(depth int) (text string, integer bool) {
	switch r.u8() {
	case termBinary:
		return string(r.take(r.u32())), false
	case termSmallInt:
		r.take(1)
		return "", true
	case termInt:
		r.take(4)
		return "", true
	case termMap:
		if depth < 2 {
			for n := r.u32(); n > 0 && !r.bad; n-- {
				r.value(depth + 1)
				r.value(depth + 1)
			}
			return "", false
		}
	}
	r.bad = true
	return "", false
}
