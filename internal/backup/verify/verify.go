// Package verify checks backups of a target without changing them (R-BAK-019): the manifest and its signature (R-BAK-034),
// every file the manifest lists, and the pool objects the blob list names, each once even when several backups share it. It
// records what it found in backup_verification (Q-BAK-85), which the backup's own login cannot write (H-555).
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
	"github.com/guided-traffic/quader/internal/panics"
)

// DefaultConcurrency is the number of pool objects checked at once.
const DefaultConcurrency = 16

// Verifier implements [backup.Verifier].
type Verifier struct {
	Store  target.Store
	Layout format.Layout
	// Trusted are the keys of backup.signing.trusted_keys: with one, a backup none of them signed is a finding, nothing else of it is
	// checked, and it is not the newest and not counted (R-BAK-034). Empty checks every backup as it is.
	Trusted *format.TrustedKeys
	// Record writes the verification's row at its end (Q-BAK-85); nil records nothing. What a failure to record means depends on
	// the trigger: a scheduled verification fails with it, a manual one logs it and ends by its findings.
	Record backup.VerificationStore
	// RunHistory is backup.run_history: after its insert the verification deletes the rows older than it; 0 deletes none.
	RunHistory time.Duration
	// Stall is backup.stall_timeout: a verification without progress for this long ends failed with stalled, exit 75 (R-BAK-013);
	// 0 never stalls.
	Stall time.Duration
	// Target, Pod, JobName and QuaderVersion complete the record; NewID returns a UUIDv7.
	Target, Pod, JobName, QuaderVersion string
	NewID                               func() string
	// Concurrency is the number of pool objects checked at once; the default is [DefaultConcurrency].
	Concurrency int
	// Marks records every pool object with a finding under Location, the target's config.BackupTarget.Location, so that the next
	// create run of the target copies its blob again (R-BAK-032 item 8); nil records none. A failure to record is logged.
	Marks    backup.PoolMarker
	Location string
	Log      *slog.Logger
}

var _ backup.Verifier = (*Verifier)(nil)

func (v *Verifier) manifests() listing.Manifests {
	return listing.Manifests{Store: v.Store, Layout: v.Layout, Trusted: v.Trusted}
}

// Verify implements [backup.Verifier]. A report with findings comes with [backup.ErrFindings] (exit 5), also an empty target; a
// manifest of a higher format is exit 6; a backup that was asked for by ID and does not exist is exit 2; a verification without
// progress for the stall timeout is exit 75. The run is recorded once at its end; a scheduled one that cannot be recorded fails
// (exit 75 for a database that does not answer, exit 2 for a login that may not write the record).
func (v *Verifier) Verify(ctx context.Context, opts backup.VerifyOptions) (*backup.VerifyReport, error) {
	log := v.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	started := time.Now()
	id := ""
	if v.NewID != nil {
		id = v.NewID()
	}
	wctx, w := watchStall(ctx, v.Stall)
	var marks []mark
	rep, err := v.verify(wctx, opts, w.tick, &marks)
	w.stop()
	if err != nil && errors.Is(context.Cause(wctx), backup.ErrStalled) && ctx.Err() == nil {
		err = fmt.Errorf("%w (%s)", backup.ErrStalled, v.Stall)
	}
	if err == nil {
		v.dropSuperseded(ctx, rep, &marks, log)
	}
	v.mark(ctx, id, marks, log)
	if n := len(rep.Findings); err == nil && n > 0 {
		err = fmt.Errorf("%w: %d findings", backup.ErrFindings, n)
	}
	if rerr := v.record(ctx, id, opts, rep, err, time.Since(started), log); rerr != nil {
		if opts.Trigger == backup.TriggerSchedule {
			return rep, rerr
		}
		log.Warn("the verification is not recorded", "err", rerr)
	}
	return rep, err
}

// record writes the verification's row (Q-BAK-85) and deletes the rows beyond the history. The row holds the first
// [backup.MaxStoredFindings] findings and the count of all.
func (v *Verifier) record(ctx context.Context, id string, opts backup.VerifyOptions, rep *backup.VerifyReport, runErr error, took time.Duration, log *slog.Logger) error {
	if v.Record == nil {
		return nil
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	nv := backup.NewVerification{
		ID: id, Trigger: opts.Trigger, Scope: opts.Scope(), Deep: opts.Deep, Target: v.Target, Pod: v.Pod, JobName: v.JobName,
		QuaderVersion: v.QuaderVersion, State: backup.StateCompleted, CompleteBackups: rep.CompleteBackups,
		FindingsCount: int64(len(rep.Findings)), Duration: took,
	}
	if nv.Trigger == "" {
		nv.Trigger = backup.TriggerManual
	}
	if nb := rep.NewestBackup; nb != nil {
		at := nb.SnapshotAt
		nv.NewestBackupID, nv.NewestSnapshotAt = string(nb.ID), &at
	}
	if runErr != nil && !errors.Is(runErr, backup.ErrFindings) {
		nv.State = backup.StateFailed
		code := backup.ErrorCode(runErr)
		if ctx.Err() != nil {
			nv.State, code = backup.StateInterrupted, backup.CodeInterrupted
		}
		nv.Error, _ = json.Marshal(map[string]string{"code": code, "message": runErr.Error()})
	}
	stored := *rep
	if len(stored.Findings) > backup.MaxStoredFindings {
		stored.Findings, stored.FindingsTruncated = stored.Findings[:backup.MaxStoredFindings], true
	}
	nv.Result, _ = json.Marshal(stored)
	if err := v.Record.Record(rctx, nv); err != nil {
		return backup.VerificationNotRecorded(err)
	}
	if v.RunHistory > 0 {
		if _, err := v.Record.PruneVerifications(rctx, v.RunHistory); err != nil {
			log.Warn("the verifications older than backup.run_history were not deleted", "err", err)
		}
	}
	return nil
}

// mark is a pool object with a finding and the backups whose blob lists name it.
type mark struct {
	backup.PoolMark
	backups []format.ID
}

// dropSuperseded heads the manifest of every backup with a finding again before the findings are reported: a backup that retention
// deleted while it was being verified (a create that finished meanwhile, keep_last 1) has no findings, only an entry in
// superseded, and its pool objects are not marked (Q-BAK-85).
func (v *Verifier) dropSuperseded(ctx context.Context, rep *backup.VerifyReport, marks *[]mark, log *slog.Logger) {
	gone := map[format.ID]bool{}
	asked := map[format.ID]bool{}
	for _, f := range rep.Findings {
		id := format.ID(f.BackupID)
		if id == "" || asked[id] {
			continue
		}
		asked[id] = true
		if _, err := v.Store.Head(ctx, v.Layout.Manifest(id)); errors.Is(err, target.ErrNotFound) {
			gone[id] = true
			rep.Superseded = append(rep.Superseded, id)
		} else if err != nil {
			log.Warn("the manifest of a backup with findings could not be read again; its findings stand", "backup", id, "err", err)
		}
	}
	if len(gone) == 0 {
		return
	}
	kept := rep.Findings[:0]
	for _, f := range rep.Findings {
		if !gone[format.ID(f.BackupID)] {
			kept = append(kept, f)
		}
	}
	rep.Findings = kept
	var ms []mark
	for _, m := range *marks {
		for _, id := range m.backups {
			if !gone[id] {
				ms = append(ms, m)
				break
			}
		}
	}
	*marks = ms
}

// mark records the pool objects with findings (R-BAK-032 item 8), also those of a run that ended early: what it found holds.
func (v *Verifier) mark(ctx context.Context, runID string, marks []mark, log *slog.Logger) {
	if v.Marks == nil || len(marks) == 0 {
		return
	}
	pm := make([]backup.PoolMark, len(marks))
	for i, m := range marks {
		pm[i] = m.PoolMark
	}
	mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := v.Marks.MarkPool(mctx, v.Location, runID, pm); err != nil {
		log.Warn("the damaged pool objects are not marked, so the next backup inherits them", "objects", len(marks), "err", err)
		return
	}
	log.Info("damaged pool objects marked: the next backup copies their blobs again", "objects", len(marks))
}

// stallWatch cancels a verification that reported no progress for the stall timeout (R-BAK-013): a verification has no run row
// and no heartbeat, so the rule of the run handle is kept in process.
type stallWatch struct {
	last atomic.Int64
	done chan struct{}
	wg   sync.WaitGroup
}

func watchStall(ctx context.Context, stall time.Duration) (context.Context, *stallWatch) {
	w := &stallWatch{done: make(chan struct{})}
	w.tick()
	if stall <= 0 {
		return ctx, w
	}
	wctx, cancel := context.WithCancelCause(ctx)
	every := max(stall/10, time.Millisecond)
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-w.done:
				cancel(nil)
				return
			case <-wctx.Done():
				return
			case now := <-t.C:
				if now.Sub(time.Unix(0, w.last.Load())) >= stall {
					cancel(backup.ErrStalled)
					return
				}
			}
		}
	}()
	return wctx, w
}

// tick records progress: a listing page, a checked file, a checked pool object.
func (w *stallWatch) tick() { w.last.Store(time.Now().UnixNano()) }

func (w *stallWatch) stop() {
	select {
	case <-w.done:
	default:
		close(w.done)
	}
	w.wg.Wait()
}

func (v *Verifier) verify(ctx context.Context, opts backup.VerifyOptions, tick func(), marks *[]mark) (*backup.VerifyReport, error) {
	rep := &backup.VerifyReport{Verified: []format.ID{}, Findings: []backup.Finding{}, Superseded: []format.ID{}}
	ids, newest, err := v.selectBackups(ctx, opts, rep, tick)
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

	var usable []listing.CheckedList
	var newestManifest *format.Manifest
	for _, id := range ids {
		c, findings, err := v.checkFiles(ctx, id, marker, haveMarker, opts.Identities, tick)
		if err != nil {
			return rep, err
		}
		rep.Findings = append(rep.Findings, findings...)
		rep.Verified = append(rep.Verified, id)
		if c == nil {
			continue
		}
		usable = append(usable, *c)
		if id == newest {
			newestManifest = c.Manifest
		}
	}
	v.setNewest(ctx, rep, newest, newestManifest)
	keys := &backupKeys{v: v, ring: opts.KeyRing, ids: opts.Identities, read: map[format.ID]backup.SealedKeys{}, opened: map[format.ID]*backup.OpenedKeys{}}
	defer keys.close()
	pool, err := v.checkPool(ctx, usable, opts, tick, keys, marks)
	rep.Findings = append(rep.Findings, pool...)
	rep.NotAuthenticated = keys.unauthenticated.Load()
	return rep, err
}

// setNewest records the newest complete backup of the target's listing and its snapshot time: from its manifest when the run checked
// it, otherwise from one more read of it. A manifest that cannot be read leaves the snapshot unknown; its finding, where the run
// checked it, says why.
func (v *Verifier) setNewest(ctx context.Context, rep *backup.VerifyReport, newest format.ID, m *format.Manifest) {
	if newest == "" {
		return
	}
	if m == nil {
		b, err := v.manifests().Read(ctx, newest)
		if err != nil || !b.Complete() {
			return
		}
		m = b.Manifest
	}
	rep.NewestBackup = &backup.VerifiedBackup{ID: newest, SnapshotAt: m.SnapshotAt}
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

// selectBackups lists the target once: the backups to verify, the newest complete backup and the number of complete ones (Q-BAK-85).
// The selection of --latest and --all comes from the listing, never from the run table (H-555). A target without a complete backup
// is a finding, the worst answer a verification can give: it reaches QuaderBackupVerifyFindings.
//
// With a trusted key, a backup none of the keys signed is not complete (R-BAK-034). --all verifies it like the rest, which is its
// finding; --latest verifies the newest complete backup and every refused one that is newer, which would pass for the newest.
func (v *Verifier) selectBackups(ctx context.Context, opts backup.VerifyOptions, rep *backup.VerifyReport, tick func()) ([]format.ID, format.ID, error) {
	dirs, err := listing.DirsTicking(ctx, v.Store, v.Layout, tick)
	if err != nil {
		return nil, "", err
	}
	var ids, latest []format.ID // newest first
	var newest format.ID
	for _, d := range dirs {
		if !d.HasManifest {
			continue
		}
		complete, err := v.counts(ctx, d.ID)
		if errors.Is(err, target.ErrNotFound) {
			continue // retention deleted it since the listing
		}
		if err != nil {
			return nil, "", err
		}
		tick()
		ids = append(ids, d.ID)
		if newest == "" {
			latest = append(latest, d.ID)
		}
		if complete {
			rep.CompleteBackups++
			if newest == "" {
				newest = d.ID
			}
		}
	}
	if opts.ID != "" {
		_, err := v.Store.Head(ctx, v.Layout.Manifest(opts.ID))
		if errors.Is(err, target.ErrNotFound) {
			return nil, newest, backup.Failf(backup.ExitUsage, backup.CodeConfig, "backup %s does not exist in the target (no manifest)", opts.ID)
		}
		if err != nil {
			return nil, newest, fmt.Errorf("looking for backup %s: %w", opts.ID, err)
		}
		return []format.ID{opts.ID}, newest, nil
	}
	if rep.CompleteBackups == 0 {
		rep.Findings = append(rep.Findings, backup.Finding{
			Kind: backup.FindingMissing, Object: v.Layout.BackupsPrefix(), Detail: "the target holds no complete backup",
		})
	}
	if opts.Latest {
		ids = latest
	}
	return ids, newest, nil
}

// counts reports whether a directory with a manifest is a complete backup. Without a trusted key every one is, and nothing is read. A
// signed manifest that does not decode is a complete backup too, whose finding its own check says.
func (v *Verifier) counts(ctx context.Context, id format.ID) (bool, error) {
	if v.Trusted.Empty() {
		return true, nil
	}
	b, err := v.manifests().Read(ctx, id)
	if err != nil && !b.Authenticity.Verified() {
		return false, err
	}
	return b.Refused == nil, nil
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
	raw, err := io.ReadAll(io.LimitReader(rc, format.MaxMarker+1))
	if err != nil {
		return format.Marker{}, false, fmt.Errorf("reading the target marker: %w", err)
	}
	m, err := format.DecodeMarker(raw)
	return m, err == nil, err
}

// checkFiles verifies the manifest and the files it lists. It returns the blob list when it is intact, so that the pool check reads it,
// and nil when it is not (its entries are not trusted). A backup refused by its signature is one finding: what its manifest says is
// not looked at (R-BAK-034).
func (v *Verifier) checkFiles(ctx context.Context, id format.ID, marker format.Marker, haveMarker bool, idents *format.Identities, tick func()) (*listing.CheckedList, []backup.Finding, error) {
	var out []backup.Finding
	add := func(kind backup.FindingKind, object, detail string) {
		out = append(out, backup.Finding{Kind: kind, BackupID: string(id), Object: object, Detail: detail})
	}
	b, err := v.manifests().Read(ctx, id)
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
	if refused := b.Refused; refused != nil {
		add(backup.FindingNotAuthenticated, v.Layout.Manifest(id), refused.Error())
		return nil, out, nil
	}
	m := b.Manifest
	// Nothing of this check reads plaintext: the manifest's sums are over the stored bytes, so a backup encrypted client-side is
	// verified without its key. An identity that was given must open it, so a wrong one is still exit 6 (R-BAK-027).
	if idents != nil {
		if err := backup.RequireIdentity(m, idents); err != nil {
			return nil, nil, err
		}
	}
	tick()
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
		tick()
	}
	listKey := v.Layout.BlobList(id)
	list, err := listing.CheckBlobList(ctx, v.Store, v.Layout, m)
	switch {
	case errors.Is(err, target.ErrNotFound):
		add(backup.FindingMissing, listKey, "")
		return nil, out, nil
	case errors.Is(err, listing.ErrBlobList):
		add(backup.FindingFileChecksumMismatch, listKey, "")
		return nil, out, nil
	case err != nil:
		return nil, nil, fmt.Errorf("reading %s: %w", listKey, err)
	}
	tick()
	return &list, out, nil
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
func (v *Verifier) checkPool(ctx context.Context, lists []listing.CheckedList, opts backup.VerifyOptions, tick func(), keys *backupKeys,
	marks *[]mark,
) ([]backup.Finding, error) {
	var findings []backup.Finding
	keys.manifests = map[format.ID]*format.Manifest{}
	for _, c := range lists {
		keys.manifests[c.Manifest.BackupID] = c.Manifest
	}
	srcs := make([]*source, 0, len(lists))
	defer func() {
		for _, s := range srcs {
			s.list.Close()
		}
	}()
	for _, c := range lists {
		m := c.Manifest
		bl, err := listing.OpenBlobList(ctx, v.Store, v.Layout, c)
		if errors.Is(err, listing.ErrBlobList) {
			findings = append(findings, backup.Finding{
				Kind: backup.FindingFileChecksumMismatch, BackupID: string(m.BackupID), Object: v.Layout.BlobList(m.BackupID), Detail: err.Error(),
			})
			continue
		}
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
		panics.Go(v.Log, "the check of a pool object", func() {
			for it := range items {
				fs, err := v.checkObject(wctx, it, opts.Deep, lim, keys)
				mu.Lock()
				findings = append(findings, fs...)
				if len(fs) > 0 {
					*marks = append(*marks, mark{
						PoolMark: backup.PoolMark{Digest: it.entry.Digest, Pool: it.entry.PoolOf(), Kind: fs[0].Kind, Detail: fs[0].Detail},
						backups:  it.backups,
					})
				}
				if err != nil && firstErr == nil {
					firstErr = err
					cancel(err)
				}
				mu.Unlock()
				tick()
			}
		}, func(err error) {
			// a check that panicked is no finding: the verification fails, for it did not see every object
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
					cancel(err)
				}
				mu.Unlock()
			}
			wg.Done()
		})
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
	if !keys.ids.Opens(keys.manifests[id]) {
		// The backup's storage_keys is encrypted client-side and no identity was given: the record's form and the size are all a
		// keyless verification checks of the copy (Q-BAK-85).
		keys.unauthenticated.Add(1)
		return out, nil
	}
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
