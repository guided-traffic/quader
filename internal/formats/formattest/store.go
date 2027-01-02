package formattest

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
)

type itemRec struct {
	ref     formats.ItemRef
	data    []byte
	digests formats.Digests
	media   string
	at      time.Time
	version formats.VersionID
	removed bool
	// op is the trash operation a removal with the reason "trash" put the item in, the cascade's files with their lead's (storage.md
	// Q-STOR-748): a restore brings the whole operation back. 0 for a live item and for a removal of any other reason.
	op int64
}

type pkgRec struct {
	id      formats.PackageID
	name    string
	display string
	attrs   json.RawMessage
	rev     formats.RevSeq
}

type verRec struct {
	id      formats.VersionID
	pkg     formats.PackageID
	version string
	display string
	lead    int64
	attrs   json.RawMessage
	at      time.Time
	by      string
	trashed bool
	deleted bool
	// pre is the stored pre-release flag, as the host writes it: the view adapter's answer or the flag of the version's data
	// (formats.NewVersion.Prerelease, Q-ARCH-1507).
	pre bool
	// unlisted is NewVersion.Unlisted.
	unlisted bool
	// upstream marks an upstream's version, as the host marks a copied one (formats.VersionRow.Upstream): MarkUpstream.
	upstream bool
}

// row is the version as the package store returns it.
func (v *verRec) row() formats.VersionRow {
	return formats.VersionRow{
		ID: v.id, Version: v.version, DisplayVersion: v.display, LeadItem: v.lead, Attributes: v.attrs, CreatedAt: v.at, CreatedBy: v.by, Upstream: v.upstream,
	}
}

// MarkUpstream marks every live version as an upstream's, as if a copy out of a remote repository had brought it.
func (h *Host) MarkUpstream() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, v := range h.vers {
		v.upstream = !v.trashed && !v.deleted
	}
}

// memTx is the transaction of the in-memory Host: opaque to the format (it is a
// formats.Tx), with the hooks of meta.Tx and an undo log that a rollback plays
// backwards.
type memTx struct {
	before     []stagedHook
	after      []func()
	onRollback []func()
	values     map[any]any
	undo       []func()
	bumped     map[formats.PackageID]bool
	notes      []Notification
	noted      map[Notification]bool
	locked     bool // a package's row is locked
}

var _ formats.Tx = (*memTx)(nil)

func newTx() *memTx {
	return &memTx{values: map[any]any{}, bumped: map[formats.PackageID]bool{}, noted: map[Notification]bool{}}
}

// stagedHook is a pre-commit hook with its stage; ran says it ran.
type stagedHook struct {
	stage meta.Stage
	fn    func(context.Context, formats.Tx) error
	ran   bool
}

// runBefore runs the pre-commit hooks as meta.TxState does: stage by stage, within a stage in registration order, a hook a hook
// registers included.
func (t *memTx) runBefore(ctx context.Context) error {
	for {
		next := -1
		for i, h := range t.before {
			if !h.ran && (next < 0 || h.stage < t.before[next].stage) {
				next = i
			}
		}
		if next < 0 {
			return nil
		}
		t.before[next].ran = true
		if err := t.before[next].fn(inTx(ctx), t); err != nil {
			return err
		}
	}
}

// note attaches a notification once per transaction, as the production writer does
// for one (area, payload).
func (t *memTx) note(n Notification) {
	if t.noted[n] {
		return
	}
	t.noted[n] = true
	t.notes = append(t.notes, n)
}

func (t *memTx) Before(fn func(context.Context, formats.Tx) error) { t.BeforeAt(meta.StageWork, fn) }

func (t *memTx) BeforeAt(stage meta.Stage, fn func(context.Context, formats.Tx) error) {
	t.before = append(t.before, stagedHook{stage: stage, fn: fn})
}

func (t *memTx) After(fn func())      { t.after = append(t.after, fn) }
func (t *memTx) OnRollback(fn func()) { t.onRollback = append(t.onRollback, fn) }
func (t *memTx) Value(key any) any    { return t.values[key] }
func (t *memTx) SetValue(key, v any)  { t.values[key] = v }

// Write implements formats.Host: fn runs against the Host's rows under an undo
// log. A failure of fn or of a Before hook plays the log backwards, so the rows,
// the notifications of the attempt vanish; a commit publishes the notifications
// and runs the After hooks.
//
// Transactions run one at a time, in the order they begin. PostgreSQL lets two transactions
// run side by side and makes the conflicting ones wait: the package row lock (EnsureLocked), the
// unique path of an item and the unique version of a package. A rolled-back transaction there
// never shows a row, and a transaction never sees the rows of one that has not ended. The undo
// log here writes straight into the shared maps, so two overlapping transactions would see each
// other's uncommitted rows and a rollback would take away rows another transaction had built on;
// running them one after the other is one of the outcomes the database allows and is the one
// this Host models. The reads outside a transaction (Stat, Versions) are not blocked by it, and they are dirty: the rows of a
// transaction that is still open are visible to them, and vanish again if it rolls back, which PostgreSQL's read committed
// isolation never shows. Applying a transaction's writes at commit would close that, but the transaction reads its own writes through
// every writer and item method, so it would need a second layer of overlay maps; the gap is accepted and a test that depends on a
// reader seeing only committed rows must not rely on this Host.
//
// A write of a request needs an allowed write decision of it, as in production (Q-ARCH-1580); one of no request (nil) stands for a
// fill, a job or a copy.
func (h *Host) Write(ctx context.Context, rq *formats.Request, fn func(tx formats.Tx, w formats.PackageWriter) error) error {
	if err := mayWrite(rq); err != nil {
		return err
	}
	return h.transact(ctx, rq, fn)
}

// WriteCopy is the transaction of a copy into the Host's repository (R-STOR-019), its writer bound to rq as the copy's caller: the platform
// decided the copy before it began (files.Service), so rq carries no write decision of a format.
func (h *Host) WriteCopy(ctx context.Context, rq *formats.Request, fn func(tx formats.Tx, w formats.PackageWriter) error) error {
	return h.transact(ctx, rq, fn)
}

// Savepoint runs fn, the work of one unit of a copy or a restore, in a savepoint of a transaction of the Host (storage.md Q-STOR-742): when
// fn fails, its rows, hooks and notifications are taken back as meta.TxState.Discard takes them back, and the transaction goes on.
func (h *Host) Savepoint(tx formats.Tx, fn func() error) error {
	t := tx.(*memTx)
	mark, values, bumped, noted := *t, maps.Clone(t.values), maps.Clone(t.bumped), maps.Clone(t.noted)
	var rewinds []func()
	for _, v := range t.values {
		if r, ok := v.(meta.Rewindable); ok {
			rewinds = append(rewinds, r.Checkpoint())
		}
	}
	err := fn()
	if err == nil {
		return nil
	}
	h.mu.Lock()
	for _, undo := range slices.Backward(t.undo[len(mark.undo):]) {
		undo()
	}
	h.mu.Unlock()
	for _, restore := range rewinds {
		restore()
	}
	undone := t.onRollback[len(mark.onRollback):]
	*t = mark
	t.values, t.bumped, t.noted = values, bumped, noted
	for _, f := range undone {
		f()
	}
	return err
}

// transact is Write for the changes of the Host itself, which decides nothing for a request: a commit after its own check, and what the
// platform does to stored items (Remove, Restore, Purge).
func (h *Host) transact(ctx context.Context, rq *formats.Request, fn func(tx formats.Tx, w formats.PackageWriter) error) error {
	h.runInterleaved()
	h.txMu.Lock()
	defer h.txMu.Unlock()
	return h.write(ctx, rq, fn)
}

// OnNextWrite registers fn to run once, before the next transaction begins and while no transaction is
// running: another client's request that completes between the checks a handler makes outside its
// transaction and the transaction itself. It cannot run inside a transaction, where a second
// transaction on the same rows would wait for the first (see [Host.Write]).
func (h *Host) OnNextWrite(fn func()) {
	h.mu.Lock()
	h.interleaved = append(h.interleaved, fn)
	h.mu.Unlock()
}

