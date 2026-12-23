package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// Which names of a remote's download queue and of its upstream's catalogue a caller is told (remote-curation.md R-CUR-005, Q-CUR-343):
//
//   - a row, and a bulk or a sync of a package: by its name alone, whoever started it and whoever manages the repository;
//   - a read of the index, which names a level: always;
//   - a bulk or a sync of a sub-section: to who reads the whole repository, who manages it and who started it.
//
// What is not shown is answered as what does not exist.

// nameReads decides which names of one repository the caller reads. The zero value reads none.
type nameReads struct {
	acc    *edge.Access
	repo   qname.Repo
	format string
	scope  authz.ReadScope
}

// readsOf classifies the caller's read of the repository. ReadShape is conservative: every token with a scope of its own and every
// endpoint with exposure rules is decided name by name, though it may read them all.
func readsOf(ctx context.Context, acc *edge.Access, repo qname.Repo, format string) (nameReads, error) {
	d, ok := acc.D.(authz.ReadScoper)
	if !ok {
		return nameReads{}, errNoDecisionPoint()
	}
	sc, err := d.ReadScopeOn(ctx, acc.Index(), acc.Subject, qname.Repo{}, []qname.Repo{repo})
	if err != nil {
		return nameReads{}, err
	}
	return nameReads{acc: acc, repo: repo, format: format, scope: sc}, nil
}

// all reports that the caller reads every name, so that nothing is decided one by one.
func (n nameReads) all() bool { return n.scope != nil && n.scope.Shape(n.repo) == authz.ReadAll }

// among returns the names the caller reads. A package is decided as its row in every listing is (authz.ReadScope.MayRead); a format
// without package names has the paths of its files in the queue, which are decided as its listing of files decides them, so that an
// unlisted repository tells none to who reads it by its level (formats/generic.md R-GENERIC-018).
func (n nameReads) among(ctx context.Context, names []string) ([]string, error) {
	if n.scope == nil {
		return nil, nil
	}
	if n.all() || len(names) == 0 {
		return names, nil
	}
	out := make([]string, 0, len(names))
	if !noPackageNames(n.format) {
		for _, name := range names {
			if n.scope.MayRead(n.repo, canonicalName(n.format, name), "") {
				out = append(out, name)
			}
		}
		return out, nil
	}
	allowed, err := n.acc.PathsAllowed(ctx, authz.Coordinate{Repository: n.repo, Kind: authz.KindMetadata, Listing: true}, authz.Read, names, nil)
	if err != nil {
		return nil, err
	}
	for i, name := range names {
		if allowed[i] {
			out = append(out, name)
		}
	}
	return out, nil
}

// name reports whether the caller reads the name; a decision that fails reads it as hidden.
func (n nameReads) name(ctx context.Context, name string) bool {
	got, err := n.among(ctx, []string{name})
	if err != nil {
		httpserver.Logger(ctx).Warn("the read of a name of the download queue could not be decided", "repository", n.repo.String(), "error", err)
	}
	return err == nil && len(got) == 1
}

// maxQueuedNames bounds the distinct names of a queue one answer decides.
const maxQueuedNames = 100_000

// shownOf narrows a listing of the queue to what the caller is shown: nil for a reader of the whole repository, whose statements stay
// as they are. incomplete says that the queue names more packages than one answer decides, so that entries may be missing.
func shownOf(ctx context.Context, r queue.Reader, repoID int64, reads nameReads, manager bool) (shown *queue.Shown, incomplete bool, err error) {
	if reads.all() {
		return nil, false, nil
	}
	names, err := r.Names(ctx, repoID, maxQueuedNames+1)
	if err != nil {
		return nil, false, err
	}
	if incomplete = len(names) > maxQueuedNames; incomplete {
		names = names[:maxQueuedNames]
	}
	if names, err = reads.among(ctx, names); err != nil {
		return nil, false, err
	}
	return &queue.Shown{Names: names, Sections: manager, StartedBy: callerID(ctx)}, incomplete, nil
}

// markIncomplete adds the page's member incomplete where entries the caller reads may be missing.
func markIncomplete(page map[string]any, incomplete bool) map[string]any {
	if incomplete {
		page["incomplete"] = true
	}
	return page
}

// rowHidden reports whether a row is not shown to the caller, who gets the 404 of a row that does not exist: a request's examination, to
// whoever may not decide (hiddenOrigin), and a row whose name the caller does not read, unless it reads an index.
func (s *Server) rowHidden(ctx context.Context, acc *edge.Access, t downloadTarget, row queue.Row) bool {
	if row.Origin == remotecuration.OriginRequest && !downloadManager(ctx, acc, t.Key) {
		return true
	}
	return !indexRead(row) && !t.Reads.name(ctx, row.Name)
}

// indexRead reports whether a row reads the upstream's index of a level, which its name is.
func indexRead(row queue.Row) bool { return row.Probe != nil && row.Probe.Index }

// bulkHidden is rowHidden of a bulk.
func bulkHidden(ctx context.Context, acc *edge.Access, t downloadTarget, b queue.Bulk) bool {
	if b.Origin == remotecuration.OriginRequest && !downloadManager(ctx, acc, t.Key) {
		return true
	}
	return subjectHidden(ctx, acc, t, b.Level, b.Subject, b.StartedBy)
}

// subjectHidden reports whether the bulk or the sync of a subject, which startedBy set up, is not shown to the caller.
func subjectHidden(ctx context.Context, acc *edge.Access, t downloadTarget, level queue.Level, subject, startedBy string) bool {
	if level != queue.LevelSection {
		return !t.Reads.name(ctx, subject)
	}
	return !t.Reads.all() && (startedBy == "" || startedBy != callerID(ctx)) && !downloadManager(ctx, acc, t.Key)
}

// syncHidden is rowHidden of a sync.
func syncHidden(ctx context.Context, acc *edge.Access, t downloadTarget, sy queue.Sync) bool {
	return subjectHidden(ctx, acc, t, sy.Level, sy.Subject, sy.CreatedBy)
}
