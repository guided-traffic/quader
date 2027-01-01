package untrusted

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/pierrec/lz4/v4"
	"github.com/ulikunitz/xz/lzma"
)

func lz4Of(t *testing.T, s string, options ...lz4.Option) string {
	t.Helper()
	var b bytes.Buffer
	w := lz4.NewWriter(&b)
	if err := w.Apply(options...); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, s); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// lzipOf is an lzip member of s whose header states the dictionary byte dict.
func lzipOf(t *testing.T, s string, dict byte) string {
	t.Helper()
	var b bytes.Buffer
	w, err := lzma.WriterConfig{Properties: &lzma.Properties{LC: 3, LP: 0, PB: 2}, DictCap: 1 << 16, EOSMarker: true}.NewWriter(&b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, s); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	stream := b.Bytes()[lzma.HeaderLen:]
	le := binary.LittleEndian
	out := append([]byte{'L', 'Z', 'I', 'P', 1, dict}, stream...)
	out = le.AppendUint32(out, crc32.ChecksumIEEE([]byte(s)))
	out = le.AppendUint64(out, uint64(len(s)))
	return string(le.AppendUint64(out, uint64(len(stream)+lzipHeaderLen+lzipTrailerLen)))
}

// R-MAL-007: an lz4 and an lzip stream are read frame by frame and member by member, as their tools read them, and what follows the last
// one is left.
func TestR_MAL_007_TheFramesAndMembersOfAStreamAreReadOneAfterAnother(t *testing.T) {
	long := strings.Repeat("quader ", 40_000) // more than one block of 64 KiB
	skip := "\x50\x2a\x4d\x18\x03\x00\x00\x00abc"
	summed := []lz4.Option{lz4.BlockSizeOption(lz4.Block64Kb), lz4.BlockChecksumOption(true), lz4.SizeOption(uint64(len(long)))}
	lzip := func(br *bufio.Reader, max int64) io.Reader { return NewLzipReader(t.Context(), br, max) }
	open := map[string]func(*bufio.Reader, int64) io.Reader{"lz4": NewLZ4Reader, "lzip": lzip}
	for name, c := range map[string]struct {
		kind, stream, want, rest string
	}{
		"an lz4 frame":              {"lz4", lz4Of(t, "text"), "text", ""},
		"every option of a frame":   {"lz4", lz4Of(t, long, summed...), long, ""},
		"two frames, one skippable": {"lz4", lz4Of(t, "one ") + skip + lz4Of(t, "two"), "one two", ""},
		"other bytes after a frame": {"lz4", lz4Of(t, "text") + "more bytes", "text", "more bytes"},
		"few bytes after a frame":   {"lz4", lz4Of(t, "text") + "xy", "text", "xy"},
		"the legacy format":         {"lz4", lz4Of(t, long, lz4.LegacyOption(true)), long, ""},
		"an lzip member":            {"lzip", lzipOf(t, long, 16), long, ""},
		"two members":               {"lzip", lzipOf(t, "one ", 16) + lzipOf(t, "two", 12), "one two", ""},
		"other bytes after one":     {"lzip", lzipOf(t, "text", 16) + "LZI", "text", "LZI"},
	} {
		if head := []byte(c.stream[:min(len(c.stream), 512)]); LZ4Header(head) != (c.kind == "lz4") || LzipHeader(head) != (c.kind == "lzip") {
			t.Errorf("%s: its header is not told", name)
		}
		br := bufio.NewReader(strings.NewReader(c.stream))
		got, err := io.ReadAll(open[c.kind](br, 1<<20))
		rest, _ := io.ReadAll(br)
		if err != nil || string(got) != c.want || string(rest) != c.rest {
			t.Errorf("%s: %d bytes and %q after them (%v)", name, len(got), rest, err)
		}
		if _, err := io.ReadAll(open[c.kind](bufio.NewReader(strings.NewReader(c.stream)), 3)); !IsTooLarge(err) || errors.Is(err, ErrWindow) {
			t.Errorf("%s: past the bound: %v", name, err)
		}
	}
}

