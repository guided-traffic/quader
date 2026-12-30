package restore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"sync"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/panics"
)

// stepBlobs is step 3 (R-BAK-021): every digest of the blob list that is not damaged goes from the pool to the first connection
// without drain (R-BAK-030), server-side when the credentials allow it, otherwise streamed and hashed. An object that exists with
// the right size is skipped, so a resumed restore copies only what is missing. The blobs come before the load so that the load
// commits references only to objects that exist (R-STOR-005). Once the marker's phase is loaded the step has completed.
func (r *Restorer) stepBlobs(ctx context.Context, st *state, marker *postgres.RestoreMarker) error {
	// an encrypted sink's keys serve the fix-ups too, also when a resumed restore is past this step (R-BAK-031)
	r.marker = marker
	if err := r.prepareSink(st, marker); err != nil {
		return err
	}
	if marker.Phase != postgres.PhaseBlobs {
		return nil
	}
	sink, err := r.sink()
	if err != nil {
		return err
	}
	list, err := r.openList(ctx, st)
	if err != nil {
		return err
	}
	defer list.Close()
	skip := map[string]bool{}
	for d := range st.m.DamagedSet() {
		skip[d] = true
	}
	it := format.Without(list, skip)

	conc := max(r.d.Config.Copy.Concurrency, 1)
	cp := &copier{r: r, st: st, mode: r.d.Config.Copy.ServerSide, sink: sink.Store, conn: sink}
	if cp.mode == "never" {
		cp.streamOnly.Store(true)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	work := make(chan format.BlobEntry, conc*2)
	var wg sync.WaitGroup
	var firstErr error
	var once sync.Once
	fail := func(err error) { once.Do(func() { firstErr = err; cancel(err) }) }
	for range conc {
		wg.Add(1)
		panics.Go(r.d.Log, "the restore of a blob", func() {
			for e := range work {
				if err := cp.one(ctx, e); err != nil {
					fail(err)
					return
				}
			}
		}, func(err error) {
			if err != nil {
				fail(err)
			}
			wg.Done()
		})
	}
	var listErr error
produce:
	for {
		e, err := it.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			listErr = err
			break
		}
		select {
		case work <- e:
		case <-ctx.Done():
			break produce
		}
	}
	close(work)
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if listErr != nil {
		return listErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := list.Drain(); err != nil {
		return err
	}
	// The copies are verified when this process streamed and hashed every blob, or read and hashed what it kept (--deep), and none
	// went server-side (Q-BAK-72, R-BAK-025); an encrypted pool object written as it is was not hashed (R-BAK-031).
	r.streamedAll = cp.skipped.Load() == 0 && cp.server.Load() == 0 && cp.asIsN.Load() == 0
	r.counts = &backup.RestoreBlobCounts{Kept: cp.skipped.Load() + cp.hashed.Load(), Copied: cp.copied.Load(), Rewritten: cp.rewritten.Load()}
	r.step3Done = r.d.Now()
	r.d.Log.Info("blobs copied", "connection", sink.ID, "copied", cp.copied.Load(), "kept", r.counts.Kept, "rewritten", cp.rewritten.Load(),
		"server_side", cp.server.Load(), "streamed", cp.streamed.Load())
	return nil
}

// blobList is the backup's blob list as every step of the restore reads it: from the target each time, for it is too long to keep, and
// each time held to the manifest's SHA-256 at its end.
type blobList struct {
	*format.BlobListReader
	rc   io.ReadCloser
	tee  io.Reader
	sum  hash.Hash
	want string
}

func (r *Restorer) openList(ctx context.Context, st *state) (*blobList, error) {
	rc, _, err := r.d.Target.Get(ctx, r.d.Layout.BlobList(st.id))
	if err != nil {
		return nil, err
	}
	l := &blobList{rc: rc, sum: sha256.New(), want: st.m.Blobs.SHA256}
	l.tee = io.TeeReader(rc, l.sum)
	if l.BlobListReader, err = format.NewBlobListReader(l.tee); err != nil {
		_ = rc.Close()
		return nil, err
	}
	return l, nil
}

// Drain reads the rest of the object and compares its SHA-256 with the manifest's. A step that used the list calls it before what it
// did counts.
func (l *blobList) Drain() error {
	if _, err := io.Copy(io.Discard, l.tee); err != nil {
		return err
	}
	if got := hex.EncodeToString(l.sum.Sum(nil)); got != l.want {
		return backup.Failf(backup.ExitFailed, backup.CodeInternal, "the blob list has SHA-256 %s, the manifest says %s; run quader backup verify", got, l.want)
	}
	return nil
}

// Close releases the list.
func (l *blobList) Close() {
	l.BlobListReader.Close()
	_ = l.rc.Close()
}

// copier copies one digest at a time for the workers of stepBlobs.
type copier struct {
	r          *Restorer
	st         *state
	mode       string
	sink       BlobStore
	conn       Connection
	asIsN      atomic.Int64
	streamOnly atomic.Bool
	// copied is the objects written where none was, rewritten those written again over an object that was not the blob, skipped the
	// objects kept on their size (and record), hashed those kept after --deep read and hashed them (R-BAK-025).
	copied, rewritten, skipped, hashed atomic.Int64
	server, streamed                   atomic.Int64
	writes                             atomic.Int64
}

// keep counts an object step 3 keeps.
func (c *copier) keep() {
	if c.r.deep {
		c.hashed.Add(1)
	} else {
		c.skipped.Add(1)
	}
	c.r.progress()
}

// stale logs an object the sink holds under the blob's name that is not the blob, which step 3 writes again (R-BAK-025).
func (c *copier) stale(e format.BlobEntry) {
	c.r.d.Log.Warn("an object of the blob store is not the blob it is named for; it is written again from the pool", "connection", c.conn.ID, "sha256", e.Digest.Hex())
}

func (c *copier) one(ctx context.Context, e format.BlobEntry) error {
	if c.conn.Encrypted || e.Encrypted() {
		return c.sealedOne(ctx, c.conn, e)
	}
	sink := c.sink
	keep, present, err := c.sealedHas(ctx, c.conn, e)
	if err != nil {
		return err
	}
	if keep {
		c.keep()
		return nil
	}
	if present {
		c.stale(e)
	}
	key := c.r.d.Layout.Pool(e.Digest)
	if !c.streamOnly.Load() {
		src := target.ObjectRef{Endpoint: c.r.d.TargetEndpoint, Bucket: c.r.d.TargetBucket, Key: key, Size: e.Size, Progress: func(int64) { c.r.progress() }}
		err := sink.CopyFrom(ctx, src, e.Digest, e.Size)
		switch {
		case err == nil:
			c.done(true, present)
			return nil
		case errors.Is(err, target.ErrServerCopyUnavailable):
			if c.mode == "always" {
				return backup.Failf(backup.ExitFailed, backup.CodeInternal, "backup.copy.server_side is always, but the blob store cannot copy from the target: %w", err)
			}
			if c.streamOnly.CompareAndSwap(false, true) {
				c.r.d.Log.Info("server-side copy is not available, streaming from now on")
			}
		case errors.Is(err, target.ErrNotFound), errors.Is(err, backup.ErrBlobNotFound):
			return c.missing(e)
		default:
			return fmt.Errorf("copy %s: %w", e.Digest.Hex(), err)
		}
	}
	body, _, err := c.r.d.Target.Get(ctx, key)
	if err != nil {
		if errors.Is(err, target.ErrNotFound) {
			return c.missing(e)
		}
		return err
	}
	defer func() { _ = body.Close() }()
	if err := sink.Put(ctx, e.Digest, e.Size, &progressReader{r: body, f: c.r.progress}); err != nil {
		return fmt.Errorf("copy %s: %w", e.Digest.Hex(), err)
	}
	c.done(false, present)
	return nil
}

// done counts an object step 3 wrote, server-side or streamed, where none was or over one that was not the blob (rewrite).
func (c *copier) done(server, rewrite bool) {
	if server {
		c.server.Add(1)
	} else {
		c.streamed.Add(1)
	}
	if rewrite {
		c.rewritten.Add(1)
	} else {
		c.copied.Add(1)
	}
	n := c.writes.Add(1)
	c.r.progress()
	c.r.hook(fmt.Sprintf("step3:copied:%d", n))
}

func (c *copier) missing(e format.BlobEntry) error {
	return backup.Failf(backup.ExitFailed, backup.CodeMissingPoolObject,
		"pool object %s of backup %s is missing from the target; quader backup verify %s reports it", e.Digest.Hex(), c.st.id, c.st.id)
}

// progressReader reports every read as progress.
type progressReader struct {
	r io.Reader
	f func()
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.f()
	}
	return n, err
}