func (h *Host) runInterleaved() {
	h.mu.Lock()
	fns := h.interleaved
	h.interleaved = nil
	h.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (h *Host) write(ctx context.Context, rq *formats.Request, fn func(tx formats.Tx, w formats.PackageWriter) error) error {
	tx := newTx()
	w := &writer{h: h, tx: tx, rq: rq, prefix: h.f.Descriptor().PropertyPrefix}
	err := fn(tx, w)
	if err == nil {
		err = tx.runBefore(ctx)
	}
	if err != nil {
		h.mu.Lock()
		for i := len(tx.undo) - 1; i >= 0; i-- {
			tx.undo[i]()
		}
		h.mu.Unlock()
		for _, fn := range tx.onRollback {
			fn()
		}
		return err
	}
	h.mu.Lock()
	h.notified = append(h.notified, tx.notes...)
	h.mu.Unlock()
	for _, fn := range tx.after {
		fn()
	}
	return nil
}

// Seed runs fn in a transaction bound to no request, the way a fill or a job
// writes: it prepares the rows a case starts from. Claim answers an internal
// error on such a writer.
func (h *Host) Seed(ctx context.Context, fn func(w formats.PackageWriter) error) error {
	return h.Write(ctx, nil, func(_ formats.Tx, w formats.PackageWriter) error { return fn(w) })
}

// writer is the PackageWriter of one memTx. It follows internal/packages: a
// package gets one revision raise per transaction, however many calls touch it.
type writer struct {
	h      *Host
	tx     *memTx
	rq     *formats.Request
	prefix string
	// own are the packages a publish's Claim passed for: a version an item is linked to afterwards is no upstream's any more.
	own map[string]bool
}

var _ formats.PackageWriter = (*writer)(nil)

func (w *writer) ref(p *pkgRec) formats.PackageRef {
	return formats.PackageRef{ID: p.id, Repo: w.h.ref, Name: p.name, RevSeq: p.rev}
}

// touch raises the revision of a package once per transaction. The caller holds
// the Host's lock.
func (w *writer) touch(p *pkgRec) {
	if w.tx.bumped[p.id] {
		return
	}
	old := p.rev
	p.rev++
	w.tx.bumped[p.id] = true
	w.tx.undo = append(w.tx.undo, func() { p.rev = old; delete(w.tx.bumped, p.id) })
	w.signal(p)
}

// signal attaches the early-eviction signal of a package the transaction raised: the
// writer does it, once per package, so a format never repeats it (Q-ARCH-259).
func (w *writer) signal(p *pkgRec) {
	w.tx.note(Notification{Area: catalog.MetadataChangedArea, Payload: catalog.PackageChanged(w.h.ref.ID, p.name)})
}

func (w *writer) EnsureLocked(_ context.Context, repo formats.RepoRef, name, displayName string) (formats.PackageRef, bool, error) {
	if repo.ID != w.h.ref.ID {
		return formats.PackageRef{}, false, errs.E(errs.Internal, errs.CodeInternal, "formattest: the repository is not the host's")
	}
	if displayName == "" {
		displayName = name
	}
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	w.tx.locked = true
	if p, ok := w.h.pkgs[name]; ok {
		return w.ref(p), false, nil
	}
	p := &pkgRec{id: formats.PackageID(w.h.id()), name: name, display: displayName, rev: 1}
	w.h.pkgs[name] = p
	w.h.pkgByID[p.id] = p
	w.tx.bumped[p.id] = true // a created package starts at 1, which is this transaction's raise
	w.signal(p)
	w.tx.undo = append(w.tx.undo, func() { delete(w.h.pkgs, name); delete(w.h.pkgByID, p.id); delete(w.tx.bumped, p.id) })
	return w.ref(p), true, nil
}

func (w *writer) LockPackageOf(_ context.Context, v formats.VersionID) (formats.PackageRef, bool, error) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	rec, ok := w.h.vers[v]
	if !ok || rec.deleted {
		return formats.PackageRef{}, false, nil
	}
	p, ok := w.h.pkgByID[rec.pkg]
	if !ok {
		return formats.PackageRef{}, false, nil
	}
	return w.ref(p), true, nil
}

func (w *writer) SetDisplayName(_ context.Context, repo formats.RepoRef, name, displayName string) (bool, error) {
	if repo.ID != w.h.ref.ID {
		return false, errs.E(errs.Internal, errs.CodeInternal, "formattest: the repository is not the host's")
	}
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	p, ok := w.h.pkgs[name]
	if !ok || displayName == "" || p.display == displayName {
		return false, nil
	}
	old := p.display
	p.display = displayName
	w.tx.undo = append(w.tx.undo, func() { p.display = old })
	w.touch(p)
	return true, nil
}

func (w *writer) live(p *pkgRec) []formats.VersionRow {
	var out []formats.VersionRow
	for _, v := range w.h.vers {
		if v.pkg == p.id && !v.trashed && !v.deleted {
			out = append(out, v.row())
		}
	}
	slices.SortFunc(out, func(a, b formats.VersionRow) int { return int(a.ID - b.ID) })
	return out
}

func (w *writer) Versions(_ context.Context, pkg formats.PackageRef) ([]formats.VersionRow, error) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	p, ok := w.h.pkgByID[pkg.ID]
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The package does not exist.")
	}
	return w.live(p), nil
}

func (w *writer) InsertVersion(_ context.Context, pkg formats.PackageRef, v formats.NewVersion) (formats.VersionID, error) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	p, ok := w.h.pkgByID[pkg.ID]
	if !ok {
		return 0, errs.E(errs.NotFound, errs.CodeNotFound, "The package does not exist.")
	}
	for _, e := range w.live(p) {
		if e.Version == v.Version {
			return 0, errs.E(errs.Conflict, errs.CodeAlreadyExists, "The version already exists.")
		}
	}
	if v.DisplayVersion == "" {
		v.DisplayVersion = v.Version
	}
	rec := &verRec{id: formats.VersionID(w.h.id()), pkg: p.id, version: v.Version, display: v.DisplayVersion, attrs: v.Attributes, by: v.CreatedBy, at: w.h.opts.Now()}
	rec.pre, rec.unlisted = v.Prerelease, v.Unlisted
	if a := w.h.f.View(); a != nil && a.Prerelease(v.Version) {
		rec.pre = true
	}
	w.h.vers[rec.id] = rec
	w.tx.undo = append(w.tx.undo, func() { delete(w.h.vers, rec.id) })
	if v.LeadItem != nil {
		rec.lead = v.LeadItem.ID
		w.link(v.LeadItem.ID, rec.id)
	}
	w.touch(p)
	return rec.id, nil
}

// link attaches an item to a version, logging the undo. The caller holds the lock.
func (w *writer) link(item int64, ver formats.VersionID) {
	if it, ok := w.h.byID[item]; ok {
		old := it.version
		it.version = ver
		w.tx.undo = append(w.tx.undo, func() { it.version = old })
	}
}

// filesOf are the paths of the live and of the trashed items of a version, sorted. The caller holds the lock.
func (h *Host) filesOf(v formats.VersionID) (live, trashed []string) {
	for _, it := range h.byID {
		switch {
		case it.version != v:
		case !it.removed:
			live = append(live, it.ref.Path)
		case it.op != 0:
			trashed = append(trashed, it.ref.Path)
		}
	}
	slices.Sort(live)
	slices.Sort(trashed)
	return live, trashed
}

// LiveVersionFiles are the paths of the live items of a version row, sorted, for a format's twin whose statement reads them by the row and
// not by the version's name: the same version stored again has a row of its own.
func (h *Host) LiveVersionFiles(v formats.VersionID) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	live, _ := h.filesOf(v)
	return live
}

// HoldsVersion reports whether a version row exists, live or in the trash, for a format's twin whose rows hang on it.
func (h *Host) HoldsVersion(v formats.VersionID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.vers[v]
	return ok && !rec.deleted
}

// ItemState reports whether an item is live and whether it lies in the trash, for a format's twin whose statement joins the item: neither
// for one that was removed for good.
func (h *Host) ItemState(id int64) (live, trashed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.byID[id]
	return ok && !rec.removed, ok && rec.removed && rec.op != 0
}

