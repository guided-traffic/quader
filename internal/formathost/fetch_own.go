package formathost

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/proxy"
)

// audience is who reads the file an artifact's request is answered with.
type audience uint8

const (
	toClient audience = iota // the client's response, a download
	toFormat                 // the format, which fetched the file for itself ([remote.FetchOwn])
	toStore                  // nobody: the format wants the file stored and keeps none of its bytes (FetchOwn with keep 0)
)

// FetchOwn implements [formats.RemoteFetcher]: [remote.artifact] into a writer of the host's, for a plain GET of the file. The engine ends
// an answer that has begun with http.ErrAbortHandler, which would cut the client's response here; it is this call's error instead.
func (r *remote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, expected formats.Digests, keep int64) (_ []byte, err error) {
	if proxy.AttemptLogOf(ctx) == nil { // the engine writes the reason of a cut there
		ctx = proxy.WithAttemptLog(ctx)
		proxy.AttemptLogOf(ctx).Begin()
	}
	defer func() {
		if e := recover(); e != nil {
			if cut, ok := e.(error); !ok || !errors.Is(cut, http.ErrAbortHandler) {
				panic(e)
			}
			err = ownFetchFailed(p, errors.Join(formats.ErrOwnFetchCut, proxy.AttemptLogOf(ctx).Cut()))
		}
	}()
	own := *rq
	own.Request = plainGet(ctx, rq.Request)
	w, to := &ownBody{h: http.Header{}, keep: keep}, toFormat
	if keep == 0 {
		to = toStore
	}
	if err := r.artifact(ctx, &own, p, expected, w, to); err != nil {
		return nil, err
	}
	switch {
	case w.status != 0 && w.status != http.StatusOK: // none written is 200, as for every handler
		return nil, ownFetchFailed(p, fmt.Errorf("%w: the answer is %d", formats.ErrOwnFetchCut, w.status))
	case w.over:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
			"The upstream's file "+p.Path+" is larger than "+strconv.FormatInt(keep, 10)+" bytes, the most Quader reads of it.",
			errs.WithBound(errs.BoundUpstreamDocumentBytes, keep, keep+1), errs.WithCause(formats.ErrOwnFetchTooLong))
	}
	return w.body, nil
}

func ownFetchFailed(p formats.Path, cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's file "+p.Path+" could not be read.", errs.WithCause(cause))
}

// plainGet is the request of an own fetch: the client's as a GET of the whole file, without its range and its conditions.
func plainGet(ctx context.Context, r *http.Request) *http.Request {
	hr := r.Clone(ctx)
	hr.Method = http.MethodGet
	for _, name := range []string{"Range", "If-Range", "If-None-Match", "If-Match", "If-Modified-Since", "If-Unmodified-Since"} {
		hr.Header.Del(name)
	}
	return hr
}

// ownBody is the answer of an own fetch: its status and at most keep bytes of its body. The rest is let go, so that the engine stores the
// whole file.
type ownBody struct {
	h      http.Header
	status int
	keep   int64
	body   []byte
	over   bool // longer than keep, which is not 0
}

func (w *ownBody) Header() http.Header { return w.h }

func (w *ownBody) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *ownBody) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	switch {
	case w.keep == 0 || w.over:
	case int64(len(w.body)+len(b)) > w.keep:
		w.body, w.over = nil, true
	default:
		w.body = append(w.body, b...)
	}
	return len(b), nil
}
