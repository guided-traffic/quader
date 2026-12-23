package imagescan

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/syncwrite"
)

// The codes of a scan that did not finish (R-VULN-034). Terminal ones are not retried until the manifest, the limits or the analyser change.
const (
	CodeLayerMissing     = "layer_missing"
	CodeImageTooLarge    = "image_too_large"
	CodeTooManyLayers    = "too_many_layers"
	CodeDecompressedSize = "decompressed_size"
	CodeTooManyEntries   = "too_many_entries"
	CodePathTraversal    = "path_traversal"
	CodeDigestMismatch   = "digest_mismatch"
	CodeManifestInvalid  = "manifest_invalid"
	CodeLayerFormat      = "layer_format"
	CodeTimeout          = "timeout"
	CodeAnalyserFailed   = "analyser_failed"
	CodeReportTooLarge   = "report_too_large"
)

// ScanError is a scan that did not finish for a reason that belongs to the image or the analyser, or, with Defer, to the installation;
// never to the worker itself.
type ScanError struct {
	Code, Detail string
	// Terminal says that another attempt on the same bytes cannot succeed.
	Terminal bool
	// Defer, when set, says that the scan did not start or did not finish for a reason of the installation (no room, no scanner, a
	// refused pull, R-VULN-034): it is due again after this long and no attempt is spent.
	Defer time.Duration
	// RefusedAnalysis says that the analyser refused the stored analysis in a detection (R-VULN-048): the worker deletes it, so that the
	// next attempt analyses the image again (Q-VULN-202).
	RefusedAnalysis bool
}

func (e *ScanError) Error() string { return e.Code + ": " + e.Detail }

// BlobReader reads the content of an image of a repository: in the scanner, from the scan listener of packages with the call's scan
// token (internal/vuln/scanner, R-VULN-042).
type BlobReader interface {
	// ReadManifest returns the bytes of a manifest, at most limit.
	ReadManifest(ctx context.Context, ref ImageRef, limit int64) ([]byte, error)
	// OpenBlob opens a blob of the image; found is false when the repository does not hold it (a remote repository whose client had the
	// layer already).
	OpenBlob(ctx context.Context, ref ImageRef, digest string) (rc io.ReadCloser, size int64, found bool, err error)
}

// ImageRef names one manifest of an image in a repository.
type ImageRef struct {
	RepoID int64
	Repo   string
	Name   string
	Digest [32]byte
}

// DigestString is the digest as the registry spells it.
func (r ImageRef) DigestString() string { return "sha256:" + hex.EncodeToString(r.Digest[:]) }

// ContentLimits bound what is read of an image before the analyser sees it (R-VULN-036).
type ContentLimits struct {
	// MaxLayers is the largest number of layers.
	MaxLayers int
	// MaxImageBytes bounds the compressed size of the config and the layers together.
	MaxImageBytes int64
	// MaxUncompressedBytes bounds what the layers decompress to, together, the holes of their sparse entries included.
	MaxUncompressedBytes int64
	// MaxEntries bounds the tar entries of all layers together.
	MaxEntries int64
}

// maxManifestBytes matches the limit of the registry (R-OCI-020); maxConfigBytes bounds the image configuration held in the layout.
const maxManifestBytes = 4 << 20

type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

type imageManifest struct {
	SchemaVersion int          `json:"schemaVersion"`
	Config        descriptor   `json:"config"`
	Layers        []descriptor `json:"layers"`
}

// Contents is what BuildLayout saw of the image's files while it checked the layers, stated with the analysis (Q-VULN-303).
type Contents struct {
	// JavaArchives says that a layer holds a regular file named *.jar, *.war, *.ear or *.par. The analysis skips them (javaArchives,
	// H-810), so its list names none of the Java libraries inside them and an absence of findings does not cover them.
	JavaArchives bool
	// Uncompressed is what the layers decompress to, together: the room Grype's analysis takes in its working directory (RoomOf). The
	// holes of a sparse entry are not in it: they are no bytes of the stream.
	Uncompressed int64
}

