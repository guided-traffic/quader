package formathost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages/reread"
	"github.com/guided-traffic/quader/internal/repository"
)

// The second read of a file a remote stored and its format's reader refused (storage.md Q-STOR-8750): the handler of the job
// remote-reread. It reads the stored object with the format's FillInspector and runs the format's commit hook on the item as it is
// stored. It asks the upstream nothing, and it neither removes nor replaces a file, nor writes an event, a charge or a download.
//
//	job ─▶ marked, and not read by this reader? ─▶ InspectFill over the stored object ─▶ one transaction: the item locked with the
//	                                                                                     same SHA-256, OnCommit with Reread
//	        a refusal of either ─▶ the stamp alone          the store or the database does not answer ─▶ the job's next attempt

// The outcomes of a second read, as the job's result and the log name them.
const (
	// RereadTaken: the reader takes the file; it has its facts and carries no mark.
	RereadTaken = "taken"
	// RereadUnread: the reader refuses it still.
	RereadUnread = "unread"
	// RereadRefused: a fill of the file would be refused, so it keeps what it had.
	RereadRefused = "refused"
	// RereadNothing: the file is gone, was replaced, or is not due.
	RereadNothing = "nothing"
)

// RereadResult is what a run of the job records.
type RereadResult struct {
	Outcome string `json:"outcome"`
	Format  string `json:"format,omitempty"`
	Repo    string `json:"repo,omitempty"`
	Path    string `json:"path,omitempty"`
	// Code is the code of the refusal.
	Code string `json:"code,omitempty"`
}

// StoredFiles are the statements of the second read; [reread.Files] implements them.
type StoredFiles interface {
	File(ctx context.Context, item int64) (f reread.File, ok bool, err error)
	Lock(ctx context.Context, tx meta.Tx, item int64, sha256 []byte) (version int64, ok bool, err error)
	Property(ctx context.Context, tx meta.Tx, item int64, key string) (string, error)
	Refused(ctx context.Context, f reread.File, prefix, code string, r reread.Reader) error
}

var _ StoredFiles = reread.Files{}

// BlobOpener opens a stored blob; *blob.Store implements it.
type BlobOpener interface {
	Open(ctx context.Context, d blob.Digest, size int64, o blob.OpenOptions) (io.ReadCloser, error)
}

// Rereader is the handler of the job remote-reread.
type Rereader struct {
	Deps  Deps
	DB    meta.Runner
	Files StoredFiles
	Blobs BlobOpener
	Repos repository.Reader
	// Release is the release the replica runs.
	Release string
}

// RereadReader is what reads the files of the format f on a replica of the release: the limits are those of the build, tightened by the
// format's own.
func RereadReader(release string, f formats.Format) reread.Reader {
	return reread.NewReader(release, untrusted.DefaultLimits().Tighten(f.Descriptor().Limits))
}

// Handle implements [jobs.Handler].
func (x *Rereader) Handle(ctx context.Context, run *jobs.Run) error {
	var a reread.Args
	if err := json.Unmarshal(run.Args, &a); err != nil {
		return jobs.Permanent(fmt.Errorf("%s: the arguments do not read: %w", reread.JobKind, err))
	}
	res, err := x.Read(ctx, a.Item)
	if err != nil {
		return err
	}
	return run.SetResult(res)
}

