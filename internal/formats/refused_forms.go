package formats

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// RefusedForms is what the upstreams of a format's remotes refused this replica of a folder's index (formats/conda.md R-CONDA-012,
// formats/alpine.md R-APK-015): an index has more than one form, each at a path of its own, and an upstream may refuse one form with 403
// ([errs.IsUpstreamForbidden]) while it serves another. The format then reads the other one:
//
//	reading for a file          EachFound ─▶ the forms in order; the refusal only when none is found
//	answering for one form      Document  ─▶ absent while other proves that the folder is read, else the refusal
//
// A form passed over so is not asked for again for the remote's cache.notFoundTtlSeconds, at its configuration as it stands. The engine
// keeps no memory of a 403, so without the note every package file would cost a request for the refused form. The note is this replica's
// own observation and never leaves it; another replica asks once for itself. The zero value is ready.
type RefusedForms struct {
	mu sync.Mutex
	// m is when each note ends.
	m map[refusedKey]time.Time
}

// refusedKey names a form of a remote at one version of its configuration: another credential or upstream asks again.
type refusedKey struct {
	repo    string
	version int64
	path    string
}

// maxRefusedForms bounds the notes of a replica: a few hundred kilobytes.
const maxRefusedForms = 4096

func refusedKeyOf(rq *Request, path string) refusedKey {
	return refusedKey{repo: rq.Repo.ID, version: rq.Repo.Version, path: path}
}

// Refused reports whether the form at path of the remote rq addresses is noted as refused. The cache view contacts no upstream, so it
// reads what is stored whatever is noted.
func (r *RefusedForms) Refused(rq *Request, path string) bool {
	if rq.CacheView {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	k := refusedKeyOf(rq, path)
	end, ok := r.m[k]
	if ok && !time.Now().Before(end) {
		delete(r.m, k)
		return false
	}
	return ok
}

// note records that the upstream refused the form at path while another form of its folder is read. A remote that remembers no absence
// (notFoundTtlSeconds 0) remembers no refusal either.
func (r *RefusedForms) note(ctx context.Context, rq *Request, path string) {
	set, ok := rq.Repo.Remote()
	if !ok || set.Cache.NotFoundTTLSeconds <= 0 {
		return
	}
	if r.put(refusedKeyOf(rq, path), time.Duration(set.Cache.NotFoundTTLSeconds)*time.Second) {
		observability.LoggerFrom(ctx).Info("the upstream refuses one form of an index and serves another, which the remote reads",
			"repository", rq.Repo.Name.String(), "path", path, "status", http.StatusForbidden)
	}
}

// put keeps k for ttl and reports whether it was not noted.
func (r *RefusedForms) put(k refusedKey, ttl time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if end, ok := r.m[k]; ok && now.Before(end) {
		return false
	}
	if r.m == nil {
		r.m = map[refusedKey]time.Time{}
	}
	if len(r.m) >= maxRefusedForms {
		for old, end := range r.m {
			if !now.Before(end) || len(r.m) >= maxRefusedForms {
				delete(r.m, old)
			}
		}
	}
	r.m[k] = now.Add(ttl)
	return true
}

// drop forgets k: the upstream answers for it again.
func (r *RefusedForms) drop(k refusedKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.m, k)
}

// ask reads the form at path through the engine. An answer that is no refusal ends its note; a cache view's, a failure and a stale copy
// say nothing of the upstream and leave it.
func (r *RefusedForms) ask(ctx context.Context, rq *Request, path string) (*RemoteDocument, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, Path{Path: path}, "")
	if err == nil && !rq.CacheView && !doc.Stale && !doc.Status.Stale {
		r.drop(refusedKeyOf(rq, path))
	}
	return doc, err
}

// Document is the engine's document of the form of a folder's index at path. Where the upstream refuses it, other says whether another
// form of the folder is read, as the caller needs it ([RemoteDocument.Found], [RemoteDocument.Current]): the form is then absent, a
// negative document, and noted; else the refusal is the answer. An error of other that is no refusal is the answer as it is. A noted form
// is not asked for while other holds.
func (r *RefusedForms) Document(ctx context.Context, rq *Request, path string, other func(context.Context) (bool, error)) (*RemoteDocument, error) {
	header := "quader; hit; detail=negative"
	noted := r.Refused(rq, path)
	var refusal error
	if !noted {
		doc, err := r.ask(ctx, rq, path)
		if !errs.IsUpstreamForbidden(err) {
			return doc, err
		}
		refusal, header = err, ""
		if e, ok := errs.As(err); ok {
			header = e.Headers["Cache-Status"]
		}
	}
	read, err := other(ctx)
	switch {
	case err != nil && !errs.IsUpstreamForbidden(err):
		return nil, err
	case err == nil && read:
		if !noted {
			r.note(ctx, rq, path)
		}
		return &RemoteDocument{Status: CacheStatus{Hit: noted, Negative: true, Detail: "negative", Header: header}}, nil
	case noted:
		return r.ask(ctx, rq, path)
	}
	return nil, refusal
}

// EachFound calls visit with the path and the document of each form of a folder's index at paths the remote has, in their order, until
// visit is done or fails, and reports whether it was done. A read that fails for another reason is visited with its error and no document:
// visit returns the error, or passes the form over. A form the upstream does not have is passed over, and so is one it refuses, which is noted once another
// was found. The first refusal is the answer when none was found; noted forms are asked for again before that.
func (r *RefusedForms) EachFound(ctx context.Context, rq *Request, paths []string, visit func(path string, doc *RemoteDocument, err error) (done bool, _ error)) (bool, error) {
	w := formWalk{r: r, rq: rq, visit: visit}
	var noted []string
	for _, p := range paths {
		if r.Refused(rq, p) {
			noted = append(noted, p)
			continue
		}
		if done, err := w.read(ctx, p); done || err != nil {
			w.settle(ctx)
			return done, err
		}
	}
	for _, p := range noted {
		if w.found {
			break
		}
		if done, err := w.read(ctx, p); done || err != nil {
			w.settle(ctx)
			return done, err
		}
	}
	w.settle(ctx)
	if !w.found {
		return false, w.refusal
	}
	return false, nil
}

// formWalk is one walk of EachFound: what it found and what the upstream refused it.
type formWalk struct {
	r       *RefusedForms
	rq      *Request
	visit   func(string, *RemoteDocument, error) (bool, error)
	found   bool
	refused []string
	refusal error
}

func (w *formWalk) read(ctx context.Context, path string) (bool, error) {
	doc, err := w.r.ask(ctx, w.rq, path)
	switch {
	case errs.IsUpstreamForbidden(err):
		w.refused = append(w.refused, path)
		if w.refusal == nil {
			w.refusal = err
		}
		return false, nil
	case errs.KindOf(err) == errs.NotFound:
		return false, nil
	case err != nil:
		return w.visit(path, nil, err)
	case !doc.Found():
		return false, nil
	}
	w.found = true
	return w.visit(path, doc, nil)
}

// settle notes what was refused, once another form was found.
func (w *formWalk) settle(ctx context.Context) {
	if !w.found {
		return
	}
	for _, p := range w.refused {
		w.r.note(ctx, w.rq, p)
	}
}

// Found reports whether the upstream has the document, or had it when it was stored: a stale copy is found, a negative one is not.
func (d *RemoteDocument) Found() bool {
	return d != nil && !d.Status.Negative && (d.Bytes != nil || d.Open != nil)
}

// Current reports whether the document is what the upstream serves within its period: stored and not expired, or fetched now. A stale copy
// and one the upstream deleted say nothing of the upstream as it is.
func (d *RemoteDocument) Current() bool {
	return d.Found() && !d.Stale && !d.Status.Stale && d.GoneAt.IsZero()
}
