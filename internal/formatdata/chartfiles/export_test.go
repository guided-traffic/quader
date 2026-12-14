package chartfiles

import "github.com/guided-traffic/quader/internal/cache"

// NewBounded is New with the bounds of a test.
func NewBounded(caches *cache.Registry, blobs BlobOpener, entries int, bytes int64) *Reader {
	return newReader(caches, blobs, entries, bytes)
}
