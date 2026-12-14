package support

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/panics"
)

// The replica's side of a bundle (R-OPS-027 step 2): every live web and worker replica learns of a new bundle through the change area
// support and writes its own part. The work outlasts the request that created the bundle, so it is background work of the replica,
// bounded by the bundle's deadline (support.collect_timeout from the creation) and abandoned at SIGTERM, a bounded exception of
// architecture.md R-ARCH-001; the bundle then turns partial. It holds no database connection while it captures or uploads: the reads
// of the row before and the link of the part after are statements of their own.

// maxPartBytes bounds one part: the ring buffer holds at most log.ring_buffer_bytes (8 MiB by default), the profiles and the metrics a
// few MiB more. A part above it fails to upload and the bundle turns partial.
const maxPartBytes = 256 << 20

// Blobs is the blob store the parts live in; *blob.Store implements it.
type Blobs interface {
	Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error)
	Ingest(ctx context.Context, body io.Reader, o blob.IngestOptions) (*blob.Spooled, error)
	Commit(ctx context.Context, sp *blob.Spooled, link blob.LinkFunc) (blob.CommitResult, error)
}

// upload streams a part into the blob store as write produces it and links it to the bundle in the commit. It reports false when the
// bundle stopped collecting before the part arrived.
func upload(ctx context.Context, log *slog.Logger, blobs Blobs, id, name string, write func(io.Writer) ([]Item, error)) (bool, error) {
	pr, pw := io.Pipe()
	var items []Item
	done := make(chan error, 1)
	panics.Go(log, "the writer of a support bundle's part", func() {
		var err error
		items, err = write(pw)
		_ = pw.CloseWithError(err)
		done <- err
	}, func(err error) {
		if err != nil {
			_ = pw.CloseWithError(err)
			done <- err
		}
	})
	sp, err := blobs.Ingest(ctx, pr, blob.IngestOptions{ContentLength: -1, MaxSize: maxPartBytes})
	_ = pr.CloseWithError(errors.Join(err, io.ErrClosedPipe))
	werr := <-done
	if err != nil {
		return false, errors.Join(err, werr)
	}
	defer func() { _ = sp.Close() }()
	if werr != nil {
		return false, werr
	}
	var linked bool
	_, err = blobs.Commit(ctx, sp, func(ctx context.Context, tx meta.Tx) error {
		var err error
		linked, err = putPart(ctx, tx, id, name, sp.SHA256.Bytes(), sp.Size, items)
		return err
	})
	return linked, err
}

// CollectorOptions configure [NewCollector].
type CollectorOptions struct {
	Store   *Store
	Blobs   Blobs
	Sources ReplicaSources
	Log     *slog.Logger
}

// Collector writes this replica's parts. It is a component of the replica: Stop abandons the parts it is still writing.
type Collector struct {
	o    CollectorOptions
	part string

	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	running map[string]bool
	wg      sync.WaitGroup
}

// NewCollector returns the collector of the replica the sources describe.
func NewCollector(o CollectorOptions) (*Collector, error) {
	if o.Store == nil || o.Blobs == nil || o.Sources.Name == "" {
		return nil, errors.New("support: the collector needs the store, the blob store and the replica's name")
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Collector{o: o, part: ReplicaPart(o.Sources.Name), ctx: ctx, cancel: cancel, running: map[string]bool{}}, nil
}

// Name implements the replica's Component.
func (c *Collector) Name() string { return "support-bundle-collector" }

// Start implements the replica's Component; the collector waits for the area's changes.
func (c *Collector) Start(context.Context) error { return nil }

// Drain abandons every part still being written at the start of the shutdown (R-OPS-001, shutdown step 1) and takes no new one; the
// bundles that waited for this replica turn partial at their deadline.
func (c *Collector) Drain(context.Context) {
	c.mu.Lock()
	c.cancel()
	c.mu.Unlock()
}

// Stop abandons every part still being written and waits for them to end, at most until ctx ends (R-OPS-001, shutdown).
func (c *Collector) Stop(ctx context.Context) error {
	c.mu.Lock()
	c.cancel()
	c.mu.Unlock()
	done := make(chan struct{})
	panics.Go(c.o.Log, "the wait for a support bundle's parts", func() { c.wg.Wait(); close(done) }, nil)
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Heard handles a change of the area support: the payload names the bundle, and the replica writes its part if the bundle expects it.
// A change heard twice (the commit's own, Valkey's message, the poll) starts one capture.
func (c *Collector) Heard(payload json.RawMessage) {
	var p changePayload
	if err := json.Unmarshal(payload, &p); err != nil || !validID(p.Bundle) {
		return
	}
	c.collect(p.Bundle)
}

// Resync looks up the bundles that still wait for this replica's part, after the poll resynchronised the area and may have skipped
// their change.
func (c *Collector) Resync() {
	c.mu.Lock()
	ctx := c.ctx
	c.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ids, err := c.o.Store.awaiting(ctx, c.part)
	if err != nil {
		c.o.Log.Warn("support bundles: the bundles that wait for this replica's part could not be read", "error", Text(err.Error()))
		return
	}
	for _, id := range ids {
		c.collect(id)
	}
}

// collect starts the capture of the part for one bundle, unless one runs or the collector stopped.
func (c *Collector) collect(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil || c.running[id] {
		return
	}
	c.running[id] = true
	c.wg.Add(1)
	ctx := c.ctx
	panics.Go(c.o.Log, "a support bundle's part", func() { c.capture(ctx, id) }, func(error) {
		c.mu.Lock()
		delete(c.running, id)
		c.mu.Unlock()
		c.wg.Done()
	})
}

// capture writes and uploads the part, if the bundle still collects, expects it and does not have it, before the deadline.
func (c *Collector) capture(ctx context.Context, id string) {
	b, err := c.o.Store.Get(ctx, id)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			c.o.Log.Warn("support bundles: the bundle could not be read", "bundle", id, "error", Text(err.Error()))
		}
		return
	}
	if b.State != StateCollecting || !slices.Contains(b.ExpectedParts, c.part) || collected(b, c.part) {
		return
	}
	ctx, cancel := context.WithDeadline(ctx, b.CollectUntil)
	defer cancel()
	cpuLimit := time.Duration(c.o.Store.o.Support.MaxCPUProfileSeconds) * time.Second
	start := time.Now()
	linked, err := upload(ctx, c.o.Log, c.o.Blobs, id, c.part, func(w io.Writer) ([]Item, error) {
		return WriteReplicaPart(ctx, w, id, c.o.Sources, b.Include, cpuLimit)
	})
	switch {
	case err != nil:
		c.o.Log.Warn("support bundles: this replica's part was not written", "bundle", id, "error", Text(err.Error()))
	case !linked:
		c.o.Log.Info("support bundles: this replica's part came after the bundle ended", "bundle", id)
	default:
		c.o.Log.Info("support bundles: this replica's part is written", "bundle", id, "seconds", time.Since(start).Seconds())
	}
}

func collected(b Bundle, part string) bool {
	for _, p := range b.Parts {
		if p.Name == part {
			return p.State == PartCollected
		}
	}
	return false
}
