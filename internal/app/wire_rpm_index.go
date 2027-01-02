package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/formats"
	rpmformat "github.com/guided-traffic/quader/internal/formats/rpm"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
)

// startRPMIndexer builds the indexer of the job rpm-index (formats/rpm.md R-RPM-012) on a replica that claims jobs and keeps it in the
// App, where the registry's handler and [App.RPMIndexer] find it. The publication port is the item store, which the files area builds
// later, so the builder asks for it when a build runs.
func (a *App) startRPMIndexer(ports map[formats.ID]any) {
	st, ok := ports[rpmformat.ID].(*rpmdata.Store)
	if !ok {
		return
	}
	a.rpmIndexer.set(&rpmdata.Indexer{
		Store:        st,
		MetadataKeep: a.cfg.RPM.MetadataKeep,
		Observe:      a.indexObserver(rpmformat.ID),
		Publisher: func() indexjob.Port {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Log:    a.log.With("component", "rpm-index"),
		Remote: a.rpmRemoteParse(st),
		// A virtual repository's build (R-RPM-021): its members from the repository model, its local members' files through the item
		// store, its remote members' roots read as a request reads them.
		Virtual: rpmVirtualRepos{indexSource: indexSource{a}, st: st}, Members: rpmMemberFiles{a: a}, VirtualInterval: a.cfg.RPM.VirtualIndexInterval,
		Snapshot: func(ctx context.Context, up discover.Upstream, repoID int64, root string) ([]byte, error) {
			return rpmformat.SnapshotRoot(ctx, st, up, repoID, root)
		},
	})
}

// rpmRemoteParse is the runtime of the job rpm-remote-parse (formats/rpm.md R-RPM-016): the parse of a remote's primary through the
// upstream of the shadowing check's fills, and the removal of the stored packages its rows refuse through the item store, asked when a run needs it.
func (a *App) rpmRemoteParse(st *rpmdata.Store) *rpmdata.RemoteParse {
	return &rpmdata.RemoteParse{
		Store: st, Background: debBackground{a}, Fills: checkFills{a}, Read: rpmformat.ReadRootFile,
		Log: a.log.With("component", "rpm-index"),
		Fetch: func(ctx context.Context, up discover.Upstream, repoID int64, root string) error {
			return rpmformat.FetchRoot(ctx, st, up, repoID, root)
		},
		Items: func() rpmdata.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
	}
}

// The RPM data port holds the remote class's rows, and parses a root's primary in the run of a read of the index (Q-CUR-297).
var (
	_ rpmformat.RemoteStore = (*rpmdata.Store)(nil)
	_ rpmformat.IndexStore  = (*rpmdata.Store)(nil)
)

// RPMIndexer is this replica's builder of the RPM metadata, or nil on a replica that claims no jobs.
func (a *App) RPMIndexer() *rpmdata.Indexer {
	x, _ := a.rpmIndexer.get()
	return x
}

// rpmStore is the bound RPM data port, false on a replica without the data ports.
func (a *App) rpmStore() (*rpmdata.Store, bool) {
	b := part[formatPortsArea](a.parts).bindings
	if b == nil {
		return nil, false
	}
	st, ok := b.Get(rpmformat.ID).(*rpmdata.Store)
	return st, ok
}

// upstreamSignatures are the reads of what a format's remotes stored of their upstream's signatures (api-and-ui.md Q-UI-2379): RPM's
// stored repomd.xml.asc.
func (a *App) upstreamSignatures() map[string]v1.UpstreamSignatureService {
	st, ok := a.rpmStore()
	if !ok {
		return nil
	}
	return map[string]v1.UpstreamSignatureService{string(rpmformat.ID): rpmSignatures{st: st}}
}

// rpmSignatureRoots bounds the roots whose stored signature one read judges, as the API's answer does.
const rpmSignatureRoots = 1000

// rpmSignatures reads the stored repomd.xml.asc of an RPM remote's roots and names those a key could check while it holds no keys
// (rpmformat.UncheckedRoots).
type rpmSignatures struct{ st *rpmdata.Store }

func (rpmSignatures) Setting() string { return rpmformat.KeysSetting }

func (r rpmSignatures) Unchecked(ctx context.Context, repoID int64, config json.RawMessage) ([]string, error) {
	if rpmformat.SettingsOf(config).UpstreamKeys != "" {
		// Keys decide what the remote stores (R-RPM-017): nothing to read.
		return []string{}, nil
	}
	stored, err := r.st.RemoteSignatures(ctx, repoID, rpmSignatureRoots)
	if err != nil {
		return nil, err
	}
	return rpmformat.UncheckedRoots(config, stored), nil
}

// rpmIndex reads the index state of an RPM repository (R-RPM-012, R-API-090): each metadata root of a local or virtual repository is a
// unit, "" the top of one of depth 0; a remote answers the roots it holds of its upstream (Q-RPM-27610).
type rpmIndex struct {
	st  *rpmdata.Store
	max time.Duration
}

var (
	_ v1.IndexStateService    = rpmIndex{}
	_ v1.UpstreamIndexService = rpmIndex{}
)

// maxUpstreamRoots bounds the roots a remote's index state names.
const maxUpstreamRoots = 1000

// Upstream lists the roots a remote holds the metadata of, each with its revision, why the upstream's newest metadata were not taken
// where they were not, and since when it serves older ones than before where it does (R-RPM-017).
func (x rpmIndex) Upstream(ctx context.Context, repoID int64) ([]v1.UpstreamUnit, error) {
	rs, err := x.st.RemoteRootStates(ctx, repoID, maxUpstreamRoots)
	if err != nil {
		return nil, err
	}
	out := make([]v1.UpstreamUnit, len(rs))
	for i, r := range rs {
		out[i] = upstreamRoot(r)
	}
	return out, nil
}

func upstreamRoot(r rows.RootState) v1.UpstreamUnit {
	facts := &v1.RPMUpstreamFacts{Revision: r.Revision}
	if r.Refusal.Set() {
		facts.Refusal = &v1.RPMUpstreamRefusal{Since: r.RefusedAt, Code: r.Refusal.Code, Detail: r.Refusal.Detail, Keys: r.Refusal.Keys}
	}
	if r.WentBack.Set() {
		facts.WentBack = &v1.RPMUpstreamWentBack{Since: r.WentBack.Since, Newest: r.WentBack.Newest}
	}
	out := v1.UpstreamUnit{Unit: r.Root, StoredAt: r.StoredAt, RPM: facts}
	if at, ok := rpmformat.RevisionTime(r.Revision); ok {
		out.PublishedAt = &at
	}
	return out
}

func rpmUnit(r rows.Root) v1.IndexUnitState {
	return v1.IndexUnitState{
		Unit: r.Root, ChangeSeq: r.ChangeSeq, PublishedSeq: r.BuiltSeq, Generation: r.Generation, PublishedAt: r.PublishedAt,
		State: r.State, Reason: r.Reason, SignedBy: r.SignedBy,
	}
}

// State lists the roots of the repository.
func (x rpmIndex) State(ctx context.Context, repoID int64) ([]v1.IndexUnitState, error) {
	rs, err := x.st.Roots(ctx, repoID)
	if err != nil {
		return nil, err
	}
	out := make([]v1.IndexUnitState, len(rs))
	for i, r := range rs {
		out[i] = rpmUnit(r)
	}
	return out, nil
}

// Wait waits for the root's published number without holding a transaction.
func (x rpmIndex) Wait(ctx context.Context, repoID int64, root string, seq int64, max time.Duration) (v1.IndexUnitState, bool, error) {
	r, found, err := x.st.WaitRoot(ctx, repoID, root, seq, max)
	return rpmUnit(r), found, err
}

// MaxWait is rpm.index_wait_max.
func (x rpmIndex) MaxWait() time.Duration { return x.max }

// rpmHook holds the RPM data port the repository hook takes a change of the folder depth through. The hooks of the repository service
// are built once per process while a process may compose several replicas (the integration tests do): the hook follows the port of the
// replica composed last, which writes to the same database wherever the replicas share one.
var rpmHook struct{ store atomic.Pointer[rpmdata.Store] }

// bindMigrationRPMHooks makes the repository hook follow a data port over the session of `quader migrate`, whose reconcile changes the
// presets a virtual repository lists (R-REPO-067, R-RPM-021): it writes the rows of the declared job (jobs.DeclaredQueue), which the
// first worker finds by polling, and holds no blob store and no keys. A process that runs a replica keeps the replica's.
func bindMigrationRPMHooks(db meta.Runner, rec audit.Recorder) error {
	if rpmHook.store.Load() != nil {
		return nil
	}
	s, err := rpmdata.New(rpmdata.Options{DB: db, Recorder: rec, Jobs: jobs.DeclaredQueue{}})
	if err != nil {
		return fmt.Errorf("formats: the RPM hook of the migration: %w", err)
	}
	rpmHook.store.CompareAndSwap(nil, s)
	return nil
}

// rpmRepositoryHook takes a change of an RPM repository in the transaction of the update. A change of a local repository's folder depth
// (formats/rpm.md R-RPM-002, Q-RPM-45): the data port checks the stored packages against the new depth, refusing the update with 409
// rpm_depth_conflict, or enqueues the build, which moves them to their new roots first (Q-RPM-35380). A change of a virtual repository (its members, pin rules
// or rpm.paths) enqueues its build, and a change of a member (its patterns, delivery mode or upstream keys) the builds of the virtual
// repositories that list it (R-RPM-021); a change that leaves what the repository serves (repository.ServingChanged) enqueues none.
type rpmRepositoryHook struct{}

var _ repository.Hooks = rpmRepositoryHook{}

// OnUpdated implements [repository.Hooks].
func (rpmRepositoryHook) OnUpdated(ctx context.Context, tx meta.Tx, _ repository.Caller, before, after repository.Repository) error {
	if after.Format != string(rpmformat.ID) {
		return nil
	}
	if !repository.ServingChanged(before, after) {
		return nil
	}
	st := rpmHook.store.Load()
	if st == nil {
		return errors.New("formats: the RPM data port is not composed")
	}
	if after.Class == repository.Virtual {
		if err := st.EnqueueBuild(ctx, tx, after.NumericID()); err != nil {
			return err
		}
	}
	if err := st.EnqueueVirtualBuilds(ctx, tx, after.NumericID(), false); err != nil {
		return err
	}
	depth := rpmformat.SettingsOf(after.Config).Depth
	if after.Class != repository.Local || rpmformat.SettingsOf(before.Config).Depth == depth {
		return nil
	}
	return st.DepthChanged(ctx, tx, after.NumericID(), depth)
}

// OnDelete implements [repository.Hooks]: a repository's rows go with it by their foreign keys.
func (rpmRepositoryHook) OnDelete(context.Context, meta.Tx, repository.Caller, repository.Repository) error {
	return nil
}

// rpmPort builds RPM's data port: an uploaded package is recorded as package.published in its transaction; the key files serve the
// custody's keys, whose primary signs the metadata the job rpm-index builds (formats/rpm.md R-RPM-006, R-RPM-009, R-RPM-012). The
// repository hook of a change of the folder depth reaches the port through rpmHook (bindProcessHooks).
func rpmPort(db meta.Runner, rec audit.Recorder, actor func(context.Context) audit.Actor, queue nugetdata.Jobs, blobs *blob.Store, custody *repokeys.Custody, cfg config.RPM, replay bool) (*rpmdata.Store, error) {
	opts := rpmdata.Options{
		DB: db, Keys: custody, Recorder: rec, Source: caller.SourceFrom, IndexDelay: cfg.IndexDelay, Replay: replay,
		Actor: actor,
	}
	if blobs != nil {
		opts.Blobs = blobRanges{blobs}
	}
	if jq, ok := queue.(indexjob.Queue); ok {
		opts.Jobs = jq
	}
	rpm, err := rpmdata.New(opts)
	if err != nil {
		return nil, fmt.Errorf("formats: rpm data port: %w", err)
	}
	return rpm, nil
}
