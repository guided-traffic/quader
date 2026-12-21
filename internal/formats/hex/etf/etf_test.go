package etf

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// golden reads a file of term_to_binary.escript: one "<name> <hex>" a line.
func golden(t testing.TB, file string) map[string][]byte {
	t.Helper()
	f, err := os.Open("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string][]byte{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		name, h, ok := strings.Cut(sc.Text(), " ")
		b, err := hex.DecodeString(h)
		if !ok || err != nil {
			t.Fatalf("%s: line %q", file, sc.Text())
		}
		out[name] = b
	}
	return out
}

// accepted are the terms of term_to_binary.escript's first list as Decode returns them, each map's pairs in Erlang's order.
var accepted = map[string]Term{
	"error_404": Map{{"message", "Page not found"}, {"status", int64(404)}},
	"validation_422": Map{
		{"errors", Map{
			{"requirements", Map{{"decimal", "is not a package name"}}},
			{"version", "must be a version Elixir reads"},
		}},
		{"message", "Validation error(s)"},
		{"status", int64(422)},
	},
	"publish_201": Map{
		{"checksum", "c8d560ead9af89b4a06b7f780d9d359e3882477e51d5284cf8fced89c0066a71"},
		{"configs", Map{}},
		{"downloads", int64(0)},
		{"has_docs", Atom("false")},
		{"html_url", Atom("nil")},
		{"meta", List{}},
		{"retired", Atom("true")},
		{"url", "http://quader/api/hex/p/r/api/packages/acme_tiny/releases/0.1.0"},
		{"version", "0.1.0"},
	},
	"users_me":    Map{{"organizations", List{}}, {"username", "ci"}},
	"retire_body": Map{{"message", "broken"}, {"reason", "security"}},
	"integers": List{
		int64(0), int64(1), int64(255), int64(256), int64(-1), int64(2147483647), int64(-2147483648),
		int64(2147483648), int64(-2147483649), int64(9223372036854775807), int64(-9223372036854775808),
	},
	"charlist":     List{int64('a'), int64('b'), int64('c')},
	"unicode_list": List{int64('h'), int64(233), int64(8364)},
	"empty":        List{List{}, "", Map{}, Tuple{}},
	"tuple":        Tuple{Atom("ok"), "x", List{int64(1), int64(2)}},
	"atoms":        List{Atom("true"), Atom("false"), Atom("nil"), Atom("quoted atom"), Atom("héllo")},
	"mixed_keys":   Map{{int64(1), Atom("a")}, {Tuple{Atom("t")}, int64(4)}, {List{}, int64(3)}, {"b", int64(2)}},
	"nested":       List{List{List{List{"deep"}}}},
	"bytes":        "\x00\x01\x02\xff",
}

// R-HEX-008: the encoder's bytes equal Erlang/OTP 29.2's term_to_binary/1 for every shape of Hex's API bodies, and the decoder
// reads them back to the same terms.
func TestR_HEX_008_EncodeIsTermToBinaryAndDecodeReadsIt(t *testing.T) {
	want := golden(t, "accepted.txt")
	for name, term := range accepted {
		b, ok := want[name]
		if !ok {
			t.Fatalf("%s: no golden bytes", name)
		}
		got, err := Encode(term)
		if err != nil || !bytes.Equal(got, b) {
			t.Errorf("%s: Encode = %x, %v; term_to_binary %x", name, got, err, b)
		}
		back, err := Decode(b, DefaultLimits())
		if err != nil || !reflect.DeepEqual(back, term) {
			t.Errorf("%s: Decode = %#v, %v", name, back, err)
		}
	}
}

