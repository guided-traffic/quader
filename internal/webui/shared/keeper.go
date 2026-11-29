package shared

import (
	"bytes"
	"context"
	"io/fs"
	"log/slog"
	"maps"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/webui"
)

const (
	// PublishWait bounds the publish of the start-up (Q-HA-123): a replica waits for it while it is not ready yet, and
	// becomes ready without it when the store cannot take the build in that time; the Keeper then tries again every
	// retryEvery. The replica's own files never depend on the store, only the other release's pages do.
	PublishWait = time.Minute
	retryEvery  = time.Minute
)

// Keeper publishes a replica's build at start-up and keeps it in the store while the replica runs: every RenewEvery it
// renews the build's rows, publishes what is missing (after a restore, or a row another replica pruned), and prunes the
// rows no replica renewed within the retention (Q-HA-122). It is a component of the replica (internal/app).
type Keeper struct {
	store     *Store
	tree      fs.FS
	files     []webui.File
	log       *slog.Logger
	every     time.Duration
	retention time.Duration

	mu        sync.Mutex
	published bool // a cycle has succeeded once
	current   bool // the last cycle succeeded
	cancel    context.CancelFunc
	done      chan struct{}
	// added are the files Add put into the build, by name; kick tells the loop to publish them.
	added map[string][]byte
	kick  chan struct{}
}

// NewKeeper returns the keeper of a build: tree and its hashed files (webui.HashedFiles).
func NewKeeper(store *Store, tree fs.FS, files []webui.File, log *slog.Logger) *Keeper {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Keeper{
		store: store, tree: tree, files: files, log: log, every: RenewEvery, retention: Retention,
		added: map[string][]byte{}, kick: make(chan struct{}, 1),
	}
}

// Add puts a hashed file that the replica makes while it runs into its build: the documentation's search index, rendered with
// the site on its first request (Q-OPS-157, Q-UI-1675). The loop publishes it at once and renews it with the build from then on.
// A file already added is not added again.
func (k *Keeper) Add(f webui.File, data []byte) {
	k.mu.Lock()
	if _, dup := k.added[f.Name()]; dup {
		k.mu.Unlock()
		return
	}
	k.added[f.Name()] = data
	k.files = append(k.files, f)
	k.mu.Unlock()
	select {
	case k.kick <- struct{}{}:
	default: // a publish is asked for already
	}
}

// build is the tree and the files a cycle publishes: the embedded build with the added files over it.
func (k *Keeper) build() (fs.FS, []webui.File) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.added) == 0 {
		return k.tree, k.files
	}
	return addedTree{base: k.tree, added: maps.Clone(k.added)}, slices.Clone(k.files)
}

// addedTree is a build with the files of Add over it.
type addedTree struct {
	base  fs.FS
	added map[string][]byte
}

func (t addedTree) Open(name string) (fs.File, error) {
	if data, ok := t.added[name]; ok {
		return &addedFile{name: path.Base(name), r: bytes.NewReader(data), size: int64(len(data))}, nil
	}
	return t.base.Open(name)
}

// addedFile is an added file opened for reading.
type addedFile struct {
	name string
	r    *bytes.Reader
	size int64
}

func (f *addedFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *addedFile) Close() error               { return nil }
func (f *addedFile) Stat() (fs.FileInfo, error) { return addedInfo{f}, nil }
func (i addedInfo) Name() string                { return i.f.name }
func (i addedInfo) Size() int64                 { return i.f.size }
func (i addedInfo) Mode() fs.FileMode           { return 0o444 }
func (i addedInfo) ModTime() time.Time          { return time.Time{} }
func (i addedInfo) IsDir() bool                 { return false }
func (i addedInfo) Sys() any                    { return nil }

type addedInfo struct{ f *addedFile }

// Name implements the component interface of internal/app.
func (k *Keeper) Name() string { return "ui-assets" }

// PublishAtStart publishes the build before the replica turns ready, retrying a failure until wait has passed. It
// returns the last error when the build is not in the store by then; the replica starts anyway and the loop of Start
// tries again.
func (k *Keeper) PublishAtStart(ctx context.Context, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	// The bound holds for an attempt too: a store that accepts and then hangs ends the attempt at the deadline.
	pctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	delay := time.Second
	for {
		err := k.cycle(pctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if pctx.Err() != nil || time.Now().Add(delay).After(deadline) {
			return err
		}
		k.log.Warn("the UI's hashed files are not in the shared asset store yet; retrying", "error", err, "retry_in", delay.String())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 15*time.Second)
	}
}

// cycle is one publish and prune.
func (k *Keeper) cycle(ctx context.Context) error {
	start := time.Now()
	tree, files := k.build()
	res, err := k.store.Publish(ctx, tree, files)
	k.mu.Lock()
	first := !k.published && err == nil
	k.published = k.published || err == nil
	k.current = err == nil
	k.mu.Unlock()
	if err != nil {
		return err
	}
	level := slog.LevelDebug
	if first || res.Inserted > 0 {
		level = slog.LevelInfo
	}
	k.log.Log(ctx, level, "the UI's hashed files are in the shared asset store",
		"files", res.Files, "inserted", res.Inserted, "renewed", res.Renewed, "skipped", res.Skipped,
		"took", time.Since(start).Round(time.Millisecond).String())
	pruned, err := k.store.Prune(ctx, k.retention)
	if err != nil {
		// the build is in the store; an old row stays one cycle longer
		k.log.Warn("the shared asset store was not pruned", "error", err)
		return nil
	}
	if pruned > 0 {
		k.log.Info("removed the UI files that no replica renewed within the retention from the shared asset store",
			"rows", pruned, "retention", k.retention.String())
	}
	return nil
}

// Start runs the loop: every RenewEvery after a cycle that succeeded, every minute after one that failed, so that a build
// whose publish failed is put into the store within a minute of the store's return.
func (k *Keeper) Start(context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	k.mu.Lock()
	k.cancel, k.done = cancel, make(chan struct{})
	k.mu.Unlock()
	go func() {
		defer close(k.done)
		for {
			k.mu.Lock()
			wait := k.every
			if !k.current {
				wait = retryEvery
			}
			k.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			case <-k.kick: // a file Add put into the build
			}
			if err := k.cycle(ctx); err != nil && ctx.Err() == nil {
				k.log.Warn("the UI's hashed files could not be renewed in the shared asset store", "error", err)
			}
		}
	}()
	return nil
}

// Stop ends the loop and waits for a cycle that runs.
func (k *Keeper) Stop(ctx context.Context) error {
	k.mu.Lock()
	cancel, done := k.cancel, k.done
	k.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
