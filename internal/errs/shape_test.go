package errs

import (
	"bytes"
	"math"
	"net/http"
	"testing"
)

// TestR_BAS_095_TheShapeErlangTermIsReadAsMixReadsIt: the reader of the shape takes the detail from a term of either integer form and
// reads over what else a map holds, takes the text line of the paths outside api/, and refuses a body that is cut, that goes on after
// its term or that lacks one of the two keys, whatever length it declares. Microseconds, bytes.
func TestR_BAS_095_TheShapeErlangTermIsReadAsMixReadsIt(t *testing.T) {
	const shape = "erlang-term"
	for _, status := range []int{0, http.StatusOK, http.StatusForbidden, http.StatusServiceUnavailable} {
		if got, err := ReadShape(shape, ErlangContentType, ErlangTerm(status, "No.")); err != nil || got != (Shaped{Detail: "No."}) {
			t.Errorf("%d: %+v %v", status, got, err)
		}
	}
	if got, err := ReadShape(shape, "text/plain; charset=utf-8", []byte("read_only: No.")); err != nil || got != (Shaped{Code: "read_only", Detail: "No."}) {
		t.Errorf("the line: %+v %v", got, err)
	}
	str := func(s string) []byte { return appendTermBinary(nil, s) }
	term := func(n byte, parts ...[]byte) []byte {
		return append([]byte{termVersion, termMap, 0, 0, 0, n}, bytes.Join(parts, nil)...)
	}
	fields := append([]byte{termMap, 0, 0, 0, 1}, bytes.Join([][]byte{str("name"), str("is taken")}, nil)...)
	if got, err := ReadShape(shape, ErlangContentType, term(3, str("errors"), fields, str("message"), str("No."), str("status"), []byte{termSmallInt, 7})); err != nil || got.Detail != "No." {
		t.Errorf("with the fields of a publish: %+v %v", got, err)
	}
	whole := ErlangTerm(http.StatusForbidden, "No.")
	bad := map[string][]byte{
		"nothing":               {},
		"more after the term":   append(bytes.Clone(whole), 0),
		"another version":       append([]byte{130}, whole[1:]...),
		"no message":            term(1, str("status"), []byte{termSmallInt, 7}),
		"no status":             term(1, str("message"), str("No.")),
		"a status of text":      term(2, str("message"), str("No."), str("status"), str("403")),
		"a length past the end": {termVersion, termMap, 0xff, 0xff, 0xff, 0xff, termBinary, 0xff, 0xff, 0xff, 0xff},
		"problem details":       []byte(`{"status":403}`),
	}
	deep := []byte{termVersion}
	for range math.MaxUint8 {
		deep = append(append(deep, termMap, 0, 0, 0, 1), str("message")...)
	}
	bad["maps in maps"] = deep
	for i := range whole {
		if _, err := ReadShape(shape, ErlangContentType, whole[:i]); err == nil {
			t.Errorf("a term cut after %d bytes is read", i)
		}
	}
	for name, b := range bad {
		if got, err := ReadShape(shape, ErlangContentType, b); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
	if _, err := ReadShape(shape, ProblemContentType, whole); err == nil {
		t.Error("a term with the media type of problem details is read")
	}
}
