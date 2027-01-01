package formathost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

type jobKey struct{}

// WithJobID names the job that runs a background fetch: the upstream log record of every request of [Host.BackgroundUpstream]
// carries it (R-REPO-057). A context without one logs no job.
func WithJobID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, jobKey{}, id)
}

// BackgroundUpstream returns a [discover.Upstream] for one job run of one remote repository: the egress, credential, background
// share (R-REPO-055) and throttling (R-REPO-054) rules of a mirror pass, without a pass, its fence or its window (Q-REPO-272). Its
// Document and Artifact behave as they do for a pass: the same engine, the same slot, the same store. The jobs of the Debian format
// use it: the housekeeping of a remote, the fetch of the release documents a virtual repository's build merges
// (R-DEB-026).
//
// What differs from a pass: the run has a window of its own, which starts at 1 and is held below the repository's background share
// (mirror.Window); a rate-limit answer waits inside the call, and a wait longer than mirror.LongWait ends the run with a
// *mirror.DeferredError for the job to retry at its time. An error of the engine is the one a pass's plan would see (mirror.Host).
// An artifact it stores is counted by no pass. The repository is read by its id (a move does not change it) and must be a remote
// repository. The upstream is for one run; the run's goroutines may share it.
func (h *Host) BackgroundUpstream(ctx context.Context, ref formats.RepoRef) (discover.Upstream, error) {
	return h.newBackgroundUpstream(ctx, ref, backgroundRun{})
}

// CheckFillUpstream is [Host.BackgroundUpstream] for the fill a name server queues for the shadowing check (R-REPO-048): the read of
// Helm's and CRAN's index, the parse of Debian's and RPM's. A remote that is stored disabled is read where a try of the change that
// enables it recorded the stored version for it, for as long as the record holds (repository.ForCheckFill, Q-REPO-142090); without a
// record it is refused as every other run's.
func (h *Host) CheckFillUpstream(ctx context.Context, ref formats.RepoRef) (discover.Upstream, error) {
	return h.newBackgroundUpstream(ctx, ref, backgroundRun{checkFill: true})
}

// BackgroundUpstreamIgnoringYield is [Host.BackgroundUpstream] for a run a client's download waits for, the background fetch of a
// remote's signatures that a gated download asks for (signatures.md R-SIG-067, Q-SIG-501): its requests ignore the signal mirror_yield,
// which would hold them back for 30 s after a client's fetch of the same remote (R-REPO-055). Everything else is a background run's.
func (h *Host) BackgroundUpstreamIgnoringYield(ctx context.Context, ref formats.RepoRef) (discover.Upstream, error) {
	return h.newBackgroundUpstream(ctx, ref, backgroundRun{ignoresYield: true})
}

// backgroundRun is what sets a run apart from a plain one of [Host.BackgroundUpstream].
type backgroundRun struct{ ignoresYield, checkFill bool }

