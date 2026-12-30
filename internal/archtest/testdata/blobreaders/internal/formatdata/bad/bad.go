// Package bad opens stored blobs in functions the test's list does not name.
package bad

import (
	"context"
	"io"

	"example.test/fix/internal/formatdata/stored"
	"example.test/fix/internal/items"
)

type blobs interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
	OpenRange(ctx context.Context, sha256 [32]byte, size, off, n int64) (io.ReadCloser, error)
	ReaderAt(ctx context.Context, sha256 []byte, size int64) io.ReaderAt
}

type files interface {
	Open(ctx context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error)
}

// Store is a data port.
type Store struct {
	b blobs
	f files
}

// Whole opens a blob.
func (s *Store) Whole(ctx context.Context) (io.ReadCloser, error) {
	return s.b.Open(ctx, [32]byte{}, 1)
}

// Part opens a range of one.
func (s Store) Part(ctx context.Context) (io.ReadCloser, error) {
	return s.b.OpenRange(ctx, [32]byte{}, 1, 0, 1)
}

// File opens a stored file by its path.
func (s *Store) File(ctx context.Context) (io.ReadCloser, bool, error) {
	return s.f.Open(ctx, items.RepoRef{}, "a/b")
}

// Through reads a stored document by its row.
func (s *Store) Through(ctx context.Context) (io.ReadCloser, error) {
	return stored.Row{}.Read(ctx, s.b)
}

// value takes the method as a value.
func value(b blobs) func(context.Context, []byte, int64) io.ReaderAt { return b.ReaderAt }

// Listed is named in the test's list.
func (s *Store) Listed(ctx context.Context) (io.ReadCloser, error) {
	return s.b.Open(ctx, [32]byte{}, 1)
}

var _ = value
