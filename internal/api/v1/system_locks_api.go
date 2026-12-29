package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The lock diagnostics (operations-and-observability.md R-OPS-026, api-and-ui.md R-API-045): the PostgreSQL advisory locks of
// Quader's categories, read in one transaction on the request pool by internal/cluster, for settings:read.

// LockReader reads the advisory locks; the composition root's implements it over the request pool (cluster.ListLocks).
type LockReader interface {
	Locks(ctx context.Context, category string) (cluster.LockSnapshot, error)
}

// ListSystemLocks implements GET /api/v1/system/locks (R-OPS-026).
func (s *Server) ListSystemLocks(w http.ResponseWriter, r *http.Request, params gen.ListSystemLocksParams) {
	if s.o.Locks == nil {
		httpserver.Problem(w, r, unavailable("The lock diagnostics"))
		return
	}
	category := ""
	if params.Category != nil {
		if !params.Category.Valid() {
			httpserver.Problem(w, r, refusedParam(errs.NotOneOf("category",
				"lease", "migration", "config", "repository", "deb_remote_coordinates", "deb_remote_directory", "go_module_fold", "repository_settings")))
			return
		}
		category = string(*params.Category)
	}
	snap, err := s.o.Locks.Locks(r.Context(), category)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listSystemLocks"))
		return
	}
	out := gen.LockList{SnapshotAt: snap.SnapshotAt, Items: make([]gen.Lock, len(snap.Items))}
	for i, it := range snap.Items {
		out.Items[i] = gen.Lock{
			Category: gen.LockCategory(it.Category), Key: it.Key, Pid: int(it.PID), Granted: it.Granted,
			Replica: optString(it.Replica), Class: optString(it.Class),
			HeldSince: optTime(it.HeldSince), WaitStart: optTime(it.WaitStart),
		}
	}
	writeJSON(w, r, http.StatusOK, out)
}