// held is [formats.ItemsEvent.Held] of a removal of the trash operation op, 0 for none: the paths another item holds, live or in the trash.
func (h *Host) held(op int64) func(context.Context, ...string) (map[string]bool, error) {
	return func(_ context.Context, paths ...string) (map[string]bool, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		out := map[string]bool{}
		for _, it := range h.byID {
			if (!it.removed || it.op != 0 && it.op != op) && slices.Contains(paths, it.ref.Path) {
				out[it.ref.Path] = true
			}
		}
		return out, nil
	}
}

// inTrash is [formats.ItemsEvent.InTrash] of a removal of the trash operation op, 0 for none.
func (h *Host) inTrash(op int64) func(context.Context, formats.VersionID) (bool, error) {
	return func(_ context.Context, v formats.VersionID) (bool, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, it := range h.byID {
			if it.version == v && it.removed && it.op != 0 && it.op != op {
				return true, nil
			}
		}
		return false, nil
	}
}

// unlink takes the link to a deleted version off its items, as the item row's foreign key does (ON DELETE SET NULL): an item of the
// version in the trash comes back without one. The caller holds the lock.
func (w *writer) unlink(v formats.VersionID) {
	for _, it := range w.h.byID {
		if it.version == v {
			it.version = 0
			w.tx.undo = append(w.tx.undo, func() { it.version = v })
		}
	}
}

func (w *writer) TrashOrDeleteVersion(_ context.Context, v formats.VersionID, purge bool) error {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	rec, ok := w.h.vers[v]
	if !ok || rec.deleted {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	oldT, oldD := rec.trashed, rec.deleted
	if purge {
		rec.deleted = true
		w.unlink(v)
	} else {
		rec.trashed = true
	}
	w.tx.undo = append(w.tx.undo, func() { rec.trashed, rec.deleted = oldT, oldD })
	w.touch(w.h.pkgByID[rec.pkg])
	return nil
}

func (w *writer) KeepVersion(_ context.Context, v formats.VersionID) (bool, error) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	rec, ok := w.h.vers[v]
	if !ok || rec.deleted {
		return false, nil
	}
	live, _ := w.h.filesOf(v)
	if len(live) == 0 {
		return false, nil
	}
	// A lead that was removed for good is none: the foreign key clears it in the database.
	if lead, ok := w.h.byID[rec.lead]; ok && (!lead.removed || lead.op != 0) {
		return true, nil
	}
	old := rec.lead
	rec.lead = w.h.items[live[0]].ref.ID
	w.tx.undo = append(w.tx.undo, func() { rec.lead = old })
	w.touch(w.h.pkgByID[rec.pkg])
	return true, nil
}

func (w *writer) SetPackageAttributes(_ context.Context, pkg formats.PackageRef, attrs json.RawMessage) error {
	if err := checkAttrs(attrs); err != nil {
		return err
	}
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	p, ok := w.h.pkgByID[pkg.ID]
	if !ok {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The package does not exist.")
	}
	old := p.attrs
	p.attrs = attrs
	w.tx.undo = append(w.tx.undo, func() { p.attrs = old })
	w.touch(p)
	return nil
}

func (w *writer) SetVersionAttributes(_ context.Context, v formats.VersionID, attrs json.RawMessage) error {
	if err := checkAttrs(attrs); err != nil {
		return err
	}
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	rec, ok := w.h.vers[v]
	if !ok || rec.trashed || rec.deleted {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	old := rec.attrs
	rec.attrs = attrs
	w.tx.undo = append(w.tx.undo, func() { rec.attrs = old })
	w.touch(w.h.pkgByID[rec.pkg])
	return nil
}

func checkAttrs(raw json.RawMessage) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	if raw[0] != '{' || !json.Valid(raw) {
		return errs.E(errs.Internal, errs.CodeInternal, "formattest: attributes are a JSON object")
	}
	return nil
}

func (w *writer) LinkItem(_ context.Context, it formats.ItemRef, v formats.VersionID, lead bool) error {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	rec, ok := w.h.vers[v]
	if !ok || rec.trashed || rec.deleted {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The item or the version does not exist in the repository.")
	}
	if _, ok := w.h.byID[it.ID]; !ok {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The item or the version does not exist in the repository.")
	}
	w.link(it.ID, v)
	if rec.upstream && w.own[w.h.pkgByID[rec.pkg].name] {
		rec.upstream = false
		w.tx.undo = append(w.tx.undo, func() { rec.upstream = true })
	}
	if lead {
		old := rec.lead
		rec.lead = it.ID
		w.tx.undo = append(w.tx.undo, func() { rec.lead = old })
	}
	w.touch(w.h.pkgByID[rec.pkg])
	return nil
}

func (w *writer) SetProperties(_ context.Context, it formats.ItemRef, props map[string]string) error {
	if w.prefix == "" {
		return errs.E(errs.Internal, errs.CodeInternal, "formattest: this writer has no property namespace")
	}
	for k := range props {
		if !strings.HasPrefix(k, w.prefix) {
			return errs.E(errs.Internal, errs.CodeInternal, "formattest: the property "+k+" is outside the namespace "+w.prefix)
		}
	}
	if err := marksUndeclared(w.h.f.Descriptor(), props); err != nil {
		return err
	}
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	old, had := w.h.props[it.ID]
	if len(props) > 0 {
		w.h.props[it.ID] = maps0(props)
	} else {
		delete(w.h.props, it.ID)
	}
	w.tx.undo = append(w.tx.undo, func() {
		if had {
			w.h.props[it.ID] = old
		} else {
			delete(w.h.props, it.ID)
		}
	})
	if rec, ok := w.h.byID[it.ID]; ok && rec.version != 0 {
		if v, ok := w.h.vers[rec.version]; ok {
			w.touch(w.h.pkgByID[v.pkg])
		}
	}
	return nil
}

func maps0(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (w *writer) BumpRevision(_ context.Context, pkg formats.PackageRef) (formats.RevSeq, time.Time, error) {
	w.h.mu.Lock()
	defer w.h.mu.Unlock()
	p, ok := w.h.pkgByID[pkg.ID]
	if !ok {
		return 0, time.Time{}, errs.E(errs.NotFound, errs.CodeNotFound, "The package does not exist.")
	}
	w.touch(p)
	return p.rev, w.h.opts.Now(), nil
}

func (w *writer) Claim(_ context.Context, t formats.Target, ow formats.OwnershipWrite) error {
	if w.rq == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "A writer bound to no request decides no ownership.")
	}
	w.h.mu.Lock()
	w.h.claims = append(w.h.claims, ClaimCall{Target: t, Write: ow})
	w.h.mu.Unlock()
	if w.h.opts.Claim != nil {
		if err := w.h.opts.Claim(t, ow); err != nil {
			return err
		}
	}
	if ow.Publish {
		if w.own == nil {
			w.own = map[string]bool{}
		}
		w.own[t.Package] = true
	}
	return nil
}

func (w *writer) AutoClaim(_ context.Context, name string) (formats.AutoClaimResult, error) {
	if w.rq == nil {
		return formats.AutoClaimResult{}, errs.E(errs.Internal, errs.CodeInternal, "A writer bound to no request makes no auto claim.")
	}
	if w.h.opts.AutoClaim != nil {
		return w.h.opts.AutoClaim(name)
	}
	return formats.AutoClaimResult{Reason: "disabled"}, nil
}

// DeleteItems removes the files at the paths, a folder's subtree included, and runs
// OnItemsRemoved in this transaction with a writer bound to no request, as the
// production Host does for the hook of an item store.
func (w *writer) DeleteItems(ctx context.Context, repo formats.RepoRef, paths ...string) error {
	if w.rq == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "A writer bound to no request removes no items.")
	}
	if repo.ID != w.h.ref.ID {
		return errs.E(errs.Internal, errs.CodeInternal, "formattest: the repository is not the host's")
	}
	if err := w.h.lockRemovalIn(ctx, w.tx, w, paths); err != nil {
		return err
	}
	w.h.mu.Lock()
	var files []string
	for _, rec := range w.h.sortedItems() {
		if !rec.removed && coveredBy(rec.ref.Path, paths) {
			files = append(files, rec.ref.Path)
		}
	}
	w.h.removals = append(w.h.removals, removal{paths: files, reason: "delete", request: true})
	w.h.mu.Unlock()
	return w.removeCovered(ctx, paths, "delete", w.rq.Subject.ID, true, 0)
}

