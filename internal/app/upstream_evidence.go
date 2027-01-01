package app

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	hexformat "github.com/guided-traffic/quader/internal/formats/hex"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/repository"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// upstreamChanged is OnUpstreamChanged of a repository service (R-REPO-011, R-REPO-045): the update's transaction records the
// invalidation of scope all, and where a setting changed that the stored documents were checked with (repository.UpstreamChange.Evidence,
// Q-REPO-720) drops every metadata document of the remote and the format's rows of them, so that none is served again, not even stale while
// the upstream fails. Another address (UpstreamChange.Address) drops them for a format with a name server: the shadowing check reads the
// index of the address the remote has now (R-REPO-048, Q-REPO-85600). It also starts the remote's mirror from nothing (R-REPO-053,
// Q-REPO-131350). docs returns the format hooks that drop the rows.
func upstreamChanged(inv *invalidation.Service, docs func() (remotecache.Documents, error)) func(context.Context, meta.Tx, repository.Caller, repository.Repository, repository.UpstreamChange) error {
	return func(ctx context.Context, tx meta.Tx, c repository.Caller, r repository.Repository, change repository.UpstreamChange) error {
		if _, err := inv.InvalidateTx(ctx, tx, c, r, "", invalidation.ScopeAll); err != nil {
			return err
		}
		if change.Address {
			if err := mirror.Readdress(ctx, tx, r.NumericID(), time.Now()); err != nil {
				return err
			}
		}
		if !dropsDocuments(r, change) {
			return nil
		}
		d, err := docs()
		if err != nil {
			return err
		}
		_, err = remotecache.DropDocuments(ctx, tx, d, items.RepoOf(r))
		return err
	}
}

// upstreamKeysChanged is OnUpstreamKeysChanged of a repository service (signatures.md R-SIG-006, Q-SIG-80720): the update's transaction
// makes due the signatures the remote attaches that the change may decide otherwise.
func upstreamKeysChanged(st *sigstore.Store) func(context.Context, meta.Tx, int64, bool) error {
	return func(ctx context.Context, tx meta.Tx, repoID int64, emptied bool) error {
		_, err := st.RecheckUpstreamKeys(ctx, tx, repoID, emptied)
		return err
	}
}

// upstreamMembersAdded is OnUpstreamMembersAdded of a repository service (signatures.md R-SIG-016, Q-SIG-95520): the save's transaction
// makes due the signatures a named key refuted that the project starts to reach by the new members of its virtual repository.
func upstreamMembersAdded(st *sigstore.Store) func(context.Context, meta.Tx, string, int64, []int64) error {
	return func(ctx context.Context, tx meta.Tx, project string, virtualID int64, members []int64) error {
		_, err := st.RecheckAddedMembers(ctx, tx, project, virtualID, members)
		return err
	}
}

// dropsDocuments reports whether a change of a remote's upstream drops its stored metadata documents.
func dropsDocuments(r repository.Repository, change repository.UpstreamChange) bool {
	return change.Evidence || change.Address && formats.RemoteCapabilities(formats.ID(r.Format)).Names != nil
}

// migrationDocuments are the format hooks that drop a remote's document rows when `quader migrate` reconciles a preset whose keys the
// catalog changed (Q-REPO-720): the formats' data ports over the migration's session, with signals that publish nothing, as the restore
// builds them (restoreItemStore). Built at the first use, once. Like the restore's, the process's hooks do not follow them
// (bindProcessHooks): they hold no key ring, and a repository with keys that the same run creates after them would fail its creation.
func migrationDocuments(db meta.Runner, rec audit.Recorder, log *slog.Logger) func() (remotecache.Documents, error) {
	return sync.OnceValues(func() (remotecache.Documents, error) {
		ports, _, err := formatPorts(db, rec, nil, refusedJobs{}, nil, formatConfigs{}, signaturePorts{}, log, nil)
		if err != nil {
			return nil, err
		}
		return portDocuments(ports, log.With("component", "migrate-documents"))
	})
}

// portDocuments are the format hooks that drop a remote's document rows, over the given data ports.
func portDocuments(ports map[formats.ID]any, log *slog.Logger) (remotecache.Documents, error) {
	bindings, err := bindFormatPorts(formats.List(), ports)
	if err != nil {
		return nil, err
	}
	return formathost.NewHooks(formathost.Deps{Bindings: bindings, Signals: silentSignals{}, Log: log}), nil
}

// hexReplayHook holds the format hooks the replay drops a Hex remote's documents with, registered once per process like debHook.
var hexReplayHook struct {
	once sync.Once
	docs atomic.Pointer[remotecache.Documents]
}

// bindHexReplayHook binds what the replay of removed upstream keys does to a Hex remote (repositories-and-proxy.md R-REPO-061,
// Q-REPO-61180): its stored metadata documents were verified with the keys the entry names, so they are dropped as an update of the keys
// drops them (upstreamChanged) and read from the upstream again. The updates of a replica do not run this hook.
func bindHexReplayHook(ports map[formats.ID]any, log *slog.Logger) error {
	docs, err := portDocuments(ports, log.With("component", "replay-documents"))
	if err != nil {
		return err
	}
	hexReplayHook.docs.Store(&docs)
	hexReplayHook.once.Do(func() {
		repository.RegisterKeysRemovedHook(string(hexformat.ID), func(ctx context.Context, tx meta.Tx, repo repository.CreatedRepo, _ []string) error {
			_, err := remotecache.DropDocuments(ctx, tx, *hexReplayHook.docs.Load(), items.RepoRef{
				ID: repo.ID, Name: repo.Name, Class: string(repository.Remote), Format: repo.Format,
			})
			return err
		})
	})
	return nil
}
