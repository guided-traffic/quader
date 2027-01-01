package untrusted

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// The blocks of a hand-made frame, each with the bit of the last one set where last is.
func block(kind, size int, last bool, body ...byte) []byte {
	h := uint32(size<<3 | kind<<1)
	if last {
		h |= 1
	}
	return append(binary.LittleEndian.AppendUint32(nil, h)[:3], body...)
}

func rawBlock(body []byte, last bool) []byte      { return block(0, len(body), last, body...) }
func runBlock(b byte, size int, last bool) []byte { return block(1, size, last, b) }

// frame is a frame without a stated size and a checksum that declares a window of 1 << log bytes.
func frame(log int, blocks ...[]byte) []byte {
	return append([]byte("\x28\xb5\x2f\xfd\x00"+string([]byte{byte(log-10) << 3})), bytes.Join(blocks, nil)...)
}

// farMatch is a frame that declares 128 MiB whose last block repeats 4 KiB of its first across 200 KiB of zeros: what decodes it holds a
// window of at least 204 KiB. It returns the content too, of 208 KiB; the frame has some 4 KiB.
func farMatch(t testing.TB) (stream []byte, content string) {
	t.Helper()
	noise := make([]byte, 4<<10)
	for i, x := 0, uint32(1); i < len(noise); i++ {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		noise[i] = byte(x)
	}
	content = string(noise) + strings.Repeat("\x00", 200<<10) + string(noise)
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf, zstd.WithWindowSize(1<<20), zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(zw, content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	stream = buf.Bytes()
	if stream[4]&0x20 != 0 || stream[5] != 0x50 || len(stream) > 6<<10 {
		t.Fatalf("the encoder wrote %d bytes, descriptor %x %x", len(stream), stream[4], stream[5])
	}
	stream[5] = 0x88
	return stream, content
}

// byNeed reads a stream by need with a window of at most window, and returns the content and what was charged.
func byNeed(stream []byte, window int64) (string, []int64, error) {
	var charged []int64
	frames := newZstdFrames(bytes.NewReader(stream), 1<<30, window, &decoderWork{release: func() {}, charge: func(n int64) error {
		charged = append(charged, n)
		return nil
	}})
	r, err := zstdByNeed(frames, frames)
	if err != nil {
		return "", nil, err
	}
	b, err := io.ReadAll(r)
	return string(b), charged, err
}

// R-ARCH-028 (architecture.md Q-ARCH-1598): a Zstandard stream read by need is held to the window its decoding needs, not to the one its
// header claims. What zstd --ultra -22 writes from a pipe declares 128 MiB whatever it holds; it is read with a few hundred KiB. Unit;
// 0.02 s; streams of at most 6 KiB, one of 1.2 MiB of zeros.
func TestR_ARCH_028_AFrameReadByNeedGetsTheWindowItsContentNeeds(t *testing.T) {
	text := strings.Repeat("Package: hello\n", 68)
	far, farText := farMatch(t)
	raw := make([]byte, zstdBlock)
	var big [][]byte
	for i := range 10 {
		big = append(big, rawBlock(raw, i == 9))
	}
	var runs [][]byte
	for i := range 24 {
		runs = append(runs, runBlock('x', zstdBlock, i == 23))
	}
	segment := append([]byte("\x28\xb5\x2f\xfd\xa0\x00\x00\x24\x00"), bytes.Join(runs[:17], nil)...) // states 2.25 MiB
	segment = append(segment, runBlock('x', zstdBlock, true)...)
	stated := append([]byte("\x28\xb5\x2f\xfd\x84\x88\xfc\x03\x00\x00"), fromHex(t, zstd22)[6:]...) // 1,020 bytes

	const mib = 1 << 20
	for _, c := range []struct {
		name    string
		stream  []byte
		window  int64
		want    string
		decoder int64 // what the module allocates for the window
	}{
		{"zstd --ultra -22 of 1,020 bytes", fromHex(t, zstd22), MaxWindow, text, 2 * zstdBlock},
		{"a frame that states 1,020 bytes and declares 128 MiB", stated, MaxWindow, text, 2 * zstdBlock},
		{"behind a skippable frame", append([]byte("\x50\x2a\x4d\x18\x03\x00\x00\x00abc"), fromHex(t, zstd22)...), MaxWindow, text, 2 * zstdBlock},
		{"a small window as declared", frame(12, rawBlock([]byte("hello"), true)), MaxWindow, "hello", 2 << 12},
		{"a match 204 KiB back, sized by its blocks", far, MaxWindow, farText, 2 * 256 << 10},
		{"3 MiB of runs, sized by their blocks", frame(27, runs...), MaxWindow, strings.Repeat("x", 3*mib), 4 * mib},
		{"content larger than the bound that needs no window", frame(27, runs...), 2 * mib, strings.Repeat("x", 3*mib), 3 * mib},
		{"a bound that is no window: the next smaller one", frame(27, runs...), 3*mib - 1, strings.Repeat("x", 3*mib), 2*mib + 3*mib/4 + mib},
		{"a frame longer than the look: the bound", frame(27, big...), 4 * mib, strings.Repeat("\x00", 10*zstdBlock), 5 * mib},
		{"a frame of one segment above the bound", segment, 2 * mib, strings.Repeat("x", 18*zstdBlock), 3 * mib},
		{"a frame of one segment within it", segment, MaxWindow, strings.Repeat("x", 18*zstdBlock), 18*zstdBlock + mib},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, charged, err := byNeed(c.stream, c.window)
			if err != nil || got != c.want {
				t.Fatalf("%d bytes, %v; want %d", len(got), err, len(c.want))
			}
			if len(charged) != 1 || charged[0] < c.decoder || charged[0] > c.decoder+2*zstdLook+256<<10 {
				t.Fatalf("charged %d, want %d and the look", charged, c.decoder)
			}
		})
	}
	t.Run("the decoder allocates what is charged", func(t *testing.T) {
		stream := fromHex(t, zstd22)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, _, err := byNeed(stream, MaxWindow)
		runtime.ReadMemStats(&after)
		if n := after.TotalAlloc - before.TotalAlloc; err != nil || n > mib {
			t.Fatalf("%d bytes allocated for a stream of %d that declares 128 MiB, %v", n, len(stream), err)
		}
	})
}