// removeCovered marks the live files the paths cover as removed and runs OnItemsRemoved for them in this transaction, with a Cascade that
// does the same for the paths the hook names, as the production host does through the item store. For a request's removal (guarded) the
// paths of a cascade are decided for `delete` first, as the production host's guard does, and the first refusal refuses the whole removal.
// A trash puts every file it removes, a cascade's included, into the trash operation op.
func (w *writer) removeCovered(ctx context.Context, paths []string, reason, actor string, guarded bool, op int64) error {
	ev := formats.ItemsEvent{Repo: w.h.ref, Reason: reason, Actor: actor, Data: w.h.opts.Data, Held: w.h.held(op), InTrash: w.h.inTrash(op)}
	w.h.mu.Lock()
	for _, rec := range w.h.sortedItems() {
		if rec.removed || !coveredBy(rec.ref.Path, paths) {
			continue
		}
		rec.removed, rec.op = true, op
		w.tx.undo = append(w.tx.undo, func() { rec.removed, rec.op = false, 0 })
		ev.Items = append(ev.Items, formats.RemovedItem{Item: rec.ref, Version: rec.version, SHA256: rec.digests.SHA256})
	}
	w.h.mu.Unlock()
	if len(ev.Items) == 0 {
		return nil
	}
	ev.Packages = &writer{h: w.h, tx: w.tx, prefix: w.prefix}
	ev.Cascade = func(ctx context.Context, cascaded ...string) error {
		if guarded {
			for i, ok := range w.h.allowedPaths(w.h.repo.Name, formats.ActionDelete, cascaded) {
				if !ok {
					return errs.E(errs.Forbidden, errs.CodeForbidden, "The removal would also take "+cascaded[i]+", which the caller may not delete.")
				}
			}
		}
		return w.removeCovered(ctx, cascaded, reason, actor, guarded, op)
	}
	w.h.noteHook("OnItemsRemoved")
	return w.h.f.OnItemsRemoved(inTx(ctx), w.tx, ev)
}

// coveredBy reports whether the path is one of the paths or below one of them.
func coveredBy(p string, paths []string) bool {
	for _, q := range paths {
		if p == q || strings.HasPrefix(p, q+"/") {
			return true
		}
	}
	return false
}

// sortedItems lists the item records by path. The caller holds the Host's lock.
func (h *Host) sortedItems() []*itemRec {
	out := make([]*itemRec, 0, len(h.items))
	for _, rec := range h.items {
		out = append(out, rec)
	}
	slices.SortFunc(out, func(a, b *itemRec) int { return strings.Compare(a.ref.Path, b.ref.Path) })
	return out
}

// Notify accepts the areas the format declared in its descriptor, as the production
// writer does, and attaches a notification once per (area, payload).
func (w *writer) Notify(area string, payload any) error {
	if area == "" {
		return errs.E(errs.Internal, errs.CodeInternal, "formattest: a notification has an area")
	}
	if !slices.Contains(w.h.f.Descriptor().NotifyAreas, area) {
		return errs.E(errs.Internal, errs.CodeInternal, "The format did not declare the notification area "+area+".")
	}
	w.tx.note(Notification{Area: area, Payload: payload})
	return nil
}

// packageStore reads the committed rows.
type packageStore struct{ h *Host }

func (s packageStore) Package(ctx context.Context, repo formats.RepoRef, name string) (formats.PackageRow, bool, error) {
	s.h.countPackageRead()
	if err := formats.RepositoryAllowed(ctx, repo); err != nil {
		return formats.PackageRow{}, false, err
	}
	s.h.mu.Lock()
	p, ok := s.h.pkgs[name]
	var row formats.PackageRow
	if ok {
		row = formats.PackageRow{
			Ref:         formats.PackageRef{ID: p.id, Repo: s.h.ref, Name: p.name, RevSeq: p.rev},
			DisplayName: p.display, Attributes: p.attrs,
		}
	}
	s.h.mu.Unlock()
	if !ok {
		// A local repository that holds no such package holds none for any subject (R-BAS-013), as the production Host notes.
		if repo.Class == formats.Local {
			s.h.noteMissing("package " + name)
		}
		return formats.PackageRow{}, false, nil
	}
	return row, true, nil
}

