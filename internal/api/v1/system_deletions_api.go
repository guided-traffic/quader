package v1

import (
	"context"
	"errors"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/maintenance"
)

// The deletion pause (ha-and-helm.md R-HA-025) on Settings › Storage, D-R1 of the restore onto existing blob stores (backup-and-restore.md
// R-BAK-025, Q-BAK-130): every holder of settings:read sees it, an instance administrator ends it. The CLI's
// `quader admin maintenance resume-deletions` does the same through the same package.

// DeletionPause reads and ends the deletion pause; *maintenance.Deletions implements it.
type DeletionPause interface {
	State(ctx context.Context) (maintenance.Pause, error)
	ResumeAs(ctx context.Context, actor audit.Actor, src audit.Source) (maintenance.Pause, error)
}

func deletionPauseBody(p maintenance.Pause) gen.DeletionPause {
	out := gen.DeletionPause{Paused: p.Set}
	if !p.Set {
		return out
	}
	out.Since = optTime(p.Since())
	if p.Reason != "" {
		out.Reason = &p.Reason
	}
	if r := p.Restore; r != nil {
		out.Restore = &gen.DeletionPauseRestore{BackupId: r.BackupID, Orphans: r.Orphans, OrphanBytes: r.OrphanBytes}
	}
	if len(p.Predecessors) > 0 {
		list := make([]gen.DeletionPausePredecessor, 0, len(p.Predecessors))
		for _, s := range p.Predecessors {
			list = append(list, gen.DeletionPausePredecessor{Connection: s.Connection, Incarnation: s.Incarnation, SeenAt: s.SeenAt.UTC()})
		}
		out.Predecessors = &list
	}
	return out
}

// GetDeletionPause implements GET /api/v1/system/maintenance/deletions; settings:read was decided by the shared step.
func (s *Server) GetDeletionPause(w http.ResponseWriter, r *http.Request) {
	if s.o.Deletions == nil {
		httpserver.Problem(w, r, unavailable("The deletion pause"))
		return
	}
	p, err := s.o.Deletions.State(r.Context())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getDeletionPause"))
		return
	}
	writeJSON(w, r, http.StatusOK, deletionPauseBody(p))
}

// ResumeDeletions implements POST /api/v1/system/maintenance/deletions/resume; the system role admin was decided by the shared step,
// and system.deletions_resumed is written as the caller in the transaction of the change.
func (s *Server) ResumeDeletions(w http.ResponseWriter, r *http.Request) {
	if s.o.Deletions == nil {
		httpserver.Problem(w, r, unavailable("The deletion pause"))
		return
	}
	c := s.sysCaller(r)
	p, err := s.o.Deletions.ResumeAs(r.Context(), c.Actor, c.Source)
	var running *maintenance.PredecessorError
	if errors.As(err, &running) {
		httpserver.Problem(w, r, errs.E(errs.Conflict, errs.CodePredecessorRunning, running.Error(), errs.WithOp("api.resumeDeletions")))
		return
	}
	if errors.Is(err, maintenance.ErrPredecessorsUnread) {
		httpserver.Problem(w, r, errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The object store did not answer whether an installation a restore replaced still runs; deletions stay paused. Try again.",
			errs.WithOp("api.resumeDeletions"), errs.WithCause(err)))
		return
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.resumeDeletions"))
		return
	}
	out := gen.DeletionsResumed{Resumed: p.Changed}
	if p.Changed {
		out.Since = optTime(p.Since())
		if p.Reason != "" {
			out.Reason = &p.Reason
		}
	}
	writeJSON(w, r, http.StatusOK, out)
}
