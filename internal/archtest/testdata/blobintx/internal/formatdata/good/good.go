// Package good reads the blob without a transaction and the row in one.
package good

import "example.test/fix/internal/meta"

// BlobReader reads a stored blob.
type BlobReader interface{ Open(sum string) string }

// Files opens what is no stored blob.
type Files interface{ Open(name string) string }

// Store is the data port.
type Store struct {
	Blobs BlobReader
	Files Files
}

// Stored reads the document.
func (s *Store) Stored() string { return s.Blobs.Open("a") }

// Digest reads the row.
func (s *Store) Digest(tx meta.Tx) string { return s.Files.Open("a") }

// Both reads the blob beside the transaction, not in it.
func (s *Store) Both(in func(func(tx meta.Tx) error) error) error {
	s.Stored()
	return in(func(tx meta.Tx) error { s.Digest(tx); return nil })
}