// R-ARCH-028 (Q-ARCH-1598): what a stream read by need is refused for: content that reaches back further than the bound, after every byte
// before it was right, and a later frame that declares more. A damaged stream stays damage, the source's failure the source's and a refused
// charge the charge's error. Unit; milliseconds; streams of at most 6 KiB. The first case holds the words of the module's error, which has
// no value: an update that rewords them fails here.
func TestR_ARCH_028_AStreamReadByNeedIsRefusedForWhatItNeeds(t *testing.T) {
	far, content := farMatch(t)
	text := strings.Repeat("Package: hello\n", 68)
	small := fromHex(t, zstd22)
	t.Run("a match past the bound", func(t *testing.T) {
		got, _, err := byNeed(far, zstdBlock)
		if !IsTooLarge(err) || !errors.Is(err, ErrWindow) || !strings.Contains(err.Error(), "the content needs a window of more than 131072 bytes") {
			t.Fatal(err)
		}
		if len(got) < zstdBlock || !strings.HasPrefix(content, got) {
			t.Fatalf("%d bytes before the refusal, or wrong ones", len(got))
		}
	})
	t.Run("a match past the content the caller takes is content past it", func(t *testing.T) {
		r, err := NewZstdReaderByNeed(t.Context(), bytes.NewReader(far), 140<<10, MaxWindow)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, r); !IsTooLarge(err) || errors.Is(err, ErrWindow) {
			t.Fatal(err)
		}
	})
	t.Run("a size the frame states past the content the caller takes is refused at once", func(t *testing.T) {
		r, err := NewZstdReaderByNeed(t.Context(), bytes.NewReader(append([]byte("\x28\xb5\x2f\xfd\xa0\x00\x00\x02\x00"), runBlock('x', zstdBlock, true)...)), 100<<10, MaxWindow)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := io.Copy(io.Discard, r); n != 0 || !IsTooLarge(err) || errors.Is(err, ErrWindow) {
			t.Fatalf("%d bytes, %v", n, err)
		}
	})
	t.Run("a later frame that declares more", func(t *testing.T) {
		for name, later := range map[string][]byte{"with a window": small, "of one segment": []byte("\x28\xb5\x2f\xfd\xa0\x00\x00\x00\x08\x09\x00\x00x")} {
			got, _, err := byNeed(append(bytes.Clone(small), later...), MaxWindow)
			if got != text || !errors.Is(err, ErrWindow) || !strings.Contains(err.Error(), "a later frame") {
				t.Fatalf("%s: %d bytes, %v", name, len(got), err)
			}
		}
	})
	t.Run("a later frame within the bound is charged what it adds", func(t *testing.T) {
		got, charged, err := byNeed(append(bytes.Clone(small), fromHex(t, zstd21)...), MaxWindow)
		if err != nil || got != text+text || len(charged) != 2 || charged[0]+charged[1] < 65<<20 {
			t.Fatalf("%d bytes, charged %d, %v", len(got), charged, err)
		}
	})
	t.Run("damage", func(t *testing.T) {
		sum := bytes.Clone(small)
		sum[len(sum)-1] ^= 1
		// The first block, which holds what the last one repeats, is a run of n bytes: a match reaches back before the content.
		first := readZstdBlock(far[6:9])
		before := func(n int) []byte {
			return append(append(bytes.Clone(far[:6]), runBlock(0, n, false)...), far[9+first.stored:]...)
		}
		for n, offset := range map[int]string{1: "(126929)", 127_000: "(208896)"} { // within the bound, and past it
			if _, _, err := byNeed(before(n), zstdBlock); err == nil || !strings.Contains(err.Error(), "match offset "+offset) {
				t.Fatalf("the stream made with a run of %d ends with %v", n, err)
			}
		}
		for name, c := range map[string]struct {
			stream []byte
			window int64
		}{
			"a wrong checksum":                {sum, MaxWindow},
			"a stream that breaks off":        {small[:len(small)-8], MaxWindow},
			"a header that breaks off":        {small[:5], MaxWindow},
			"a cut frame that breaks off":     {far[:len(far)-8], zstdBlock},
			"a match before the content":      {before(1), zstdBlock},
			"one that reaches past the bound": {before(127_000), zstdBlock},
			"a block of the reserved type":    {frame(27, block(3, 0, true)), MaxWindow},
			"a block larger than a block may": {frame(27, runBlock('x', zstdBlock+1, true)), MaxWindow},
			"no Zstandard":                    {[]byte("hello, world"), MaxWindow},
		} {
			if _, _, err := byNeed(c.stream, c.window); err == nil || IsTooLarge(err) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
	t.Run("the source's failure and a refused charge", func(t *testing.T) {
		lost, full := errors.New("the store is gone"), errors.New("no room")
		for _, at := range []int{0, 3, 5, 7, 20, len(small) - 2, len(small)} {
			r, err := NewZstdReaderByNeed(t.Context(), io.MultiReader(bytes.NewReader(small[:at]), failing{lost}), 1<<20, MaxWindow)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadAll(r); !errors.Is(err, lost) {
				t.Errorf("the source fails after %d bytes: %v", at, err)
			}
		}
		frames := newZstdFrames(bytes.NewReader(small), 1<<20, MaxWindow, &decoderWork{release: func() {}, charge: func(int64) error { return full }})
		r, err := zstdByNeed(frames, frames)
		if err != nil {
			t.Fatal(err)
		}
		if b, err := io.ReadAll(r); len(b) != 0 || !errors.Is(err, full) {
			t.Errorf("%d bytes, %v", len(b), err)
		}
	})
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

// FuzzR_ARCH_028_ZstdByNeed: whatever the bytes, a stream read by need gives what the module gives with a window of its own of up to 8 MiB,
// or ends with a bound crossed after bytes that are right.
func FuzzR_ARCH_028_ZstdByNeed(f *testing.F) {
	far, _ := farMatch(f)
	small, err := hex.DecodeString(zstd22)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(small)
	f.Add(far)
	f.Add(append(bytes.Clone(small), small...))
	f.Add(frame(27, runBlock('x', zstdBlock, false), rawBlock([]byte("hello"), true)))
	f.Add([]byte("\x28\xb5\x2f\xfd\x60\x00\x02\x03\x90\x00x"))
	f.Add([]byte("\x50\x2a\x4d\x18\x03\x00\x00\x00abc\x28\xb5\x2f\xfd\x20\x01\x09\x00\x00x"))
	const limit, window = 1 << 20, 8 << 20
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) >= 6 && data[4]&0x20 == 0 && data[5] > 0x68 {
			data[5] = 0x68 // 8 MiB, what the module below may hold
		}
		zr, err := openZstd(bytes.NewReader(data), window, window)
		if err != nil {
			t.Fatal(err)
		}
		defer zr.Close()
		want, wantErr := io.ReadAll(Limit(zr, limit))
		if errors.Is(wantErr, zstd.ErrWindowSizeExceeded) || errors.Is(wantErr, zstd.ErrDecoderSizeExceeded) {
			return // the module's own bound; what it would have read is not known
		}
		r, err := NewZstdReaderByNeed(t.Context(), bytes.NewReader(data), limit, zstdBlock)
		if err != nil {
			t.Fatal(err)
		}
		got, gotErr := io.ReadAll(r)
		switch {
		case !bytes.HasPrefix(want, got):
			t.Fatalf("read %d bytes that the module reads otherwise", len(got))
		case gotErr == nil && (wantErr != nil || len(got) != len(want)):
			t.Fatalf("read %d bytes to the end; the module read %d, %v", len(got), len(want), wantErr)
		case gotErr != nil && wantErr == nil && !IsTooLarge(gotErr):
			t.Fatalf("a stream the module reads ends with %v", gotErr)
		}
	})
}
