// Package verify checks backups of a target without changing them (R-BAK-019): the manifest, every file the manifest lists,
// and the pool objects the blob list names, each once even when several backups share it.
package verify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
)

// DefaultConcurrency is the number of pool objects checked at once.
const DefaultConcurrency = 16

// Verifier implements [backup.Verifier].
type Verifier struct {
	Store  target.Store
	Layout format.Layout
	// Runs records the run (operation verify) when the source database is reachable; nil records nothing. A failure to
	// begin the row is logged and does not stop the verification (R-BAK-019).
	Runs   backup.RunStore
	Timing backup.Timing
	// Target, Pod and QuaderVersion complete the run row; NewRunID returns a UUIDv7.
	Target, Pod, QuaderVersion string
	NewRunID                   func() string
	// Concurrency is the number of pool objects checked at once; the default is [DefaultConcurrency].
	Concurrency int
	// Marks records every pool object with a finding under Location, the target's config.BackupTarget.Location, so that the next
	// create run of the target copies its blob again (R-BAK-032 item 8); nil records none. A failure to record is logged.
	Marks    backup.PoolMarker
	Location string
	Log      *slog.Logger
}

var _ backup.Verifier = (*Verifier)(nil)

// Verify implements [backup.Verifier]. A report with findings comes with [backup.ErrFindings] (exit 5); a manifest of a
// higher format is exit 6; a backup that was asked for by ID and does not exist is exit 2. The run row of a verification
// stays in state starting: it has no phases, and the lease is renewed by the progress of the checks.
func (v *Verifier) Verify(ctx context.Context, opts backup.VerifyOptions) (*backup.VerifyReport, error) {
	log := v.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	var (
		h    *backup.Handle
		run  backup.Run
		hctx = ctx
	)
	if v.Runs != nil {
		var err error
		run, err = v.Runs.Begin(ctx, backup.NewRun{
			ID: v.NewRunID(), Operation: backup.OpVerify, BackupID: string(opts.ID), Trigger: backup.TriggerManual,
			Target: v.Target, Pod: v.Pod, QuaderVersion: v.QuaderVersion, Lease: v.Timing.Lease,
		})
		if err != nil {
			log.Warn("the verification is not recorded: the run row could not be written", "err", err)
		} else {
			h, hctx = backup.StartHandle(ctx, v.Runs, run, v.Timing, log)
			defer h.Stop()
		}
	}
	var marks []backup.PoolMark
	rep, err := v.verify(hctx, opts, h, &marks)
	v.mark(ctx, run.ID, marks, log)
	if h != nil {
		h.Stop()
		v.finish(ctx, hctx, run.ID, rep, err, log)
	}
	if err != nil {
		return rep, err
	}
	if n := len(rep.Findings); n > 0 {
		return rep, fmt.Errorf("%w: %d findings", backup.ErrFindings, n)
	}
	return rep, nil
}

func (v *Verifier) finish(ctx, hctx context.Context, id string, rep *backup.VerifyReport, runErr error, log *slog.Logger) {
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	state := backup.StateCompleted
	var errJSON json.RawMessage
	if runErr != nil {
		state = backup.StateFailed
		code := backup.ErrorCode(runErr)
		switch {
		case errors.Is(context.Cause(hctx), backup.ErrSuperseded):
			return
		case ctx.Err() != nil:
			state, code = backup.StateInterrupted, backup.CodeInterrupted
		}
		errJSON, _ = json.Marshal(map[string]string{"code": code, "message": runErr.Error()})
	}
	var result json.RawMessage
	if rep != nil {
		result, _ = json.Marshal(rep)
	}
	if err := v.Runs.Finish(fctx, id, state, result, errJSON); err != nil {
		log.Error("recording the end of the verification failed", "err", err)
	}
}

// mark records the pool objects with findings (R-BAK-032 item 8), also those of a run that ended early: what it found holds.
func (v *Verifier) mark(ctx context.Context, runID string, marks []backup.PoolMark, log *slog.Logger) {
	if v.Marks == nil || len(marks) == 0 {
		return
	}
	mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := v.Marks.MarkPool(mctx, v.Location, runID, marks); err != nil {
		log.Warn("the damaged pool objects are not marked, so the next backup inherits them", "objects", len(marks), "err", err)
		return
	}
	log.Info("damaged pool objects marked: the next backup copies their blobs again", "objects", len(marks))
}

