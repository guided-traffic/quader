package items

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/flushslot"
	"github.com/guided-traffic/quader/internal/meta"
)

// Stats aggregates download counts in memory and writes them every
// storage.stats.flush_interval, one upsert per item, in item id order in one
// transaction (R-STOR-015). Requests reach replicas at random, so several
// replicas flush the same popular items in every interval; the common order keeps
// their batches from deadlocking on each other's rows. It is a write-only buffer
// (R-ARCH-032): no request reads it, the statistics operation reads PostgreSQL.
// The buffer is flushed at shutdown, and a flush waits for the batch its loop is
// writing, so a drain loses no counts while the database answers; a crash loses
// at most one interval.
type Stats struct {
	run      meta.Runner
	interval time.Duration
	log      *slog.Logger
	now      func() time.Time

	mu      sync.Mutex
	pending map[int64]*statEntry
	// writing is held by the flush that writes, until its batch is committed or back in pending.
	writing flushslot.Slot
	// after is the hook of AfterFlush, nil for none.
	after func(ctx context.Context, tx meta.Tx, flushed []Flushed) error

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

type statEntry struct {
	n   int64
	at  time.Time
	who string
}

// NewStats creates the buffer; interval is storage.stats.flush_interval.
func NewStats(run meta.Runner, interval time.Duration, log *slog.Logger) *Stats {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Stats{
		run: run, interval: interval, log: log, now: time.Now,
		pending: map[int64]*statEntry{}, stop: make(chan struct{}), done: make(chan struct{}),
	}
}

// Flushed is one item's downloads in one flush.
type Flushed struct {
	ItemID, N int64
}

// AfterFlush sets the hook a flush calls in its transaction after it wrote
// the counts, with each item's downloads of the batch in item id order: the
// malware scanning adds them to the demand of the items' blobs
// (malware-scanning.md R-MAL-037), so that the download path runs no statement
// for it and the package of the items knows no statement of the scanning. A
// hook that fails fails the flush, whose batch is kept for the next one. Set it
// before Start.
func (s *Stats) AfterFlush(fn func(ctx context.Context, tx meta.Tx, flushed []Flushed) error) {
	if s != nil {
		s.after = fn
	}
}

// Add counts one download of an item by a principal ("" for anonymous or a
// principal without a row).
func (s *Stats) Add(itemID int64, who string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	e := s.pending[itemID]
	if e == nil {
		e = &statEntry{}
		s.pending[itemID] = e
	}
	e.n++
	e.at, e.who = s.now(), who
	s.mu.Unlock()
}

// Start runs the flush loop until Stop or ctx ends. It returns at once.
func (s *Stats) Start(ctx context.Context) {
	go func() {
		defer close(s.done)
		t := time.NewTicker(s.interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.stop:
				return
			case <-t.C:
				// A batch the end of the loop cut short has no next interval: whoever stops the buffer reads Pending.
				if err := s.Flush(ctx); err != nil && ctx.Err() == nil {
					s.log.Warn("download statistics were not written; they are kept for the next interval", "error", err)
				}
			}
		}
	}()
}

// Stop ends the loop and waits up to a second for it; it writes nothing. The
// shutdown flushes before it (R-ARCH-024 step 6). A batch the loop is still
// writing ends with the context of Start. What was not written is Pending.
func (s *Stats) Stop() {
	s.once.Do(func() { close(s.stop) })
	select {
	case <-s.done:
	case <-time.After(time.Second):
	}
}

// Pending is what the buffer holds and no flush has taken: how many items, with
// how many downloads.
func (s *Stats) Pending() (items int, downloads int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.pending {
		downloads += e.n
	}
	return len(s.pending), downloads
}

// Flush writes the pending counts: once it returned nil, everything counted
// before the call is in the database. One flush writes at a time, so a call
// waits for the batch another one is writing, until ctx ends; it then returns
// the context's error and has taken nothing. A batch that fails stays in the
// buffer, merged with what arrived meanwhile, and is retried at the next call.
func (s *Stats) Flush(ctx context.Context) error {
	if err := s.writing.Take(ctx); err != nil {
		return err
	}
	defer s.writing.Free()
	s.mu.Lock()
	batch := s.pending
	s.pending = map[int64]*statEntry{}
	s.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(batch))
	for id := range batch {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	type row struct {
		ID  string `json:"id"`
		N   int64  `json:"n"`
		At  string `json:"at"`
		Who string `json:"who"`
	}
	rows := make([]row, len(ids))
	for i, id := range ids {
		e := batch[id]
		rows[i] = row{ID: strconv.FormatInt(id, 10), N: e.n, At: e.at.UTC().Format(time.RFC3339Nano), Who: e.who}
	}
	raw, err := json.Marshal(rows)
	if err == nil {
		err = s.run.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.UpsertDownloadStats(ctx, string(raw)); err != nil || s.after == nil {
				return err
			}
			flushed := make([]Flushed, len(ids))
			for i, id := range ids {
				flushed[i] = Flushed{ItemID: id, N: batch[id].n}
			}
			return s.after(ctx, tx, flushed)
		})
	}
	if err != nil {
		s.mu.Lock()
		for id, e := range batch {
			cur := s.pending[id]
			if cur == nil {
				s.pending[id] = e
				continue
			}
			cur.n += e.n
			if e.at.After(cur.at) {
				cur.at, cur.who = e.at, e.who
			}
		}
		s.mu.Unlock()
		return err
	}
	return nil
}

