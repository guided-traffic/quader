package indexjob

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// Port is what a build that streams its index files needs of the item store: the publication port, and the replica's spool the files go to
// as they are written, so that none is ever whole in memory (R-REPO-081).
type Port interface {
	items.Publisher
	Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error)
}

const (
	// spoolHead is how much of a file is written before the spool is asked for room. A body of unknown length takes room in steps of
	// several MiB; a file that ends within the head is spooled with its size known and takes exactly that, so the many small indexes of a
	// repository do not empty the budget the replica's other jobs share.
	spoolHead = 512 << 10
	// spoolChunk is what a larger file hands to the spool at a time: a compressor writes a few hundred bytes at once.
	spoolChunk = 64 << 10
)

// Spools are the files one build writes into the replica's spool. The build closes them on every way out, whether it published or not:
// the publication neither spools a file again nor closes it. One goroutine uses them.
type Spools struct {
	port  Port
	log   *slog.Logger
	files []*SpoolFile
}

// NewSpools are the files of one build; log, which may be nil, takes a panic of the spool.
func NewSpools(port Port, log *slog.Logger) *Spools { return &Spools{port: port, log: log} }

// Close gives up the files still being written and removes every spooled one.
func (s *Spools) Close() {
	for _, f := range s.files {
		f.close()
	}
	s.files = nil
}

// File starts a file. The build writes it, then takes the spooled body with Finish.
func (s *Spools) File(ctx context.Context) *SpoolFile {
	f := &SpoolFile{ctx: ctx, port: s.port, log: s.log}
	s.files = append(s.files, f)
	return f
}

var errAbandoned = errors.New("indexjob: the build gave the file up")

// SpoolFile is one file of a build on its way into the spool.
type SpoolFile struct {
	ctx  context.Context
	port Port
	log  *slog.Logger
	// head is the file so far, until it passes spoolHead and the spool reads the rest from the pipe.
	head bytes.Buffer
	pw   *io.PipeWriter
	buf  *bufio.Writer
	done chan struct{}
	// sp and err are what the spool answered; the build reads them once done is closed.
	sp  *items.Spooled
	err error
}

// Write implements io.Writer: it fails with the spool's error, a full spool among them.
func (f *SpoolFile) Write(p []byte) (int, error) {
	if f.pw != nil {
		return f.buf.Write(p)
	}
	if f.head.Len()+len(p) <= spoolHead {
		return f.head.Write(p)
	}
	f.stream()
	if _, err := f.buf.Write(f.head.Bytes()); err != nil {
		return 0, err
	}
	f.head = bytes.Buffer{}
	return f.buf.Write(p)
}

// stream starts the spool's read of the file.
func (f *SpoolFile) stream() {
	pr, pw := io.Pipe()
	f.pw, f.buf, f.done = pw, bufio.NewWriterSize(pw, spoolChunk), make(chan struct{})
	panics.Go(f.log, "the spool of an index file", func() {
		f.sp, f.err = f.port.Spool(f.ctx, pr, items.IngestOptions{ContentLength: -1})
	}, func(err error) {
		f.err = cmp.Or(err, f.err)
		_ = pr.CloseWithError(cmp.Or(f.err, io.ErrClosedPipe)) // the writer learns why nobody reads any more
		close(f.done)
	})
}

// Finish ends the file and returns its spooled body with its size and digests, which Spools.Close closes.
func (f *SpoolFile) Finish() (*items.Spooled, error) {
	if f.pw == nil {
		// The size is the bound and not the declared length: the spool keeps a small body of a declared length in memory.
		f.sp, f.err = f.port.Spool(f.ctx, bytes.NewReader(f.head.Bytes()), items.IngestOptions{ContentLength: -1, MaxSize: int64(f.head.Len())})
		f.head = bytes.Buffer{}
		return f.sp, f.err
	}
	_ = f.pw.CloseWithError(f.buf.Flush()) // nil ends the file; an error of the flush is the spool's own
	<-f.done
	return f.sp, f.err
}

func (f *SpoolFile) close() {
	if f.pw != nil {
		_ = f.pw.CloseWithError(errAbandoned) // a finished file keeps its end
		<-f.done
	}
	f.head = bytes.Buffer{}
	_ = f.sp.Close()
}

// GeneratedSpooled is a generated file of a build whose body is in the spool; one body may stand at several paths.
func GeneratedSpooled(path string, body *items.Spooled, media string, at time.Time) items.GeneratedFile {
	return items.GeneratedFile{Path: repository.Cleaned{Path: path}, Spooled: body, Size: body.Size, MediaType: media, ModifiedAt: at}
}