// R-HEX-008: Encode takes Go's forms besides the package's own and writes a map's pairs in Erlang's order whatever order they
// are given in.
func TestR_HEX_008_EncodeTakesGoFormsAndSortsMaps(t *testing.T) {
	want := golden(t, "accepted.txt")
	given := Map{
		{"version", "0.1.0"},
		{"url", "http://quader/api/hex/p/r/api/packages/acme_tiny/releases/0.1.0"},
		{"retired", true},
		{"meta", List{}},
		{"html_url", nil},
		{"has_docs", false},
		{"downloads", 0},
		{"configs", Map{}},
		{"checksum", []byte("c8d560ead9af89b4a06b7f780d9d359e3882477e51d5284cf8fced89c0066a71")},
	}
	if got, err := Encode(given); err != nil || !bytes.Equal(got, want["publish_201"]) {
		t.Fatalf("Encode = %x, %v", got, err)
	}
	for _, bad := range []Term{3.5, Map{{"a", 1}, {"a", 2}}, Atom(strings.Repeat("a", 256)), Atom("\xff"), List{struct{}{}}} {
		if _, err := Encode(bad); err == nil {
			t.Errorf("Encode(%#v) = nil error", bad)
		}
	}
	self := List{nil}
	self[0] = self
	if _, err := Encode(self); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a list that holds itself: %v", err)
	}
}