// R-MAL-007: a stream that is cut short, or whose content is not what its checksum states, is refused; so is one whose reader would need a
// dictionary past the bound or one the stream does not hold, each with a mark of its own.
func TestR_MAL_007_AStreamThatBreaksIsToldFromOneThatIsNotRead(t *testing.T) {
	lzip := func(br *bufio.Reader, max int64) io.Reader { return NewLzipReader(t.Context(), br, max) }
	member, frame := lzipOf(t, "text", 16), lz4Of(t, "text")
	change := func(s string, at int, b byte) string { return s[:at] + string([]byte{b}) + s[at+1:] }
	many := strings.Repeat(lzipOf(t, "", 26), 2) // 64 MiB each for no content
	for name, c := range map[string]struct {
		open   func(*bufio.Reader, int64) io.Reader
		stream string
		mark   error
	}{
		"a member cut short":          {lzip, member[:len(member)-25], nil},
		"its trailer cut short":       {lzip, member[:len(member)-1], nil},
		"another checksum":            {lzip, change(member, len(member)-20, 0), nil},
		"another size":                {lzip, change(member, len(member)-16, 9), nil},
		"another length":              {lzip, change(member, len(member)-8, 9), nil},
		"a member of another version": {lzip, member + change(member, 4, 9), nil},
		"a dictionary past the bound": {lzip, change(member, 5, 27), ErrWindow},
		"many of the largest":         {lzip, many, ErrWindow},
		"a frame cut short":           {NewLZ4Reader, frame[:len(frame)-1], nil},
		"a frame's changed content":   {NewLZ4Reader, strings.Replace(frame, "text", "next", 1), nil},
		"a second frame cut short":    {NewLZ4Reader, frame + frame[:3], nil},
		"a frame with a dictionary":   {NewLZ4Reader, lz4Of(t, "text", lz4.DictionaryOption([]byte("a dictionary")), lz4.DictionaryIDOption(7)), ErrDictionary},
	} {
		_, err := io.ReadAll(c.open(bufio.NewReader(strings.NewReader(c.stream)), 1<<20))
		if err == nil || c.mark != nil && !errors.Is(err, c.mark) || c.mark == nil && (errors.Is(err, ErrWindow) || errors.Is(err, ErrDictionary)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	fail := errors.New("the source fails")
	for name, open := range map[string]func(*bufio.Reader, int64) io.Reader{member[:20]: lzip, frame[:9]: NewLZ4Reader} {
		if _, err := io.ReadAll(open(bufio.NewReader(io.MultiReader(strings.NewReader(name), failing{fail})), 1<<20)); !errors.Is(err, fail) {
			t.Errorf("%q: a source that fails: %v", name[:4], err)
		}
	}
}

// R-MAL-007: a stream compress(1) wrote (compress -b 11 of macOS 27; GNU gzip 1.13 reads the same) is read to its end, over codes of 9 to 11 bits and a table that is
// cleared once; one of the forms without a clearing code too. A code that names nothing breaks it, and content that has only its magic is none.
func TestR_MAL_007_ACompressStreamIsReadToItsEnd(t *testing.T) {
	var b strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&b, "stone %d\n", i%20)
	}
	want := b.String()[:14_000]
	b.Reset()
	for i := range 3000 {
		fmt.Fprintf(&b, "quader %d\n", i*37%50)
	}
	want += b.String()[:12_000]
	stream, err := os.ReadFile("testdata/cleared.Z")
	if err != nil {
		t.Fatal(err)
	}
	read := func(s []byte, most int64) (string, error) {
		r, err := NewCompressReader(bytes.NewReader(s), most)
		if err != nil {
			return "", err
		}
		got, err := io.ReadAll(r)
		return string(got), err
	}
	if got, err := read(stream, 1<<20); err != nil || got != want || !CompressHeader(stream[:512]) {
		t.Errorf("%d bytes of %d (%v)", len(got), len(want), err)
	}
	if _, err := read(stream, 100); !IsTooLarge(err) {
		t.Errorf("past the bound: %v", err)
	}
	// "aaa" and "b" in codes of 9 bits: a, the first entry of the table, which is not yet complete, and b.
	for name, c := range map[string]struct {
		flags byte
		codes []int
		want  string
		fails bool
	}{
		"with a clearing code":     {0x90, []int{'a', 257, 'b'}, "aaab", false},
		"without one":              {0x10, []int{'a', 256, 'b'}, "aaab", false},
		"cleared at once":          {0x90, []int{'a', 256}, "a", false},
		"a code that is not there": {0x90, []int{'a', 258}, "a", true},
		"a first code of no byte":  {0x90, []int{300}, "", true},
		"codes of 8 bits":          {0x88, []int{'a'}, "", true},
		"codes of 17 bits":         {0x91, []int{'a'}, "", true},
		"a reserved flag":          {0xb0, []int{'a'}, "", true},
	} {
		bits, s := 0, []byte{0x1f, 0x9d, c.flags}
		for i, code := range c.codes {
			bits |= code << (9 * i)
		}
		for i := 0; i < 9*len(c.codes); i += 8 {
			s = append(s, byte(bits>>i))
		}
		if got, err := read(s, 1<<20); got != c.want || (err != nil) != c.fails || CompressHeader(s) == c.fails {
			t.Errorf("%s: %q (%v)", name, got, err)
		}
	}
	if CompressHeader([]byte(lzwMagic)) || CompressHeader(append(stream[:3:3], bytes.Repeat([]byte("other"), 100)...)) {
		t.Error("the magic alone tells a stream")
	}
}
