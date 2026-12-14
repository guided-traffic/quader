package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// The installation-wide cache flush (operations-and-observability.md R-OPS-047): an instance administrator's synchronous action, no
// screen offers it (Q-UI-2099).

// CacheFlusher flushes the installation's caches; *sysstate.CacheFlush implements it.
type CacheFlusher interface {
	Flush(ctx context.Context, c sysstate.Caller, req sysstate.FlushRequest) (sysstate.FlushResult, error)
}

// cacheFlushBody is the optional body; an absent member is true.
type cacheFlushBody struct {
	InProcess *bool `json:"inProcess"`
	Negative  *bool `json:"negative"`
}

// FlushCaches implements POST /api/v1/system/caches/flush; the system role admin was decided by the shared step, and
// system.caches_flushed is written as the caller in the transaction of the flush.
func (s *Server) FlushCaches(w http.ResponseWriter, r *http.Request) {
	if s.o.CacheFlush == nil {
		httpserver.Problem(w, r, unavailable("The cache flush"))
		return
	}
	req, err := s.readCacheFlush(w, r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	res, err := s.o.CacheFlush.Flush(r.Context(), s.sysCaller(r), req)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.flushCaches"))
		return
	}
	writeJSON(w, r, http.StatusOK, gen.CacheFlushResult{InProcess: res.InProcess, NegativeRepositories: res.NegativeRepositories})
}

// readCacheFlush reads the optional body: none flushes both.
func (s *Server) readCacheFlush(w http.ResponseWriter, r *http.Request) (sysstate.FlushRequest, error) {
	req := sysstate.FlushRequest{InProcess: true, Negative: true}
	body, err := readOptionalBody(w, r, s.bodyLimit())
	if err != nil || body == nil {
		return req, err
	}
	if err := requireJSON(r, MediaJSON); err != nil {
		return req, err
	}
	var b cacheFlushBody
	if err := StrictUnmarshal(body, &b); err != nil {
		return req, err
	}
	if b.InProcess != nil {
		req.InProcess = *b.InProcess
	}
	if b.Negative != nil {
		req.Negative = *b.Negative
	}
	return req, nil
}