func (v *Verifier) tick(h *backup.Handle) {
	if h != nil {
		h.Tick()
	}
}

func (v *Verifier) verify(ctx context.Context, opts backup.VerifyOptions, h *backup.Handle, marks *[]backup.PoolMark) (*backup.VerifyReport, error) {
	rep := &backup.VerifyReport{Verified: []format.ID{}, Findings: []backup.Finding{}}
	ids, err := v.selectBackups(ctx, opts, h)
	if err != nil {
		return rep, err
	}
	marker, haveMarker, err := v.marker(ctx)
	if err != nil {
		return rep, err
	}
	if !haveMarker {
		rep.Findings = append(rep.Findings, backup.Finding{
			Kind: backup.FindingMissing, Object: v.Layout.Marker(), Detail: "the target marker does not exist",
		})
	}

	var usable []*format.Manifest
	for _, id := range ids {
		m, findings, err := v.checkFiles(ctx, id, marker, haveMarker, opts.Identities, h)
		if err != nil {
			return rep, err
		}
		rep.Findings = append(rep.Findings, findings...)
		rep.Verified = append(rep.Verified, id)
		if m != nil {
			usable = append(usable, m)
		}
	}
	keys := &backupKeys{v: v, ring: opts.KeyRing, ids: opts.Identities, read: map[format.ID]backup.SealedKeys{}, opened: map[format.ID]*backup.OpenedKeys{}}
	defer keys.close()
	pool, err := v.checkPool(ctx, usable, opts, h, keys, marks)
	rep.Findings = append(rep.Findings, pool...)
	rep.NotAuthenticated = keys.unauthenticated.Load()
	return rep, err
}

// backupKeys reads, once per backup, the storage keys a backup holds (its own storage_keys, R-BAK-031), and opens them with the key
// ring of --key-ring when one is given.
type backupKeys struct {
	v               *Verifier
	ring            storagekeys.Sealer
	ids             *format.Identities
	mu              sync.Mutex
	manifests       map[format.ID]*format.Manifest
	read            map[format.ID]backup.SealedKeys
	opened          map[format.ID]*backup.OpenedKeys
	unauthenticated atomic.Int64
}

func (k *backupKeys) rows(ctx context.Context, id format.ID) (backup.SealedKeys, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if r, ok := k.read[id]; ok {
		return r, nil
	}
	r, err := backup.ReadBackupKeys(ctx, k.v.Store, k.v.Layout, k.manifests[id], k.ids)
	if err != nil {
		return nil, err
	}
	k.read[id] = r
	return r, nil
}

func (k *backupKeys) open(ctx context.Context, id format.ID) (*backup.OpenedKeys, error) {
	rows, err := k.rows(ctx, id)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if o, ok := k.opened[id]; ok {
		return o, nil
	}
	o, err := rows.Open(k.ring)
	if err != nil {
		return nil, err
	}
	k.opened[id] = o
	return o, nil
}

func (k *backupKeys) close() {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, o := range k.opened {
		o.Close()
	}
}

func (v *Verifier) selectBackups(ctx context.Context, opts backup.VerifyOptions, h *backup.Handle) ([]format.ID, error) {
	if opts.ID != "" {
		_, err := v.Store.Head(ctx, v.Layout.Manifest(opts.ID))
		if errors.Is(err, target.ErrNotFound) {
			return nil, backup.Failf(backup.ExitUsage, backup.CodeConfig, "backup %s does not exist in the target (no manifest)", opts.ID)
		}
		if err != nil {
			return nil, fmt.Errorf("looking for backup %s: %w", opts.ID, err)
		}
		return []format.ID{opts.ID}, nil
	}
	var tick func()
	if h != nil {
		tick = h.Tick
	}
	dirs, err := listing.DirsTicking(ctx, v.Store, v.Layout, tick)
	if err != nil {
		return nil, err
	}
	var ids []format.ID
	for _, d := range dirs {
		if d.HasManifest {
			ids = append(ids, d.ID)
		}
	}
	if len(ids) == 0 {
		return nil, backup.Failf(backup.ExitUsage, backup.CodeConfig, "the target holds no complete backup")
	}
	if opts.Latest {
		ids = ids[:1]
	}
	return ids, nil
}

