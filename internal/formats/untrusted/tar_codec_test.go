package untrusted_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bzip2 streams below were written by Python 3's bz2 module (libbzip2) in the Miniforge image of conda 26.9.4: the standard
// library writes no bzip2. small is a tar of a.txt ("hello\n"); zeros a tar of one file of 4 MiB of zero bytes, 105 bytes compressed.
const (
	bz2Small = "425a6839314159265359858a5d9700006dfb80c990000440015580000862449e40080820005434827a0099190f2824a6a68c8d341a6207dde8321041e" +
		"8422579c4da59c1021c1763adde2c1c228c41b4ea93c19b9a339daf9e8e5155167522203f177245385090858a5d97"
	bz2Zeros = "425a6839314159265359f5c2be450080c2df80c880400055801000000862009e100008200075094d141a1ea07a9ea054a81900341f5a97a4840176042" +
		"200adb4acce944220000816ce33a18e5f09a129508c4e709aae7dafaeaef7924200fc5dc914e14243d70af914"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func tarZst(t *testing.T, opts []zstd.EOption, build func(tw *tar.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf, opts...)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	build(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func tarXz(t *testing.T, build func(tw *tar.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	xw, err := xz.WriterConfig{DictCap: 1 << 16}.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(xw)
	build(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// readFirst reads the first entry of a tar whole, up to max bytes.
func readFirst(data []byte, max int64, opt untrusted.TarOption) ([]byte, error) {
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(data), untrusted.DefaultLimits(), opt)
	if _, err := tr.Next(); err != nil {
		return nil, err
	}
	return tr.ReadEntry(max)
}

// walk passes over every entry and reads none.
func walk(data []byte, l untrusted.Limits, opt untrusted.TarOption) error {
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(data), l, opt)
	for {
		if _, err := tr.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// R-ARCH-028, formats/conda.md R-CONDA-004 and formats/conan.md R-CONAN-012: a Zstandard-, bzip2- or xz-compressed tar is read with
// the rules and bounds of a gzip one: the ratio of an entry read, the cap of the inflated bytes a walk passes over, and a damaged stream
// refused. Milliseconds; data under 1 KiB compressed.
func TestR_ARCH_028_ZstdBzip2AndXzCompressedTars(t *testing.T) {
	small := tarZst(t, nil, func(tw *tar.Writer) { file(t, tw, "a.txt", "hello\n") })
	zeros := tarZst(t, nil, func(tw *tar.Writer) { file(t, tw, "zeros", strings.Repeat("\x00", 4<<20)) })
	cases := []struct {
		name         string
		opt          untrusted.TarOption
		small, zeros []byte
	}{
		{"Zstandard", untrusted.ZstdCompressed(), small, zeros},
		{"bzip2", untrusted.Bzip2Compressed(), unhex(t, bz2Small), unhex(t, bz2Zeros)},
		{
			"xz", untrusted.XzCompressed(), tarXz(t, func(tw *tar.Writer) { file(t, tw, "a.txt", "hello\n") }),
			// 1.25 MiB of zeros: past the walk's cap of 1 MiB and the ratio, and a quarter of the encoding the race detector slows.
			tarXz(t, func(tw *tar.Writer) { file(t, tw, "zeros", strings.Repeat("\x00", 5<<18)) }),
		},
	}
	for _, c := range cases {
		t.Run(c.name+" reads an entry", func(t *testing.T) {
			got, err := readFirst(c.small, 0, c.opt)
			if err != nil || string(got) != "hello\n" {
				t.Fatalf("%q, %v", got, err)
			}
			if err := walk(c.small, untrusted.DefaultLimits(), c.opt); err != nil {
				t.Fatal(err)
			}
		})
		t.Run(c.name+" an entry read past the ratio is TooLarge", func(t *testing.T) {
			_, err := readFirst(c.zeros, 8<<20, c.opt)
			wantKind(t, err, errs.TooLarge)
			if !strings.Contains(err.Error(), "compresses by more than") {
				t.Fatal(err)
			}
		})
		t.Run(c.name+" a walk past the inflated cap is TooLarge", func(t *testing.T) {
			wantKind(t, walk(c.zeros, untrusted.Limits{StreamBytes: 1 << 20, Entries: 10}, c.opt), errs.TooLarge)
		})
		t.Run(c.name+" a damaged stream is refused and named", func(t *testing.T) {
			err := walk(c.small[:len(c.small)/2], untrusted.DefaultLimits(), c.opt)
			wantKind(t, err, errs.Unprocessable)
			if !strings.Contains(err.Error(), c.name+"-compressed tar") {
				t.Fatal(err)
			}
		})
	}
	t.Run("an xz block whose dictionary is past the memory bound is TooLarge", func(t *testing.T) {
		var buf bytes.Buffer
		xw, err := xz.WriterConfig{DictCap: 8 << 20}.NewWriter(&buf)
		if err != nil {
			t.Fatal(err)
		}
		tw := tar.NewWriter(xw)
		file(t, tw, "a.txt", "hello\n")
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := xw.Close(); err != nil {
			t.Fatal(err)
		}
		err = walk(buf.Bytes(), untrusted.Limits{UncompressedBytes: 1 << 20}, untrusted.XzCompressed())
		wantKind(t, err, errs.TooLarge)
		if !errors.Is(err, untrusted.ErrWindow) {
			t.Fatal(err)
		}
	})
	t.Run("a Zstandard frame whose window is past the memory bound is read, and the decoder's allocation is charged before", func(t *testing.T) {
		// Text whose ratio holds and whose frame ends within the look: the entry's ratio counts what the decoder took, not what was
		// read ahead.
		var text strings.Builder
		for i := 0; text.Len() < 700<<10; i++ {
			fmt.Fprintf(&text, "%x %d\n", i*i*2654435761, i)
		}
		big := tarZst(t, []zstd.EOption{zstd.WithWindowSize(8 << 20)}, func(tw *tar.Writer) { file(t, tw, "a.txt", text.String()) })
		charged, read := int64(0), int64(0)
		src := readerFunc(func(p []byte) (int, error) {
			n := copy(p, big[read:])
			if read += int64(n); n == 0 {
				return 0, io.EOF
			}
			return n, nil
		})
		tr := untrusted.NewTarGz(context.Background(), src, untrusted.Limits{UncompressedBytes: 1 << 20}, untrusted.ZstdCharged(0, func(n int64) error {
			charged += n
			return nil
		}))
		if _, err := tr.Next(); err != nil {
			t.Fatal(err)
		}
		if got, err := tr.ReadEntry(1 << 20); err != nil || string(got) != text.String() {
			t.Fatalf("%d bytes, %v", len(got), err)
		}
		if _, err := tr.Next(); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		// Six blocks of 128 KiB decompress to 768 KiB, the decoder holds twice that, and the look what it read.
		if look := charged - 2*(768<<10); look < int64(len(big))-1<<10 || look > 3*int64(len(big)) {
			t.Fatalf("%d bytes charged for a stream of %d", charged, len(big))
		}
	})
	t.Run("a charge that is refused ends the read with its error before the decoder allocates", func(t *testing.T) {
		full := errors.New("no room")
		tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(small), untrusted.DefaultLimits(), untrusted.ZstdCharged(0, func(int64) error { return full }))
		for range 2 {
			if _, err := tr.Next(); !errors.Is(err, full) {
				t.Fatal(err)
			}
		}
	})
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// R-ARCH-028 and formats/conan.md R-CONAN-012 (architecture.md Q-ARCH-1386): an xz-compressed tar is read as Python's lzma reads it:
// two concatenated streams as one, and every check verified, so that an archive whose block check, block header, index or footer does
// not match is refused before a client's extraction would fail on it. Milliseconds; streams under 1 KiB.
func TestR_ARCH_028_AnXzTarIsVerifiedAsLzmaVerifiesIt(t *testing.T) {
	body := strings.Repeat("quader ", 40)
	good := tarXz(t, func(tw *tar.Writer) { file(t, tw, "a.txt", body) })
	read := func(data []byte) error {
		got, err := readFirst(data, 0, untrusted.XzCompressed())
		if err == nil && string(got) != body {
			return fmt.Errorf("read %q", got)
		}
		if err == nil {
			err = walk(data, untrusted.DefaultLimits(), untrusted.XzCompressed())
		}
		return err
	}
	if err := read(good); err != nil {
		t.Fatal(err)
	}
	// The tar's first half and its end blocks in two streams, as xz -d and Python's lzma read them.
	var whole bytes.Buffer
	tw := tar.NewWriter(&whole)
	file(t, tw, "a.txt", body)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	cut := whole.Len() / 2
	two := append(xzOf(t, whole.Bytes()[:cut]), xzOf(t, whole.Bytes()[cut:])...)
	if err := read(two); err != nil {
		t.Fatalf("two streams: %v", err)
	}

	// The footer's last 12 bytes; the index before it, of the backward size; the block's CRC64 before the index.
	footer := len(good) - 12
	index := footer - int((binary.LittleEndian.Uint32(good[footer+4:footer+8])+1)*4)
	for name, c := range map[string]struct {
		at    int
		reCRC bool // the index's CRC32 written again, so that only its record differs
		want  string
	}{
		"a block's check":            {index - 1, false, "does not match its check"},
		"a block header's CRC32":     {12 + 1, false, "block header is not valid"},
		"an index record":            {index + 3, true, "index of an xz stream does not match its blocks"},
		"the index's CRC32":          {footer - 1, false, "index of an xz stream is not valid"},
		"the footer's backward size": {footer + 4, false, "footer of an xz stream"},
		"the stream header's CRC32":  {8, false, "not a valid xz-compressed tar"},
	} {
		bad := append([]byte(nil), good...)
		bad[c.at] ^= 0x01
		if c.reCRC {
			binary.LittleEndian.PutUint32(bad[footer-4:footer], crc32.ChecksumIEEE(bad[index:footer-4]))
		}
		err := read(bad)
		wantKind(t, err, errs.Unprocessable)
		if !strings.Contains(err.Error(), "xz-compressed tar") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// R-ARCH-028: a read ends with its context at the next read of decompressed bytes, whatever the archive is compressed with: after the
// first byte of an entry the context ends, and neither the rest of it nor the next entry is handed out. Unit, archives of
// under 2 KiB, microseconds.
func TestR_ARCH_028_ATarReadEndsWithItsContextInEveryCompression(t *testing.T) {
	small := func(tw *tar.Writer) { file(t, tw, "a.txt", "hello\n") }
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	small(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		data []byte
		opts []untrusted.TarOption
	}{
		{"none", plain.Bytes(), []untrusted.TarOption{untrusted.Uncompressed()}},
		{"gzip", tarGz(t, small), nil},
		{"Zstandard", tarZst(t, nil, small), []untrusted.TarOption{untrusted.ZstdCompressed()}},
		{"bzip2", unhex(t, bz2Small), []untrusted.TarOption{untrusted.Bzip2Compressed()}},
		{"xz", tarXz(t, small), []untrusted.TarOption{untrusted.XzCompressed()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tr := untrusted.NewTarGz(ctx, bytes.NewReader(c.data), untrusted.DefaultLimits(), c.opts...)
			if e, err := tr.Next(); err != nil || e.Name != "a.txt" {
				t.Fatalf("%+v, %v", e, err)
			}
			buf := make([]byte, 16)
			if n, err := tr.Read(buf[:1]); n != 1 || err != nil {
				t.Fatalf("%d bytes, %v", n, err)
			}
			cancel()
			if n, err := tr.Read(buf); n != 0 || !errors.Is(err, context.Canceled) {
				t.Errorf("the content after the context's end: %d bytes, %v", n, err)
			}
			if _, err := tr.Next(); !errors.Is(err, context.Canceled) {
				t.Errorf("the next entry after the context's end: %v", err)
			}
		})
	}
}

func xzOf(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	xw, err := xz.WriterConfig{DictCap: 1 << 16}.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// R-ARCH-028 (formats/conan.md Q-CONAN-39): a pass that keeps nothing reads past the default bound of entries and of inflated bytes
// with its format's own; without them the defaults hold, and what it reads into memory stays bound by the Limits. Milliseconds; tars
// under 2 KiB.
func TestR_ARCH_028_APassReadsWithinItsOwnBounds(t *testing.T) {
	many := tarGz(t, func(tw *tar.Writer) {
		for i := range 12 {
			file(t, tw, fmt.Sprintf("f%02d", i), "x")
		}
	})
	l := untrusted.Limits{Entries: 10, StreamBytes: 8}
	if err := walkWith(many, l); !untrusted.IsTooLarge(err) {
		t.Fatalf("12 entries past 10: %v", err)
	}
	if err := walkWith(many, l, untrusted.PassBounds(12, 0)); !untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), "unpacks to more than 8") {
		t.Fatalf("12 bytes past 8: %v", err)
	}
	if err := walkWith(many, l, untrusted.PassBounds(12, 12)); err != nil {
		t.Fatalf("within the pass's bounds: %v", err)
	}
	if err := walkWith(many, l, untrusted.PassBounds(11, 12)); !untrusted.IsTooLarge(err) {
		t.Fatalf("12 entries past the pass's 11: %v", err)
	}
	big := tarGz(t, func(tw *tar.Writer) { file(t, tw, "a", strings.Repeat("x", 4096)) })
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(big), untrusted.Limits{UncompressedBytes: 1024}, untrusted.PassBounds(1<<20, 1<<30))
	if _, err := tr.Next(); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.ReadEntry(1 << 20); !untrusted.IsTooLarge(err) {
		t.Fatalf("an entry read into memory past UncompressedBytes: %v", err)
	}
}

// TestR_ARCH_028_WhatIsStreamedHoldsTheRatioOfTheArchive: an entry that compresses by more than 100:1 passes Stream behind other content
// and is refused by ReadEntry, which keeps it; a file of zeros in front, and several small ones that cross the archive's ratio only
// together, are refused (Q-ARCH-1401, Q-ARCH-4300). Milliseconds; tars of at most 70 KiB that hold 600 KiB.
func TestR_ARCH_028_WhatIsStreamedHoldsTheRatioOfTheArchive(t *testing.T) {
	noise := make([]byte, 64<<10)
	_, _ = rand.NewChaCha8([32]byte{}).Read(noise)
	table := strings.Repeat("0, ", 120_000)
	small := strings.Repeat("0, ", 40_000) // below the 128 KiB an entry has free
	codecs := map[string]struct {
		opts  []untrusted.TarOption
		write func(w io.Writer) (io.WriteCloser, error)
	}{
		"gzip": {nil, func(w io.Writer) (io.WriteCloser, error) { return gzip.NewWriter(w), nil }},
		"Zstandard": {[]untrusted.TarOption{untrusted.ZstdCompressed()}, func(w io.Writer) (io.WriteCloser, error) {
			return zstd.NewWriter(w, zstd.WithEncoderConcurrency(1))
		}},
	}
	stream := func(tr *untrusted.TarReader, _ untrusted.Entry) error { _, err := tr.Stream(io.Discard); return err }
	keep := func(tr *untrusted.TarReader, e untrusted.Entry) error { _, err := tr.ReadEntry(e.Size); return err }
	for codec, c := range codecs {
		for name, row := range map[string]struct {
			files []string
			take  func(*untrusted.TarReader, untrusted.Entry) error
			want  string // "" when the archive is read
		}{
			"streamed behind other content":    {[]string{string(noise), table}, stream, ""},
			"streamed in front":                {[]string{table}, stream, `the archive compresses by more than 100:1 at entry "f0"`},
			"small ones that cross together":   {[]string{small, small, small, small, small}, stream, "the archive compresses by more than 100:1 at entry "},
			"read into memory, as an entry is": {[]string{string(noise), table}, keep, `entry "f1" compresses by more than 100:1`},
		} {
			t.Run(codec+": "+name, func(t *testing.T) {
				var b bytes.Buffer
				zw, err := c.write(&b)
				if err != nil {
					t.Fatal(err)
				}
				tw := tar.NewWriter(zw)
				for i, content := range row.files {
					file(t, tw, fmt.Sprintf("f%d", i), content)
				}
				if err := errors.Join(tw.Close(), zw.Close()); err != nil {
					t.Fatal(err)
				}
				tr := untrusted.NewTarGz(t.Context(), &b, untrusted.Limits{}, c.opts...)
				for err == nil {
					var e untrusted.Entry
					if e, err = tr.Next(); err == nil {
						err = row.take(tr, e)
					}
				}
				switch {
				case row.want == "" && !errors.Is(err, io.EOF):
					t.Fatalf("refused: %v", err)
				case row.want != "" && (!untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), row.want)):
					t.Fatalf("%v, want %q", err, row.want)
				}
			})
		}
	}
}

func walkWith(data []byte, l untrusted.Limits, opts ...untrusted.TarOption) error {
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(data), l, opts...)
	for {
		if _, err := tr.Next(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}