func (s packageStore) Versions(ctx context.Context, repo formats.RepoRef, name string) ([]formats.VersionRow, formats.RevSeq, error) {
	s.h.countPackageRead()
	if err := formats.RepositoryAllowed(ctx, repo); err != nil {
		return nil, 0, err
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	p, ok := s.h.pkgs[name]
	if !ok {
		return nil, 0, nil
	}
	w := &writer{h: s.h}
	return w.live(p), p.rev, nil
}

func (s packageStore) RevSeqs(ctx context.Context, repos []formats.RepoRef, name string) (map[int64]formats.RevSeq, error) {
	s.h.countPackageRead()
	for _, r := range repos {
		if err := formats.RepositoryAllowed(ctx, r); err != nil {
			return nil, err
		}
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	out := make(map[int64]formats.RevSeq, len(repos))
	for _, r := range repos {
		out[r.ID] = 0
		if r.ID == s.h.ref.ID {
			if p, ok := s.h.pkgs[name]; ok {
				out[r.ID] = p.rev
			}
		}
	}
	return out, nil
}

// countPackageRead records a read of the package store.
func (h *Host) countPackageRead() {
	h.mu.Lock()
	h.packageReads++
	h.mu.Unlock()
}

// PackageReads returns how often the format read the package store (Package, Versions, RevSeqs): what a format's test counts where a
// read must cost a constant number of statements.
func (h *Host) PackageReads() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.packageReads
}

// RevSeq returns packages.rev_seq of a package of the addressed repository, 0 when
// the package does not exist.
func (h *Host) RevSeq(name string) formats.RevSeq {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, ok := h.pkgs[name]; ok {
		return p.rev
	}
	return 0
}

// liveVersions returns the versions of the package that are neither trashed nor deleted, sorted.
func (h *Host) liveVersions(name string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, ok := h.pkgs[name]
	if !ok {
		return nil
	}
	var out []string
	for _, v := range h.vers {
		if v.pkg == p.id && !v.trashed && !v.deleted {
			out = append(out, v.version)
		}
	}
	slices.Sort(out)
	return out
}

// Trashed reports whether the item at p is in the trash can (removed with the reason "trash") and no live item holds the path: what a
// format's data port reads of the item store's trashed rows.
func (h *Host) Trashed(p string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rec, ok := h.items[p]; ok && !rec.removed {
		return false
	}
	for _, rec := range h.byID { // a path deleted twice has a trashed item of each deletion
		if rec.ref.Path == p && rec.removed && rec.op != 0 {
			return true
		}
	}
	return false
}

// PutItem stores an item without running any hook: the state a case starts from.
func (h *Host) PutItem(p, mediaType string, data []byte) formats.ItemRef {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.putLocked(p, mediaType, data, nil).ref
}

// ReplaceByCopy gives the live item at p other bytes in place and ends its version link, as a copy that overwrites a file leaves it to the
// format's copier (formats.ItemsCopier, storage.md Q-STOR-741). It runs no hook.
func (h *Host) ReplaceByCopy(p, mediaType string, data []byte) formats.ItemRef {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec := h.items[p]
	rec.data, rec.digests, rec.media = append([]byte(nil), data...), digests(data), mediaType
	rec.version = 0
	return rec.ref
}

// putLocked stores or replaces the item at p. undo, when not nil, receives the
// function that restores the previous state.
func (h *Host) putLocked(p, mediaType string, data []byte, undo *[]func()) *itemRec {
	old := h.items[p]
	rec := &itemRec{
		ref:  formats.ItemRef{ID: h.id(), Repo: h.ref, Path: p},
		data: append([]byte(nil), data...), digests: digests(data), media: mediaType, at: h.opts.Now(),
	}
	h.items[p], h.byID[rec.ref.ID] = rec, rec
	if undo != nil {
		*undo = append(*undo, func() {
			delete(h.byID, rec.ref.ID)
			if old != nil {
				h.items[p] = old
			} else {
				delete(h.items, p)
			}
		})
	}
	return rec
}

type itemStore struct{ h *Host }

func (s itemStore) Stat(ctx context.Context, repo formats.RepoRef, p formats.Path) (formats.Item, bool, error) {
	if err := formats.RepositoryAllowed(ctx, repo); err != nil {
		return formats.Item{}, false, err
	}
	s.h.mu.Lock()
	rec, ok := s.h.items[p.Path]
	found := ok && !rec.removed
	var it formats.Item
	if found {
		it = s.h.itemOf(rec)
	}
	s.h.mu.Unlock()
	if !found {
		// A local repository that holds no item at the path holds none for any subject (R-BAS-013), as the production Host notes.
		if repo.Class == formats.Local {
			s.h.noteMissing("path " + p.Path)
		}
		return formats.Item{}, false, nil
	}
	return it, true, nil
}

func (h *Host) itemOf(rec *itemRec) formats.Item {
	return formats.Item{
		Ref: rec.ref, Size: int64(len(rec.data)), Digests: rec.digests, MediaType: rec.media, Modified: rec.at,
		Version: rec.version, Handle: rec,
	}
}

// Check is the option of the same name; without it every item passes.
func (s itemStore) Check(ctx context.Context, rq *formats.Request, it formats.Item) error {
	if c := s.h.opts.Check; c != nil {
		if err := c(ctx, rq, it); err != nil {
			s.h.noteUnknown() // a refusal is never a negative entry (R-BAS-013)
			return err
		}
	}
	return nil
}

func (s itemStore) Serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, it formats.Item, mode formats.ServeMode) error {
	rec, ok := it.Handle.(*itemRec)
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "The item was not read by this host.")
	}
	if err := s.h.mayHandOut(ctx, it.Ref.Repo.Name, it.Ref.Path); err != nil {
		return err
	}
	if err := s.h.f.ServeCheck(ctx, s.h, it.Ref.Repo, it.Ref, mode); err != nil {
		s.h.noteUnknown() // a serve-time refusal is never a negative entry (R-BAS-013)
		return err
	}
	etag := `"` + hex.EncodeToString(rec.digests.SHA256) + `"`
	// If-None-Match that names the content address answers 304 without the body, before the admission, as the production Host's
	// conditionals do (edge.ServeItem, R-STOR-012): a Bastion revalidates what it keeps with it (kit check 19, R-BAS-058).
	if rq != nil && (rq.Method == http.MethodGet || rq.Method == http.MethodHead) && etagListed(rq.Header.Get("If-None-Match"), etag) {
		s.h.mu.Lock()
		s.h.served = true
		s.h.servedPaths = append(s.h.servedPaths, it.Ref.Path)
		s.h.mu.Unlock()
		hd := w.Header()
		if rec.media != "" && hd.Get("Content-Type") == "" {
			hd.Set("Content-Type", rec.media)
		}
		hd.Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	// The admission of a download, before the status line and before any byte, as the production Host's (R-LIM-021).
	if a := s.h.opts.Admit; a != nil && rq != nil && rq.Method == http.MethodGet && formats.ReadsContent(rq.Route, it.Ref.Path, s.h.f.Classify) {
		if err := a(ctx, rq); err != nil {
			return err
		}
	}
	s.h.mu.Lock()
	s.h.served = true
	s.h.servedPaths = append(s.h.servedPaths, it.Ref.Path)
	s.h.mu.Unlock()
	s.h.noteRead(rec.data)
	hd := w.Header()
	if rec.media != "" && hd.Get("Content-Type") == "" {
		hd.Set("Content-Type", rec.media)
	}
	hd.Set("Content-Length", strconv.Itoa(len(rec.data)))
	hd.Set("ETag", etag)
	w.WriteHeader(http.StatusOK)
	if rq != nil && rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(rec.data)
	return err
}

// etagListed reports whether an If-None-Match value names etag, with the weak comparison of RFC 9110 section 13.1.2: "*", or a
// listed tag equal to etag once a W/ prefix is ignored.
func etagListed(header, etag string) bool {
	for tag := range strings.SplitSeq(header, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == strings.TrimPrefix(etag, "W/") {
			return true
		}
	}
	return false
}

// RecordDownload records the download, but not of a caller refused artifacts on a route that is no Download, as the production host counts
// one only for a caller who may download (R-STOR-015).
func (s itemStore) RecordDownload(_ context.Context, rq *formats.Request, it formats.Item) {
	if s.h.opts.RefuseArtifacts && rq != nil && rq.Route != nil && rq.Route.Kind != formats.Download {
		return
	}
	s.h.mu.Lock()
	defer s.h.mu.Unlock()
	s.h.recorded = append(s.h.recorded, it.Ref.Path)
}

func (s itemStore) Open(ctx context.Context, it formats.Item) (io.ReadCloser, error) {
	rec, ok := it.Handle.(*itemRec)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The item was not read by this host.")
	}
	if err := s.h.mayHandOut(ctx, it.Ref.Repo.Name, it.Ref.Path); err != nil {
		return nil, err
	}
	s.h.noteRead(rec.data)
	return io.NopCloser(bytes.NewReader(rec.data)), nil
}

func (s itemStore) OpenRange(ctx context.Context, it formats.Item, offset, length int64) (io.ReadCloser, error) {
	rec, ok := it.Handle.(*itemRec)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The item was not read by this host.")
	}
	if err := s.h.mayHandOut(ctx, it.Ref.Repo.Name, it.Ref.Path); err != nil {
		return nil, err
	}
	if offset < 0 || length <= 0 || offset+length > int64(len(rec.data)) {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "A range outside the item's content.")
	}
	return io.NopCloser(bytes.NewReader(rec.data[offset : offset+length])), nil
}

// memSpool is a spooled body held in memory.
type memSpool struct {
	data []byte
	d    formats.Digests
	// expect are the digests the upload announced, which Spool held the body to (CommitEvent.Verified).
	expect formats.Digests
}

var _ formats.Spooled = (*memSpool)(nil)

func (s *memSpool) Digests() formats.Digests { return s.d }
func (s *memSpool) Size() int64              { return int64(len(s.data)) }
func (s *memSpool) Open() (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.data)), nil
}
func (s *memSpool) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s.data), nil }

// Spool wraps bytes as the spool of an upload, with their digests: what
// Ingest().Spool returns, for a test that calls Inspect directly.
func Spool(data []byte) formats.Spooled { return &memSpool{data: data, d: digests(data)} }

type ingestor struct{ h *Host }

// tooLarge is the 413 of a body past the upload limit, as the production spool answers it.
func tooLarge() error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, "The upload is larger than the limit.")
}

func (i ingestor) Spool(_ context.Context, rq *formats.Request, body io.Reader, o formats.IngestOptions) (formats.Spooled, error) {
	limit := o.MaxSize
	if m := i.h.opts.MaxUpload; m > 0 && (limit <= 0 || m < limit) {
		limit = m
	}
	r := body
	if limit > 0 {
		r = io.LimitReader(body, limit+1)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if limit > 0 && int64(len(data)) > limit {
		return nil, tooLarge()
	}
	i.h.mu.Lock()
	i.h.spooled += int64(len(data))
	i.h.mu.Unlock()
	sp := &memSpool{data: data, d: digests(data), expect: o.Expect}
	for _, c := range []struct{ want, got []byte }{
		{o.Expect.SHA256, sp.d.SHA256}, {o.Expect.SHA512, sp.d.SHA512}, {o.Expect.SHA1, sp.d.SHA1}, {o.Expect.MD5, sp.d.MD5},
	} {
		if c.want != nil && !bytes.Equal(c.want, c.got) {
			return nil, errs.E(errs.Conflict, errs.CodeConflict, "The body does not match the digest the request announced.")
		}
	}
	_ = rq
	return sp, nil
}

// Bound holds the body to HostOptions.MaxUpload, as the production host holds it to the repository's and the system's limit.
func (i ingestor) Bound(_ context.Context, _ *formats.Request, body io.Reader, length int64) (io.Reader, error) {
	limit := i.h.opts.MaxUpload
	if limit <= 0 {
		return body, nil
	}
	if length > limit {
		return nil, tooLarge()
	}
	return &boundedBody{r: body, left: limit}, nil
}

// boundedBody fails the read that takes its body past the limit.
type boundedBody struct {
	r    io.Reader
	left int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.r.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return 0, tooLarge()
	}
	return n, err
}

// Commit stores the spooled body at the path and runs OnCommit in the same
// transaction (items.Store.Commit with Origin Upload): the item and every row the
// hook writes commit together or not at all. The same content at the same path is
// an identical commit that runs no hook.
func (i ingestor) Commit(ctx context.Context, rq *formats.Request, sp formats.Spooled, c formats.Commit) (formats.Committed, error) {
	s, ok := sp.(*memSpool)
	if !ok {
		return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "The body was not spooled by this host.")
	}
	h := i.h
	if err := checkPaths(c); err != nil {
		return formats.Committed{}, err
	}
	if err := h.mayCommit(rq, c); err != nil {
		return formats.Committed{}, err
	}
	var out formats.Committed
	err := h.transact(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		mt := tx.(*memTx)
		h.mu.Lock()
		old := h.items[c.Path.Path]
		if old != nil && !old.removed {
			if bytes.Equal(old.digests.SHA256, s.d.SHA256) {
				h.mu.Unlock()
				out = formats.Committed{Item: old.ref, Identical: true}
				return nil
			}
			if c.CreateOnly || (!c.MayOverwrite && (c.MayReplace == nil || !bytes.Equal(old.digests.SHA256, c.MayReplace))) {
				h.mu.Unlock()
				return errs.E(errs.Forbidden, errs.CodeForbidden, "The action overwrite is not permitted on "+c.Path.Path+".")
			}
		}
		rec := h.putLocked(c.Path.Path, c.MediaType, s.data, &mt.undo)
		h.mu.Unlock()
		// The checksum files sent before the file are checked in its commit (storage.md R-STOR-010).
		if err := h.takePending(c.Path.Path, rec.digests); err != nil {
			return err
		}
		replaced := old != nil && !old.removed
		var prior []byte
		if replaced {
			prior = old.digests.SHA256
		}
		out = formats.Committed{Item: rec.ref, Created: !replaced, Overwritten: replaced}
		h.noteHook("OnCommit")
		// The commit's actor is the request's principal, as items.Store.Commit records it (R-ARCH-009).
		actor := ""
		if rq != nil {
			actor = rq.Subject.ID
		}
		if err := h.f.OnCommit(inTx(ctx), tx, formats.CommitEvent{
			Origin: formats.OriginUpload, Repo: h.ref, Item: rec.ref, Path: c.Path, Size: int64(len(s.data)), Digests: rec.digests,
			Verified: s.expect, Inspection: c.Inspection, Payload: c.Payload, Replaced: replaced, ReplacedSHA256: prior, Actor: actor, Packages: w, Data: h.opts.Data,
		}); err != nil {
			return err
		}
		// The companions commit in the transaction of the lead, after it, each with its own
		// hook (R-ARCH-009): everything one client request writes is one unit.
		for _, comp := range c.Companions {
			cs, ok := comp.Spooled.(*memSpool)
			if !ok {
				return errs.E(errs.Internal, errs.CodeInternal, "The body was not spooled by this host.")
			}
			h.mu.Lock()
			if old := h.items[comp.Path.Path]; old != nil && !old.removed && bytes.Equal(old.digests.SHA256, cs.d.SHA256) {
				h.mu.Unlock()
				out.Companions = append(out.Companions, old.ref) // an identical companion runs no hook either
				continue
			}
			crec := h.putLocked(comp.Path.Path, comp.MediaType, cs.data, &mt.undo)
			h.mu.Unlock()
			out.Companions = append(out.Companions, crec.ref)
			if err := h.f.OnCommit(inTx(ctx), tx, formats.CommitEvent{
				Origin: formats.OriginUpload, Repo: h.ref, Item: crec.ref, Lead: rec.ref, Path: comp.Path, Size: int64(len(cs.data)),
				Digests: crec.digests, Verified: cs.expect, Payload: comp.Payload, Actor: actor, Packages: w, Data: h.opts.Data,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (i ingestor) Close(formats.Spooled) {}

// Stored is the spool of a live file of the Host's repository that its Items().Stat read: the in-memory Host holds the bytes and
// spools them again, which a commit stores under the same content address as the production host's link of the blob.
func (i ingestor) Stored(ctx context.Context, _ *formats.Request, it formats.Item) (formats.Spooled, error) {
	rec, ok := it.Handle.(*itemRec)
	h := i.h
	if err := h.mayHandOut(ctx, it.Ref.Repo.Name, it.Ref.Path); err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !ok || it.Folder || it.Ref.Repo.ID != h.ref.ID || rec.removed {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
	}
	return Spool(append([]byte(nil), rec.data...)), nil
}

// Linked are the sources the format asked Ingest().Link for, in the order of the calls.
func (h *Host) Linked() []formats.SourceRef {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.linked)
}

// Link commits an item with the content of the item named by from (the Host's own repository only), which the Host must hold live and the caller (HostOptions.Allow) may
// read; anything else is errs.NotFound, as the production host answers (ADR-161). The commit is Commit's, hooks included.
func (i ingestor) Link(ctx context.Context, rq *formats.Request, from formats.SourceRef, c formats.Commit) (formats.Committed, error) {
	h := i.h
	h.mu.Lock()
	h.linked = append(h.linked, from)
	h.mu.Unlock()
	if from.Repo != h.ref.Name { // the in-memory Host holds one repository
		return formats.Committed{}, errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
	}
	h.mu.Lock()
	rec := h.items[from.Path]
	var data []byte
	if rec != nil && !rec.removed {
		data = append([]byte(nil), rec.data...)
	}
	h.mu.Unlock()
	if rec == nil || rec.removed {
		return formats.Committed{}, errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
	}
	if h.opts.Allow != nil {
		if err := h.opts.Allow(formats.Target{Path: from.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return formats.Committed{}, errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
		}
	}
	if len(c.Companions) > 0 {
		return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "A linked commit takes no companions.")
	}
	return i.Commit(ctx, rq, Spool(data), c)
}

// Remove removes the items at the paths and runs OnItemsRemoved in the same
// transaction; reason is "delete", "trash", "move" or "purge".
func (h *Host) Remove(ctx context.Context, rq *formats.Request, reason string, paths ...string) error {
	return h.transact(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		if err := h.lockRemovalIn(ctx, tx, w, paths); err != nil {
			return err
		}
		mt := tx.(*memTx)
		wr := &writer{h: h, tx: mt, prefix: h.f.Descriptor().PropertyPrefix}
		// Only the listed files go (a path is a file here, as the items API removes them), and the writer of the event is the transaction's.
		// The actor is the request's subject, and none for a removal without a request, as the item store names a system actor.
		ev := formats.ItemsEvent{Repo: h.ref, Reason: reason, Packages: w, Data: h.opts.Data}
		if rq != nil {
			ev.Actor = rq.Subject.ID
		}
		h.mu.Lock()
		var op int64
		if reason == "trash" {
			h.nextID++
			op = h.nextID
		}
		var files []string
		for _, p := range paths {
			rec, ok := h.items[p]
			if !ok || rec.removed {
				continue
			}
			rec.removed, rec.op = true, op
			mt.undo = append(mt.undo, func() { rec.removed, rec.op = false, 0 })
			ev.Items = append(ev.Items, formats.RemovedItem{Item: rec.ref, Version: rec.version, SHA256: rec.digests.SHA256})
			files = append(files, p)
		}
		h.removals = append(h.removals, removal{paths: files, reason: reason, request: rq != nil})
		h.mu.Unlock()
		ev.Held, ev.InTrash = h.held(op), h.inTrash(op)
		ev.Cascade = func(ctx context.Context, cascaded ...string) error {
			return wr.removeCovered(ctx, cascaded, reason, "", false, op)
		}
		h.noteHook("OnItemsRemoved")
		return h.f.OnItemsRemoved(inTx(ctx), tx, ev)
	})
}

// Restore restores removed items and runs the format's optional OnItemsRestored
// (formats.ItemsRestorer) in the same transaction. A path that went to the trash
// brings back its whole trash operation, the files its removal's cascade took
// included, as the platform's restore does (storage.md R-STOR-023, Q-STOR-748).
func (h *Host) Restore(ctx context.Context, rq *formats.Request, paths ...string) error {
	return h.restore(ctx, rq, func() []*itemRec { return h.restorable(paths) })
}

// restore is a restore of the items pick names under the Host's lock. A path a live item holds, or a version published again, is refused, as
// the platform skips it (storage.md R-STOR-023).
func (h *Host) restore(ctx context.Context, rq *formats.Request, pick func() []*itemRec) error {
	return h.transact(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		mt := tx.(*memTx)
		ev := formats.ItemsEvent{Repo: h.ref, Reason: "restore", Packages: w, Data: h.opts.Data}
		h.mu.Lock()
		for _, rec := range pick() {
			at := h.items[rec.ref.Path]
			if at != nil && !at.removed {
				h.mu.Unlock()
				return errs.E(errs.Conflict, errs.CodeConflict, "formattest: a live item holds "+rec.ref.Path)
			}
			if !h.untrashVersion(mt, rec.version) {
				h.mu.Unlock()
				return errs.E(errs.Conflict, errs.CodeConflict, "formattest: the version of "+rec.ref.Path+" was published again")
			}
			op := rec.op
			rec.removed, rec.op, h.items[rec.ref.Path] = false, 0, rec
			mt.undo = append(mt.undo, func() { rec.removed, rec.op, h.items[rec.ref.Path] = true, op, at })
			ev.Items = append(ev.Items, formats.RemovedItem{Item: rec.ref, Version: rec.version, SHA256: rec.digests.SHA256})
		}
		h.mu.Unlock()
		r := formats.CapabilitiesOf(h.f).ItemsRestorer
		if r == nil {
			return nil // the format keeps no state for a restored item
		}
		h.noteHook("OnItemsRestored")
		return r.OnItemsRestored(inTx(ctx), tx, ev)
	})
}

// untrashVersion re-links the version row the trash took with an item, and answers false when a live row holds its version already
// (storage.md R-STOR-023, Q-STOR-748). The caller holds the lock.
func (h *Host) untrashVersion(tx *memTx, id formats.VersionID) bool {
	v, ok := h.vers[id]
	if !ok || !v.trashed || v.deleted {
		return true
	}
	for _, o := range h.vers {
		if o.pkg == v.pkg && o.version == v.version && !o.trashed && !o.deleted {
			return false
		}
	}
	v.trashed = false
	tx.undo = append(tx.undo, func() { v.trashed = true })
	return true
}

// Purge removes for good what the trash took at the paths: the whole trash operation each path's trashed item belongs to, in one event
// with the reason "purge", as the platform's purge of an expired entry does (storage.md R-STOR-022). A path that holds a live item again
// keeps it: only the trashed items are purged. The event's Cascade takes nothing more, since what the trash's cascade took is in the
// operation: a purge never reaches a live item (Q-STOR-760).
func (h *Host) Purge(ctx context.Context, rq *formats.Request, paths ...string) error {
	h.mu.Lock()
	ops := map[int64]bool{}
	for _, rec := range h.byID {
		if rec.removed && rec.op != 0 && slices.Contains(paths, rec.ref.Path) {
			ops[rec.op] = true
		}
	}
	h.mu.Unlock()
	return h.purge(ctx, rq, ops)
}

// purge is the purge of whole trash operations, in one event.
func (h *Host) purge(ctx context.Context, rq *formats.Request, ops map[int64]bool) error {
	return h.transact(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		mt := tx.(*memTx)
		ev := formats.ItemsEvent{Repo: h.ref, Reason: "purge", Packages: w, Data: h.opts.Data, Held: h.held(0), InTrash: h.inTrash(0)}
		ev.Cascade = func(context.Context, ...string) error { return nil }
		h.mu.Lock()
		for _, rec := range h.trashed(ops) {
			op := rec.op
			rec.op = 0
			mt.undo = append(mt.undo, func() { rec.op = op })
			ev.Items = append(ev.Items, formats.RemovedItem{Item: rec.ref, Version: rec.version, SHA256: rec.digests.SHA256})
		}
		h.mu.Unlock()
		if len(ev.Items) == 0 {
			return nil
		}
		h.noteHook("OnItemsRemoved")
		if err := h.f.OnItemsRemoved(inTx(ctx), tx, ev); err != nil {
			return err
		}
		h.dropEmptied(mt, ev.Items)
		return nil
	})
}

// dropEmptied deletes the trashed versions of purged items that no item belongs to any more, as the item store does after the hook
// (storage.md Q-STOR-858).
func (h *Host) dropEmptied(tx *memTx, purged []formats.RemovedItem) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, it := range purged {
		v, ok := h.vers[it.Version]
		if !ok || !v.trashed || v.deleted {
			continue
		}
		if live, trashed := h.filesOf(v.id); len(live)+len(trashed) == 0 {
			v.deleted = true
			tx.undo = append(tx.undo, func() { v.deleted = false })
		}
	}
}

// trashed returns the items of the trash operations, by path. The caller holds the Host's lock.
func (h *Host) trashed(ops map[int64]bool) []*itemRec {
	var recs []*itemRec
	for _, rec := range h.byID {
		if rec.removed && rec.op != 0 && ops[rec.op] {
			recs = append(recs, rec)
		}
	}
	slices.SortFunc(recs, func(a, b *itemRec) int { return strings.Compare(a.ref.Path, b.ref.Path) })
	return recs
}

// restorable returns the removed items a restore of the paths brings back, by path: each removed path, and every item of the trash
// operation a path's item went to. The caller holds the Host's lock.
func (h *Host) restorable(paths []string) []*itemRec {
	ops := map[int64]bool{}
	named := map[string]bool{}
	for _, p := range paths {
		if rec, ok := h.items[p]; ok && rec.removed {
			named[p] = true
			if rec.op != 0 {
				ops[rec.op] = true
			}
		}
	}
	var out []*itemRec
	for _, rec := range h.sortedItems() {
		if rec.removed && (named[rec.ref.Path] || ops[rec.op]) {
			out = append(out, rec)
		}
	}
	return out
}

// MemRemote is an in-memory formats.RemoteFetcher over fixed documents and
// artifacts. A Host it is given to records what a handler reads through it.
type MemRemote struct {
	// Docs are the stored metadata documents by canonical path; Artifacts the
	// artifacts by canonical path.
	Docs      map[string][]byte
	Artifacts map[string][]byte
	// Exchanges answers Exchange; nil answers it with [formats.ErrOffline].
	Exchanges func(ctx context.Context, rq *formats.Request, x formats.Exchange) (*http.Response, error)
	// Queries answers Query; nil answers it with [formats.ErrOffline].
	Queries func(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error)
	// Probes are the probes the format told the fake of (Probed), in order (R-REPO-065); ProbedOn the repositories of their
	// requests, the addressed one or the member a request was derived for (Q-REPO-367).
	Probes   []formats.Probe
	ProbedOn []formats.RepoRef
	// NegativeMisses answers a document Docs does not hold as the remote engine answers an upstream's 404 of a document, fetched or
	// remembered: a document without content whose status is Negative. Without it the miss is errs.UpstreamMissing, the engine's 404 of
	// a file. Check 30 asks both.
	NegativeMisses bool
	// Refused are the errors a document's path answers in place of its document, as the engine answers a failure of the upstream with
	// nothing stored; Stale the paths of Docs whose documents are answered as stale copies, Moved of those the ones asked at another
	// address than the repository has now.
	Refused      map[string]error
	Stale, Moved map[string]bool
	// MayNotFill makes MayAsk answer false, as for a caller who may read the remote and not fill its cache (R-AUTHZ-008, R-EP-019) or a
	// request that wants a stored answer only.
	MayNotFill bool
	// Mismatches are the integrity mismatches of stored artifacts the format told the fake of (IntegrityMismatch), in order.
	Mismatches []MemMismatch
	// Refusals are the downloads the format refused itself and told the fake of (DownloadRefused), in order.
	Refusals []MemRefusal

	note  func([]byte)
	asked []string
	mu    sync.Mutex
}