func (v *Verifier) marker(ctx context.Context) (format.Marker, bool, error) {
	rc, _, err := v.Store.Get(ctx, v.Layout.Marker())
	if errors.Is(err, target.ErrNotFound) {
		return format.Marker{}, false, nil
	}
	if err != nil {
		return format.Marker{}, false, fmt.Errorf("reading the target marker: %w", err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, 1<<20))
	if err != nil {
		return format.Marker{}, false, fmt.Errorf("reading the target marker: %w", err)
	}
	m, err := format.DecodeMarker(raw)
	return m, err == nil, err
}

// checkFiles verifies the manifest and the files it lists. It returns the manifest when the blob list is intact, so that the
// pool check reads it, and a nil manifest when it is not (its entries are not trusted).
func (v *Verifier) checkFiles(ctx context.Context, id format.ID, marker format.Marker, haveMarker bool, idents *format.Identities, h *backup.Handle) (*format.Manifest, []backup.Finding, error) {
	var out []backup.Finding
	add := func(kind backup.FindingKind, object, detail string) {
		out = append(out, backup.Finding{Kind: kind, BackupID: string(id), Object: object, Detail: detail})
	}
	m, err := listing.ReadManifest(ctx, v.Store, v.Layout, id)
	if err != nil {
		var uf *format.UnknownFormatError
		if errors.As(err, &uf) || ctx.Err() != nil {
			return nil, nil, err
		}
		kind := backup.FindingFileChecksumMismatch
		if errors.Is(err, target.ErrNotFound) {
			kind = backup.FindingMissing
		}
		add(kind, v.Layout.Manifest(id), err.Error())
		return nil, out, nil
	}
	if err := backup.RequireIdentity(m, idents); err != nil {
		return nil, nil, err
	}
	v.tick(h)
	if haveMarker && marker.AdoptedAt == nil && m.InstallationID != marker.InstallationID {
		add(backup.FindingFileChecksumMismatch, v.Layout.Manifest(id),
			fmt.Sprintf("the manifest names installation %s, the target marker names %s", m.InstallationID, marker.InstallationID))
	}
	for _, t := range m.Tables {
		key := v.Layout.Dir(id) + t.File
		sum, size, err := listing.HashObject(ctx, v.Store, key, nil)
		switch {
		case errors.Is(err, target.ErrNotFound):
			add(backup.FindingMissing, key, "")
		case err != nil:
			return nil, nil, fmt.Errorf("reading %s: %w", key, err)
		case size != t.CompressedBytes:
			add(backup.FindingSizeMismatch, key, fmt.Sprintf("%d bytes, the manifest says %d", size, t.CompressedBytes))
		case sum != t.SHA256:
			add(backup.FindingFileChecksumMismatch, key, "")
		}
		v.tick(h)
	}
	listKey := v.Layout.BlobList(id)
	switch err := listing.CheckBlobList(ctx, v.Store, v.Layout, m); {
	case errors.Is(err, target.ErrNotFound):
		add(backup.FindingMissing, listKey, "")
		return nil, out, nil
	case errors.Is(err, listing.ErrBlobList):
		add(backup.FindingFileChecksumMismatch, listKey, "")
		return nil, out, nil
	case err != nil:
		return nil, nil, fmt.Errorf("reading %s: %w", listKey, err)
	}
	v.tick(h)
	return m, out, nil
}

// source is one backup's blob list in the merge of the pool check.
type source struct {
	m    *format.Manifest
	it   format.BlobIterator
	list *listing.BlobList
	head format.BlobEntry
	ok   bool
}

// poolItem is one distinct pool object (a digest and the pool its lines name, R-BAK-032) with the sizes the backups that list it
// expect.
type poolItem struct {
	entry   format.BlobEntry
	backups []format.ID
	sizes   []int64
}