// BuildLayout writes the manifest, its config and its layers as an OCI layout under dir, verifying every blob against its digest and
// checking every layer against the limits before the analyser reads it, and returns what the layers hold that the analysis skips. A
// blob the repository does not hold ends the build with [CodeLayerMissing], which is not terminal: a pull of a remote image brings its
// layers after its manifest. admit, when not nil, is called with the compressed size of the config and the layers once the manifest
// passed its checks and before the first blob is written; its error ends the build, so the room for the blobs is held before they exist
// (Q-VULN-145).
func BuildLayout(ctx context.Context, src BlobReader, ref ImageRef, dir string, lim ContentLimits, admit func(total int64) error) (Contents, error) {
	raw, err := src.ReadManifest(ctx, ref, maxManifestBytes)
	if err != nil {
		return Contents{}, err
	}
	var m imageManifest
	if err := untrusted.UnmarshalJSON(raw, untrusted.DefaultLimits().Tighten(untrusted.Limits{DocumentBytes: maxManifestBytes}), &m); err != nil {
		return Contents{}, &ScanError{Code: CodeManifestInvalid, Detail: "the manifest cannot be read", Terminal: true}
	}
	total, err := checkManifest(m, lim)
	if err != nil {
		return Contents{}, err
	}
	if admit != nil {
		if err := admit(total); err != nil {
			return Contents{}, err
		}
	}
	blobs := filepath.Join(dir, "blobs", "sha256")
	if err := os.MkdirAll(blobs, 0o700); err != nil {
		return Contents{}, &syncwrite.WriteError{Op: "create", Err: err}
	}
	if err := copyBlob(ctx, src, ref, m.Config, blobs); err != nil {
		return Contents{}, err
	}
	budget := &entryBudget{bytes: lim.MaxUncompressedBytes, entries: lim.MaxEntries}
	var seen Contents
	for _, l := range m.Layers {
		if err := copyBlob(ctx, src, ref, l, blobs); err != nil {
			return Contents{}, err
		}
		if err := checkLayer(ctx, filepath.Join(blobs, hexOf(l.Digest)), budget, &seen); err != nil {
			return Contents{}, err
		}
	}
	if err := writeBlob(filepath.Join(blobs, hexOf(ref.DigestString())), raw); err != nil {
		return Contents{}, err
	}
	index, err := json.Marshal(map[string]any{
		"schemaVersion": 2,
		"manifests": []map[string]any{{
			"mediaType": "application/vnd.oci.image.manifest.v1+json", "digest": ref.DigestString(), "size": len(raw),
		}},
	})
	if err != nil {
		return Contents{}, err
	}
	if err := writeBlob(filepath.Join(dir, "index.json"), index); err != nil {
		return Contents{}, err
	}
	if err := writeBlob(filepath.Join(dir, "oci-layout"), []byte(`{"imageLayoutVersion":"1.0.0"}`)); err != nil {
		return Contents{}, err
	}
	return seen, nil
}

// writeBlob writes a small file of the layout; a failure is the disk's (Q-VULN-237).
func writeBlob(p string, b []byte) error {
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return &syncwrite.WriteError{Op: "write", Err: err}
	}
	return nil
}

func hexOf(digest string) string { return strings.TrimPrefix(digest, "sha256:") }

// checkManifest returns the compressed size of the config and the layers together: at least what copyBlob writes of them, so the sizes,
// which are the pusher's claims, are summed without wrapping.
func checkManifest(m imageManifest, lim ContentLimits) (int64, error) {
	if !ValidDigest(m.Config.Digest) {
		return 0, &ScanError{Code: CodeManifestInvalid, Detail: "the manifest names no valid config digest", Terminal: true}
	}
	if m.Config.Size < 0 {
		return 0, &ScanError{Code: CodeManifestInvalid, Detail: "the manifest names a config of negative size", Terminal: true}
	}
	if len(m.Layers) > lim.MaxLayers {
		return 0, &ScanError{Code: CodeTooManyLayers, Detail: fmt.Sprintf("the image has %d layers, the limit is %d", len(m.Layers), lim.MaxLayers), Terminal: true}
	}
	total := m.Config.Size
	for _, l := range m.Layers {
		if !ValidDigest(l.Digest) {
			return 0, &ScanError{Code: CodeManifestInvalid, Detail: "the manifest names a layer without a valid digest", Terminal: true}
		}
		if l.Size < 0 {
			return 0, &ScanError{Code: CodeManifestInvalid, Detail: "the manifest names a layer of negative size", Terminal: true}
		}
		total += min(l.Size, math.MaxInt64-total)
	}
	if total > lim.MaxImageBytes {
		return 0, &ScanError{Code: CodeImageTooLarge, Detail: fmt.Sprintf("the image is %d bytes compressed, the limit is %d", total, lim.MaxImageBytes), Terminal: true}
	}
	return total, nil
}

