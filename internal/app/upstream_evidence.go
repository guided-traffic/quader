package app

import (
	"context"
	"log/slog"
	"sync"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/repository"
)

// upstreamChanged is OnUpstreamChanged of a repository service (R-REPO-011, R-REPO-045): the update's transaction records the
// invalidation of scope all, and where a setting changed that the stored documents were checked with (repository.UpstreamChange.Evidence,
// Q-REPO-720) drops every metadata document of the remote and the format's rows of them, so that none is served again, not even stale while
// the upstream fails. docs returns the format hooks that drop the rows.
func upstreamChanged(inv *invalidation.Service, docs func() (remotecache.Documents, error)) func(context.Context, meta.Tx, repository.Caller, repository.Repository, repository.UpstreamChange) error {
	return func(ctx context.Context, tx meta.Tx, c repository.Caller, r repository.Repository, change repository.UpstreamChange) error {
		if _, err := inv.InvalidateTx(ctx, tx, c, r, "", invalidation.ScopeAll); err != nil || !change.Evidence {
			return err
		}
		d, err := docs()
		if err != nil {
			return err
		}
		_, err = remotecache.DropDocuments(ctx, tx, d, items.RepoOf(r))
		return err
	}
}

// migrationDocuments are the format hooks that drop a remote's document rows when `quader migrate` reconciles a preset whose keys the
// catalog changed (Q-REPO-720): the formats' data ports over the migration's session, with signals that publish nothing, as the restore
// builds them (restoreItemStore). Built at the first use, once. Unlike the restore's, the process's hooks do not follow them
// (bindProcessHooks): they hold no key ring, and a repository with keys that the same run creates after them would fail its creation.
func migrationDocuments(db meta.Runner, rec audit.Recorder, log *slog.Logger) func() (remotecache.Documents, error) {
	return sync.OnceValues(func() (remotecache.Documents, error) {
		ports, _, err := formatPorts(db, rec, nil, refusedJobs{}, nil, formatConfigs{}, signaturePorts{}, log, nil, nil)
		if err != nil {
			return nil, err
		}
		bindings, err := bindFormatPorts(formats.List(), ports)
		if err != nil {
			return nil, err
		}
		return formathost.NewHooks(formathost.Deps{Bindings: bindings, Signals: silentSignals{}, Log: log.With("component", "migrate-documents")}), nil
	})
}
