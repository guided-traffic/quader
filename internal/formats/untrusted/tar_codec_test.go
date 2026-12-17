package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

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

// R-ARCH-028 and formats/conda.md R-CONDA-004: a Zstandard- or bzip2-compressed tar is read with the rules and bounds of a gzip one:
// the ratio of an entry read, the cap of the inflated bytes a walk passes over, and a damaged stream refused. Microseconds; data under
// 1 KiB compressed.
func TestR_ARCH_028_ZstdAndBzip2CompressedTars(t *testing.T) {
	small := tarZst(t, nil, func(tw *tar.Writer) { file(t, tw, "a.txt", "hello\n") })
	zeros := tarZst(t, nil, func(tw *tar.Writer) { file(t, tw, "zeros", strings.Repeat("\x00", 4<<20)) })
	cases := []struct {
		name         string
		opt          untrusted.TarOption
		small, zeros []byte
	}{
		{"Zstandard", untrusted.ZstdCompressed(), small, zeros},
		{"bzip2", untrusted.Bzip2Compressed(), unhex(t, bz2Small), unhex(t, bz2Zeros)},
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
	t.Run("a Zstandard frame whose window is past the memory bound is TooLarge", func(t *testing.T) {
		big := tarZst(t, []zstd.EOption{zstd.WithWindowSize(8 << 20), zstd.WithSingleSegment(false)}, func(tw *tar.Writer) {
			file(t, tw, "a.txt", strings.Repeat("x", 9<<20))
		})
		err := walk(big, untrusted.Limits{UncompressedBytes: 1 << 20}, untrusted.ZstdCompressed())
		wantKind(t, err, errs.TooLarge)
		if !errors.Is(err, untrusted.ErrWindow) {
			t.Fatal(err)
		}
	})
}
