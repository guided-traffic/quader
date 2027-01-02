// Package indexjobtest is the item store's part of an index build without a database and an object store, for the unit tests of the
// formats' data ports: a real spool in a directory of the test, and a publication that keeps what it was given.
package indexjobtest

import (
	"context"
	"io"
	"os"
	"runtime"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// Port implements indexjob.Port. Its spool never keeps a body in memory unless the build declared its size.
type Port struct {
	t     testing.TB
	dir   string
	spool *blob.Spool
	// Spools counts the bodies spooled. SpoolErr, when set, is asked before each one, by its number from 1.
	Spools   int
	SpoolErr func(n int) error
	// Err fails the publication after it has read its files. PublishErr, when set, is asked at the end of each one, by its number from 1.
	Err        error
	PublishErr func(n int) error
	// Discard reads the published files and keeps none.
	Discard bool
	// Published are the bytes of the published files by path; Publications counts the calls.
	Published    map[string][]byte
	Publications int
}

var _ indexjob.Port = (*Port)(nil)

// New is a port with a spool of 256 MiB.
func New(t testing.TB) *Port {
	t.Helper()
	dir := t.TempDir()
	sp, err := blob.NewSpool(config.StorageSpool{Dir: dir, MaxBytes: 256 << 20, MemoryThreshold: 1 << 20},
		blob.WithFreeBytes(func(string) (uint64, error) { return 1 << 40, nil }))
	if err != nil {
		t.Fatal(err)
	}
	return &Port{t: t, dir: dir, spool: sp, Published: map[string][]byte{}}
}

// Spool implements indexjob.Port.
func (p *Port) Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error) {
	p.Spools++
	if p.SpoolErr != nil {
		if err := p.SpoolErr(p.Spools); err != nil {
			return nil, err
		}
	}
	return p.spool.Ingest(ctx, body, blob.IngestOptions{ContentLength: o.ContentLength, MaxSize: o.MaxSize})
}

// Publish implements items.Publisher; the caller's own rows are not written.
func (p *Port) Publish(_ context.Context, _ items.RepoRef, files []items.GeneratedFile, _ []repository.Cleaned, _ func(context.Context, meta.Tx) error) error {
	p.Publications++
	for _, f := range files {
		body := f.Body
		if f.Spooled != nil {
			body = f.Spooled.Reader()
		}
		if p.Discard {
			if _, err := io.Copy(io.Discard, body); err != nil {
				return err
			}
			continue
		}
		b, err := io.ReadAll(body)
		if err != nil {
			return err
		}
		if int64(len(b)) != f.Size {
			p.t.Errorf("%s has %d bytes and says %d", f.Path.Path, len(b), f.Size)
		}
		p.Published[f.Path.Path] = b
	}
	if p.PublishErr != nil {
		return p.PublishErr(p.Publications)
	}
	return p.Err
}

// Reserved is the room of the spool that is taken now.
func (p *Port) Reserved() int64 { return p.spool.Reserved() }

// Empty fails the test when the spool still holds a file or room: every way out of a build leaves it empty.
func (p *Port) Empty(after string) {
	p.t.Helper()
	left, err := os.ReadDir(p.dir)
	if err != nil {
		p.t.Fatal(err)
	}
	if len(left) != 0 || p.spool.Reserved() != 0 {
		p.t.Errorf("after %s the spool holds %d files and %d bytes of room", after, len(left), p.spool.Reserved())
	}
}

// Peak measures the live heap at the points of a build a test calls Sample at, above what lived when it was made.
type Peak struct{ base, most uint64 }

// NewPeak starts a measurement.
func NewPeak() *Peak { return &Peak{base: live()} }

// Sample takes the live heap now.
func (p *Peak) Sample() { p.most = max(p.most, live()) }

// Bytes is the most a sample found.
func (p *Peak) Bytes() int64 { return int64(p.most) - int64(p.base) } //nolint:gosec // the heap of a test

// live is the live heap without what lies unused in a sync.Pool, such as the spool's copy buffers of 256 KiB: a pool keeps that through
// one collection and not through a second, and how many buffers it has depends on the scheduler and not on the build.
func live() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
