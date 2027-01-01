package nuget

import (
	"context"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reads of the embedded files of a version (R-NUGET-024, Q-NUGET-135): what the .nuspec names, from PostgreSQL, and the bytes of
// one file, out of the stored .nupkg with ranged reads. The statement is in internal/meta/postgres/queries/nuget_embedded.sql.

// EmbeddedNames reads, in one statement, the package paths the .nuspec of a live version of the repository names for its icon, its
// license file and its README. found is false when the repository holds no live version of the number.
func (s *Store) EmbeddedNames(ctx context.Context, repoID int64, lowerID, lowerVersion string) (rows.Embedded, bool, error) {
	var out rows.Embedded
	var found bool
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.NuGetEmbeddedNames(ctx, q.NuGetEmbeddedNamesParams{RepositoryID: repoID, LowerID: lowerID, LowerVersion: lowerVersion})
		if err != nil || len(rs) == 0 {
			return err
		}
		out, found = rows.Embedded{Icon: rs[0].Icon, License: rs[0].License, Readme: rs[0].Readme}, true
		return nil
	})
	return out, found, err
}

// EmbeddedFile reads one file of the stored package with the SHA-256 digest and the size given, at most max bytes, with ranged reads of
// the object store through the one reader of a stored package (nupkg.Open): the end record, the central directory and the entry. A
// package that cannot be opened within the nuget.archive limits, a path it does not hold, a folder and a file larger than max are no file
// (nil); an object store that fails is an error, so that a failure is never answered as a missing file.
func (s *Store) EmbeddedFile(ctx context.Context, sha256 []byte, size int64, path string, max int64) ([]byte, error) {
	if s.o.Blobs == nil {
		return nil, errNoBlobs()
	}
	return readStored(ctx, s.o.Blobs.ReaderAt(ctx, sha256, size), size, s.o.Limits, max, func(a *nupkg.Archive) (nupkg.Entry, bool) {
		e, ok := a.Lookup(path)
		return e, ok && !e.Dir && e.Size <= max
	})
}

// StoredNuspec reads the .nuspec entry of the stored package with the SHA-256 digest and the size given, at most max bytes, as
// EmbeddedFile reads a file: the .nuspec a remote of a v2 upstream answers out of its cached .nupkg (formats/nuget.md
// Q-NUGET-256). A package that cannot be opened and a .nuspec larger than max are none (nil); an object store that fails is an error.
func (s *Store) StoredNuspec(ctx context.Context, sha256 []byte, size int64, max int64) ([]byte, error) {
	if s.o.Blobs == nil {
		return nil, errNoBlobs()
	}
	return readStored(ctx, s.o.Blobs.ReaderAt(ctx, sha256, size), size, s.o.Limits, max, func(a *nupkg.Archive) (nupkg.Entry, bool) {
		return a.NuspecEntry(), true
	})
}

func errNoBlobs() error {
	return errs.E(errs.Internal, errs.CodeInternal, "nuget: the data port reads no stored package")
}

// readStored reads the entry pick finds in the stored package r, size bytes long and opened within lim: nil for none and for what the
// reader refuses.
func readStored(
	ctx context.Context, r io.ReaderAt, size int64, lim nupkg.Limits, max int64, pick func(*nupkg.Archive) (nupkg.Entry, bool),
) ([]byte, error) {
	from := &notedReader{r: r}
	a, err := nupkg.Open(ctx, from, size, lim)
	if err != nil {
		return nil, from.fault(err)
	}
	e, ok := pick(a)
	if !ok {
		return nil, nil
	}
	b, err := a.Read(ctx, e, max)
	if err != nil {
		return nil, from.fault(err)
	}
	return b, nil
}

// notedReader keeps the first failure of r, which the archive reader reports as a damaged archive. Not safe for concurrent use.
type notedReader struct {
	r   io.ReaderAt
	err error
}

func (n *notedReader) ReadAt(p []byte, off int64) (int, error) {
	c, err := n.r.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) && n.err == nil {
		n.err = err
	}
	return c, err
}

// fault is the failure of a read where one failed, nil for a refusal of the package's content, else err.
func (n *notedReader) fault(err error) error {
	switch {
	case n.err != nil:
		return n.err
	case nupkg.IsRefusal(err):
		return nil
	}
	return err
}