// R-HEX-008: the body hex_core 0.22.0 sends for mix hex.retire (53 bytes) gives its reason and message.
func TestR_HEX_008_DecodeReadsTheRetireBody(t *testing.T) {
	b := golden(t, "accepted.txt")["retire_body"]
	if len(b) != 53 {
		t.Fatalf("%d bytes", len(b))
	}
	term, err := Decode(b, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	m, _ := term.(Map)
	reason, ok1 := m.Binary("reason")
	message, ok2 := m.Binary("message")
	if !ok1 || !ok2 || reason != "security" || message != "broken" {
		t.Fatalf("%#v", term)
	}
	if _, ok := m.Binary("other"); ok {
		t.Fatal("a key the body lacks")
	}
	if _, ok := (Map{{"n", int64(1)}}).Binary("n"); ok {
		t.Fatal("an integer read as a binary")
	}
}

// R-HEX-008: the Latin-1 atoms Erlang wrote before OTP 26 read as their text.
func TestR_HEX_008_DecodeReadsLatin1Atoms(t *testing.T) {
	term, err := Decode(golden(t, "accepted.txt")["older_atoms_latin1"], DefaultLimits())
	if err != nil || !reflect.DeepEqual(term, List{Atom("abc"), Atom("héllo"), Atom("true")}) {
		t.Fatalf("%#v, %v", term, err)
	}
}

// R-HEX-008: a fun, a reference, a pid, a port, a float, a compressed term, an integer past int64, an improper list and a
// bitstring, each as Erlang/OTP 29.2 wrote it, are refused whole.
func TestR_HEX_008_DecodeRefusesWhatHexNeverSends(t *testing.T) {
	refused := golden(t, "refused.txt")
	if len(refused) != 10 {
		t.Fatalf("%d refused terms", len(refused))
	}
	for name, b := range refused {
		want := ErrUnsupported
		if name == "improper_list" {
			want = ErrMalformed
		}
		if term, err := Decode(b, DefaultLimits()); !errors.Is(err, want) {
			t.Errorf("%s: %#v, %v", name, term, err)
		}
	}
}

// R-HEX-008: the bounds and the structure: a body past its size, a term past its depth, a length the body cannot hold, an atom
// past 255 characters, a key twice, a cut term, bytes after it, another version.
func TestR_HEX_008_DecodeRefusesPastItsBounds(t *testing.T) {
	nest := func(n int) []byte {
		b := []byte{Version}
		for range n {
			b = append(b, tagList, 0, 0, 0, 1)
		}
		b = append(b, tagNil)
		for range n {
			b = append(b, tagNil)
		}
		return b
	}
	lim := DefaultLimits()
	if _, err := Decode(nest(32), lim); err != nil {
		t.Fatalf("32 levels: %v", err)
	}
	longAtom := append([]byte{Version, tagAtomUTF8, 1, 0}, bytes.Repeat([]byte("a"), 256)...)
	wideAtom := append([]byte{Version, tagAtomUTF8, 1, 0xfe}, bytes.Repeat([]byte("é"), 255)...)
	cases := []struct {
		name string
		body []byte
		want error
	}{
		{"past MaxBytes", append([]byte{Version, tagBinary, 0, 1, 0, 0}, make([]byte, 64<<10)...), ErrTooLarge},
		{"33 levels", nest(33), ErrTooLarge},
		{"a list of 4 billion elements", []byte{Version, tagList, 0xff, 0xff, 0xff, 0xff, tagNil}, ErrTooLarge},
		{"a map of 2 billion pairs", []byte{Version, tagMap, 0x7f, 0xff, 0xff, 0xff, tagNil, tagNil}, ErrTooLarge},
		{"a binary longer than the body", []byte{Version, tagBinary, 0, 0, 1, 0, 'a'}, ErrMalformed},
		{"an atom of 256 characters", longAtom, ErrMalformed},
		{"an atom that is not UTF-8", []byte{Version, tagSmallAtomUTF8, 1, 0xff}, ErrMalformed},
		{"a key twice", []byte{Version, tagMap, 0, 0, 0, 2, tagSmallInteger, 1, tagNil, tagInteger, 0, 0, 0, 1, tagNil}, ErrMalformed},
		{"a cut term", []byte{Version, tagInteger, 0, 0}, ErrMalformed},
		{"bytes after the term", []byte{Version, tagNil, tagNil}, ErrMalformed},
		{"another version", []byte{130, tagNil}, ErrMalformed},
		{"no bytes", nil, ErrMalformed},
		{"a big integer's sign 2", []byte{Version, tagSmallBig, 1, 2, 1}, ErrMalformed},
		{"2^64 in nine bytes", []byte{Version, tagSmallBig, 9, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, ErrUnsupported},
		{"2^63", []byte{Version, tagSmallBig, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0x80}, ErrUnsupported},
		{"a large big", []byte{Version, 111, 0, 0, 0, 1, 0, 1}, ErrUnsupported},
		{"an atom cache reference", []byte{Version, 82, 0}, ErrUnsupported},
	}
	for _, c := range cases {
		if term, err := Decode(c.body, lim); !errors.Is(err, c.want) {
			t.Errorf("%s: %#v, %v", c.name, term, err)
		}
	}
	if term, err := Decode(wideAtom, lim); err != nil || term != Atom(strings.Repeat("é", 255)) {
		t.Errorf("an atom of 255 characters in 510 bytes: %v", err)
	}
	if term, err := Decode([]byte{Version, tagSmallBig, 8, 1, 0, 0, 0, 0, 0, 0, 0, 0x80}, lim); err != nil || term != int64(-1<<63) {
		t.Errorf("-2^63: %v, %v", term, err)
	}
}

// R-HEX-008: whatever the bytes, Decode returns a term or an error and never panics; a term it returns encodes, and the encoding
// decodes to the same term with each map in Erlang's order.
func FuzzR_HEX_008_Decode(f *testing.F) {
	for _, b := range golden(f, "accepted.txt") {
		f.Add(b)
	}
	for _, b := range golden(f, "refused.txt") {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		term, err := Decode(body, DefaultLimits())
		if err != nil {
			return
		}
		enc, err := Encode(term)
		if err != nil {
			t.Fatalf("Encode(%#v): %v", term, err)
		}
		back, err := Decode(enc, Limits{MaxBytes: 1 << 20, MaxDepth: 32})
		if err != nil {
			t.Fatalf("Decode(Encode(%#v)): %v", term, err)
		}
		again, err := Encode(back)
		if err != nil || !bytes.Equal(again, enc) {
			t.Fatalf("Encode is not stable: %x, %x", enc, again)
		}
	})
}