// ServedEvent is a download that was answered with its content.
type ServedEvent struct {
	Item     Item
	Actor    audit.Actor
	Source   audit.Source
	Endpoint string
	// CountStats is false for a request that asked not to be counted
	// (`?stats=false`) and for a mount (R-OCI-012).
	CountStats bool
	// Delivery is "link" for a download handed to a signed link of the object store, counted when the link was issued (storage.md
	// R-STOR-073, Q-STOR-292), "handover" for one handed over to a Bastion (R-STOR-095), "mount" for a blob a mount linked
	// into another repository (R-OCI-012); empty for a download whose bytes Quader wrote. LinkExpiresAt is the link's expiry, zero where
	// no link was handed out.
	Delivery      string
	LinkExpiresAt time.Time
	// Bastion, Connection and Encrypted name a handover's registration, the connection its link names and whether the copy is
	// encrypted (R-STOR-095); they are written only with the delivery handover.
	Bastion, Connection string
	Encrypted           bool
	// Unit names the download the item is part of (operations-and-observability.md R-OPS-054), as the host learned it from the
	// format; zero where the server knows none (a download by path through the files API).
	Unit DownloadUnit
}

// DownloadUnit is what a download event names of the unit its item belongs to (R-OPS-054, R-OPS-049): the package and the version
// the format classifies the item's path in, else the version the request was allowed to read (the tag an image's manifest was
// fetched by), and Key, the unit's name for the audit log's rows (R-OPS-055): an image's name for a format whose unit is an image,
// "<name>@<version>" for a format whose unit is a version, "" for one whose unit is a file or for an item of no package.
type DownloadUnit struct {
	Package, Version, Key string
	// Files says that the format's unit is one file (generic): a download names no unit, and a change names the folder it was made in
	// (R-OPS-056).
	Files bool
}

// DeliveryHandover is the delivery of a download handed over to a Bastion (storage.md R-STOR-095).
const DeliveryHandover = "handover"

// DeliveryMount is the delivery of a blob a mount linked into another repository (formats/oci.md R-OCI-012).
const DeliveryMount = "mount"

// Served records a download that was answered with its content: 200 with the
// whole file, or 206 for a range that starts at byte 0 (R-STOR-015). HEAD, 304
// and `?stats=false` are not counted. It counts the download statistics, the
// repository activity and, with audit.record_downloads, the asynchronous event
// (R-OPS-015). It never blocks and never fails the request. The GET a Bastion
// sends for a caller's HEAD (Options.NoDownload, Q-BAS-479) is recorded as the
// HEAD would be: not at all.
func (s *Store) Served(ctx context.Context, e ServedEvent) {
	if s.noDl != nil && s.noDl(ctx) {
		return
	}
	s.touch(e.Item.RepoID)
	if e.CountStats && s.stats != nil {
		s.stats.Add(e.Item.ID, actorID(e.Actor))
	}
	if s.download {
		// The unit and the size are written from 2026-11-26 on (R-OPS-054): the audit log reads a download of several items as one row
		// by the unit (R-OPS-055) and shows the bytes its items held. An event written before names neither.
		details := map[string]any{"path": e.Item.Path, "sha256": e.Item.Digest.Hex(), "size": e.Item.Size}
		if u := e.Unit; u.Package != "" {
			details["package"] = u.Package
			if u.Version != "" {
				details["version"] = u.Version
			}
			if u.Key != "" {
				details["unit"] = u.Key
			}
		}
		if e.Delivery != "" {
			details["delivery"] = e.Delivery
		}
		if !e.LinkExpiresAt.IsZero() {
			details["linkExpiresAt"] = e.LinkExpiresAt.UTC().Format(time.RFC3339)
		}
		if e.Delivery == DeliveryHandover {
			details["bastion"], details["connection"], details["encrypted"] = e.Bastion, e.Connection, e.Encrypted
		}
		raw, _ := json.Marshal(details)
		s.rec.Record(ctx, audit.Event{
			Type: audit.EventArtifactDownloaded, Actor: e.Actor, Outcome: audit.Success, Source: e.Source, Endpoint: e.Endpoint,
			Subject: audit.Subject{Kind: "repository", Name: e.Item.Repository.String()}, Repository: e.Item.Repository.String(), Project: e.Item.Repository.Project,
			Path: e.Item.Path, Details: raw,
		})
	}
}