// Read reads one stored file again.
func (x *Rereader) Read(ctx context.Context, item int64) (RereadResult, error) {
	nothing := RereadResult{Outcome: RereadNothing}
	file, ok, err := x.Files.File(ctx, item)
	if err != nil || !ok {
		return nothing, err
	}
	f, ok := x.Deps.lookup(file.Format)
	if !ok || !f.Descriptor().MarksUnread {
		return nothing, nil
	}
	prefix, reader := f.Descriptor().PropertyPrefix, RereadReader(x.Release, f)
	mark, stamp := reread.Keys(prefix)
	code, err := x.Files.Property(ctx, nil, item, mark)
	if err != nil || code == "" {
		return nothing, err
	}
	if by, err := x.Files.Property(ctx, nil, item, stamp); err != nil || !reader.Due(by) {
		return nothing, err
	}
	repo, err := x.Repos.ByID(ctx, file.RepoID)
	if errs.KindOf(err) == errs.NotFound {
		return nothing, nil
	} else if err != nil {
		return nothing, err
	}
	res := RereadResult{Outcome: RereadTaken, Format: file.Format, Repo: repo.Name.String(), Path: file.Path}
	res.Code, err = x.read(ctx, f, &repo, file, mark)
	switch {
	case errors.Is(err, errChanged):
		return nothing, nil
	case errors.Is(err, formats.ErrStillUnread):
		res.Outcome = RereadUnread
		err = x.Files.Refused(ctx, file, prefix, res.Code, reader)
	case err != nil && file.Lost, refusedAsFill(err):
		x.log(ctx, slog.LevelWarn, "a stored file stays unread: a fetch of it would be refused", res, err)
		e, _ := errs.As(err)
		res.Outcome, res.Code = RereadRefused, e.Code
		return res, x.Files.Refused(ctx, file, prefix, "", reader) // the mark keeps its code
	}
	if err != nil {
		return nothing, err
	}
	x.log(ctx, slog.LevelInfo, "read a stored file again that another release or other limits had left unread", res, nil)
	return res, nil
}

func (x *Rereader) log(ctx context.Context, level slog.Level, msg string, res RereadResult, err error) {
	args := []any{"format", res.Format, "repo", res.Repo, "path", res.Path, "outcome", res.Outcome, "code", res.Code}
	if err != nil {
		args = append(args, "err", err)
	}
	x.Deps.log().Log(ctx, level, msg, args...)
}

// errChanged ends a read whose file is gone or holds other bytes by now.
var errChanged = errors.New("the stored file changed")

// refusedAsFill reports whether err is a refusal of the file's content, as [untrusted.UnreadCode] classes one, or a 502 by which a fill
// stores nothing. Anything else is the store's or the database's, or a stored document replaced since the inspection read it
// ([errs.DocumentChanged]), and another attempt, which inspects the file again, may pass.
func refusedAsFill(err error) bool {
	if _, refused := untrusted.UnreadCode(err); refused {
		return true
	}
	return err != nil && errs.KindOf(err) == errs.UpstreamFailed
}

// read inspects the file and commits what it found; the code is that of [formats.ErrStillUnread].
func (x *Rereader) read(ctx context.Context, f formats.Format, repo *repository.Repository, file reread.File, mark string) (string, error) {
	if file.Lost {
		return "", errs.BlobUnreadable("", errors.New("the store's check found no whole copy of the file"))
	}
	ref := formats.RepoRef{ID: file.RepoID, Name: repo.Name, Class: repo.Class, Format: formats.ID(file.Format)}
	a := newAdapter(f, repo, ref, x.Deps)
	p := formats.Path{Path: file.Path}
	fill := formats.CapabilitiesOf(f).Remote.Fill
	if fill == nil || !fill.InspectsFill(p) {
		return "", errChanged // the format reads no such file any more
	}
	rc := a.remoteContext()
	rc.Reread = true
	sp := &rereadSpool{ctx: ctx, blobs: x.Blobs, file: file}
	ins, err := fill.InspectFill(ctx, rc, p, sp)
	// A store that failed under the reader is no refusal, whatever the reader made of the cut stream.
	if serr := sp.failed(); serr != nil {
		return "", serr
	}
	if err != nil {
		return "", err
	}
	unchecked, err := x.Files.Property(ctx, nil, file.Item, f.Descriptor().PropertyPrefix+propertyUnchecked)
	if err != nil {
		return "", err
	}
	var code string
	err = x.DB.InTx(ctx, func(tx meta.Tx) error {
		was, ok, err := x.Files.Lock(ctx, tx, file.Item, file.SHA256)
		if err != nil {
			return err
		}
		if !ok {
			return errChanged
		}
		w, err := x.Deps.writerForEvent(tx, ref, file.Format)
		if err != nil {
			return err
		}
		ev := formats.CommitEvent{
			Repo: ref, Item: formats.ItemRef{ID: file.Item, Repo: ref, Path: file.Path}, Path: p, Size: file.Size, Digests: sp.Digests(),
			Inspection: ins, Packages: w, Data: a.data,
		}
		if unchecked == "" {
			ev.Verified = sp.Digests()
		}
		code, err = formats.CommitReread(ctx, tx, f, ev, formats.VersionID(was), func(ctx context.Context) (string, formats.VersionID, error) {
			v, _, err := x.Files.Lock(ctx, tx, file.Item, file.SHA256)
			if err != nil {
				return "", 0, err
			}
			unread, err := x.Files.Property(ctx, tx, file.Item, mark)
			return unread, formats.VersionID(v), err
		})
		return err
	})
	return code, err
}

