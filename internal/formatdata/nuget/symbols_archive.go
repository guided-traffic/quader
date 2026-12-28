package nuget

import (
	"context"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
)

// storedArchive is a stored .snupkg or .nupkg that an indexing run reads with ranged reads.
type storedArchive struct {
	*nupkg.Archive
	from *readAhead
}

// openStored opens the archive in r, size bytes long. An archive the reader refuses is [ReasonUnparseable].
func openStored(ctx context.Context, r io.ReaderAt, size int64, lim nupkg.Limits) (*storedArchive, error) {
	s := &storedArchive{from: &readAhead{r: r, size: size}}
	var err error
	if s.Archive, err = nupkg.Open(ctx, s.from, size, lim); err != nil {
		return nil, s.fault(err)
	}
	return s, nil
}

// fault is what an error of reading the archive means: the object store's own failure where a read of it failed, which a later attempt may
// not meet and which the archive reader reports as a damaged archive; else the refusal of the content as the package's failure, and any
// other error as it is.
func (s *storedArchive) fault(err error) error {
	switch {
	case s.from.err != nil:
		return s.from.err
	case nupkg.IsRefusal(err):
		return failed(ReasonUnparseable, err)
	}
	return err
}

// aheadBytes is what one ranged read of a stored archive fetches at least.
const aheadBytes = 256 << 10

// readAhead reads a stored archive in ranges of at least aheadBytes: the archive reader inflates an entry through reads of a few
// kilobytes, each of which would be a request to the object store. Not safe for concurrent use.
type readAhead struct {
	r    io.ReaderAt
	size int64
	off  int64
	buf  []byte
	// err is the first failure of r.
	err error
}

func (a *readAhead) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= a.size {
		return 0, io.EOF
	}
	want := p[:min(int64(len(p)), a.size-off)]
	if len(want) >= aheadBytes {
		if err := a.fill(want, off); err != nil {
			return 0, err
		}
	} else {
		if off < a.off || off+int64(len(want)) > a.off+int64(len(a.buf)) {
			if err := a.load(off); err != nil {
				return 0, err
			}
		}
		copy(want, a.buf[off-a.off:])
	}
	if len(want) < len(p) {
		return len(want), io.EOF
	}
	return len(want), nil
}

// load reads the range that begins at off into the buffer.
func (a *readAhead) load(off int64) error {
	if a.buf == nil {
		a.buf = make([]byte, 0, min(aheadBytes, a.size))
	}
	buf := a.buf[:min(aheadBytes, a.size-off)]
	a.buf = a.buf[:0] // nothing is held while the read may fail
	if err := a.fill(buf, off); err != nil {
		return err
	}
	a.off, a.buf = off, buf
	return nil
}

// fill reads the whole of p, which lies within the archive.
func (a *readAhead) fill(p []byte, off int64) error {
	n, err := a.r.ReadAt(p, off)
	if n == len(p) {
		return nil
	}
	if err == nil || errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF // the stored object is shorter than its row says
	}
	if a.err == nil {
		a.err = err
	}
	return err
}
