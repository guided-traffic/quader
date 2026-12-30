// Package good opens nothing that is stored.
package good

import (
	"context"
	"io"
)

type spool interface{ Open() (io.ReadCloser, error) }

type upstream interface {
	Open(ctx context.Context, path string, size int64) (io.ReadCloser, error)
}

// Read opens a spooled body and an upstream's answer.
func Read(ctx context.Context, s spool, u upstream) error {
	if _, err := s.Open(); err != nil {
		return err
	}
	_, err := u.Open(ctx, "a", 1)
	return err
}