// propertyUnchecked ends the property of a file nothing held to a digest when it was fetched (gem.unchecked, pub.unchecked).
const propertyUnchecked = "unchecked"

// rereadSpool is a stored object as a fill's reader sees its spool: read whole and verified against its digest by Open, in ranges by
// ReaderAt. It keeps the first failure of the store.
type rereadSpool struct {
	ctx   context.Context
	blobs BlobOpener
	file  reread.File

	mu  sync.Mutex
	err error
}

var _ formats.Spooled = (*rereadSpool)(nil)

func (s *rereadSpool) note(err error) error {
	if err != nil && !errors.Is(err, io.EOF) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.err == nil {
			s.err = err
		}
	}
	return err
}

func (s *rereadSpool) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func (s *rereadSpool) digest() blob.Digest {
	var d blob.Digest
	copy(d[:], s.file.SHA256)
	return d
}

func (s *rereadSpool) Digests() formats.Digests {
	return formats.Digests{SHA256: s.file.SHA256, SHA512: s.file.SHA512, SHA1: s.file.SHA1, MD5: s.file.MD5}
}

func (s *rereadSpool) Size() int64 { return s.file.Size }

func (s *rereadSpool) Open() (io.ReadCloser, error) {
	rc, err := s.blobs.Open(s.ctx, s.digest(), s.file.Size, blob.OpenOptions{})
	if err != nil {
		return nil, s.note(err)
	}
	return notedBody{ReadCloser: rc, s: s}, nil
}

type notedBody struct {
	io.ReadCloser
	s *rereadSpool
}

func (b notedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	return n, b.s.note(err)
}

func (s *rereadSpool) ReaderAt() (io.ReaderAt, error) { return &rangedObject{s: s}, nil }

// rereadWindow is what one ranged request of [rangedObject] fetches at least: a zip's directory and a package's control archive are read in
// steps of a few KiB.
const rereadWindow = 256 << 10

// rangedObject reads the object at offsets through one window of it.
type rangedObject struct {
	s *rereadSpool

	mu  sync.Mutex
	off int64
	buf []byte
}

func (r *rangedObject) ReadAt(p []byte, off int64) (int, error) {
	size := r.s.file.Size
	if off < 0 {
		return 0, errors.New("a negative offset")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for n < len(p) && off+int64(n) < size {
		at := off + int64(n)
		if at < r.off || at >= r.off+int64(len(r.buf)) {
			if err := r.fetch(at, min(max(int64(len(p)-n), rereadWindow), size-at)); err != nil {
				return n, err
			}
		}
		n += copy(p[n:], r.buf[at-r.off:])
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (r *rangedObject) fetch(off, length int64) error {
	body, err := r.s.blobs.Open(r.s.ctx, r.s.digest(), r.s.file.Size, blob.OpenOptions{Range: &object.ByteRange{Offset: off, Length: length}})
	if err != nil {
		return r.s.note(err)
	}
	defer func() { _ = body.Close() }()
	buf := make([]byte, length)
	if _, err := io.ReadFull(body, buf); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return r.s.note(err)
	}
	r.off, r.buf = off, buf
	return nil
}