// ValidDigest reports whether d is a SHA-256 digest as the registry spells it: "sha256:" and 64 lower-case hexadecimal digits.
func ValidDigest(d string) bool {
	h, ok := strings.CutPrefix(d, "sha256:")
	if !ok || len(h) != 64 {
		return false
	}
	_, err := hex.DecodeString(h)
	return err == nil && strings.ToLower(h) == h
}

// copyBlob copies one blob into the layout and checks that its bytes are the digest the manifest names and no more than its size.
func copyBlob(ctx context.Context, src BlobReader, ref ImageRef, d descriptor, blobs string) error {
	rc, _, found, err := src.OpenBlob(ctx, ref, d.Digest)
	if err != nil {
		return err
	}
	if !found {
		return &ScanError{Code: CodeLayerMissing, Detail: "the repository does not hold " + d.Digest + " yet"}
	}
	defer func() { _ = rc.Close() }()
	target := filepath.Join(blobs, hexOf(d.Digest))
	if filepath.Base(target) != hexOf(d.Digest) {
		return &ScanError{Code: CodeManifestInvalid, Detail: "a digest is not a file name", Terminal: true}
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // a digest checked above, below the scan's own directory
	if err != nil {
		return &syncwrite.WriteError{Op: "create", Err: err}
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	// Flushed every 32 MiB, as the database's loader does: a layer of gigabytes would otherwise leave its dirty pages in the scanner
	// container's memory until the kernel kills it (Q-VULN-212, Q-VULN-225).
	n, err := syncwrite.Copy(f, io.TeeReader(io.LimitReader(contextReader{ctx, rc}, d.Size+1), sum), syncwrite.Every)
	if err != nil {
		return err
	}
	if n != d.Size || "sha256:"+hex.EncodeToString(sum.Sum(nil)) != d.Digest {
		return &ScanError{Code: CodeDigestMismatch, Detail: d.Digest + " does not have the bytes the manifest names", Terminal: true}
	}
	return nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, context.Cause(c.ctx)
	}
	return c.r.Read(p)
}

// entryBudget is what is left of the limits of the decompressed layers, across all layers of the image.
type entryBudget struct {
	bytes, entries int64
}

// checkLayer reads a layer the way the analyser will, within the limits: it decompresses the stream, walks the tar and refuses an entry
// whose name climbs out of the root, before any bytes of it are read by the analyser. This is where a decompression bomb ends (R-VULN-036).
// The walk is also where seen learns of a Java archive: the entry headers are read anyway, so it costs no read of its own.
func checkLayer(ctx context.Context, path string, budget *entryBudget, seen *Contents) error {
	f, err := os.Open(path) //nolint:gosec // a path under the scan's own scratch directory
	if err != nil {
		return &syncwrite.WriteError{Op: "open", Err: err}
	}
	defer func() { _ = f.Close() }()
	disk := &diskReader{r: f}
	counter := &countingReader{left: budget.bytes}
	if err := walkLayer(ctx, bufio.NewReader(disk), counter, budget, seen); err != nil {
		return layerError(ctx, err, disk, counter)
	}
	seen.Uncompressed += counter.read
	budget.bytes = counter.left
	return nil
}

// layerError is what ended the walk of a layer: the end of the call, a fault of the scanner's own disk, a bound, or a layer that is
// damaged, which ends the same way on every attempt (R-VULN-036).
func layerError(ctx context.Context, err error, disk *diskReader, counter *countingReader) error {
	switch {
	case errors.As(err, new(*ScanError)):
		return err
	case ctx.Err() != nil:
		return context.Cause(ctx)
	case disk.err != nil:
		return &syncwrite.WriteError{Op: "read", Err: disk.err}
	case counter.exceeded, untrusted.IsTooLarge(err) && !errors.Is(err, untrusted.ErrWindow):
		return &ScanError{Code: CodeDecompressedSize, Detail: "the layers decompress to more than the limit", Terminal: true}
	}
	return &ScanError{Code: CodeLayerFormat, Detail: "a layer cannot be read: " + err.Error(), Terminal: true}
}

// walkLayer decompresses br through counter and checks every entry of the tar.
func walkLayer(ctx context.Context, br *bufio.Reader, counter *countingReader, budget *entryBudget, seen *Contents) error {
	stream, closeStream, err := decompressor(br, budget.bytes)
	if err != nil {
		return err
	}
	defer closeStream()
	counter.r = contextReader{ctx, stream}
	tr := tar.NewReader(counter)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		budget.entries--
		if budget.entries < 0 {
			return &ScanError{Code: CodeTooManyEntries, Detail: "the layers hold more entries than the limit", Terminal: true}
		}
		// A symbolic link may point anywhere: the analyser reads the tar and does not follow it on a disk. A hard link names another entry of
		// the archive, so it must stay inside.
		if traverses(h.Name) || (h.Typeflag == tar.TypeLink && traverses(h.Linkname)) {
			return &ScanError{Code: CodePathTraversal, Detail: "a layer names a path outside the image root", Terminal: true}
		}
		if !seen.JavaArchives && h.FileInfo().Mode().IsRegular() && javaArchive(h.Name) {
			seen.JavaArchives = true
		}
		if err := passEntry(ctx, tr, h, counter); err != nil {
			return err
		}
	}
	// The analyser of a unit unpacks the layer whole (RoomOf), so what follows the tar's end counts too.
	_, err = io.Copy(io.Discard, counter)
	return err
}

