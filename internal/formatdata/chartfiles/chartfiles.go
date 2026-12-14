// Package chartfiles reads the README and values.yaml of a stored Helm chart archive for a chart's page, once per blob digest, for the
// data ports of the two formats that hold charts (formats/helm.md Q-HELM-40, formats/oci.md Q-OCI-341, ADR-574):
//
//	chart's page (OCI or Helm) ─▶ data port ─▶ Reader.Read(digest)
//	                                              ├─ hit:  the files kept in the cache chart_files
//	                                              └─ miss: blob store ─▶ chartarchive.Read ─▶ kept when the content decided it
//
// A blob's content is fixed by its digest, so no change invalidates an entry and one chart pushed to an OCI and a Helm repository is
// read once. Who may see the files is decided by the view on every request, never here.
package chartfiles

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
)

// CacheName is the registered name of the cache (R-ARCH-018).
const CacheName = "chart_files"

// The bounds of the cache per replica. An entry is at most a README and a values.yaml of chartarchive.MaxFileBytes each, so 1,024
// entries could weigh 128 MiB; the 16 MiB bound comes first, and an entry larger than it is never kept.
const (
	MaxEntries = 1024
	MaxBytes   = 16 << 20
	// SafetyTTL bounds the age of an entry; nothing invalidates one, so it only returns the memory of a chart nobody reads.
	SafetyTTL = 24 * time.Hour
	// entryOverhead is what an entry holds beside its texts: the key, the list element, the strings' headers and an error.
	entryOverhead = 256
)

// BlobOpener opens a stored blob by its SHA-256 and size, verified as it is read.
type BlobOpener interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Reader reads a chart's files through the cache. The zero of its fields reads none: a replica without the blob store.
type Reader struct {
	blobs BlobOpener
	c     *cache.Cache[[32]byte, chartarchive.Files]
}

// New creates the reader over the blob store. caches is the replica's registry; nil keeps nothing (a restore), and every read reads
// the blob. blobs nil reads no chart.
func New(caches *cache.Registry, blobs BlobOpener) *Reader {
	return newReader(caches, blobs, MaxEntries, MaxBytes)
}

func newReader(caches *cache.Registry, blobs BlobOpener, entries int, bytes int64) *Reader {
	r := &Reader{blobs: blobs}
	if caches != nil && blobs != nil {
		r.c = cache.Register(caches, CacheName, cache.Options[[32]byte, chartarchive.Files]{
			MaxEntries: entries, MaxBytes: bytes, SafetyTTL: SafetyTTL, Weigh: weigh,
		})
	}
	return r
}

// weigh is the memory an entry holds.
func weigh(_ [32]byte, f chartarchive.Files) int64 {
	return entryOverhead + int64(len(f.Readme)+len(f.ReadmeName)+len(f.Values)+len(f.ChartYAML)+len(f.RequirementsYAML))
}

// Read returns the README and the values of the chart archive with the digest and size: the files kept for the digest, else the
// archive read by chartarchive.Read and kept when its content decided the outcome (read to its end, a bound crossed, a structure
// refused, a broken gzip stream). A failure of the blob store or of the request's context is returned in Files.Err as before and not
// kept, so the next view reads again. ok is false on a reader without blobs; err is the failure to open the blob.
func (r *Reader) Read(ctx context.Context, sha256 [32]byte, size int64) (chartarchive.Files, bool, error) {
	if r == nil || r.blobs == nil {
		return chartarchive.Files{}, false, nil
	}
	if r.c != nil {
		if f, hit := r.c.Get(sha256); hit {
			return f, true, nil
		}
	}
	body, err := r.blobs.Open(ctx, sha256, size)
	if err != nil {
		return chartarchive.Files{}, false, err
	}
	src := &source{r: body}
	f := chartarchive.Read(ctx, src, chartarchive.Readme|chartarchive.Values)
	_ = body.Close()
	if r.c != nil && src.err == nil && ctx.Err() == nil {
		r.c.Set(sha256, f)
	}
	return f, true, nil
}

// source notes a failure of the stored blob's stream, which says nothing of the chart's content.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && s.err == nil {
		s.err = err
	}
	return n, err
}
