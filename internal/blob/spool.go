package blob

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // MD5 is part of the digest set for client compatibility (R-STOR-002)
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // SHA-1 is part of the digest set for client compatibility (R-STOR-002)
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/syncwrite"
)

const (
	// copyBuffer is the read size of the hashing pass.
	copyBuffer = 256 << 10
	// growStep is how much budget a body of unknown length reserves at a time.
	growStep = 4 << 20
)

// Spool is the replica-local scratch space of uploads (R-STOR-004): one
// directory on an emptyDir or generic ephemeral volume, a byte budget shared by
// all concurrent uploads of the replica and the single hashing pass. It holds
// the data of running requests only; nothing in it outlives its request.
type Spool struct {
	dir          string
	max          int64
	minFree      int64
	memThreshold int64
	warnPercent  int
	free         func(dir string) (uint64, error)
	log          *slog.Logger
	metrics      *Metrics
	room         *SpoolMetrics
	// syncEvery is how many bytes of a spool file are written between two flushes (syncwrite.Every, Q-STOR-486); wrapFile, when set,
	// stands between the spool file and the flushing writer: the tests record the flushes with it.
	syncEvery int64
	wrapFile  func(syncwrite.File) syncwrite.File

	// share is the most the bodies of one caller may hold (storage.spool.max_principal_percent of max, never less than one upload of
	// storage.upload.max_size: H-14); byCaller is what each caller's uploads, fetches and arriving files it reads hold now. A body of no
	// caller (a mirror's fill, a product write, a Hold) is not counted per caller.
	share int64
	// part is the percentage of max alone, without the raise to an upload's size: a window that is not taken back is given within it
	// ([Spool.LedWindow]).
	part int64
	// setting is the chart's value that sizes this replica's spool ([WithBudgetSetting]), named by the refusal of a body the spool
	// can never hold (R-STOR-114).
	setting string

	mu       sync.Mutex
	reserved int64
	held     [spoolKinds]int64 // reserved, by what holds it
	byCaller map[string]int64
	warnedAt time.Time
	windows  []*Window // those that hold room, the oldest first
}

// SpoolOption configures a Spool.
type SpoolOption func(*Spool)

// WithSpoolLogger sets the logger of the budget warning.
func WithSpoolLogger(l *slog.Logger) SpoolOption { return func(s *Spool) { s.log = l } }

// WithSpoolMetrics sets the metrics: the upload rejections and the gauges of the spool's room.
func WithSpoolMetrics(m *Metrics) SpoolOption {
	return func(s *Spool) { s.metrics, s.room = m, m.spoolMetrics() }
}

// WithSpoolRoom sets the gauges of the spool's room alone: the spool of a process without a blob store, whose holds are no uploads
// (the image scanner, Q-OPS-237).
func WithSpoolRoom(m *SpoolMetrics) SpoolOption { return func(s *Spool) { s.room = m } }

// WithUploadFloor raises the share of one caller to at least n bytes, the largest upload (storage.upload.max_size): the share
// bounds how many bodies a caller holds at once, never whether one upload of the permitted size fits (H-14).
func WithUploadFloor(n int64) SpoolOption {
	return func(s *Spool) { s.share = max(s.share, min(n, s.max)) }
}

// WithBudgetSetting names the chart's value that sizes the spool of this replica's role (config.SpoolSizeValue): the refusal of a
// body larger than the whole budget tells the operator to raise it (R-STOR-114). Empty names storage.spool.max_bytes alone.
func WithBudgetSetting(name string) SpoolOption { return func(s *Spool) { s.setting = name } }

// WithFreeBytes replaces the free-space probe of the spool volume; tests use it
// to simulate a full volume.
func WithFreeBytes(f func(dir string) (uint64, error)) SpoolOption {
	return func(s *Spool) { s.free = f }
}

// ImageScanDir is the name of the directory below the spool directory that the image scanning works in (R-VULN-036). Its files are not
// spool files, so the spool does not create or delete them; the scanning takes the room for them from the spool's budget with [Spool.Hold]
// and [Spool.Adopt] (Q-VULN-145).
const ImageScanDir = "imagescan"

// NewSpool prepares the spool directory and deletes the spool files a crashed
// process left in it: no spool file survives its request (R-STOR-004 step 6).
// It deletes only what the spool itself creates, regular files named by a UUID.
// A directory that holds anything else (a misconfigured storage.spool.dir such
// as a data directory or a home directory) is refused with an error naming the
// entry, before anything is deleted. The tolerated entries are lost+found, the
// directory a freshly formatted volume carries, and [ImageScanDir], the working
// directory of the image scanning, which shares this volume because a pod may
// write nowhere else (R-HA-061).
func NewSpool(cfg config.StorageSpool, opts ...SpoolOption) (*Spool, error) {
	s := &Spool{
		dir: cfg.Dir, max: int64(cfg.MaxBytes), minFree: int64(cfg.MinFreeBytes),
		memThreshold: int64(cfg.MemoryThreshold), warnPercent: cfg.WarnPercent,
		free: freeBytes, log: slog.New(slog.DiscardHandler), syncEvery: syncwrite.Every, byCaller: map[string]int64{},
	}
	s.share = s.max
	if p := cfg.MaxPrincipalPercent; p > 0 && p < 100 {
		s.share = s.max/100*int64(p) + s.max%100*int64(p)/100 // exact, without overflowing a large budget
	}
	s.part = s.share
	for _, o := range opts {
		o(s)
	}
	if s.dir == "" {
		return nil, errors.New("storage.spool.dir is empty")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, fmt.Errorf("spool directory: %w", err)
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("spool directory: %w", err)
	}
	var stale []string
	for _, e := range entries {
		path := filepath.Join(s.dir, e.Name())
		switch {
		case e.Name() == "lost+found" && e.IsDir():
		case e.Name() == ImageScanDir && e.IsDir():
		case e.Type().IsRegular() && isSpoolName(e.Name()):
			stale = append(stale, path)
		default:
			return nil, fmt.Errorf("spool directory %s holds %s, which is not a spool file; "+
				"storage.spool.dir must be a directory of its own and is emptied at start", s.dir, path)
		}
	}
	for _, path := range stale {
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("clean spool directory: %w", err)
		}
	}
	// The gauges have the volume's free space from the start, so a replica that has held nothing yet is not read as a full volume.
	if free, err := s.free(s.dir); err == nil {
		s.room.setFree(free)
	}
	return s, nil
}

// isSpoolName reports a name create generates: a lower-case version 4 UUID.
func isSpoolName(name string) bool {
	if len(name) != 36 {
		return false
	}
	for i, c := range []byte(name) {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case i == 14:
			if c != '4' {
				return false
			}
		case i == 19:
			if c != '8' && c != '9' && c != 'a' && c != 'b' {
				return false
			}
		case (c < '0' || c > '9') && (c < 'a' || c > 'f'):
			return false
		}
	}
	return true
}

// Dir is the spool directory.
func (s *Spool) Dir() string { return s.dir }

// Reserved is the budget held by running uploads.
func (s *Spool) Reserved() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reserved
}

// Share is the most the bodies of one caller may hold on the spool at once (H-14).
func (s *Spool) Share() int64 { return s.share }

// reserve takes n bytes of the budget for a body of kind and of caller (empty: no caller's) that holds own bytes already, or fails with
// ErrSpoolFull when the budget or the free space of the volume cannot cover it, with ErrSpoolShare when the caller's share cannot. Before
// it fails it takes back the room of the windows (window.go), which only spare a reader a wait: for the budget and the volume from
// everybody, for the caller's share from the caller alone. A window whose first client reads it is kept ([Leader]).
func (s *Spool) reserve(kind spoolKind, n int64, caller string, own int64) error {
	for {
		no := s.take(kind, n, caller, own, false)
		if no == nil {
			return nil
		}
		if !s.yield(no, caller) {
			s.metrics.reject(no.reason)
			return no.err
		}
	}
}

