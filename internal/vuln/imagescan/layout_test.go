package imagescan

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/syncwrite"
)

// sparseTar is a tar of one old GNU sparse entry: body, then a hole up to the logical size.
func sparseTar(t *testing.T, body string, logical int64) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "var/log/lastlog", Mode: 0o644, Size: int64(len(body)), Format: tar.FormatGNU}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(tw, body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	h := buf.Bytes()[:512]
	h[156] = tar.TypeGNUSparse
	number := func(at int, n int64) { // base-256, as GNU tar writes a size above 8 GiB
		h[at] = 0x80
		binary.BigEndian.PutUint64(h[at+4:], uint64(n)) //nolint:gosec // G115: a test's positive sizes
	}
	number(386, 0)
	number(398, int64(len(body)))
	number(483, logical)
	copy(h[148:156], "        ")
	sum := 0
	for _, b := range h {
		sum += int(b)
	}
	copy(h[148:156], fmt.Sprintf("%06o\x00 ", sum))
	return buf.Bytes()
}

// zstdFrame is content as one uncompressed block of a Zstandard frame whose header declares the window of the descriptor window
// (0x68 is 8 MiB, 0x88 is 128 MiB).
func zstdFrame(window byte, content []byte) []byte {
	n := len(content)<<3 | 1
	return append([]byte{0x28, 0xb5, 0x2f, 0xfd, 0, window, byte(n), byte(n >> 8), byte(n >> 16)}, content...)
}

func wantTerminal(t *testing.T, err error, code string) {
	t.Helper()
	wantScanError(t, err, code)
	var se *ScanError
	if errors.As(err, &se); !se.Terminal {
		t.Fatalf("%v is tried again, though the same bytes end the same way", err)
	}
}

// R-VULN-036: the room an analysis holds is the sum of the sizes the manifest declares, so a sum past the largest int64 is refused
// before room is asked for and a blob is pulled, and so is a negative size (SR-035). Unit; microseconds; no blob exists.
func TestR_VULN_036_TheDeclaredSizesOfAnImageCannotWrap(t *testing.T) {
	digest := digestStr([]byte("x"))
	of := func(config int64, layers ...int64) memBlobs {
		var ls []string
		for _, n := range layers {
			ls = append(ls, fmt.Sprintf(`{"digest":%q,"size":%d}`, digest, n))
		}
		return memBlobs{manifest: []byte(fmt.Sprintf(`{"schemaVersion":2,"config":{"digest":%q,"size":%d},"layers":[%s]}`, digest, config, strings.Join(ls, ",")))}
	}
	for _, c := range []struct {
		name  string
		image memBlobs
		code  string
	}{
		{"a sum that wraps to a few bytes", of(2, math.MaxInt64, math.MaxInt64, 5), CodeImageTooLarge},
		{"a sum that wraps below zero", of(2, math.MaxInt64), CodeImageTooLarge},
		{"a config of negative size", of(-1, 5), CodeManifestInvalid},
		{"a config of negative size that hides a layer's", of(-1<<40, 1<<40), CodeManifestInvalid},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := BuildLayout(context.Background(), c.image, ImageRef{}, t.TempDir(), lims(), func(n int64) error {
				t.Errorf("room for %d bytes was asked for", n)
				return nil
			})
			wantTerminal(t, err, c.code)
		})
	}
}

