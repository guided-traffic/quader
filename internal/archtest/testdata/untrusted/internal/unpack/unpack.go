// Package unpack writes an archive's entries under their names: a new writer of files the test does not allow.
package unpack

import (
	"archive/tar"
	"io"
	"os"
	"path/filepath"
)

// All unpacks every entry below dir.
func All(r *tar.Reader, dir string) error {
	for {
		h, err := r.Next()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, h.Name), b, 0o600); err != nil {
			return err
		}
	}
}

// Into writes below an os.Root, which is a write as well.
func Into(root *os.Root, name string) error {
	f, err := root.Create(name)
	if err != nil {
		return err
	}
	return f.Close()
}
