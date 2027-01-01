package storedtext

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestR_ARCH_028_ForeignTextIsMadeStorable: what the database refuses in a text becomes U+FFFD, the rest stays byte for byte, and a cut
// counts characters and splits none. A table of bytes, microseconds.
func TestR_ARCH_028_ForeignTextIsMadeStorable(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain text", "acme/tools 1.0 · ü", "acme/tools 1.0 · ü"},
		{"U+0000", "a\x00b", "a\uFFFDb"},
		{"a Latin-1 name", "CN=Caf\xe9", "CN=Caf\uFFFD"},
		{"other control characters stay", "a\x01\tb", "a\x01\tb"},
		{"empty", "", ""},
	} {
		if got := Clean(tc.in); got != tc.want {
			t.Errorf("%s: Clean(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct {
		in   string
		n    int
		want string
	}{
		{"äöü", 2, "äö"},
		{"äöü", 3, "äöü"},
		{"äöü", 4, "äöü"},
		{"äöü", 0, ""},
		{"a\x00\xe9b", 3, "a\uFFFD\uFFFD"}, // cleaned first, so the cut never leaves half a character
	} {
		if got := Cut(tc.in, tc.n); got != tc.want {
			t.Errorf("Cut(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

// TestR_ARCH_028_AForeignDocumentIsMadeStorable: the strings of a JSON document lose exactly the escapes and the bytes jsonb refuses, a
// number outside the range of numeric becomes null, a document without them comes back as the same bytes, and Storable names a document jsonb refuses, for an escape, for its bytes or for a
// number. That PostgreSQL judges the same documents alike is the area conventions' (TestR_ARCH_028_StorableIsWhatJsonbTakes). A table of
// bytes, microseconds.
func TestR_ARCH_028_AForeignDocumentIsMadeStorable(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		storable       bool
	}{
		{"nothing to clean", `{"a":["b\n",1.5e3,null]}`, `{"a":["b\n",1.5e3,null]}`, true},
		{"the escape of U+0000", `{"a":"x\u0000y"}`, `{"a":"x\ufffdy"}`, false},
		{"in a member's name", `{"\u0000":1}`, `{"\ufffd":1}`, false},
		{"an escaped backslash before u0000", `{"a":"x\\u0000"}`, `{"a":"x\\u0000"}`, true},
		{"an escaped backslash, then the escape", `{"a":"x\\\u0000"}`, `{"a":"x\\\ufffd"}`, false},
		{"a surrogate pair", `"\uD83D\uDE00"`, `"\uD83D\uDE00"`, true},
		{"a high surrogate alone", `"\ud83d."`, `"\ufffd."`, false},
		{"a high surrogate at the end", `"\ud83d"`, `"\ufffd"`, false},
		{"a low surrogate alone", `"\ude00"`, `"\ufffd"`, false},
		{"a high surrogate before a pair", `"\ud83d\ud83d\ude00"`, `"\ufffd\ud83d\ude00"`, false},
		{"a high surrogate before U+0000", `"\ud83d\u0000"`, `"\ufffd\ufffd"`, false},
		{"bytes that are no UTF-8", "\"Caf\xe9\"", "\"Caf\uFFFD\"", false},
		{"the largest number", `1e131071`, `1e131071`, true},
		{"a number too large", `[1,-1e131072]`, `[1,null]`, false},
		{"a number too large in a member", `{"a":{"b":1e200000},"c":"1e200000"}`, `{"a":{"b":null},"c":"1e200000"}`, false},
		{"numbers too large around an escape", `[1e200000,"\u0000",2,1e200000]`, `[null,"\ufffd",2,null]`, false},
		{"the most decimal places", `1.5e-16382`, `1.5e-16382`, true},
		{"too many decimal places", `1.5e-16383`, `null`, false},
		{"an exponent past every integer", `1e99999999999999999999`, `null`, false},
		{"digits of a number inside a string", `"1e999999"`, `"1e999999"`, true},
		{"no JSON", `{"a":`, `{"a":`, false},
	} {
		if got := string(JSON([]byte(tc.in))); got != tc.want {
			t.Errorf("%s: JSON(%s) = %s, want %s", tc.name, tc.in, got, tc.want)
		} else if json.Valid([]byte(tc.in)) && !Storable([]byte(got)) {
			t.Errorf("%s: JSON(%s) = %s, which is not storable", tc.name, tc.in, got)
		}
		if got := Storable([]byte(tc.in)); got != tc.storable {
			t.Errorf("%s: Storable(%s) = %v, want %v", tc.name, tc.in, got, tc.storable)
		}
	}
	in := []byte(`{"a":"` + strings.Repeat("b", 16) + `"}`)
	if got := JSON(in); &got[0] != &in[0] {
		t.Error("a document with nothing to clean was copied")
	}
}
