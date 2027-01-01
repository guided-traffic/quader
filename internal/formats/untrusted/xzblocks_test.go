package untrusted

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
)

func xzBlocksOf(t *testing.T, data []byte, blockSize int64) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := xz.WriterConfig{DictCap: 1 << 16, BlockSize: blockSize}.NewWriter(&b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// R-DEB-039: the block reader decodes a stream of one block and of many, refuses a block that declares a dictionary over its bound before
// a byte of it is decoded, refuses a filter chain it does not read and caps the decompressed bytes.
func TestR_DEB_039_TheXZBlockReaderBoundsTheDictionary(t *testing.T) {
	data := []byte(strings.Repeat("quader reads the data archive as a stream. ", 2000))
	for _, bs := range []int64{0, 4096} {
		r, err := NewXZBlocksReader(t.Context(), bytes.NewReader(xzBlocksOf(t, data, bs)), 1<<20, 8<<20)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("block size %d: %d bytes, %v", bs, len(got), err)
		}
	}

	stream := xzBlocksOf(t, data, 0)
	at := bytes.Index(stream[12:], []byte{0x21, 0x01}) + 12 + 2
	big := append([]byte(nil), stream...)
	big[at] = 40 // 4 GiB
	r, err := NewXZBlocksReader(t.Context(), bytes.NewReader(big), 1<<20, 8<<20)
	if err == nil {
		_, err = io.ReadAll(r)
	}
	if !IsTooLarge(err) {
		t.Fatalf("a 4 GiB dictionary: %v", err)
	}

	bcj := append([]byte(nil), stream...)
	bcj[13] |= 0x01 // two filters
	if r, err := NewXZBlocksReader(t.Context(), bytes.NewReader(bcj), 1<<20, 8<<20); err == nil {
		if _, err = io.ReadAll(r); err == nil || IsTooLarge(err) || !errors.Is(err, ErrFilter) {
			t.Fatalf("a filter chain: %v", err)
		}
	}

	r, err = NewXZBlocksReader(t.Context(), bytes.NewReader(stream), 1000, 8<<20)
	if err == nil {
		_, err = io.ReadAll(r)
	}
	if !IsTooLarge(err) {
		t.Fatalf("the decompressed cap: %v", err)
	}
	if _, err := NewXZBlocksReader(t.Context(), strings.NewReader("not xz at all"), 1<<20, 8<<20); err == nil {
		t.Fatal("a stream that is no xz was read")
	}
}

// malware-scanning.md R-MAL-007: the streams reader reads concatenated streams as xz -d does, a stream of many blocks (an index of many
// records) and stream padding between them included; the blocks reader stops after the first; content after a stream that is neither
// padding nor a stream is refused, and a dictionary past the bound is TooLarge under ErrWindow.
func TestR_MAL_007_TheXZStreamsReaderReadsEveryStream(t *testing.T) {
	first := []byte(strings.Repeat("the first stream ", 600))
	second := []byte("MALWARE")
	two := append(append(xzBlocksOf(t, first, 1024), 0, 0, 0, 0, 0, 0, 0, 0), xzBlocksOf(t, second, 0)...)
	read := func(open func(context.Context, io.Reader, int64, int64) (io.Reader, error), b []byte) ([]byte, error) {
		r, err := open(t.Context(), bytes.NewReader(b), 1<<20, 8<<20)
		if err != nil {
			return nil, err
		}
		return io.ReadAll(r)
	}
	if got, err := read(NewXZStreamsReader, two); err != nil || !bytes.Equal(got, append(append([]byte{}, first...), second...)) {
		t.Fatalf("two streams: %d bytes, %v", len(got), err)
	}
	if got, err := read(NewXZBlocksReader, two); err != nil || !bytes.Equal(got, first) {
		t.Fatalf("the blocks reader reads the first stream: %d bytes, %v", len(got), err)
	}
	for name, tail := range map[string][]byte{"other bytes": []byte("MALWARE!"), "padding of three bytes": {0, 0, 0}} {
		if _, err := read(NewXZStreamsReader, append(xzBlocksOf(t, first, 0), tail...)); !IsRefused(err) {
			t.Fatalf("%s after a stream: %v", name, err)
		}
	}
	big := xzBlocksOf(t, second, 0)
	big[bytes.Index(big[12:], []byte{0x21, 0x01})+12+2] = 40
	if _, err := read(NewXZStreamsReader, big); !IsTooLarge(err) || !errors.Is(err, ErrWindow) {
		t.Fatalf("a 4 GiB dictionary: %v", err)
	}
}

// malware-scanning.md R-MAL-047: the head reader returns the first bytes the streams reader returns, in the smallest dictionary, and
// refuses what that reader refuses: a dictionary past the bound, and more dictionaries together than the stream's budget. Unit;
// milliseconds; streams of at most 5 KiB.
func TestR_MAL_047_TheXZHeadReaderReadsTheFirstBytesInTheSmallestDictionary(t *testing.T) {
	text := []byte(strings.Repeat("the first stream ", 600))
	ones := strings.Split(strings.Repeat("x", 200), "")
	for name, c := range map[string]struct {
		stream []byte
		window bool
	}{
		"one block":                             {xzBlocksOf(t, text, 0), false},
		"many blocks":                           {xzBlocksOf(t, text, 100), false},
		"two streams":                           {append(xzBlocksOf(t, text[:10], 0), xzBlocksOf(t, text, 0)...), false},
		"xz -9":                                 {fromHex(t, xz9), false},
		"xz -9 with threads":                    {fromHex(t, xz9Threads), false},
		"a stream of three bytes":               {xzOfBlocks(28, true, "x", "yz"), false},
		"a stream cut off":                      {xzBlocksOf(t, text, 0)[:30], false},
		"other content":                         {text, false},
		"a dictionary past the bound":           {xzOfBlocks(29, false, "x"), true},
		"more dictionaries than the stream may": {xzOfBlocks(28, false, ones...), true},
	} {
		read := func(open func(context.Context, io.Reader, int64, int64) (io.Reader, error)) ([]byte, error) {
			r, err := open(t.Context(), bytes.NewReader(c.stream), 1<<20, 64<<20)
			if err != nil {
				return nil, err
			}
			return io.ReadAll(io.LimitReader(r, xzHeadBytes))
		}
		want, werr := read(NewXZStreamsReader)
		got, err := read(NewXZHeadReader)
		if !bytes.Equal(got, want) || fmt.Sprint(err) != fmt.Sprint(werr) || errors.Is(err, ErrWindow) != c.window {
			t.Errorf("%s: %q, %v, want %q, %v", name, got, err, want, werr)
		}
	}
	x := &xzBlocks{maxDict: 64 << 20, head: true}
	if n, err := x.dictionary(xzOfBlocks(28, false, "x")[12:]); n != 4<<10 || err != nil {
		t.Errorf("a dictionary of %d bytes, %v", n, err)
	}
}
