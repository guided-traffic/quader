package ansible

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The answer of docs-blob/ (R-ANS-035). A full answer reads up to 16 MiB of rows or of a stored document, renders them and holds the whole
// document until it is written. Two bounds keep many of them at once from taking the replica (Q-ANS-5392): the replica builds docsSlots
// answers at a time, whoever asks, and what a build and its answer hold is charged to the memory guard. The slot is given back before the
// answer is written, so a client that reads slowly keeps none.
const (
	// docsSlots is the number of docs-blob/ answers a replica builds at a time.
	docsSlots = 4
	// docsBusyWait is how long a request waits for a slot before it is answered 503 server_busy with Retry-After.
	docsBusyWait = 2 * time.Second
	// docsBuildFactor is what a build holds for each byte of its source: the source, the set and the rendered texts. Prose held 3.3 bytes
	// beside the source and markup of nothing but images 12.8 (measured on 2026-12-26 with 6 MB of source).
	docsBuildFactor = 4
)

// docsSource is the documentation of a version before it is read.
type docsSource struct {
	// tag is the validator where it is known without reading, else "": it is computed from the set then.
	tag string
	// size is the size of the source where it is known without reading, else 0: the texts of the set are counted then.
	size int64
	load func(ctx context.Context) (rows.DocSet, bool, error)
}

// rowDocs is the documentation in the rows of the data port: a local repository's.
func rowDocs(st Store, repoID int64, name, ver string) docsSource {
	return docsSource{load: func(ctx context.Context) (rows.DocSet, bool, error) { return st.DocSet(ctx, repoID, name, ver) }}
}

// storedDocs is the documentation of a remote repository, in the upstream's stored document. Its validator is the document's digest with
// the Host's markup policy, so a revalidation reads nothing of the document (Q-ANS-163).
func storedDocs(rq *formats.Request, doc *formats.RemoteDocument) docsSource {
	return docsSource{
		tag: galaxydoc.StoredDocsTag(doc.Digest, rq.Host.Markup().Policy()), size: doc.Size,
		load: func(ctx context.Context) (rows.DocSet, bool, error) {
			set, err := parseStoredDocs(ctx, doc)
			return set, err == nil, err
		},
	}
}

// docsAnswer is a built answer; body is nil when the request holds its validator.
type docsAnswer struct {
	tag     string
	body    []byte
	release func()
}

// serveDocs answers the documentation of a version: 304 to a request that holds the validator, before anything is rendered and, where the
// validator is known beforehand, before anything is read; otherwise the document. The renderer keeps what it rendered, so a full answer
// renders a text once per replica (R-UI-008).
func (f *Format) serveDocs(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name, ver string, src docsSource) error {
	a := docsAnswer{tag: src.tag, release: func() {}}
	if src.tag == "" || !matches(rq.Header.Get("If-None-Match"), src.tag) {
		var err error
		if a, err = f.buildDocs(ctx, rq, name, ver, src); err != nil {
			return err
		}
	}
	defer a.release()
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("ETag", a.tag)
	if a.body == nil {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(a.body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(a.body)
	}
	return nil
}

// buildDocs reads and renders the documentation in one of the replica's slots. The answer it returns stays charged to the memory guard
// until its release. A Host without a renderer fails the request: nothing unrendered is served.
func (f *Format) buildDocs(ctx context.Context, rq *formats.Request, name, ver string, src docsSource) (docsAnswer, error) {
	leave, err := f.replicaOf(rq.Host).docsSlot(ctx, docsBusyWait)
	if err != nil {
		return docsAnswer{}, err
	}
	defer leave()
	charged, err := workmem.Charge(ctx, docsBuildFactor*src.size)
	if err != nil {
		return docsAnswer{}, err
	}
	defer charged()
	set, found, err := src.load(ctx)
	if err != nil {
		return docsAnswer{}, err
	}
	if !found {
		return docsAnswer{}, errNoDocs(name, ver)
	}
	a := docsAnswer{tag: src.tag, release: func() {}}
	if a.tag == "" {
		a.tag = galaxydoc.DocsTag(set, rq.Host.Markup().Policy())
		if matches(rq.Header.Get("If-None-Match"), a.tag) {
			return a, nil
		}
		counted, err := workmem.Charge(ctx, docsBuildFactor*set.TextBytes())
		if err != nil {
			return docsAnswer{}, err
		}
		defer counted()
	}
	body, err := galaxydoc.RenderDocsBlob(set, rq.Host.Markup())
	if err != nil {
		return docsAnswer{}, errs.E(errs.Internal, errs.CodeInternal, "The documentation of the version cannot be rendered on this replica.", errs.WithCause(err))
	}
	if a.release, err = workmem.Charge(ctx, int64(len(body))); err != nil {
		return docsAnswer{}, err
	}
	a.body = body
	return a, nil
}

// docsSlot takes one of the replica's slots of docs-blob/ answers within wait; release gives it back. No slot within wait is 503
// server_busy.
func (r *replica) docsSlot(ctx context.Context, wait time.Duration) (release func(), err error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case r.docs <- struct{}{}:
		return func() { <-r.docs }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy,
			"The replica is building as many documentation answers as it does at a time; retry after the Retry-After period.",
			errs.WithRetryAfter(time.Second))
	}
}