// ask records an upstream request the fake answers (a document, a file, an exchange or a query), for check 23: a refused request asks
// none (R-CUR-004).
func (m *MemRemote) ask(what string) {
	m.mu.Lock()
	m.asked = append(m.asked, what)
	m.mu.Unlock()
}

// Asked returns a copy of the upstream requests the fake answered so far, as "metadata <path>", "artifact <path>", "own <path>" (a
// file the format fetched for itself), "exchange <method> <path>" or "query <path>".
func (m *MemRemote) Asked() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.asked...)
}

// Probed records the probe (R-REPO-065): the fake starts no background download.
func (m *MemRemote) Probed(_ context.Context, rq *formats.Request, p formats.Probe) {
	m.mu.Lock()
	m.Probes = append(m.Probes, p)
	m.ProbedOn = append(m.ProbedOn, rq.RepoRef())
	m.mu.Unlock()
}

// ProbedOnSeen returns a copy of the repositories of the probes recorded so far.
func (m *MemRemote) ProbedOnSeen() []formats.RepoRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]formats.RepoRef(nil), m.ProbedOn...)
}

// ProbesSeen returns a copy of the probes recorded so far.
func (m *MemRemote) ProbesSeen() []formats.Probe {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]formats.Probe(nil), m.Probes...)
}

// MemMismatch is one integrity mismatch of a stored artifact a format told a [MemRemote] of: the artifact's path and the SHA-256 of
// its stored bytes.
type MemMismatch struct {
	Path   string
	SHA256 []byte
}

// IntegrityMismatch records the mismatch: the fake writes no security event.
func (m *MemRemote) IntegrityMismatch(_ context.Context, _ *formats.Request, p formats.Path, sha256 []byte) {
	m.mu.Lock()
	m.Mismatches = append(m.Mismatches, MemMismatch{Path: p.Path, SHA256: append([]byte(nil), sha256...)})
	m.mu.Unlock()
}

// MemRefusal is one download a format refused itself and told a [MemRemote] of: the path the client asked for and the refusal.
type MemRefusal struct {
	Path string
	Err  error
}

// DownloadRefused records the refusal: the fake keeps no list of downloads.
func (m *MemRemote) DownloadRefused(_ context.Context, _ *formats.Request, p formats.Path, err error) {
	m.mu.Lock()
	m.Refusals = append(m.Refusals, MemRefusal{Path: p.Path, Err: err})
	m.mu.Unlock()
}

// RefusalsSeen returns a copy of the refusals recorded so far.
func (m *MemRemote) RefusalsSeen() []MemRefusal {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MemRefusal(nil), m.Refusals...)
}

// MismatchesSeen returns a copy of the integrity mismatches recorded so far.
func (m *MemRemote) MismatchesSeen() []MemMismatch {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MemMismatch(nil), m.Mismatches...)
}

// MayAsk allows every request but a cache view, and none with MayNotFill: otherwise the fake's caller may fill it.
func (m *MemRemote) MayAsk(_ context.Context, rq *formats.Request, _ formats.Path) bool {
	return !rq.CacheView && !m.MayNotFill
}

var _ formats.RemoteFetcher = (*MemRemote)(nil)

func (m *MemRemote) read(b []byte) {
	if m.note != nil {
		m.note(b)
	}
}

func (m *MemRemote) doc(p formats.Path) (*formats.RemoteDocument, error) {
	if err := m.Refused[p.Path]; err != nil {
		return nil, err
	}
	b, ok := m.Docs[p.Path]
	switch {
	case !ok && m.NegativeMisses:
		return &formats.RemoteDocument{AskedAt: time.Now(), Status: formats.CacheStatus{Hit: true, Negative: true, Detail: "negative", Header: "quader; hit; detail=negative"}}, nil
	case !ok:
		return nil, errs.UpstreamMissing()
	}
	d := digests(b)
	var dig [32]byte
	copy(dig[:], d.SHA256)
	return &formats.RemoteDocument{
		Digest: dig, Size: int64(len(b)), OfAnotherAddress: m.Moved[p.Path], Stale: m.Stale[p.Path], Status: formats.CacheStatus{Stale: m.Stale[p.Path]},
		Bytes: func(context.Context) ([]byte, error) { m.read(b); return append([]byte(nil), b...), nil },
		Open:  func(context.Context) (io.ReadCloser, error) { m.read(b); return io.NopCloser(bytes.NewReader(b)), nil },
	}, nil
}

func (m *MemRemote) Metadata(_ context.Context, _ *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, error) {
	m.ask("metadata " + p.Path)
	return m.doc(p)
}

// MetadataSince answers as Metadata: the fake asks its upstream every time.
func (m *MemRemote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, _ time.Time) (*formats.RemoteDocument, error) {
	return m.Metadata(ctx, rq, p, variant)
}

func (m *MemRemote) Artifact(_ context.Context, _ *formats.Request, p formats.Path, _ formats.Digests, w http.ResponseWriter) error {
	m.ask("artifact " + p.Path)
	return m.file(p, w)
}

// file answers the file the upstream has at p.
func (m *MemRemote) file(p formats.Path, w http.ResponseWriter) error {
	b, ok := m.Artifacts[p.Path]
	if !ok {
		return errs.UpstreamMissing()
	}
	m.read(b)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(b)
	return err
}

func (m *MemRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, nil
}

func (m *MemRemote) EnsureCurrent(_ context.Context, _ *formats.Request, p formats.Path, _ string) (*formats.RemoteDocument, formats.Currency, error) {
	m.ask("metadata " + p.Path)
	d, err := m.doc(p)
	return d, formats.Current, err
}

func (m *MemRemote) EntryState(_ context.Context, _ *formats.Request, p formats.Path) (formats.EntryState, error) {
	_, ok := m.Docs[p.Path]
	return formats.EntryState{Stored: ok}, nil
}

// Query answers with Queries, or with [formats.ErrOffline].
func (m *MemRemote) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	m.ask("query " + q.Path.Path)
	if m.Queries == nil {
		return nil, formats.ErrOffline
	}
	return m.Queries(ctx, rq, q)
}

// Gate allows every artifact: the fake has no marks.
func (m *MemRemote) Gate(context.Context, *formats.Request, formats.Path) error { return nil }

// GateWith allows every artifact and keeps the facts it was given.
func (m *MemRemote) GateWith(_ context.Context, _ *formats.Request, _ formats.Path, have formats.ServeFacts) (formats.ServeFacts, error) {
	return have, nil
}

func (m *MemRemote) Exchange(ctx context.Context, rq *formats.Request, x formats.Exchange) (*http.Response, error) {
	m.ask("exchange " + x.Method + " " + x.Path)
	if m.Exchanges == nil {
		return nil, formats.ErrOffline
	}
	return m.Exchanges(ctx, rq, x)
}

// lockRemovalIn runs the format's optional RemovalLocker (formats.RemovalLocker) with the live files the paths cover, before the rows are
// marked removed, as the item store does before it deletes them.
func (h *Host) lockRemovalIn(ctx context.Context, tx formats.Tx, w formats.PackageWriter, paths []string) error {
	l := formats.CapabilitiesOf(h.f).RemovalLocker
	if l == nil {
		return nil
	}
	h.mu.Lock()
	var files []string
	for _, rec := range h.sortedItems() {
		if !rec.removed && coveredBy(rec.ref.Path, paths) {
			files = append(files, rec.ref.Path)
		}
	}
	h.mu.Unlock()
	if len(files) == 0 {
		return nil
	}
	h.noteHook("LockRemoval")
	return l.LockRemoval(ctx, tx, w, h.ref, files)
}