func (h *Host) newBackgroundUpstream(ctx context.Context, ref formats.RepoRef, run backgroundRun) (discover.Upstream, error) {
	eng, ok := h.o.Engine.(MirrorEngine)
	if !ok {
		return nil, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This process has no remote engine for background fetches.")
	}
	if h.o.Repos == nil {
		return nil, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This process has no repository reader for background fetches.")
	}
	repo, err := h.o.Repos.ByID(ctx, ref.ID)
	if err == nil && run.checkFill {
		repo, err = repository.ForCheckFill(ctx, h.o.Repos, repo)
	}
	if err != nil {
		return nil, err
	}
	m := &MirrorHost{h: h, e: eng}
	rem, err := proxy.NewRemote(repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	var hostsOf func(*url.URL) []string
	if lister, ok := m.Lister(repo.Format); ok {
		hostsOf = lister.MirrorHosts
	}
	share := proxy.BackgroundShare(rem.Settings.Limits.MaxConcurrentFetches, rem.Settings.Mirror.Concurrency)
	jobID, _ := ctx.Value(jobKey{}).(string)
	pu, err := m.newPassUpstream(repo, rem, mirror.Pass{JobID: jobID, Ceiling: share, IgnoresYield: run.ignoresYield}, hostsOf)
	if err != nil {
		return nil, err
	}
	b := newBackground(pu, mirror.NewWindow(nil, nil, share))
	b.checkFill = run.checkFill
	return b, nil
}

// backgroundUpstream is a pass's upstream whose requests go through a window of the run's own, and which goes on with the stored version of
// the repository (Q-REPO-8400):
//
//	request ──▶ window ──▶ passUpstream of version n ──▶ mirror.ErrRepositoryChanged
//	   ▲                                                        │ repository.ReadStored
//	   └── once more, with the passUpstream of version n+1 ◀────┤ a remote that still runs
//	                              the run's request ends with ◀──┘ gone, being deleted, disabled, no remote any more
//
// A request that names an address (Get, Head) is repeated only while the upstream's URL is the same: a caller read the address from the
// one before. Its error stays mirror.ErrRepositoryChanged, and the caller starts again from the new Base ([backgroundUpstream.fromStart]).
type backgroundUpstream struct {
	win *mirror.Window
	// ends reports a repository the run would not have started with, beside those no run starts with; nil reports none.
	ends func(repository.Repository) bool
	// checkFill is a run of [Host.CheckFillUpstream]: the repository read again is taken as at its start.
	checkFill bool

	cur atomic.Pointer[passUpstream]
	mu  sync.Mutex // held while the repository is read again
}

func newBackground(u *passUpstream, w *mirror.Window) *backgroundUpstream {
	b := &backgroundUpstream{win: w}
	b.cur.Store(u)
	return b
}

// now is the upstream of the version of the repository the run goes on with.
func (b *backgroundUpstream) now() *passUpstream { return b.cur.Load() }

// errRunOver is wrapped by the error of a request whose repository, read again, is one the run would not have started with.
var errRunOver = errors.New("formathost: the repository of the run runs no more")

// renewed is the upstream of the repository as it is stored now, for a request that was refused with held.
func (b *backgroundUpstream) renewed(ctx context.Context, held *passUpstream) (*passUpstream, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if u := b.now(); u != held {
		return u, nil // another request of the run read it already
	}
	if held.m.h.o.Repos == nil {
		return held, nil
	}
	repo, err := repository.ReadStored(ctx, held.m.h.o.Repos, held.repo.NumericID(), held.repo.Version)
	if err == nil && b.checkFill {
		repo, err = repository.ForCheckFill(ctx, held.m.h.o.Repos, repo)
	}
	switch {
	case errs.KindOf(err) == errs.NotFound:
		return nil, fmt.Errorf("%w: %w", errRunOver, err)
	case err != nil:
		return nil, err
	case repo.Lifecycle == repository.Deleting:
		return nil, fmt.Errorf("%w: %w", errRunOver, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "The repository is being deleted."))
	case repo.Disabled:
		return nil, fmt.Errorf("%w: %w", errRunOver, errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled."))
	case repo.Version == held.repo.Version:
		return held, nil
	}
	u, err := held.with(repo)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRunOver, err)
	}
	if b.ends != nil && b.ends(repo) {
		return nil, fmt.Errorf("%w: %w", errRunOver, errs.E(errs.Conflict, errs.CodeConflict, "The settings of the repository no longer allow the run."))
	}
	b.cur.Store(u)
	return u, nil
}

// do sends one request of the run through the window with the upstream in force, and once more with that of the stored version for each
// version it was refused for. addressed is a request for an address of the upstream. The run gives back what it was handed last before it
// waits for the window (Q-ARCH-192350).
func (b *backgroundUpstream) do(ctx context.Context, addressed bool, fn func(context.Context, *passUpstream) error) error {
	workmem.Last(ctx).Release()
	u, again := b.now(), false
	for {
		err := b.win.Do(ctx, func(c context.Context) error { return fn(c, u) })
		if !errors.Is(err, mirror.ErrRepositoryChanged) || ctx.Err() != nil {
			return err
		}
		n, rerr := b.renewed(ctx, u)
		switch {
		case rerr != nil:
			return rerr
		case addressed && !n.sameAddress(u):
			return err
		case n == u && again:
			return err // the stored version is the one refused twice: nothing more to read
		}
		again, u = n == u, n
	}
}

// fromStart runs a step that reads addresses of the upstream and asks for them, and runs it again from its start when the repository's
// upstream URL was changed meanwhile, so that no step goes on with the addresses of the URL before.
func (b *backgroundUpstream) fromStart(ctx context.Context, step func() error) error {
	for {
		began := b.now()
		if err := step(); ctx.Err() != nil || b.now().sameAddress(began) {
			return err
		}
	}
}

