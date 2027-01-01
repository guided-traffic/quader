package terraform

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/workmem"
)

// packing is what a module archive's request tells its answer's reader (formats.SourceAccess.Note): the decompressor key of an archive
// that is not stored as fetched, and the digest its location binds the fetched bytes to.
type packing struct {
	packed string
	sha256 []byte
}

// packingNote is the note of src's request: "packed=<key>[ sha256=<hex>]", "" for an archive stored as fetched.
func packingNote(src moduleSource) string {
	if src.Packed == "" {
		return ""
	}
	n := "packed=" + src.Packed
	if src.SHA256 != nil {
		n += " sha256=" + hex.EncodeToString(src.SHA256)
	}
	return n
}

func parsePackingNote(n string) packing {
	var p packing
	for _, f := range strings.Fields(n) {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "packed":
			p.packed = v
		case "sha256":
			p.sha256, _ = hex.DecodeString(v)
		}
	}
	return p
}

// transcodeArchive returns the tar.gz of a tar.xz or tar.bz2 body as a reader (Q-TF-110): the tar stream is decompressed and compressed
// again as it arrives, bounded by the format's expanded bytes, and the fetched bytes are held to the location's checksum when it gives
// one. The tar inside passes the fill's inspection as any stored archive does. A refusal is the reader's error. What the decoder of a tar.xz
// holds is charged to work, nil for none.
func transcodeArchive(log *slog.Logger, work workmem.Charger, body io.ReadCloser, note packing, l untrusted.Limits, p formats.Path) io.ReadCloser {
	pr, pw := io.Pipe()
	src := &arriving{ReadCloser: body}
	var err error
	panics.Go(log, "the transcoding of a module archive of a Terraform remote", func() {
		err = transcode(workmem.With(context.Background(), work), src, pw, note, l)
	}, func(panicked error) {
		_ = body.Close()
		switch {
		case panicked != nil:
			err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's module archive could not be transcoded.", errs.WithCause(panicked))
		case err != nil:
			err = refusedArchive(p, src.failure(err))
		}
		_ = pw.CloseWithError(err)
	})
	return pr
}

func transcode(ctx context.Context, r io.Reader, w io.Writer, note packing, l untrusted.Limits) error {
	l = untrusted.DefaultLimits().Tighten(l)
	h := sha256.New()
	raw := io.TeeReader(r, h)
	var plain io.Reader
	switch note.packed {
	case packedXz:
		xr, err := untrusted.NewXZReaderMax(ctx, raw, l.UncompressedBytes+1) // the copy below names the format's bound
		if err != nil {
			return invalidArchive("The archive is not the tar.xz archive its location names: " + decodeReason(err) + ".")
		}
		plain = xr
	case packedBzip2:
		br, err := untrusted.NewBzip2Reader(ctx, raw, l.UncompressedBytes+1)
		if err != nil {
			return err // the memory guard's refusal; nothing was read yet
		}
		plain = br
	default:
		return errs.E(errs.Internal, errs.CodeInternal, "terraform: an unknown packing "+note.packed)
	}
	defer untrusted.CloseDecoder(plain)
	zw := gzip.NewWriter(w)
	n, err := io.Copy(zw, io.LimitReader(contextReader{ctx, plain}, l.UncompressedBytes+1))
	switch {
	case untrusted.NoRoom(err):
		return err // the memory guard's refusal says nothing of the archive
	case err != nil:
		return invalidArchive("The " + note.packed + " archive does not decompress: " + decodeReason(err) + ".")
	case n > l.UncompressedBytes:
		return invalidArchive("The " + note.packed + " archive expands to more than the format's bound of uncompressed bytes.")
	}
	// The decompressor may stop at its stream's end before the source's: the rest counts toward the digest of the fetched bytes.
	if _, err := io.Copy(io.Discard, raw); err != nil {
		return err
	}
	if note.sha256 != nil && subtle.ConstantTimeCompare(h.Sum(nil), note.sha256) != 1 {
		return invalidArchive("The archive's SHA-256 is not the checksum its location gives.")
	}
	return zw.Close()
}

// decodeReason is why a decompressor ended: the sentence of a refusal without its code, else the error's text.
func decodeReason(err error) string {
	if e, ok := errs.As(err); ok && e.Detail != "" {
		return strings.TrimSuffix(e.Detail, ".")
	}
	return err.Error()
}

// arriving is an upstream's body that a rewrite reads: it keeps the body's first failure, which is the transfer's, whatever a reader above
// it makes of it (remote-curation.md R-CUR-034).
type arriving struct {
	io.ReadCloser
	err error
}

func (a *arriving) Read(p []byte) (int, error) {
	n, err := a.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && a.err == nil {
		a.err = err
	}
	return n, err
}

// failure is the body's own failure when it had one, else err.
func (a *arriving) failure(err error) error {
	if a.err != nil {
		return a.err
	}
	return err
}

// contextReader stops a read once ctx ends.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}
