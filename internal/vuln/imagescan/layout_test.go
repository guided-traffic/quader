package imagescan

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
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
	sealHeader(h)
	return buf.Bytes()
}

// sealHeader writes the checksum of a tar header a test has changed.
func sealHeader(h []byte) {
	copy(h[148:156], "        ")
	sum := 0
	for _, b := range h[:512] {
		sum += int(b)
	}
	copy(h[148:156], fmt.Sprintf("%06o\x00 ", sum))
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

// wantDetail is wantTerminal whose sentence holds every part, within the 1,024 bytes the worker keeps of it (problemOf).
func wantDetail(t *testing.T, err error, code string, parts ...string) {
	t.Helper()
	wantTerminal(t, err, code)
	var se *ScanError
	errors.As(err, &se)
	if len(se.Detail) > 1024 {
		t.Errorf("a sentence of %d bytes: %s", len(se.Detail), se.Detail)
	}
	for _, p := range parts {
		if !strings.Contains(se.Detail, p) {
			t.Errorf("the sentence %q does not say %q", se.Detail, p)
		}
	}
}

// countingBlobs counts the blobs a build opens.
type countingBlobs struct {
	memBlobs
	opened int
}

func (c *countingBlobs) OpenBlob(ctx context.Context, ref ImageRef, digest string) (io.ReadCloser, int64, bool, error) {
	c.opened++
	return c.memBlobs.OpenBlob(ctx, ref, digest)
}

// R-VULN-036: the room an analysis holds is the sum of the sizes the manifest declares, so a sum past the largest int64 is refused
// before room is asked for and a blob is pulled, and so is a negative size (SR-035). Unit; microseconds; no blob exists.
func TestR_VULN_036_TheDeclaredSizesOfAnImageCannotWrap(t *testing.T) {
	digest := digestStr([]byte("x"))
	of := func(config int64, layers ...int64) memBlobs {
		var ls []string
		for _, n := range layers {
			ls = append(ls, fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":%d}`, ociTar, digest, n))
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
		sealHeader(h)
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
// (SR-216), a layer cut or damaged anywhere, bytes that are no archive. The end of the call and a fault of the scanner's own disk are not the layer's. Unit;
// milliseconds; layers of at most 5 KiB.
func TestR_VULN_036_ALayerThatCannotBeReadEndsTheScanOnce(t *testing.T) {
	plain := tarOf(t, map[string]string{"a": strings.Repeat("0123456789abcdef", 128)}, false)
	zipped := gzipped(t, plain)
	damaged := bytes.Clone(zipped)
	damaged[len(damaged)-6] ^= 0xff // the checksum after the last block
	for name, layer := range map[string][]byte{
		"a zstd window of 128 MiB":       zstdFrame(0x88, plain),
		"a tar cut inside an entry":      plain[:1024],
		"a gzip cut inside an entry":     zipped[:len(zipped)/2],
		"a gzip whose checksum is wrong": damaged,
		"a gzip cut inside its header":   zipped[:4],
		"bytes that are no archive":      bytes.Repeat([]byte("no archive "), 100),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := BuildLayout(context.Background(), imageWith(layer), ImageRef{}, t.TempDir(), lims(), nil)
			wantDetail(t, err, CodeLayerFormat, "layer 1 of 1 cannot be read: ")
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
		if err := checkLayer(ctx, storedLayer{path: file}, &entryBudget{bytes: 1 << 20, entries: 10}, &Contents{}); !errors.Is(err, gone) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("the scanner's disk", func(t *testing.T) {
		dir := t.TempDir() // opens and cannot be read
		for _, path := range []string{dir, filepath.Join(dir, "absent")} {
			err := checkLayer(context.Background(), storedLayer{path: path}, &entryBudget{bytes: 1 << 20, entries: 10}, &Contents{})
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

// skippableFrame is a frame of content every Zstandard reader passes over.
func skippableFrame(content []byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0x184D2A50)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(content))) //nolint:gosec // G115: a test's few bytes
	return append(b, content...)
}

// fileHeader is the tar header of a regular file.
func fileHeader(t *testing.T, name string, size int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := tar.NewWriter(&buf).WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(size), Format: tar.FormatUSTAR}); err != nil {
		t.Fatal(err)
	}
	return bytes.Clone(buf.Bytes()[:512])
}

// skippableFirst is one blob that is a tar of one file and a Zstandard stream of the archive hidden: a skippable frame holds the tar's
// header, the data frame is the file's content, and a second skippable frame holds the padding and the tar's end.
func skippableFirst(t *testing.T, hidden []byte) []byte {
	t.Helper()
	frame := zstdFrame(0x68, hidden)
	size := len(frame) + 8
	rest := (512-size%512)%512 + 1024
	h := fileHeader(t, "name", size)
	copy(h, skippableFrame(make([]byte, 504))[:8])
	sealHeader(h)
	return slices.Concat(h, frame, skippableFrame(make([]byte, rest)))
}

// zstdFirst is one blob that is a tar holding the files of hidden and, read as Zstandard, the archive decoy: an empty data frame and the
// header of a skippable frame stand in the name of the first tar header, that frame holds the rest of the tar, and the decoy's frame
// follows the tar's end.
func zstdFirst(t *testing.T, hidden, decoy []byte) []byte {
	t.Helper()
	h := fileHeader(t, "name", 0)
	start := zstdFrame(0, nil)
	copy(h, start)
	copy(h[len(start):], skippableFrame(make([]byte, 512-len(start)-8+len(hidden)))[:8])
	sealHeader(h)
	return slices.Concat(h, hidden, zstdFrame(0x68, decoy))
}

// gzipFirst is the same with gzip, whose extra field holds the rest of the first tar header and the tar.
func gzipFirst(t *testing.T, hidden, decoy []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Extra = append(fileHeader(t, "name", 0)[12:], hidden...)
	if _, err := zw.Write(decoy); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sealHeader(buf.Bytes())
	return buf.Bytes()
}

// wantFiles checks how many files a tar holds.
func wantFiles(t *testing.T, what string, r io.Reader, want int) {
	t.Helper()
	tr, n := tar.NewReader(r), 0
	for {
		if _, err := tr.Next(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		n++
	}
	if n != want {
		t.Fatalf("%s holds %d files, want %d", what, n, want)
	}
}

// zstdStream reads a Zstandard stream, the skippable frames passed over.
func zstdStream(t *testing.T, b []byte) io.Reader {
	t.Helper()
	zr, err := untrusted.NewZstdReaderMax(t.Context(), bytes.NewReader(b), untrusted.MaxWindow)
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

// R-VULN-033, R-VULN-036: a layer of a type the scan does not read ends the scan from the manifest alone, terminal, before room is held
// and a blob is pulled; the six tar types are read, matched as they are written. An EROFS layer begins with 1,024 zero bytes, the end of
// a tar, so its bytes say nothing. Unit; milliseconds; a tar of 2 KiB.
func TestR_VULN_036_ALayerOfATypeTheScanDoesNotReadEndsTheScanBeforeABlobIsPulled(t *testing.T) {
	plain := tarOf(t, map[string]string{"a": "1"}, false)
	build := func(mediaType string, lim ContentLimits) (int, error) {
		second := layerOf(plain)
		second.mediaType = mediaType
		src := &countingBlobs{memBlobs: imageOf(layerOf(plain), second)}
		_, err := BuildLayout(context.Background(), src, src.ref(), t.TempDir(), lim, func(int64) error {
			src.opened += 100 // room asked for
			return nil
		})
		return src.opened, err
	}
	for _, mediaType := range []string{
		"application/vnd.erofs.layer.v1", "application/vnd.erofs.layer.v1+zstd",
		ociGzip + "+encrypted", ociTar + "+encrypted", dockerGzip + "+encrypted",
		"application/vnd.oci.image.layer.nydus.blob.v1", "application/vnd.example.rootfs", "application/octet-stream",
		"Application/Vnd.OCI.Image.Layer.V1.tar", ociTar + "; charset=x",
		"application/vnd.oci.image.layer.nondistributable.v1.tar+gzip", "application/vnd.docker.image.rootfs.foreign.diff.tar",
	} {
		t.Run(mediaType, func(t *testing.T) {
			opened, err := build(mediaType, lims())
			wantDetail(t, err, CodeLayerFormat, `layer 2 of 2 has the media type "`+mediaType+`"`, "An image built with tar layers is scanned.")
			if opened != 0 {
				t.Errorf("room was asked for or a blob opened (%d)", opened)
			}
		})
	}
	t.Run("no type", func(t *testing.T) {
		_, err := build("", lims())
		wantDetail(t, err, CodeLayerFormat, "layer 2 of 2 names no media type.", "An image built with tar layers is scanned.")
	})
	t.Run("a type of 4 KiB is cut in the sentence", func(t *testing.T) {
		_, err := build(strings.Repeat(`"`, 4096), lims())
		wantDetail(t, err, CodeLayerFormat, "An image built with tar layers is scanned.")
	})
	t.Run("the type is named before the size", func(t *testing.T) {
		l := lims()
		l.MaxImageBytes = 10
		_, err := build("application/vnd.erofs.layer.v1", l)
		wantTerminal(t, err, CodeLayerFormat)
	})
	for _, mediaType := range []string{ociTar, ociGzip, ociZstd, dockerTar, dockerGzip, dockerZstd} {
		t.Run(mediaType+" is read", func(t *testing.T) {
			if _, err := build(mediaType, lims()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// R-VULN-033, R-VULN-036: the configuration names one diff ID per layer, and each layer unpacks to the bytes of its own, as the runtimes
// compare them; so a layer two readers unpack differently is read as a runtime reads it or ends the scan, and no analyser that selects the
// layers by the diff IDs leaves one out. Unit; milliseconds; blobs of at most 5 KiB.
func TestR_VULN_036_TheLayersAreTheOnesTheImageConfigurationNames(t *testing.T) {
	plain := tarOf(t, map[string]string{"a": "1"}, false)
	other := tarOf(t, map[string]string{"b": "2"}, false)
	zipped := gzipped(t, plain)
	hidden := tarOf(t, map[string]string{"x": "1", "y": "2"}, false) // three files with the entry that carries the other stream's header
	zstdPair, gzipPair := zstdFirst(t, hidden, plain), gzipFirst(t, hidden, plain)
	zr, err := gzip.NewReader(bytes.NewReader(gzipPair))
	if err != nil {
		t.Fatal(err)
	}
	wantFiles(t, "the gzip-first blob as a tar", bytes.NewReader(gzipPair), 3)
	wantFiles(t, "the gzip-first blob as gzip", zr, 1)
	wantFiles(t, "the zstd-first blob as a tar", bytes.NewReader(zstdPair), 3)
	wantFiles(t, "the zstd-first blob as Zstandard", zstdStream(t, zstdPair), 1)

	one := []memLayer{layerOf(zipped)}
	two := []memLayer{layerOf(other), layerOf(zipped)}
	d, dOther := digestStr(plain), digestStr(other)
	named := func(diffID string, blob []byte) memBlobs { return imageOf(memLayer{ociTar, blob, diffID}) }

	for _, c := range []struct {
		name   string
		image  memBlobs
		code   string
		opened int // the blobs opened before the scan ends
		says   []string
	}{
		{
			"no diff IDs", imageUnder(configOf(), two...), CodeManifestInvalid, 1,
			[]string{"names no diff IDs for its 2 layers (rootfs.diff_ids)", "writes one diff ID per layer", "as an OCI manifest with the empty config ({}) under a type that is no image's"},
		},
		{
			"an artifact under an image's config type", imageUnder([]byte(`{}`), one...), CodeManifestInvalid, 1,
			[]string{"names no diff IDs for its 1 layer ("},
		},
		{
			"one diff ID for two layers", imageUnder(configOf(d), two...), CodeManifestInvalid, 1,
			[]string{"names 1 diff ID for 2 layers (rootfs.diff_ids)", "writes one diff ID per layer"},
		},
		{"three diff IDs for two layers", imageUnder(configOf(dOther, d, d), two...), CodeManifestInvalid, 1, []string{"names 3 diff IDs for 2 layers ("}},
		{
			"a configuration that is no JSON", imageUnder([]byte("no JSON"), one...), CodeManifestInvalid, 1,
			[]string{"the image configuration cannot be read as JSON", "Build the image again."},
		},
		{
			"a wrong diff ID", imageUnder(configOf(dOther, dOther), two...), CodeDigestMismatch, 3,
			[]string{"layer 2 of 2 unpacks to other bytes than the image configuration names for it (rootfs.diff_ids)", "Build and push the image again."},
		},
		{"the blob's digest for the diff ID", imageUnder(configOf(digestStr(zipped)), one...), CodeDigestMismatch, 2, []string{"layer 1 of 1 "}},
		{"a diff ID in upper case", imageUnder(configOf("sha256:"+strings.ToUpper(hexOf(d))), one...), CodeDigestMismatch, 2, nil},
		{"a gzip-first tar whose diff ID is its own digest", named(digestStr(gzipPair), gzipPair), CodeDigestMismatch, 2, nil},
		{"a zstd-first tar whose diff ID is its own digest", named(digestStr(zstdPair), zstdPair), CodeDigestMismatch, 2, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := &countingBlobs{memBlobs: c.image}
			_, err := BuildLayout(context.Background(), src, src.ref(), t.TempDir(), lims(), nil)
			wantDetail(t, err, c.code, c.says...)
			if src.opened != c.opened {
				t.Errorf("%d blobs were opened, want %d", src.opened, c.opened)
			}
		})
	}
	t.Run("a configuration declared past 4 MiB", func(t *testing.T) {
		l := lims()
		l.MaxImageBytes = 1 << 30
		src := &countingBlobs{memBlobs: memBlobs{manifest: []byte(fmt.Sprintf(`{"schemaVersion":2,"config":{"digest":%q,"size":%d},"layers":[]}`, d, 4<<20+1))}}
		_, err := BuildLayout(context.Background(), src, src.ref(), t.TempDir(), l, nil)
		wantDetail(t, err, CodeManifestInvalid, "the image configuration is 4194305 bytes", "at most 4194304", "with a smaller configuration is scanned")
		if src.opened != 0 {
			t.Errorf("%d blobs were opened", src.opened)
		}
	})
	for name, image := range map[string]memBlobs{
		"plain, gzip and Zstandard":                    imageWith(plain, zipped, zstdFrame(0x68, plain)),
		"a Zstandard frame, then a skippable one":      imageOf(memLayer{ociZstd, append(zstdFrame(0x68, plain), skippableFrame([]byte("a file table"))...), d}),
		"the same layer twice":                         imageWith(zipped, zipped),
		"no layer and no diff ID":                      imageWith(),
		"gzip under the type of an uncompressed layer": named(d, zipped),
		"a configuration that names rootfs twice": imageUnder([]byte(fmt.Sprintf(
			`{"rootfs":{"diff_ids":[]},"rootfs":{"diff_ids":[%q]}}`, d)), one...),
		"a gzip-first tar whose diff ID is the unpacked stream's": named(d, gzipPair),
		"a zstd-first tar whose diff ID is the unpacked stream's": named(d, zstdPair),
	} {
		t.Run(name+" is read", func(t *testing.T) {
			if _, err := BuildLayout(context.Background(), image, image.ref(), t.TempDir(), lims(), nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// R-VULN-036: a layer that begins as a stream a runtime unpacks and the analyser reads as a plain tar ends the scan by its first bytes, with
// a sentence that says why. Unit; milliseconds; blobs of at most 5 KiB.
func TestR_VULN_036_ALayerARuntimeUnpacksAndTheAnalyserDoesNotEndsTheScan(t *testing.T) {
	plain := tarOf(t, map[string]string{"a": "1"}, false)
	pair := skippableFirst(t, tarOf(t, map[string]string{"x": "1", "y": "2", "z": "3"}, false))
	wantFiles(t, "the skippable-first blob as a tar", bytes.NewReader(pair), 1)
	wantFiles(t, "the skippable-first blob as Zstandard", zstdStream(t, pair), 3)

	// The diff ID of each is the blob's own digest, which layerOf gives: only the first bytes can refuse it.
	for _, c := range []struct {
		name string
		blob []byte
		says []string
	}{
		{"a tar that is a Zstandard stream too", pair, []string{"begins with a Zstandard skippable frame.", "begins with a data frame is scanned."}},
		{"a skippable frame, then a data frame", append(skippableFrame([]byte("x")), zstdFrame(0x68, plain)...), []string{"begins with a Zstandard skippable frame."}},
		{"bzip2", append([]byte("BZh91AY&SY"), plain...), []string{"begins as a bzip2 stream.", "packed with gzip or Zstandard is scanned."}},
		{"an empty bzip2 stream", []byte("BZh9\x17\x72\x45\x38\x50\x90\x00\x00\x00\x00"), []string{"begins as a bzip2 stream."}},
		{"xz", append([]byte("\xfd7zXZ\x00"), plain...), []string{"begins as an xz stream.", "packed with gzip or Zstandard is scanned."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := BuildLayout(context.Background(), imageWith(plain, c.blob), ImageRef{}, t.TempDir(), lims(), nil)
			wantDetail(t, err, CodeLayerFormat, append(c.says, "layer 2 of 2 ")...)
		})
	}
	t.Run("a tar whose first file is named like bzip2 begins is read", func(t *testing.T) {
		if _, err := BuildLayout(context.Background(), imageWith(tarOf(t, map[string]string{"BZhelper.txt": "1"}, false)), ImageRef{}, t.TempDir(), lims(), nil); err != nil {
			t.Fatal(err)
		}
	})
}