var (
	_ discover.Upstream       = (*backgroundUpstream)(nil)
	_ discover.Bounded        = (*backgroundUpstream)(nil)
	_ discover.Hosted         = (*backgroundUpstream)(nil)
	_ discover.Delivering     = (*backgroundUpstream)(nil)
	_ discover.RepositoryIDer = (*backgroundUpstream)(nil)
)

// Base implements [discover.Upstream].
func (b *backgroundUpstream) Base() *url.URL { return b.now().Base() }

// Settings implements [discover.Upstream].
func (b *backgroundUpstream) Settings() json.RawMessage { return b.now().Settings() }

// RepositoryID implements [discover.RepositoryIDer].
func (b *backgroundUpstream) RepositoryID() int64 { return b.now().RepositoryID() }

// Readings is the replica's reading cache ([formats.ReadingsOf]).
func (b *backgroundUpstream) Readings() formats.ReadingCache { return b.now().Readings() }

// ExtraHosts implements [discover.Hosted].
func (b *backgroundUpstream) ExtraHosts() []string { return b.now().ExtraHosts() }

// VersionBounds implements [discover.Bounded].
func (b *backgroundUpstream) VersionBounds() discover.Bounds { return b.now().VersionBounds() }

// Delivers implements [discover.Delivering].
func (b *backgroundUpstream) Delivers(name, version string) bool {
	return b.now().Delivers(name, version)
}

// Get implements [discover.Upstream] through the window.
func (b *backgroundUpstream) Get(ctx context.Context, target *url.URL, accept string, max int64) (res *discover.Response, err error) {
	err = b.do(ctx, true, func(c context.Context, u *passUpstream) (e error) {
		res, e = u.Get(c, target, accept, max)
		return e
	})
	return res, err
}

var _ discover.Header = (*backgroundUpstream)(nil)

// Head implements [discover.Header] through the window.
func (b *backgroundUpstream) Head(ctx context.Context, target *url.URL, accept string) (res *discover.Response, err error) {
	err = b.do(ctx, true, func(c context.Context, u *passUpstream) (e error) {
		res, e = u.Head(c, target, accept)
		return e
	})
	return res, err
}

// Document implements [discover.Upstream] through the window.
func (b *backgroundUpstream) Document(ctx context.Context, path, variant string) (doc []byte, found bool, err error) {
	err = b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		doc, found, e = u.Document(c, path, variant)
		return e
	})
	return doc, found, err
}

var _ discover.Asked = (*backgroundUpstream)(nil)

// AskedDocument implements [discover.Asked] through the window.
func (b *backgroundUpstream) AskedDocument(ctx context.Context, path, variant string) (doc []byte, found bool, asked time.Time, err error) {
	err = b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		doc, found, asked, e = u.AskedDocument(c, path, variant)
		return e
	})
	return doc, found, asked, err
}

var _ discover.Dated = (*backgroundUpstream)(nil)

// DatedDocument implements [discover.Dated] through the window.
func (b *backgroundUpstream) DatedDocument(ctx context.Context, path, variant string) (doc []byte, found, current bool, err error) {
	err = b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		doc, found, current, e = u.DatedDocument(c, path, variant)
		return e
	})
	return doc, found, current, err
}

// Artifact implements [discover.Upstream] through the window.
func (b *backgroundUpstream) Artifact(ctx context.Context, path string, max int64) (body []byte, found bool, err error) {
	err = b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		body, found, e = u.Artifact(c, path, max)
		return e
	})
	return body, found, err
}

var _ discover.Opening = (*backgroundUpstream)(nil)

// Open implements [discover.Opening]: the fill goes through the window, the read of the stored bytes is no request.
func (b *backgroundUpstream) Open(ctx context.Context, path string) (a discover.StoredArtifact, found bool, err error) {
	err = b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		a, found, e = u.Open(c, path)
		return e
	})
	return a, found, err
}

// Background is [Host.BackgroundUpstream] for a repository named by its id: the form the jobs of a format data port call, which hold
// no format types (internal/formatdata/deb).
func (m *MirrorHost) Background(ctx context.Context, repoID int64) (discover.Upstream, error) {
	return m.h.BackgroundUpstream(ctx, formats.RepoRef{ID: repoID})
}

