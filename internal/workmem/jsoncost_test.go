package workmem

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// TestR_ARCH_005_TheValuesOfADocumentAreCountedAsItsReaderCountsThem: JSONCost charges 600 bytes for each value the standard decoder hands
// out, keys not counted, and twice the bytes; the count ends at 100,000. Unit, microseconds; the largest document has 200 KB.
func TestR_ARCH_005_TheValuesOfADocumentAreCountedAsItsReaderCountsThem(t *testing.T) {
	for _, doc := range []string{
		`0`, `"a,b"`, `{}`, `[]`, ` [ ] `, `{ }`, `[[]]`, `[{},{}]`, `[1,2,3]`, `{"a":1}`, `{"a":{"b":[1,"2",null]},"c":true}`,
		`{"a":"[1,2]","b":"{\"x\":1,\"y\":2}"}`, `["\\",","]`, "[\n1\t,\r\n [ ] , {\"k\" : [ 0 ] } ]", `[-1.5e3,[[[false]]]]`,
	} {
		if got, want := JSONCost([]byte(doc)), 600*int64(valuesOf(t, doc))+2*int64(len(doc)); got != want {
			t.Errorf("%s is charged %d bytes, want %d", doc, got, want)
		}
	}
	many := "[" + strings.Repeat("0,", 100_100) + "0]"
	if got, want := JSONCost([]byte(many)), int64(600*100_000+2*len(many)); got != want {
		t.Errorf("a document past the readers' bound is charged %d bytes, want %d", got, want)
	}
}

// valuesOf counts the values of doc with the standard decoder: every token that opens or is a value and is no key.
func valuesOf(t *testing.T, doc string) int {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader([]byte(doc)))
	var value func() int
	value = func() int {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("%s: %v", doc, err)
		}
		n := 1
		if d, ok := tok.(json.Delim); ok {
			for dec.More() {
				if d == '{' {
					_, _ = dec.Token()
				}
				n += value()
			}
			_, _ = dec.Token()
		}
		return n
	}
	n := value()
	if _, err := dec.Token(); err != io.EOF {
		t.Fatalf("%s: %v after the value", doc, err)
	}
	return n
}
