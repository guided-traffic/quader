//go:build integration

package blob

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
)

// countingStore counts and can fail the requests of one replica.
type countingStore struct {
	object.Store
	puts, parts, deletes, deleteMany atomic.Int64

	mu         sync.Mutex
	failPart   func(n int) error // called with the 1-based count of UploadPart calls
	blockMany  chan struct{}     // when set, DeleteMany waits for it or the context
	manyCalled chan struct{}
}

func (c *countingStore) Put(ctx context.Context, key string, body io.ReadSeeker, size int64, sum object.Checksum, md object.Metadata) error {
	c.puts.Add(1)
	return c.Store.Put(ctx, key, body, size, sum, md)
}

func (c *countingStore) UploadPart(ctx context.Context, key, id string, n int, body io.ReadSeeker, size int64, sum object.Checksum) (object.Part, error) {
	count := int(c.parts.Add(1))
	c.mu.Lock()
	f := c.failPart
	c.mu.Unlock()
	if f != nil {
		if err := f(count); err != nil {
			return object.Part{}, err
		}
	}
	return c.Store.UploadPart(ctx, key, id, n, body, size, sum)
}

func (c *countingStore) Delete(ctx context.Context, key string) error {
	c.deletes.Add(1)
	return c.Store.Delete(ctx, key)
}

func (c *countingStore) DeleteMany(ctx context.Context, keys []string) ([]object.DeleteFailure, error) {
	c.deleteMany.Add(1)
	c.mu.Lock()
	block, called := c.blockMany, c.manyCalled
	c.mu.Unlock()
	if block != nil {
		if called != nil {
			select {
			case called <- struct{}{}:
			default:
			}
		}
		select {
		case <-block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return c.Store.DeleteMany(ctx, keys)
}

// replica is one quader replica's storage: its own spool and object-store client
// on the shared bucket and database.
type replica struct {
	store *blob.Store
	coll  *blob.Collector
	obj   *countingStore
	cfg   config.Storage
	pg    *pgEnv
}

// gcFast is the collection timing of the tests: no grace period, a short settle. A run deletes what it claimed only within
// handover_delay - delete_settle of the claim (R-STOR-024): 9.85 s here, because the 1.05 s of a hand-over delay of 1.2 s did
// not cover a host at a load of about 60 (2026-12-03). A test that waits for a hand-over sets gcHandover.
func gcFast(c *config.Storage) {
	c.GC.GracePeriod = 0
	c.GC.DeleteSettle = 150 * time.Millisecond
	c.GC.HandoverDelay = 10 * time.Second
	c.GC.BatchSize = 25
}

// gcHandover is the hand-over of a test that waits for a row a killed collector left: taken over after 1.2 s. Such a test
// retries its runs, so a run that misses the short window under load is followed by one that does not.
func gcHandover(c *config.Storage) { c.GC.HandoverDelay = 1200 * time.Millisecond }

// gcUnhurried is the timing of a test that counts what a commit writes and runs no collection. A commit that inserts its row later than
// half of delete_settle after its write writes the object again (R-STOR-005), which on a slow host counts every write twice.
func gcUnhurried(c *config.Storage) {
	c.GC.DeleteSettle, c.GC.HandoverDelay = 30*time.Second, 2*time.Minute
}

func newReplica(tb testing.TB, e *s3Env, p *pgEnv, mutate func(*config.Storage)) *replica {
	tb.Helper()
	cfg := e.storage(tb)
	gcFast(&cfg)
	if mutate != nil {
		mutate(&cfg)
	}
	obj := &countingStore{Store: e.raw}
	s := e.newStore(tb, cfg, obj, p.db, blob.WithLogger(quiet), blob.WithWaitPoll(25*time.Millisecond))
	c := collector(cfg, obj, p.db, blob.WithCollectorLogger(quiet))
	return &replica{store: s, coll: c, obj: obj, cfg: cfg, pg: p}
}

// upload ingests, commits and closes: the pipeline of R-STOR-004 without HTTP.
func (r *replica) upload(ctx context.Context, path string, data []byte) (blob.CommitResult, blob.Digest, error) {
	sp, err := r.store.Ingest(ctx, bytes.NewReader(data), blob.IngestOptions{ContentLength: int64(len(data))})
	if err != nil {
		return blob.CommitResult{}, blob.Digest{}, err
	}
	defer sp.Close()
	res, err := r.store.Commit(ctx, sp, r.pg.link(path, sp))
	return res, sp.SHA256, err
}

func (r *replica) spoolEmpty(tb testing.TB) {
	tb.Helper()
	if r.store.Spool().Reserved() != 0 {
		tb.Errorf("spool still has %d bytes reserved", r.store.Spool().Reserved())
	}
	if f := dirEntries(tb, r.store.Spool().Dir()); len(f) != 0 {
		tb.Errorf("spool files left: %v", f)
	}
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// busy reports the 503 answers a client retries.
func busy(err error) bool {
	return errors.Is(err, blob.ErrBlobBusy) || errors.Is(err, blob.ErrCommitAttempts)
}

// objectExists reports whether the blob's object is in the bucket.
func objectExists(tb testing.TB, e *s3Env, prefix string, d blob.Digest) bool {
	tb.Helper()
	_, err := e.raw.Head(context.Background(), blob.Key(prefix, d))
	if errors.Is(err, object.ErrNotFound) {
		return false
	}
	if err != nil {
		tb.Fatalf("head %s: %v", d, err)
	}
	return true
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }
