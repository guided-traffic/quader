// Package bad reads stored blobs with a transaction open.
package bad

import "example.test/fix/internal/meta"

// BlobReader reads a stored blob.
type BlobReader interface {
	Open(sum string) string
	OpenRange(sum string) string
}

// Store is the data port.
type Store struct{ Blobs BlobReader }

// Direct reads the blob itself.
func (s *Store) Direct(tx meta.Tx) string { return s.Blobs.Open("a") }

// Through reads it through another function.
func (s *Store) Through(tx meta.Tx) string { return s.read() }

func (s *Store) read() string { return s.Blobs.Open("a") }

// Literal reads it in the function a transaction runs.
func (s *Store) Literal(in func(func(tx meta.Tx) error) error) error {
	return in(func(tx meta.Tx) error {
		s.Blobs.OpenRange("a")
		return nil
	})
}
