package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"

	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxHeldTable bounds the decompressed bytes of a table file a command reads into memory (the canaries and the storage keys),
// whatever the manifest says of its size (Q-BAK-190).
const MaxHeldTable = 64 << 20

// TableReader streams the COPY text of one table file of a backup, decrypted when the backup is encrypted client-side (R-BAK-027). It
// is the one reader of a table file, so that no byte past a size the manifest names is read (R-BAK-003, Q-BAK-190): it fails at the
// first decompressed byte past TableFile.Bytes, at the end when fewer came, and at the first stored byte past CompressedBytes. Close
// compares the stored size and the SHA-256, so a file that was damaged in the target fails the load instead of loading wrong rows.
type TableReader struct {
	t        format.TableFile
	raw      io.ReadCloser
	h        hash.Hash
	stored   int64
	plain    io.Reader
	read     int64
	progress func()
	eof      bool
	// failed is the bound the file crossed: the decoder and the decryption above a source hand its error on in words of their own.
	failed error
}

// OpenTableFile opens the file of the table t of the backup m. progress, when set, is called for every read of the target, so a stalled
// transfer is noticed (R-BAK-013).
func OpenTableFile(ctx context.Context, st target.Store, l format.Layout, m *format.Manifest, ids *format.Identities, t format.TableFile, progress func()) (*TableReader, error) {
	key := l.Dir(m.BackupID) + t.File
	raw, _, err := st.Get(ctx, key)
	if err != nil {
		if errors.Is(err, target.ErrNotFound) {
			return nil, Failf(ExitPrecondition, CodePrecondition, "%s of the backup is missing from the target (%s)", t.File, key)
		}
		return nil, err
	}
	r := &TableReader{t: t, raw: raw, h: sha256.New(), progress: progress}
	plain, err := ids.Open(m, storedReader{r})
	if err == nil {
		// The decoder's bound is at least a frame's window, which it refuses otherwise: a small table has a window above its content.
		// The exact size is counted here.
		r.plain, err = untrusted.NewZstdReaderWindow(ctx, plain, max(t.Bytes, untrusted.MaxWindow), untrusted.MaxWindow)
	}
	if err != nil {
		_ = raw.Close()
		if r.failed != nil {
			return nil, r.failed
		}
		return nil, fmt.Errorf("%s: %w", t.File, err)
	}
	return r, nil
}

// OpenHeldTableFile is [OpenTableFile] for a table the caller holds in memory: one of more than [MaxHeldTable] is refused.
func OpenHeldTableFile(ctx context.Context, st target.Store, l format.Layout, m *format.Manifest, ids *format.Identities, t format.TableFile) (*TableReader, error) {
	if t.Bytes > MaxHeldTable {
		return nil, Failf(ExitFailed, CodeInternal, "%s: the manifest says %d bytes, and a table read into memory has at most %d", t.File, t.Bytes, MaxHeldTable)
	}
	return OpenTableFile(ctx, st, l, m, ids, t, nil)
}

// storedReader reads the stored bytes and feeds the count and the hash.
type storedReader struct{ r *TableReader }

func (s storedReader) Read(p []byte) (int, error) {
	r := s.r
	if r.failed != nil {
		return 0, r.failed
	}
	left := r.t.CompressedBytes - r.stored
	if int64(len(p)) > left+1 {
		p = p[:left+1] // one byte over is how an excess is noticed
	}
	n, err := r.raw.Read(p)
	r.h.Write(p[:n])
	r.stored += int64(n)
	if n > 0 && r.progress != nil {
		r.progress()
	}
	if int64(n) > left {
		r.failed = Failf(ExitFailed, CodeInternal, "%s: more than %d bytes in the target, the manifest says %d; run quader backup verify",
			r.t.File, r.t.CompressedBytes, r.t.CompressedBytes)
		return int(left), r.failed
	}
	return n, err
}

// Read returns decompressed bytes.
func (r *TableReader) Read(p []byte) (int, error) {
	if r.failed != nil {
		return 0, r.failed
	}
	left := r.t.Bytes - r.read
	if int64(len(p)) > left+1 {
		p = p[:left+1]
	}
	n, err := r.plain.Read(p)
	r.read += int64(n)
	switch {
	case r.failed != nil: // the stored bytes ran past their size
		return min(n, int(left)), r.failed
	case int64(n) > left:
		r.failed = r.inflated()
		return int(left), r.failed
	case errors.Is(err, io.EOF):
		r.eof = true
		if r.read < r.t.Bytes {
			r.failed = Failf(ExitFailed, CodeInternal, "%s decompresses to %d bytes, the manifest says %d; run quader backup verify", r.t.File, r.read, r.t.Bytes)
			return n, r.failed
		}
	case err != nil && !errors.Is(err, untrusted.ErrWindow) && errs.KindOf(err) == errs.TooLarge: // a frame declares more than the manifest names
		r.failed = r.inflated()
		return n, r.failed
	}
	return n, err
}

func (r *TableReader) inflated() error {
	return Failf(ExitFailed, CodeInternal, "%s decompresses to more than %d bytes, the manifest says %d; run quader backup verify", r.t.File, r.t.Bytes, r.t.Bytes)
}

// Close ends the stream. After the decoder reached the end it reads the rest of the object, up to its stored size, and compares the size
// and the SHA-256 with the manifest. A caller that stopped before the end gets the bound the file crossed, if it crossed one.
func (r *TableReader) Close() error {
	if r.eof && r.failed == nil {
		_, _ = io.Copy(io.Discard, storedReader{r})
		got := hex.EncodeToString(r.h.Sum(nil))
		switch {
		case r.failed != nil:
		case r.stored != r.t.CompressedBytes:
			r.failed = Failf(ExitFailed, CodeInternal, "%s: %d bytes in the target, the manifest says %d; run quader backup verify", r.t.File, r.stored, r.t.CompressedBytes)
		case got != r.t.SHA256:
			r.failed = Failf(ExitFailed, CodeInternal, "%s: SHA-256 %s, the manifest says %s; run quader backup verify", r.t.File, got, r.t.SHA256)
		}
	}
	cerr := r.raw.Close()
	if r.failed != nil {
		return r.failed
	}
	return cerr
}