// passEntry reads past the content of an entry. The reader makes the holes of a sparse entry itself, above the counter, so an entry costs
// its logical size: one larger than what is left is refused by its header, and what the stream did not hold of it is charged afterwards
// (Q-VULN-399).
func passEntry(ctx context.Context, tr *tar.Reader, h *tar.Header, counter *countingReader) error {
	size := contentSize(h)
	if size > counter.left {
		counter.exceeded = true
		return errUncompressedLimit
	}
	before := counter.read
	if _, err := io.Copy(io.Discard, contextReader{ctx, tr}); err != nil {
		return err
	}
	counter.left -= max(size-(counter.read-before), 0)
	return nil
}

// contentSize is what the tar reader hands out of an entry: nothing for the types that carry no content, whatever size their header states.
func contentSize(h *tar.Header) int64 {
	switch h.Typeflag {
	case tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo:
		return 0
	}
	return h.Size
}

// javaArchive reports whether a tar name is a file the analysis skips by javaArchives: its base name ends in .jar, .war, .ear or .par,
// as the analyser's patterns match, and it is no whiteout of a lower layer's file.
func javaArchive(name string) bool {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	if strings.HasPrefix(base, ".wh.") {
		return false
	}
	ext := path.Ext(base)
	return base != ext && (ext == ".jar" || ext == ".war" || ext == ".ear" || ext == ".par")
}

// traverses reports whether a tar name climbs out of the root: a NUL, or a ".." segment in either kind of slash.
func traverses(name string) bool {
	if strings.Contains(name, "\x00") {
		return true
	}
	return slices.Contains(strings.Split(strings.ReplaceAll(name, "\\", "/"), "/"), "..")
}

// decompressor opens a gzip or zstd stream by its magic bytes and passes anything else through as a plain tar. A zstd stream decodes with a
// window of at most 64 MiB (untrusted.MaxWindow, architecture.md R-ARCH-028); left is what the layers may still decompress to, which the
// caller counts.
func decompressor(br *bufio.Reader, left int64) (io.Reader, func(), error) {
	magic, err := br.Peek(4)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, err
	}
	switch {
	case len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b:
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, nil, err
		}
		return zr, func() { _ = zr.Close() }, nil
	case len(magic) >= 4 && magic[0] == 0x28 && magic[1] == 0xb5 && magic[2] == 0x2f && magic[3] == 0xfd:
		// Never less than the window: the decoder holds a frame's window to this bound too, and a small layer may declare one of 8 MiB.
		zr, err := untrusted.NewZstdReaderMax(br, max(left, untrusted.MaxWindow))
		return zr, func() {}, err
	}
	return br, func() {}, nil
}

// diskReader remembers why the scanner's own file could not be read, which the readers above it may report as a damaged layer.
type diskReader struct {
	r   io.Reader
	err error
}

func (d *diskReader) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		d.err = err
	}
	return n, err
}

var errUncompressedLimit = errors.New("the decompressed size exceeds the limit")

// countingReader ends with an error when the stream holds more than left bytes, the budget of the decompressed size.
type countingReader struct {
	r io.Reader
	// left is what is left of the budget, and read the bytes the stream gave.
	left, read int64
	exceeded   bool
}

func (c *countingReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		// A stream may end exactly at the limit: a byte more is what exceeds it.
		n, err := c.r.Read(make([]byte, 1))
		if n == 0 {
			return 0, err
		}
		c.exceeded = true
		return 0, errUncompressedLimit
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	c.read += int64(n)
	return n, err
}
