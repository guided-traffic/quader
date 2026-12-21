package formathost

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/proxy"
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
// use it: the parse of a remote's indexes (R-DEB-023), the fetch of the release documents a virtual repository's build merges
// (R-DEB-026).
//
// What differs from a pass: the run has a window of its own, which starts at 1 and is held below the repository's background share
// (mirror.Window); a rate-limit answer waits inside the call, and a wait longer than mirror.LongWait ends the run with a
// *mirror.DeferredError for the job to retry at its time. An error of the engine is the one a pass's plan would see (mirror.Host).
// An artifact it stores is counted by no pass. The repository is read by its id (a move does not change it) and must be a remote
// repository. The upstream is for one run; the run's goroutines may share it.
func (h *Host) BackgroundUpstream(ctx context.Context, ref formats.RepoRef) (discover.Upstream, error) {
	return h.newBackgroundUpstream(ctx, ref, false)
}

// BackgroundUpstreamIgnoringYield is [Host.BackgroundUpstream] for a run a client's download waits for, the background fetch of a
// remote's signatures that a gated download asks for (signatures.md R-SIG-067, Q-SIG-501): its requests ignore the signal mirror_yield,
// which would hold them back for 30 s after a client's fetch of the same remote (R-REPO-055). Everything else is a background run's.
func (h *Host) BackgroundUpstreamIgnoringYield(ctx context.Context, ref formats.RepoRef) (discover.Upstream, error) {
	return h.newBackgroundUpstream(ctx, ref, true)
}

func (h *Host) newBackgroundUpstream(ctx context.Context, ref formats.RepoRef, ignoresYield bool) (discover.Upstream, error) {
	eng, ok := h.o.Engine.(MirrorEngine)
	if !ok {
		return nil, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This process has no remote engine for background fetches.")
	}
	if h.o.Repos == nil {
		return nil, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "This process has no repository reader for background fetches.")
	}
	repo, err := h.o.Repos.ByID(ctx, ref.ID)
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
	pu, err := m.newPassUpstream(repo, rem, mirror.Pass{JobID: jobID, Ceiling: share, IgnoresYield: ignoresYield}, hostsOf)
	if err != nil {
		return nil, err
	}
	return &backgroundUpstream{passUpstream: pu, win: mirror.NewWindow(nil, nil, share)}, nil
}

// backgroundUpstream is a pass's upstream whose requests go through a window of the run's own.
type backgroundUpstream struct {
	*passUpstream
	win *mirror.Window
}

var (
	_ discover.Upstream = (*backgroundUpstream)(nil)
	_ discover.Bounded  = (*backgroundUpstream)(nil)
)

// Get implements [discover.Upstream] through the window.
func (b *backgroundUpstream) Get(ctx context.Context, target *url.URL, accept string, max int64) (res *discover.Response, err error) {
	err = b.win.Do(ctx, func(c context.Context) (e error) {
		res, e = b.passUpstream.Get(c, target, accept, max)
		return e
	})
	return res, err
}

var _ discover.Header = (*backgroundUpstream)(nil)

// Head implements [discover.Header] through the window.
func (b *backgroundUpstream) Head(ctx context.Context, target *url.URL, accept string) (res *discover.Response, err error) {
	err = b.win.Do(ctx, func(c context.Context) (e error) {
		res, e = b.passUpstream.Head(c, target, accept)
		return e
	})
	return res, err
}

// Document implements [discover.Upstream] through the window.
func (b *backgroundUpstream) Document(ctx context.Context, path, variant string) (doc []byte, found bool, err error) {
	err = b.win.Do(ctx, func(c context.Context) (e error) {
		doc, found, e = b.passUpstream.Document(c, path, variant)
		return e
	})
	return doc, found, err
}

// Artifact implements [discover.Upstream] through the window.
func (b *backgroundUpstream) Artifact(ctx context.Context, path string, max int64) (body []byte, found bool, err error) {
	err = b.win.Do(ctx, func(c context.Context) (e error) {
		body, found, e = b.passUpstream.Artifact(c, path, max)
		return e
	})
	return body, found, err
}

var _ discover.Opening = (*backgroundUpstream)(nil)

// Open implements [discover.Opening]: the fill goes through the window, the read of the stored bytes is no request.
func (b *backgroundUpstream) Open(ctx context.Context, path string) (a discover.StoredArtifact, found bool, err error) {
	err = b.win.Do(ctx, func(c context.Context) (e error) {
		a, found, e = b.passUpstream.Open(c, path)
		return e
	})
	return a, found, err
}

// Background is [Host.BackgroundUpstream] for a repository named by its id: the form the jobs of a format data port call, which hold
// no format types (internal/formatdata/deb).
func (m *MirrorHost) Background(ctx context.Context, repoID int64) (discover.Upstream, error) {
	return m.h.BackgroundUpstream(ctx, formats.RepoRef{ID: repoID})
}

// BackgroundIgnoringYield is [Host.BackgroundUpstreamIgnoringYield] for a repository named by its id: the job signature-fetch's.
func (m *MirrorHost) BackgroundIgnoringYield(ctx context.Context, repoID int64) (discover.Upstream, error) {
	return m.h.BackgroundUpstreamIgnoringYield(ctx, formats.RepoRef{ID: repoID})
}

// StoredDocument reads the metadata document of the repository as the cache holds it, with no request to the upstream and outside the
// run's window (it takes no part of the upstream's budget). found is false when none is stored. It is an optional capability of the
// upstream of a background run: a caller asserts it.
func (b *backgroundUpstream) StoredDocument(ctx context.Context, path, variant string) ([]byte, bool, error) {
	return b.stored(ctx, path, variant)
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
	err := b.win.Do(ctx, func(c context.Context) (e error) {
		doc, body, found, e = b.document(c, path, variant)
		return e
	})
	if err != nil || !found || doc.Status.Stored {
		return body, found, err
	}
	return body, true, b.detectAgain(ctx, path, variant, doc, body)
}

// DetectStored reads the stored document with no request and outside the run's window, and detects it again: the run of a remote
// whose fetch is switched off asks the upstream nothing and still attaches what a client's read stored.
func (b *backgroundUpstream) DetectStored(ctx context.Context, path, variant string) ([]byte, bool, error) {
	doc, body, found, err := b.storedDocument(ctx, path, variant)
	if err != nil || !found {
		return nil, false, err
	}
	return body, true, b.detectAgain(ctx, path, variant, doc, body)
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
