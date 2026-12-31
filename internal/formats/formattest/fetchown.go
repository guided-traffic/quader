package formattest

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// fetchOwn is [formats.RemoteFetcher].FetchOwn of a fake over its own Artifact: a plain GET of the file into a buffer, at most keep bytes
// of it handed out, with the errors of the host's (formathost).
func fetchOwn(ctx context.Context, r interface {
	Artifact(ctx context.Context, rq *formats.Request, p formats.Path, expected formats.Digests, w http.ResponseWriter) error
}, rq *formats.Request, p formats.Path, d formats.Digests, keep int64,
) ([]byte, error) {
	own := *rq
	if rq.Request != nil {
		own.Request = rq.Clone(ctx)
		own.Method = http.MethodGet
		for _, name := range []string{"Range", "If-Range", "If-None-Match", "If-Match", "If-Modified-Since", "If-Unmodified-Since"} {
			own.Header.Del(name)
		}
	}
	w := &memBody{h: http.Header{}}
	if err := r.Artifact(ctx, &own, p, d, w); err != nil {
		return nil, err
	}
	switch {
	case w.status != http.StatusOK:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The file could not be read.", errs.WithCause(formats.ErrOwnFetchCut))
	case keep == 0:
		return nil, nil
	case int64(len(w.body)) > keep:
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The file is too long.", errs.WithCause(formats.ErrOwnFetchTooLong))
	}
	return w.body, nil
}

// memBody is a response in memory.
type memBody struct {
	h      http.Header
	status int
	body   []byte
}

func (w *memBody) Header() http.Header { return w.h }

func (w *memBody) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *memBody) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	w.body = append(w.body, b...)
	return len(b), nil
}

// FetchOwn answers the file's bytes as Artifact would send them, and notes "own <path>".
func (m *MemRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	m.ask("own " + p.Path)
	return fetchOwn(ctx, memFile{m}, rq, p, d, keep)
}

// memFile is the MemRemote's Artifact without its note.
type memFile struct{ m *MemRemote }

func (f memFile) Artifact(_ context.Context, _ *formats.Request, p formats.Path, _ formats.Digests, w http.ResponseWriter) error {
	return f.m.file(p, w)
}