// CheckFill is [Host.CheckFillUpstream] for a repository named by its id.
func (m *MirrorHost) CheckFill(ctx context.Context, repoID int64) (discover.Upstream, error) {
	return m.h.CheckFillUpstream(ctx, formats.RepoRef{ID: repoID})
}

// BackgroundIgnoringYield is [Host.BackgroundUpstreamIgnoringYield] for a repository named by its id: the job signature-fetch's.
func (m *MirrorHost) BackgroundIgnoringYield(ctx context.Context, repoID int64) (discover.Upstream, error) {
	return m.h.BackgroundUpstreamIgnoringYield(ctx, formats.RepoRef{ID: repoID})
}

// StoredDocument reads the metadata document of the repository as the cache holds it, with no request to the upstream and outside the
// run's window (it takes no part of the upstream's budget). found is false when none is stored. It is an optional capability of the
// upstream of a background run: a caller asserts it.
func (b *backgroundUpstream) StoredDocument(ctx context.Context, path, variant string) ([]byte, bool, error) {
	return b.now().stored(ctx, path, variant)
}

// The run of the job signature-fetch detects the documents it reads again (signatures.md R-SIG-026, formats/pypi.md R-PYPI-029's
// Order): a signature document a client read before the file it names (a PyPI provenance before its wheel, npm's attestations before
// the tarball) was detected while no file was there to attach its signatures to, and the run the file's fill queued attaches them. Both
// are optional capabilities of the upstream of a background run, which the job's upstream asserts.
//
//	client: GET f.provenance ──▶ stored, detected: no f, nothing attached
//	fill of f ──▶ queue the run ──▶ DetectedDocument(f.provenance): current or 304, stored by no fill of this run ──▶ detected again ──▶ attached

// DetectedDocument is Document, and a document this call did not store (current, or answered 304) detected again in a transaction of
// its own, as its fill detected it; one the call stored was detected by its fill.
func (b *backgroundUpstream) DetectedDocument(ctx context.Context, path, variant string) ([]byte, bool, error) {
	var (
		doc   *formats.RemoteDocument
		body  []byte
		found bool
	)
	err := b.do(ctx, false, func(c context.Context, u *passUpstream) (e error) {
		doc, body, found, e = u.document(c, path, variant)
		return e
	})
	if err != nil || !found || doc.Status.Stored {
		return body, found, err
	}
	return body, true, b.now().detectAgain(ctx, path, variant, doc, body)
}

// DetectStored reads the stored document with no request and outside the run's window, and detects it again: the run of a remote
// whose fetch is switched off asks the upstream nothing and still attaches what a client's read stored.
func (b *backgroundUpstream) DetectStored(ctx context.Context, path, variant string) ([]byte, bool, error) {
	d, err := b.now().storedDocument(ctx, path, variant)
	if err != nil || !d.found {
		return nil, false, err
	}
	return d.body, true, b.now().detectAgain(ctx, path, variant, d.doc, d.body)
}

// detectAgain records what a stored document carries, as its fill's hook did (adapter.DocumentStored), in a transaction of its own: a
// batch replaces the document's attachments, so a document detected twice attaches its signatures once (R-SIG-004).
func (u *passUpstream) detectAgain(ctx context.Context, path, variant string, doc *formats.RemoteDocument, body []byte) error {
	h := u.m.h
	if h == nil || h.o.Signatures == nil || h.o.Runner == nil {
		return nil
	}
	f, ok := h.o.lookup(u.repo.Format)
	if !ok {
		return nil
	}
	ev := formats.SignatureEvent{
		Origin: formats.OriginFill, Repo: (&formats.Request{Repo: &u.repo}).RepoRef(), Path: formats.Path{Path: path}, Variant: variant,
		MediaType: doc.MediaType, Digests: formats.Digests{SHA256: doc.Digest[:]}, Content: documentContent(body),
	}
	return h.o.Runner.InTx(ctx, func(tx meta.Tx) error { return h.o.recordSignatures(ctx, tx, f, ev, false) })
}

// documentContent is a document's bytes, read already, as a detector reads them.
type documentContent []byte

func (c documentContent) Size() int64 { return int64(len(c)) }

func (c documentContent) Bytes(max int64) ([]byte, error) {
	if int64(len(c)) > max {
		return nil, fmt.Errorf("signatures: the content is %d bytes, more than %d", len(c), max)
	}
	return c, nil
}

func (c documentContent) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(c), nil }
