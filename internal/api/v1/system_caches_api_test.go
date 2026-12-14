package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// Tests of POST /api/v1/system/caches/flush (R-OPS-047) over a recording flusher: the optional body, the role and the answer. The flush
// itself is TestR_OPS_047 of internal/sysstate and of test/integration/proxy. Unit tier, milliseconds, no data.

// memFlusher records the requests it was given.
type memFlusher struct {
	reqs    []sysstate.FlushRequest
	callers []sysstate.Caller
}

func (m *memFlusher) Flush(_ context.Context, c sysstate.Caller, req sysstate.FlushRequest) (sysstate.FlushResult, error) {
	m.reqs, m.callers = append(m.reqs, req), append(m.callers, c)
	out := sysstate.FlushResult{InProcess: req.InProcess}
	if req.Negative {
		out.NegativeRepositories = 12
	}
	return out, nil
}

func TestR_OPS_047_TheCacheFlushOperation(t *testing.T) {
	val := newValidator(t)
	env := func(t *testing.T, m *memFlusher, access Access) setup {
		t.Helper()
		s := newSetup(t, func(o *Options) {
			o.API.Config.MaxRequestBodyBytes = config.KiB
			if m != nil {
				o.CacheFlush = m
			}
			if access != nil {
				o.Access = access
			}
		}, authed)
		s.handler = val.Handler(t, s.handler)
		return s
	}
	post := func(s setup, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/system/caches/flush", strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		s.handler.ServeHTTP(w, r)
		return w
	}

	t.Run("R-OPS-047 without a body both parts are flushed, as the calling administrator", func(t *testing.T) {
		m := &memFlusher{}
		w := post(env(t, m, nil), "")
		if w.Code != 200 || w.Body.String() != `{"inProcess":true,"negativeRepositories":12}`+"\n" {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if len(m.reqs) != 1 || m.reqs[0] != (sysstate.FlushRequest{InProcess: true, Negative: true}) || m.callers[0].Actor.Name != "alice" {
			t.Fatalf("%+v %+v", m.reqs, m.callers)
		}
	})

	t.Run("R-OPS-047 an absent member is true and a false one is left out", func(t *testing.T) {
		m := &memFlusher{}
		w := post(env(t, m, nil), `{"negative":false}`)
		if w.Code != 200 || w.Body.String() != `{"inProcess":true,"negativeRepositories":0}`+"\n" {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if m.reqs[0] != (sysstate.FlushRequest{InProcess: true}) {
			t.Fatalf("%+v", m.reqs[0])
		}
	})

	t.Run("R-OPS-047 an unknown member is refused before the flush", func(t *testing.T) {
		m := &memFlusher{}
		if w := post(env(t, m, nil), `{"valkey":true}`); w.Code != http.StatusBadRequest || len(m.reqs) != 0 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})

	t.Run("R-OPS-047 a caller who is no administrator gets 403 and flushes nothing", func(t *testing.T) {
		m := &memFlusher{}
		if w := post(env(t, m, denyAccess{}), ""); w.Code != http.StatusForbidden || len(m.reqs) != 0 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})

	t.Run("R-OPS-047 a replica without the flush answers 503", func(t *testing.T) {
		if w := post(env(t, nil, nil), ""); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("%d", w.Code)
		}
	})
}