// noRoom is why the spool does not take a body: the label of the rejection, the answer, and how many bytes are missing.
type noRoom struct {
	reason string
	err    error
	short  int64
}

const noShare = "principal_share"

// take is reserve without the windows and the count of a rejection: nil when the bytes are taken. It asks the caller's share first, so that
// reserve takes no window from anybody else for a body that share refuses. For room that is kept it holds the caller to its part of the
// budget, whatever it holds and however large an upload may be.
func (s *Spool) take(kind spoolKind, n int64, caller string, own int64, kept bool) *noRoom {
	free, ferr := s.free(s.dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	held := s.byCaller[caller]
	if kept && held+n > s.part {
		return &noRoom{noShare, spoolShare(held, s.part), held + n - s.part}
	}
	if s.beyondShare(n, caller, own) {
		return &noRoom{noShare, spoolShare(held, s.share), min(held-own, held+n-s.share)}
	}
	if s.reserved+n > s.max {
		return &noRoom{"spool_budget", spoolFull("this replica has no spool budget left for the upload"), s.reserved + n - s.max}
	}
	if ferr == nil {
		if room := int64(min(free, math.MaxInt64)) - s.minFree; room < n { //nolint:gosec // bounded above
			return &noRoom{"spool_volume", spoolFull("the spool volume of this replica is nearly full"), n - room}
		}
	}
	s.count(kind, n, free, ferr)
	if caller != "" {
		s.byCaller[caller] += n
	}
	s.warn()
	return nil
}

// yield takes windows back until what a body of caller is short of is free, the oldest first: whole for the budget and the volume; for
// the caller's share those that count on it, from the caller alone. It passes over the windows that are kept for their leader
// ([Window.yields]), takes none when all of them would not make the room, and holds no lock while it calls a window: a window's mu comes
// before the spool's.
func (s *Spool) yield(no *noRoom, caller string) bool {
	s.mu.Lock()
	windows := slices.Clone(s.windows)
	s.mu.Unlock()
	short, share := no.short, no.reason == noShare
	var takes []*Window
	for _, w := range windows {
		if !w.yields(share, caller) {
			continue
		}
		takes = append(takes, w)
		if short -= w.room; short > 0 {
			continue
		}
		for _, w := range takes {
			if share {
				w.leave(caller)
			} else {
				w.drop()
			}
		}
		return true
	}
	return false
}

// forget gives the room of w back to the budget.
func (s *Spool) forget(w *Window) {
	s.mu.Lock()
	s.windows = slices.DeleteFunc(s.windows, func(o *Window) bool { return o == w })
	s.mu.Unlock()
	s.release(heldWindow, w.room)
}

// beyondShare says that n more bytes for a body that holds own bytes already would pass the caller's share. A caller whose other bodies
// hold nothing is never beyond it: one file is admitted whatever its size, so none is refused for good. The caller holds mu.
func (s *Spool) beyondShare(n int64, caller string, own int64) bool {
	held := s.byCaller[caller]
	return caller != "" && held > own && held+n > s.share
}

// charge counts n bytes the spool holds already on the share of caller, who begins to read them, and reports false, counting nothing,
// when that would pass it.
func (s *Spool) charge(n int64, caller string) bool { return s.chargeOrWhy(n, caller) == nil }

// chargeOrWhy is charge, which says why it counted nothing.
func (s *Spool) chargeOrWhy(n int64, caller string) *noRoom {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.beyondShare(n, caller, 0) {
		held := s.byCaller[caller]
		return &noRoom{noShare, spoolShare(held, s.share), min(held, held+n-s.share)}
	}
	if caller != "" {
		s.byCaller[caller] += n
	}
	return nil
}

// discharge gives n bytes back to the share of caller; the budget stays taken until release.
func (s *Spool) discharge(n int64, caller string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if left := s.byCaller[caller] - n; left > 0 {
		s.byCaller[caller] = left
	} else {
		delete(s.byCaller, caller)
	}
}

// release gives n bytes of kind back to the budget.
func (s *Spool) release(kind spoolKind, n int64) {
	if n == 0 {
		return
	}
	free, ferr := s.free(s.dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count(kind, -n, free, ferr)
}

// Hold is budget taken on the spool for files the spool does not write itself: the unpacked vulnerability database and the working files of
// an image scan, which live below [ImageScanDir] on the same volume (Q-VULN-145). Release it on every path.
type Hold struct {
	spool *Spool
	mu    sync.Mutex
	n     int64
}

// Hold takes n bytes of the budget for files another component writes, under the same two checks as an upload: the budget of the replica
// and the free space of the volume. It fails with an error that is [ErrSpoolFull] when either cannot cover n, and takes nothing then.
func (s *Spool) Hold(n int64) (*Hold, error) {
	if n < 0 {
		return nil, fmt.Errorf("spool hold of %d bytes", n)
	}
	if err := s.reserve(heldOther, n, "", 0); err != nil {
		return nil, err
	}
	return &Hold{spool: s, n: n}, nil
}

// Adopt counts n bytes that are on the volume already (the database a restarted container finds in its volume) against the budget. The
// bytes exist whatever the budget says, so nothing is checked and nothing is refused; the next reservation sees them.
func (s *Spool) Adopt(n int64) *Hold {
	n = max(n, 0)
	free, ferr := s.free(s.dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count(heldOther, n, free, ferr)
	return &Hold{spool: s, n: n}
}

// Budget is the byte budget of the replica: the most that [Spool.Hold] and the uploads can hold together.
func (s *Spool) Budget() int64 { return s.max }

// Admits refuses a body of n declared bytes that is larger than the whole budget, which no wait makes room for (R-STOR-114): a
// 413 whose cause is a [*BeyondSpoolError]. It is nil for every other n, also one that does not fit the free part of the budget
// now, and on a nil spool. The remote engine asks it before the first byte of a fill; [Spool.Ingest] asks it of every body.
func (s *Spool) Admits(n int64) error {
	if s == nil || n <= s.max {
		return nil
	}
	return beyondSpool(n, s.max, s.setting)
}

// Size is the number of bytes the hold counts.
func (h *Hold) Size() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.n
}

// Release returns the bytes to the budget. It is safe to call more than once and on a nil hold.
func (h *Hold) Release() {
	if h == nil {
		return
	}
	h.mu.Lock()
	n := h.n
	h.n = 0
	h.mu.Unlock()
	h.spool.release(heldOther, n)
}

// create opens a new spool file: mode 0600, named by a random UUID.
func (s *Spool) create() (*os.File, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	name := h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
	return os.OpenFile(filepath.Join(s.dir, name), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the name is generated here
}

// Expected are the digests a protocol declared; empty ones are not checked.
type Expected struct {
	SHA256 []byte
	SHA512 []byte
	SHA1   []byte
	MD5    []byte
}

// IngestOptions describe one body.
type IngestOptions struct {
	// ContentLength is the declared length, -1 when unknown (chunked).
	ContentLength int64
	// MaxSize is the effective maximum size: for an upload the smaller of
	// storage.upload.max_size and the repository's limit, for a fill the
	// remote's limit. Zero means no limit beyond the spool budget.
	MaxSize int64
	// Expect are digests to verify after the body ended.
	Expect Expected
	// Caller is whose share of the spool the body counts against (storage.spool.max_principal_percent, H-14): who uploads it, [UploaderOf]
	// its key, or who leads the fetch of a remote's file. Empty for a body that is no caller's (a mirror's fill, a product write), which
	// only the budget bounds.
	Caller string
	// Fill marks a remote's fill (R-REPO-025): [Store.Ingest] bounds it by MaxSize, the remote's limit, and the spool, not by
	// storage.upload.max_size, which bounds what clients upload (R-STOR-114, Q-STOR-700). Zero MaxSize bounds it by the spool alone. The
	// spool counts the body as fetched, any other as an upload.
	Fill bool
	// Arriving, when set, receives the body of an announced length before its first byte is read: what arrived of it can be read from
	// then on ([Arrival]). It is not called for a body of unknown length, nor for one the admission refuses.
	Arriving func(*Arrival)
}

// AnonymousUploader is the key all anonymous callers share as uploaders: one share of the spool,
// whatever their address (H-14).
const AnonymousUploader = "anonymous"

// UploaderOf is the uploader key of a caller whose key is key (authz.Subject.UploaderKey): the key, or [AnonymousUploader] when it
// is empty.
func UploaderOf(key string) string {
	if key == "" {
		return AnonymousUploader
	}
	return key
}

// Spooled is a body that was spooled and hashed. The caller owns it and must
// Close it on every path; Close removes the file and returns the budget.
type Spooled struct {
	Digests

	data     []byte         // set for a body kept in memory
	staged   string         // set for a blob that is on a connection at this key already (see Staged)
	stagedOn string         // the connection of a staged blob
	sealed   *sealedStaging // the session's data key and parts of a staged blob on an encrypted connection (StagedSealed)
	hashed   bool           // the digests alone of a fill staged in the object store before its finalize (Hashed)
	file     *os.File
	spool    *Spool
	reserved int64
	kind     spoolKind // what reserved counts as
	caller   string    // whose share reserved counts against, empty for none
	closed   bool
	arrival  *Arrival // the readers of the body beside its owner, nil for none (IngestOptions.Arriving)
}

// InMemory reports whether the body was small enough to stay in memory.
func (s *Spooled) InMemory() bool { return s.file == nil }

// Path is the spool file, empty for a body in memory.
func (s *Spooled) Path() string {
	if s.file == nil {
		return ""
	}
	return s.file.Name()
}

// Readable reports whether the content can be read from the spool: a body kept in memory or in the spool file, not one staged in
// the bucket and not the digests alone of a link (a commit of content that is stored already).
func (s *Spooled) Readable() bool {
	return s != nil && !s.closed && s.staged == "" && !s.hashed && (s.file != nil || int64(len(s.data)) == s.Size)
}

// ReaderAt reads parts of a readable content; ok is false for one that is not [Spooled.Readable].
func (s *Spooled) ReaderAt() (io.ReaderAt, bool) {
	switch {
	case !s.Readable():
		return nil, false
	case s.file != nil:
		return io.NewSectionReader(s.file, 0, s.Size), true
	}
	return bytes.NewReader(s.data), true
}

// Reader returns a new reader over the whole content. Readers are independent
// of each other and read the file at their own offset.
func (s *Spooled) Reader() io.ReadSeeker { return s.Section(0, s.Size) }

// Section returns a reader over [off, off+n) of the content.
func (s *Spooled) Section(off, n int64) io.ReadSeeker {
	if s.staged != "" || s.hashed {
		return unreadable{}
	}
	if s.file == nil {
		return bytes.NewReader(s.data[off : off+n])
	}
	return io.NewSectionReader(s.file, off, n)
}

// Close removes the spool file and returns the reserved budget, once the last reader of its [Arrival] has let go too; the share of the
// body's caller is free at once, unless that caller reads the body still. It is safe to call more than once.
func (s *Spooled) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true
	file, spool, kind, reserved := s.file, s.spool, s.kind, s.reserved
	s.file, s.data, s.reserved = nil, nil, 0
	free := func() error {
		var err error
		if file != nil {
			err = file.Close()
			if rerr := os.Remove(file.Name()); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				err = errors.Join(err, rerr)
			}
		}
		if spool != nil {
			spool.release(kind, reserved)
		}
		return err
	}
	if s.arrival != nil {
		return s.arrival.letGo(free, s.caller)
	}
	if spool != nil {
		spool.discharge(reserved, s.caller)
	}
	return free()
}

// hashers is the fan-out of the single pass.
type hashers struct {
	sha256 hash.Hash
	sha1   hash.Hash
	md5    hash.Hash
	sha512 hash.Hash
	n      int64
}

func newHashers() *hashers {
	return &hashers{sha256: sha256.New(), sha1: sha1.New(), md5: md5.New(), sha512: sha512.New()} //nolint:gosec // see imports
}

func (h *hashers) write(p []byte) {
	h.sha256.Write(p)
	h.sha1.Write(p)
	h.md5.Write(p)
	h.sha512.Write(p)
	h.n += int64(len(p))
}

func (h *hashers) sum() Digests {
	var d Digests
	h.sha256.Sum(d.SHA256[:0])
	h.sha1.Sum(d.SHA1[:0])
	h.md5.Sum(d.MD5[:0])
	h.sha512.Sum(d.SHA512[:0])
	d.Size = h.n
	return d
}

// Hasher computes the digests of a body in one pass, as Ingest does, and keeps none of it: the digests of an artifact the remote engine
// passes to its client without storing it (repositories-and-proxy.md R-REPO-044).
type Hasher struct{ h *hashers }

// NewHasher returns a Hasher that has seen no byte.
func NewHasher() *Hasher { return &Hasher{h: newHashers()} }

// Write hashes p; it never fails.
func (h *Hasher) Write(p []byte) (int, error) {
	h.h.write(p)
	return len(p), nil
}

// Digests returns the digests and the size of what was written.
func (h *Hasher) Digests() Digests { return h.h.sum() }

var copyBuffers = sync.Pool{New: func() any { b := make([]byte, copyBuffer); return &b }}

// Ingest runs admission, spools the body and hashes it in one pass (R-STOR-004
// steps 1 to 4). Every error leaves nothing behind: the file is removed and the
// budget is returned. The errors are *errs.Error values: 413 for ErrTooLarge,
// also for ErrBeyondSpool (a body larger than the whole budget, R-STOR-114),
// 503 with Retry-After for ErrSpoolFull (one that does not fit the free part of
// the budget now, or the caller's share: ErrSpoolShare), 400 for ErrLengthMismatch, 409 for ErrDigestMismatch.
func (s *Spool) Ingest(ctx context.Context, body io.Reader, o IngestOptions) (out *Spooled, err error) {
	maxSize := o.MaxSize
	if maxSize <= 0 {
		maxSize = int64(^uint64(0) >> 1)
	}
	known := o.ContentLength >= 0
	// Admission, before the body is read.
	if known && o.ContentLength > maxSize {
		s.metrics.reject("too_large")
		return nil, tooLarge(maxSize)
	}
	if known {
		if err := s.Admits(o.ContentLength); err != nil {
			s.metrics.reject("too_large")
			return nil, err
		}
	}
	out = &Spooled{spool: s, kind: bodyKind(o.Fill), caller: o.Caller}
	work := out // the return statements clear out before the deferred function runs
	defer func() {
		work.arrival.finish(err)
		if err != nil {
			_ = work.Close()
		}
	}()

	h := newHashers()
	switch {
	case known && o.ContentLength <= s.memThreshold:
		buf := make([]byte, o.ContentLength)
		out.arrive(o, buf)
		if err := readWhole(&ctxReader{ctx, body}, buf, out.arrival); err != nil {
			return nil, err
		}
		h.write(buf)
		out.data = buf
	default:
		if known {
			if err := s.reserve(out.kind, o.ContentLength, o.Caller, 0); err != nil {
				return nil, err
			}
			out.reserved = o.ContentLength
		}
		f, cerr := s.create()
		if cerr != nil {
			return nil, fmt.Errorf("create spool file: %w", cerr)
		}
		out.file = f
		out.arrive(o, nil)
		if err := s.copyHashed(ctx, body, f, h, out, o, known, maxSize); err != nil {
			return nil, err
		}
	}

	out.Digests = h.sum()
	if known && out.Size != o.ContentLength {
		return nil, lengthMismatch(fmt.Sprintf("the body has %d bytes, Content-Length declared %d", out.Size, o.ContentLength))
	}
	if err := o.Expect.check(out.Digests); err != nil {
		s.metrics.reject("digest_mismatch")
		return nil, err
	}
	return out, nil
}

// arrive hands the body to who wants to read it while it arrives (IngestOptions.Arriving): from the file of out, or from mem.
func (s *Spooled) arrive(o IngestOptions, mem []byte) {
	if o.Arriving == nil || o.ContentLength < 0 {
		return
	}
	s.arrival = newArrival(o.ContentLength, s.file, mem, s.spool, o.Caller)
	o.Arriving(s.arrival)
}

// readWhole fills buf from body, which must end with it.
func readWhole(body io.Reader, buf []byte, a *Arrival) error {
	n, over := 0, make([]byte, 1) // one byte more than declared tells a body that is too long
	for {
		dst := buf[n:]
		if len(dst) == 0 {
			dst = over
		}
		m, err := body.Read(dst)
		if n += m; n > len(buf) || errors.Is(err, io.EOF) && n < len(buf) {
			return lengthMismatch(fmt.Sprintf("the body differs from the declared Content-Length of %d", len(buf)))
		}
		if m > 0 {
			a.advance(int64(n))
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *Spool) copyHashed(ctx context.Context, body io.Reader, f *os.File, h *hashers, out *Spooled, o IngestOptions, known bool, maxSize int64) error {
	bp := copyBuffers.Get().(*[]byte)
	defer copyBuffers.Put(bp)
	buf := *bp
	// The file is flushed every syncEvery bytes while the body arrives (Q-STOR-486): the kernel charges the dirty pages of the write
	// to the replica's memory, and an upload of gigabytes would otherwise hold them until the write-back at the machine's thresholds.
	// What arrives after the last flush stays for the page cache; the file is scratch.
	var file syncwrite.File = f
	if s.wrapFile != nil {
		file = s.wrapFile(f)
	}
	dst := syncwrite.NewWriter(file, s.syncEvery)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := body.Read(buf)
		if n > 0 {
			next := h.n + int64(n)
			switch {
			case next > maxSize:
				s.metrics.reject("too_large")
				return tooLarge(maxSize)
			case known && next > o.ContentLength:
				return lengthMismatch(fmt.Sprintf("the body is longer than the declared Content-Length of %d", o.ContentLength))
			case !known && next > s.max:
				// a body of unknown length that no wait lets the spool hold is refused as it crosses the budget (R-STOR-114)
				s.metrics.reject("too_large")
				return beyondSpool(-1, s.max, s.setting)
			case !known && next > out.reserved:
				step := int64(growStep)
				if next+step > maxSize {
					step = maxSize - out.reserved
				}
				need := next - out.reserved
				step = max(step, need)
				if err := s.reserve(out.kind, step, o.Caller, out.reserved); err != nil {
					// The increment does not fit; try just what the body needs now.
					step = need
					if err := s.reserve(out.kind, step, o.Caller, out.reserved); err != nil {
						return err
					}
				}
				out.reserved += step
			}
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return fmt.Errorf("write spool file: %w", werr)
			}
			h.write(buf[:n])
			out.arrival.advance(h.n)
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				return nil
			}
			return rerr
		}
	}
}

// ctxReader fails reads once the context is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func (e Expected) check(d Digests) error {
	for _, c := range []struct {
		name      string
		want, got []byte
	}{
		{"sha-256", e.SHA256, d.SHA256[:]},
		{"sha-512", e.SHA512, d.SHA512[:]},
		{"sha-1", e.SHA1, d.SHA1[:]},
		{"md5", e.MD5, d.MD5[:]},
	} {
		if len(c.want) > 0 && !bytes.Equal(c.want, c.got) {
			return digestMismatch(c.name)
		}
	}
	return nil
}
