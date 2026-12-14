package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/maintenance"
)

// Tests of the deletion pause's two operations (ha-and-helm.md R-HA-025, backup-and-restore.md Q-BAK-130) over an in-memory pause. The SQL
// behind maintenance.Deletions, its audit event and the record a restore writes run against PostgreSQL in
// test/integration/backup (TestR_BAK_025_RestoreOntoAnExistingBlobStore).

// memPause is the pause in memory; it records who resumed it.
type memPause struct {
	p      maintenance.Pause
	actors []audit.Actor
	refuse error // the resume's refusal, as maintenance.Deletions returns it
}

func (m *memPause) State(context.Context) (maintenance.Pause, error) { return m.p, nil }

func (m *memPause) ResumeAs(_ context.Context, actor audit.Actor, _ audit.Source) (maintenance.Pause, error) {
	if m.refuse != nil {
		return maintenance.Pause{}, m.refuse
	}
	out := m.p
	out.Set, out.Changed = false, m.p.Set
	if m.p.Set {
		m.actors = append(m.actors, actor)
	}
	m.p = maintenance.Pause{}
	return out, nil
}

func TestR_HA_025_DeletionPauseOperations(t *testing.T) {
	val := newValidator(t)
	env := func(t *testing.T, m *memPause, access Access) setup {
		t.Helper()
		s := newSetup(t, func(o *Options) {
			if m != nil {
				o.Deletions = m
			}
			if access != nil {
				o.Access = access
			}
		}, authed)
		s.handler = val.Handler(t, s.handler)
		return s
	}
	post := func(s setup, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		return w
	}
	const get, resume = "/api/v1/system/maintenance/deletions", "/api/v1/system/maintenance/deletions/resume"
	reason := "restore of backup 20261206T020000Z-4f1c onto existing blob stores (R-BAK-025)"
	paused := func() *memPause {
		return &memPause{p: maintenance.Pause{
			Set: true, At: "2026-12-07T09:12:40.123456Z", Reason: reason,
			Restore: &maintenance.Restore{BackupID: "20261206T020000Z-4f1c", Orphans: 1284, OrphanBytes: 7340032000},
		}}
	}

	t.Run("R-HA-025 a pause that is not set is only paused: false", func(t *testing.T) {
		w := env(t, &memPause{}, nil).get(get)
		if w.Code != 200 || w.Body.String() != `{"paused":false}`+"\n" {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})

	t.Run("R-HA-025 R-BAK-025 a restore's pause says since when, why and what waits for the orphan sweep", func(t *testing.T) {
		w := env(t, paused(), nil).get(get)
		var got gen.DeletionPause
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
			t.Fatalf("%d %s %v", w.Code, w.Body.String(), err)
		}
		if !got.Paused || got.Since == nil || got.Since.Format("15:04:05") != "09:12:40" || got.Reason == nil || *got.Reason != reason {
			t.Errorf("pause %+v", got)
		}
		if r := got.Restore; r == nil || r.BackupId != "20261206T020000Z-4f1c" || r.Orphans != 1284 || r.OrphanBytes != 7340032000 {
			t.Errorf("restore %+v", got.Restore)
		}
	})

	t.Run("R-HA-025 a pause set by hand with a time that is not RFC 3339 is paused without since", func(t *testing.T) {
		w := env(t, &memPause{p: maintenance.Pause{Set: true, At: "2026-12-07 09:12:40+00", Reason: "drill"}}, nil).get(get)
		if w.Code != 200 || w.Body.String() != `{"paused":true,"reason":"drill"}`+"\n" {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	})

	t.Run("R-HA-025 the resume ends the pause as the calling administrator and says what it ended; a second one resumes nothing", func(t *testing.T) {
		m := paused()
		s := env(t, m, nil)
		w := post(s, resume)
		var got gen.DeletionsResumed
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
			t.Fatalf("%d %s %v", w.Code, w.Body.String(), err)
		}
		if !got.Resumed || got.Since == nil || got.Reason == nil || *got.Reason != reason {
			t.Errorf("resumed %+v", got)
		}
		if len(m.actors) != 1 || m.actors[0].Name != "alice" || m.actors[0].Kind != "user" {
			t.Errorf("audited as %+v, want the caller", m.actors)
		}
		if w := post(s, resume); w.Code != 200 || w.Body.String() != `{"resumed":false}`+"\n" {
			t.Errorf("a second resume: %d %s", w.Code, w.Body.String())
		}
		if w := s.get(get); w.Body.String() != `{"paused":false}`+"\n" {
			t.Errorf("after the resume: %s", w.Body.String())
		}
	})

	t.Run("R-BAK-025 while an installation the restore replaced still signals, the pause lists it and the resume answers 409; without an answer from the store, 503", func(t *testing.T) {
		seen := maintenance.Predecessor{Connection: "primary", Incarnation: "inc-old", SeenAt: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)}
		m := paused()
		m.p.Predecessors = []maintenance.Predecessor{seen}
		m.refuse = &maintenance.PredecessorError{Seen: m.p.Predecessors}
		s := env(t, m, nil)
		var got gen.DeletionPause
		if w := s.get(get); json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Predecessors == nil || len(*got.Predecessors) != 1 ||
			(*got.Predecessors)[0].Connection != "primary" || !(*got.Predecessors)[0].SeenAt.Equal(seen.SeenAt) {
			t.Errorf("pause %d %s", w.Code, w.Body.String())
		}
		if w := post(s, resume); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"predecessor_running"`) {
			t.Errorf("resume: %d %s", w.Code, w.Body.String())
		}
		m.refuse = fmt.Errorf("%w: store down", maintenance.ErrPredecessorsUnread)
		if w := post(s, resume); w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "store down") {
			t.Errorf("resume without an answer: %d %s", w.Code, w.Body.String())
		}
		if len(m.actors) != 0 {
			t.Error("a refused resume was recorded")
		}
	})

	t.Run("R-HA-025 a caller without the permission gets 403 and reaches neither operation", func(t *testing.T) {
		m := paused()
		s := env(t, m, denyAccess{})
		if w := s.get(get); w.Code != http.StatusForbidden {
			t.Errorf("read: %d %s", w.Code, w.Body.String())
		}
		if w := post(s, resume); w.Code != http.StatusForbidden {
			t.Errorf("resume: %d %s", w.Code, w.Body.String())
		}
		if !m.p.Set || len(m.actors) != 0 {
			t.Error("a refused caller resumed deletions")
		}
	})

	t.Run("R-HA-025 a replica without the pause answers 503", func(t *testing.T) {
		s := env(t, nil, nil)
		if w := s.get(get); w.Code != http.StatusServiceUnavailable {
			t.Errorf("read: %d", w.Code)
		}
		if w := post(s, resume); w.Code != http.StatusServiceUnavailable {
			t.Errorf("resume: %d", w.Code)
		}
	})
}