// checkPool merges the blob lists of the given backups in digest order and checks every distinct digest once: HeadObject for
// the object and its size, and with Deep a download that recomputes the SHA-256. A finding is reported for every backup that
// lists the digest, minus the backups that list it as damaged. Every pool object with a finding is added to marks once (R-BAK-032
// item 8).
func (v *Verifier) checkPool(ctx context.Context, manifests []*format.Manifest, opts backup.VerifyOptions, h *backup.Handle, keys *backupKeys,
	marks *[]backup.PoolMark,
) ([]backup.Finding, error) {
	var findings []backup.Finding
	keys.manifests = map[format.ID]*format.Manifest{}
	for _, m := range manifests {
		keys.manifests[m.BackupID] = m
	}
	srcs := make([]*source, 0, len(manifests))
	defer func() {
		for _, s := range srcs {
			s.list.Close()
		}
	}()
	for _, m := range manifests {
		bl, err := listing.OpenBlobList(ctx, v.Store, v.Layout, m)
		if err != nil {
			return findings, fmt.Errorf("reading %s: %w", v.Layout.BlobList(m.BackupID), err)
		}
		srcs = append(srcs, &source{m: m, list: bl, it: bl.Without(m)})
	}
	advance := func(s *source) {
		if !s.ok && s.it == nil {
			return
		}
		e, err := s.it.Next()
		switch {
		case err == nil:
			s.head, s.ok = e, true
		case errors.Is(err, io.EOF):
			s.ok, s.it = false, nil
		default:
			findings = append(findings, backup.Finding{
				Kind: backup.FindingFileChecksumMismatch, BackupID: string(s.m.BackupID), Object: v.Layout.BlobList(s.m.BackupID), Detail: err.Error(),
			})
			s.ok, s.it = false, nil
		}
	}
	for _, s := range srcs {
		advance(s)
	}

	conc := v.Concurrency
	if conc <= 0 {
		conc = DefaultConcurrency
	}
	var (
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	wctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	items := make(chan poolItem, conc)
	lim := newLimiter(opts.BytesPerSecond)
	for range conc {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range items {
				fs, err := v.checkObject(wctx, it, opts.Deep, lim, keys)
				mu.Lock()
				findings = append(findings, fs...)
				if len(fs) > 0 {
					*marks = append(*marks, backup.PoolMark{Digest: it.entry.Digest, Pool: it.entry.PoolOf(), Kind: fs[0].Kind, Detail: fs[0].Detail})
				}
				if err != nil && firstErr == nil {
					firstErr = err
					cancel(err)
				}
				mu.Unlock()
				v.tick(h)
			}
		}()
	}
produce:
	for {
		var lowest *source
		for _, s := range srcs {
			if s.ok && (lowest == nil || s.head.PoolName() < lowest.head.PoolName()) {
				lowest = s
			}
		}
		if lowest == nil {
			break
		}
		it := poolItem{entry: format.BlobEntry{Digest: lowest.head.Digest, Pool: lowest.head.PoolOf()}}
		// advance mutates findings, which the workers append to: hold the lock around it.
		mu.Lock()
		for _, s := range srcs {
			if s.ok && s.head.PoolName() == it.entry.PoolName() {
				it.backups = append(it.backups, s.m.BackupID)
				it.sizes = append(it.sizes, s.head.Size)
				advance(s)
			}
		}
		mu.Unlock()
		select {
		case items <- it:
		case <-wctx.Done():
			break produce
		}
	}
	close(items)
	wg.Wait()
	if firstErr != nil {
		return findings, firstErr
	}
	return findings, ctx.Err()
}

// checkObject checks one pool object for every backup that lists it: the object its lines name (R-BAK-032), of the listed size, or
// for an encrypted connection's copy of S(L) of the listed size (R-BAK-031).
func (v *Verifier) checkObject(ctx context.Context, it poolItem, deep bool, lim *limiter, keys *backupKeys) ([]backup.Finding, error) {
	key := v.Layout.PoolObject(it.entry)
	name := it.entry.PoolName()
	finding := func(i int, kind backup.FindingKind, detail string) backup.Finding {
		return backup.Finding{Kind: kind, BackupID: string(it.backups[i]), Object: name, Detail: detail}
	}
	stored := func(size int64) int64 {
		if !it.entry.Encrypted() {
			return size
		}
		s, err := blobcrypt.StoredSize(size)
		if err != nil {
			return -1
		}
		return s
	}
	var out []backup.Finding
	obj, err := v.Store.Head(ctx, key)
	if errors.Is(err, target.ErrNotFound) {
		for i := range it.backups {
			out = append(out, finding(i, backup.FindingMissing, ""))
		}
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("checking pool object %s: %w", name, err)
	}
	sizeOK := -1
	for i, want := range it.sizes {
		if obj.Size != stored(want) {
			out = append(out, finding(i, backup.FindingSizeMismatch, fmt.Sprintf("%d bytes, the blob list says %d", obj.Size, want)))
			continue
		}
		sizeOK = i
	}
	if !deep || sizeOK < 0 {
		return out, nil
	}
	if it.entry.Encrypted() {
		return v.checkSealed(ctx, it, sizeOK, key, obj, lim, keys, out, finding)
	}
	sum, _, err := listing.HashObject(ctx, v.Store, key, lim.wait)
	switch {
	case errors.Is(err, target.ErrNotFound):
		for i, want := range it.sizes {
			if obj.Size == want {
				out = append(out, finding(i, backup.FindingMissing, "the object vanished during the download"))
			}
		}
	case err != nil:
		return out, fmt.Errorf("downloading pool object %s: %w", name, err)
	case sum != it.entry.Digest.Hex():
		for i, want := range it.sizes {
			if obj.Size == want {
				out = append(out, finding(i, backup.FindingDigestMismatch, "the content hashes to "+sum))
			}
		}
	}
	return out, nil
}