// R-VULN-036: a layer costs what it unpacks to, whether its bytes are in the stream, are the holes of a sparse entry or follow the tar's
// end; the room of the unpacked layers is the stream's bytes (SR-168). Unit; milliseconds; layers of at most 12 KiB, before compression
// 3 MiB.
func TestR_VULN_036_TheHolesOfASparseEntryCountAgainstTheDecompressedSize(t *testing.T) {
	build := func(l ContentLimits, layers ...[]byte) (Contents, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return BuildLayout(ctx, imageWith(layers...), ImageRef{}, t.TempDir(), l, nil)
	}
	t.Run("a hole past the limit ends the scan before a zero is produced", func(t *testing.T) {
		_, err := build(lims(), sparseTar(t, "x", 1<<50))
		wantTerminal(t, err, CodeDecompressedSize)
	})
	t.Run("the holes of several layers add up", func(t *testing.T) {
		_, err := build(lims(), sparseTar(t, "x", 600<<10), sparseTar(t, "y", 600<<10))
		wantTerminal(t, err, CodeDecompressedSize)
	})
	t.Run("a hole within the limit takes no room", func(t *testing.T) {
		layer := sparseTar(t, "x", 100<<10)
		seen, err := build(lims(), layer)
		if err != nil || seen.Uncompressed != int64(len(layer)) {
			t.Fatalf("%v, %d bytes, the stream has %d", err, seen.Uncompressed, len(layer))
		}
	})
	t.Run("a link's size is no content", func(t *testing.T) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		_ = tw.WriteHeader(&tar.Header{Name: "a", Typeflag: tar.TypeLink, Linkname: "b"})
		_ = tw.Close()
		h := buf.Bytes()[:512]
		copy(h[124:136], "77777777777\x00") // 8 GiB, as a tar may state the size of the file it links to
		copy(h[148:156], "        ")
		sum := 0
		for _, b := range h {
			sum += int(b)
		}
		copy(h[148:156], fmt.Sprintf("%06o\x00 ", sum))
		if _, err := build(lims(), buf.Bytes()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("what follows the end of the tar counts", func(t *testing.T) {
		small := tarOf(t, map[string]string{"a": "1"}, false)
		seen, err := build(lims(), append(bytes.Clone(small), make([]byte, 4096)...))
		if err != nil || seen.Uncompressed != int64(len(small)+4096) {
			t.Fatalf("%v, %d bytes", err, seen.Uncompressed)
		}
		_, err = build(lims(), gzipped(t, append(small, make([]byte, 3<<20)...)))
		wantTerminal(t, err, CodeDecompressedSize)
	})
	t.Run("a layer of exactly the limit is read", func(t *testing.T) {
		layer := tarOf(t, map[string]string{"a": "1"}, false)
		l := lims()
		l.MaxUncompressedBytes = int64(len(layer))
		if _, err := build(l, layer); err != nil {
			t.Fatal(err)
		}
		l.MaxUncompressedBytes--
		_, err := build(l, layer)
		wantTerminal(t, err, CodeDecompressedSize)
	})
}

// R-VULN-036, architecture.md R-ARCH-028: a layer the scanner cannot read ends the scan once, as layer_format: a window past 64 MiB
// (SR-216), a layer cut or damaged anywhere, an encrypted layer (Q-OCI-367). The end of the call and a fault of the scanner's own disk are not the layer's. Unit;
// milliseconds; layers of at most 5 KiB.
func TestR_VULN_036_ALayerThatCannotBeReadEndsTheScanOnce(t *testing.T) {
	plain := tarOf(t, map[string]string{"a": strings.Repeat("0123456789abcdef", 128)}, false)
	zipped := gzipped(t, plain)
	damaged := bytes.Clone(zipped)
	damaged[len(damaged)-6] ^= 0xff // the checksum after the last block
	// A layer of a type +encrypted is the AES-256-CTR stream of the archive (ocicrypt v1.3.2); the key is no secret of anybody's.
	key, err := aes.NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	encrypted := make([]byte, len(zipped))
	cipher.NewCTR(key, make([]byte, aes.BlockSize)).XORKeyStream(encrypted, zipped)
	for name, layer := range map[string][]byte{
		"a zstd window of 128 MiB":       zstdFrame(0x88, plain),
		"a tar cut inside an entry":      plain[:1024],
		"a gzip cut inside an entry":     zipped[:len(zipped)/2],
		"a gzip whose checksum is wrong": damaged,
		"a gzip cut inside its header":   zipped[:4],
		"an encrypted gzip":              encrypted,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := BuildLayout(context.Background(), imageWith(layer), ImageRef{}, t.TempDir(), lims(), nil)
			wantTerminal(t, err, CodeLayerFormat)
		})
	}
	t.Run("a zstd window of 8 MiB is read, also where less of the limit is left", func(t *testing.T) {
		if _, err := BuildLayout(context.Background(), imageWith(zstdFrame(0x68, plain)), ImageRef{}, t.TempDir(), lims(), nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the end of the call", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "layer")
		if err := os.WriteFile(file, plain, 0o600); err != nil {
			t.Fatal(err)
		}
		gone := errors.New("the call ended")
		ctx, cancel := context.WithCancelCause(context.Background())
		cancel(gone)
		if err := checkLayer(ctx, file, &entryBudget{bytes: 1 << 20, entries: 10}, &Contents{}); !errors.Is(err, gone) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("the scanner's disk", func(t *testing.T) {
		dir := t.TempDir() // opens and cannot be read
		for _, path := range []string{dir, filepath.Join(dir, "absent")} {
			err := checkLayer(context.Background(), path, &entryBudget{bytes: 1 << 20, entries: 10}, &Contents{})
			if !errors.As(err, new(*syncwrite.WriteError)) {
				t.Fatalf("%v", err)
			}
		}
	})
}

func gzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