// checkSealed is the deep check of an encrypted connection's copy in the pool (R-BAK-031, Q-BAK-66). Without a key ring: the record
// has the format's four keys in their form, its key is the one the pool name carries and a row of the storage keys of a backup that
// lists it, and the size is S(L) (checked before); the object counts as not authenticated. With --key-ring: the backup's storage keys
// are opened and the object is read as the scrub reads a copy, every segment, the final segment and the digest; a failure is
// digest_mismatch.
func (v *Verifier) checkSealed(ctx context.Context, it poolItem, i int, key string, obj target.Object, lim *limiter, keys *backupKeys,
	out []backup.Finding, finding func(int, backup.FindingKind, string) backup.Finding,
) ([]backup.Finding, error) {
	all := func(kind backup.FindingKind, detail string) []backup.Finding {
		for j, want := range it.sizes {
			if s, err := blobcrypt.StoredSize(want); err == nil && s == obj.Size {
				out = append(out, finding(j, kind, detail))
			}
		}
		return out
	}
	if err := blobcrypt.CheckRecordForm(obj.Metadata); err != nil || obj.Metadata[blobcrypt.MetaKey] != it.entry.Pool {
		return all(backup.FindingDigestMismatch, "the pool object carries no record of the storage key its name carries"), nil
	}
	id := it.backups[i]
	rows, err := keys.rows(ctx, id)
	if err != nil {
		return out, err
	}
	k, held := rows[it.entry.Pool]
	if !held || k.Destroyed() {
		return all(backup.FindingDigestMismatch, "the storage key "+it.entry.Pool+" is no key the backup's database holds"), nil
	}
	if keys.ring == nil {
		keys.unauthenticated.Add(1)
		return out, nil
	}
	opened, err := keys.open(ctx, id)
	if err != nil {
		return out, err
	}
	size := it.sizes[i]
	rc, got, err := v.Store.Get(ctx, key)
	switch {
	case errors.Is(err, target.ErrNotFound):
		return all(backup.FindingMissing, "the object vanished during the download"), nil
	case err != nil:
		return out, fmt.Errorf("downloading pool object %s: %w", it.entry.PoolName(), err)
	}
	defer func() { _ = rc.Close() }()
	stored, _ := blobcrypt.StoredSize(size)
	dk, err := blobcrypt.Open(got.Metadata, opened.Lookup(k.Connection), blobcrypt.Want{
		Known: true, Digest: it.entry.Digest, Size: size, StoredSize: stored, ObjectSize: got.Size,
	})
	if err != nil {
		return all(backup.FindingDigestMismatch, "the record does not open: "+err.Error()), nil
	}
	defer dk.Key.Destroy()
	r, err := blobcrypt.NewReader(&pacedReader{ctx: ctx, r: rc, lim: lim}, dk, true)
	if err == nil {
		_, err = io.Copy(io.Discard, r)
	}
	if _, ok := blobcrypt.ReasonOf(err); ok {
		return all(backup.FindingDigestMismatch, "the object does not authenticate: "+err.Error()), nil
	}
	if err != nil {
		return out, fmt.Errorf("downloading pool object %s: %w", it.entry.PoolName(), err)
	}
	return out, nil
}

// pacedReader throttles a download to --bytes-per-second.
type pacedReader struct {
	ctx context.Context //nolint:containedctx // the reader's calls carry no context of their own
	r   io.Reader
	lim *limiter
}

func (p *pacedReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		if werr := p.lim.wait(p.ctx, n); werr != nil {
			return n, werr
		}
	}
	return n, err
}
