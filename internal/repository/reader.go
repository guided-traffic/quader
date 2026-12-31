package repository

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// Names of the caches of this package (R-ARCH-018).
const (
	// CacheSnapshot is the repository snapshot.
	CacheSnapshot = "repositories"
	// CacheKeyMisses is the negative cache of unknown repository keys
	// (R-ARCH-011 step 2).
	CacheKeyMisses = "repo_key_misses"
)

// missSafetyTTL is the SafetyTTL of the negative cache of unknown keys
// (R-ARCH-011).
const missSafetyTTL = 60 * time.Second

// Poller triggers an immediate change-log poll and waits for it (R-ARCH-018,
// change-area step 3). *cluster.Changes implements it.
type Poller interface {
	PollNow(ctx context.Context) error
}

// ReaderOptions configure [NewReader].
type ReaderOptions struct {
	Runner meta.Runner
	// Catalog is the format catalog the model reads (R-REPO-003); nil is
	// catalog.Default.
	Catalog *catalog.Registry
	Caches  *cache.Registry
	// Poller is optional: without it a replica waits for the regular poll.
	Poller Poller
	// SafetyTTL bounds the age of the snapshot (cache.snapshot_safety_ttl).
	SafetyTTL time.Duration
	// UnknownKeys bounds the negative cache of unknown keys (cache.unknown_repo_keys);
	// zero turns it off.
	UnknownKeys int
	// LookupWait bounds the wait for the poll (repositories.lookup_wait).
	LookupWait time.Duration
	Log        *slog.Logger
	// OnLoad is optional: it is called with every repository of a snapshot, in creation order, each time the
	// snapshot is built, so a consumer that derives from it (the metrics label cap, R-OPS-007) follows its
	// changes. It runs in the caller of the rebuild and must not block or read the Reader.
	OnLoad func(repos []Repository)
}

// snapshot is the repository table as one replica holds it: immutable once built.
type snapshot struct {
	byName map[qname.Repo]Repository
	list   []Repository
	// >>> M2 virtual

	// keys maps a repository id to its key; containing maps the id of a repository to the virtual repositories that contain it:
	// for a local or remote repository those whose effective members it is among, for a virtual repository those it is nested in,
	// directly or deeper (R-REPO-018).
	keys       map[int64]qname.Repo
	containing map[int64][]Repository
	// memberships maps the id of a repository to the virtual repositories that contain it, each with its effective members and
	// the virtual repositories nested below it: the rows as read, also those linkVirtual leaves out, so that the pre-commit step
	// of a first publish compares them with the same rows read again (ShadowBasis).
	memberships map[int64]map[int64]membership

	// <<< M2 virtual
}

// byID returns the repository of an id the snapshot holds.
func (s *snapshot) byID(id int64) (Repository, bool) {
	name, ok := s.keys[id]
	if !ok {
		return Repository{}, false
	}
	repo, ok := s.byName[name]
	return repo, ok
}

// nameOf returns the name of a repository id, the zero name for an id the snapshot lacks.
func (s *snapshot) nameOf(id int64) qname.Repo { return s.keys[id] }

// SnapshotReader answers [Reader] from a per-replica snapshot of the repository
// table (R-REPO-049: an in-process copy of PostgreSQL rows). Every change of the
// change area repo_config drops it, and the next call rebuilds it; the snapshot
// is rebuilt in full after cache.snapshot_safety_ttl besides. It works without
// Valkey: the PostgreSQL change log brings a change within
// cluster.epoch_poll_interval, Valkey's message only makes it faster.
type SnapshotReader struct {
	run    meta.Runner
	cat    *catalog.Registry
	snap   *cache.Cache[struct{}, *snapshot]
	misses *cache.Cache[qname.Repo, struct{}]
	poll   Poller
	wait   time.Duration
	log    *slog.Logger
	flight flight
	onLoad func(repos []Repository)
}

var _ Reader = (*SnapshotReader)(nil)

// NewReader registers the snapshot and, unless UnknownKeys is zero, the negative
// cache of unknown keys on the registry, both invalidated by repo_config.
func NewReader(o ReaderOptions) (*SnapshotReader, error) {
	switch {
	case o.Runner == nil:
		return nil, errors.New("repository: no transaction runner")
	case o.Caches == nil:
		return nil, errors.New("repository: no cache registry")
	case o.SafetyTTL <= 0:
		return nil, errors.New("repository: no snapshot safety TTL")
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.LookupWait <= 0 {
		o.LookupWait = 5 * time.Second
	}
	r := &SnapshotReader{
		run: o.Runner, cat: catalog.Or(o.Catalog), poll: o.Poller, wait: o.LookupWait, log: o.Log, onLoad: o.OnLoad,
		flight: flight{calls: map[qname.Repo]*flightCall{}},
	}
	areas := []string{cluster.AreaRepoConfig}
	r.snap = cache.Register(o.Caches, CacheSnapshot, cache.Options[struct{}, *snapshot]{
		MaxEntries: 1, SafetyTTL: o.SafetyTTL, Areas: areas,
	})
	if o.UnknownKeys > 0 {
		r.misses = cache.Register(o.Caches, CacheKeyMisses, cache.Options[qname.Repo, struct{}]{
			MaxEntries: o.UnknownKeys, SafetyTTL: missSafetyTTL, Areas: areas,
		})
	}
	return r, nil
}

// ByName implements [Reader]. A repository being deleted is returned with
// Lifecycle Deleting; its key is taken, so it is not "unknown", and the caller
// treats it as not addressable (R-REPO-013).
//
// A key the snapshot does not hold is handled so that a repository is usable on
// every replica as soon as its creation has answered (R-ARCH-011 step 2,
// R-API-052): a key that cannot be a key answers not found without a query; any
// other key is looked up in PostgreSQL, concurrent lookups of one key sharing one
// query; if it exists, the replica polls the change log at once and rebuilds the
// snapshot; if it does not, the miss is remembered until the next repo_config
// change.
func (r *SnapshotReader) ByName(ctx context.Context, name qname.Repo) (Repository, error) {
	if !name.Valid() {
		return Repository{}, notFound(name)
	}
	s, err := r.snapshot(ctx)
	if err != nil {
		return Repository{}, err
	}
	if repo, ok := s.byName[name]; ok {
		return repo, nil
	}
	return r.flight.do(name, func() (Repository, error) {
		// The lookup belongs to every waiting caller, so it does not end with the
		// first one's request.
		return r.lookup(context.WithoutCancel(ctx), name)
	})
}

// ByID implements [Reader]. A repository the snapshot does not hold may have been created on another replica a moment
// ago: the replica polls the change log once and rebuilds the snapshot before it answers not found, so a job that was
// queued by the creating replica does not end as "gone".
func (r *SnapshotReader) ByID(ctx context.Context, id int64) (Repository, error) {
	s, err := r.snapshot(ctx)
	if err != nil {
		return Repository{}, err
	}
	if repo, ok := s.byID(id); ok {
		return repo, nil
	}
	if r.poll == nil {
		return Repository{}, unknownID()
	}
	return r.confirmed(ctx, id)
}

// ByIDAfter returns the repository of an id for a caller that holds it in the version held, which it was told is not the stored one
// (Q-REPO-8400): the snapshot's when that has another version already, else the one of a snapshot rebuilt after a poll of the change
// log. [ReadStored] calls it.
func (r *SnapshotReader) ByIDAfter(ctx context.Context, id, held int64) (Repository, error) {
	s, err := r.snapshot(ctx)
	if err != nil {
		return Repository{}, err
	}
	if repo, ok := s.byID(id); ok && repo.Version != held {
		return repo, nil
	}
	return r.confirmed(ctx, id)
}

// CatchUp returns once this replica has applied every change committed before the call, by one poll of the change log: the snapshot, the
// claim index of the routing and every other cache of a change area answer from a state at least that new afterwards. A job calls it that
// was enqueued in the transaction of the change it is about. Without a poller it does nothing.
func (r *SnapshotReader) CatchUp(ctx context.Context) error {
	if r.poll == nil {
		return nil
	}
	pctx, cancel := context.WithTimeout(ctx, r.wait)
	defer cancel()
	if err := r.poll.PollNow(pctx); err != nil {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "this replica could not confirm the repository in time; retry",
			errs.WithRetryAfter(time.Second), errs.WithCause(err))
	}
	return nil
}

// confirmed polls the change log once, rebuilds the snapshot and answers from it.
func (r *SnapshotReader) confirmed(ctx context.Context, id int64) (Repository, error) {
	if err := r.CatchUp(ctx); err != nil {
		return Repository{}, err
	}
	r.snap.Flush("lookup")
	s, err := r.snapshot(ctx)
	if err != nil {
		return Repository{}, err
	}
	if repo, ok := s.byID(id); ok {
		return repo, nil
	}
	return Repository{}, unknownID()
}

func unknownID() error {
	return errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
}

// copyReader is a [Reader] that answers from a copy and can read past it.
type copyReader interface {
	ByIDAfter(ctx context.Context, id, held int64) (Repository, error)
}

var _ copyReader = (*SnapshotReader)(nil)

// ReadStored returns the repository of an id as it is stored now, for a run that holds it in the version held and was refused a client of
// the upstream for it, because another version is stored (Q-REPO-8400). It is [Reader.ByID] for a reader without a copy of its own; a
// [SnapshotReader] whose copy still has the version held reads the table again.
func ReadStored(ctx context.Context, r Reader, id, held int64) (Repository, error) {
	if c, ok := r.(copyReader); ok {
		return c.ByIDAfter(ctx, id, held)
	}
	return r.ByID(ctx, id)
}

// List implements [Reader]: every repository of the snapshot, sorted by project key and key.
func (r *SnapshotReader) List(ctx context.Context) ([]Repository, error) {
	s, err := r.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Repository, len(s.list))
	copy(out, s.list)
	return out, nil
}

// ListProject implements [Reader]: the repositories of one project, sorted by key.
func (r *SnapshotReader) ListProject(ctx context.Context, project string) ([]Repository, error) {
	s, err := r.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var out []Repository
	for _, repo := range s.list {
		if repo.Name.Project == project {
			out = append(out, repo)
		}
	}
	return out, nil
}

func (r *SnapshotReader) snapshot(ctx context.Context) (*snapshot, error) {
	return r.snap.Load(ctx, struct{}{}, r.load)
}

func (r *SnapshotReader) load(ctx context.Context) (*snapshot, error) {
	sr, err := readSnapshot(ctx, r.run)
	if err != nil {
		return nil, err
	}
	s, repos := buildSnapshot(sr, r.cat, r.log)
	if r.onLoad != nil {
		created := slices.Clone(repos)
		sort.Slice(created, func(i, j int) bool { return created[i].rid < created[j].rid })
		r.onLoad(created)
	}
	return s, nil
}

// buildSnapshot builds a snapshot from its rows; it returns the repositories in the order of the rows as well.
func buildSnapshot(sr snapshotRows, cat *catalog.Registry, log *slog.Logger) (*snapshot, []Repository) {
	rows := sr.rows
	repos := make([]Repository, 0, len(rows))
	for _, row := range rows {
		repo, err := toRepository(row, sr.projects[row.ProjectID.String()], cat)
		if err == nil {
			err = withRules(&repo, sr.rules[row.ID], cat)
		}
		if err != nil {
			log.Error("repository: stored configuration does not load; the repository is disabled", "name", repo.Name.String(), "error", err)
		}
		withUpstream(&repo, sr.upstream)
		repos = append(repos, repo)
	}
	linkVirtual(repos, sr.rels, cat, log)
	s := &snapshot{
		byName: make(map[qname.Repo]Repository, len(rows)), list: make([]Repository, 0, len(rows)),
		keys: make(map[int64]qname.Repo, len(rows)), containing: map[int64][]Repository{}, memberships: membershipsOf(sr.rels, rows),
	}
	for _, repo := range repos {
		s.byName[repo.Name] = repo
		s.list = append(s.list, repo)
		s.keys[repo.rid] = repo.Name
		if repo.virt == nil {
			continue
		}
		nested := map[int64]bool{}
		for _, m := range repo.virt.members {
			s.containing[m.rid] = append(s.containing[m.rid], repo)
			for _, c := range repo.virt.chainOf(m.Name) {
				if !nested[c.rid] {
					nested[c.rid] = true
					s.containing[c.rid] = append(s.containing[c.rid], repo)
				}
			}
		}
	}
	sort.Slice(s.list, func(i, j int) bool {
		a, b := s.list[i].Name, s.list[j].Name
		if a.Project != b.Project {
			return a.Project < b.Project
		}
		return a.Key < b.Key
	})
	return s, repos
}

var errPresent = errors.New("repository: the key exists")

// lookup resolves a key the snapshot does not hold.
func (r *SnapshotReader) lookup(ctx context.Context, name qname.Repo) (Repository, error) {
	var row q.Repository
	var facts map[int64]q.UpstreamRepository
	var ruleRows []storedRule
	loader := func(ctx context.Context) (struct{}, error) {
		rows, err := readRows(ctx, r.run, func(qs *q.Queries) ([]q.Repository, error) {
			rows, err := qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: name.Project, Key: name.Key})
			if err != nil || len(rows) == 0 {
				return rows, err
			}
			if ruleRows, err = rulesOfRepository(ctx, qs, rows[0].ID); err != nil || !wellknown.IsProject(name.Project) {
				return rows, err
			}
			facts, err = upstreamFactsOf(ctx, qs, rows[0].ID)
			return rows, err
		})
		if err != nil {
			return struct{}{}, err
		}
		if len(rows) == 0 {
			return struct{}{}, nil // absent: Load remembers it under the fill rule
		}
		row = rows[0]
		return struct{}{}, errPresent
	}
	var err error
	if r.misses != nil {
		_, err = r.misses.Load(ctx, name, loader)
	} else {
		_, err = loader(ctx)
	}
	switch {
	case err == nil:
		return Repository{}, notFound(name)
	case !errors.Is(err, errPresent):
		return Repository{}, err
	}
	// PostgreSQL knows the key and this replica's snapshot does not: the change
	// has not been applied here yet. Apply it now.
	if r.poll != nil {
		pctx, cancel := context.WithTimeout(ctx, r.wait)
		err := r.poll.PollNow(pctx)
		cancel()
		if err != nil {
			return Repository{}, errs.E(errs.Unavailable, errs.CodeUnavailable,
				"the repository exists but this replica could not confirm it in time; retry",
				errs.WithRetryAfter(time.Second), errs.WithCause(err))
		}
	}
	r.snap.Flush("lookup")
	s, err := r.snapshot(ctx)
	if err != nil {
		return Repository{}, err
	}
	if repo, ok := s.byName[name]; ok {
		return repo, nil
	}
	// The row has been deleted since, or the poll has not seen the change: the
	// row we read is the truth (PostgreSQL decides). A virtual repository comes
	// without its members here (they are rows of their own and the snapshot
	// holds them), so it resolves nothing until the next snapshot: fail closed.
	repo, err := toRepository(row, name.Project, r.cat)
	if err == nil {
		err = withRules(&repo, ruleRows, r.cat)
	}
	if err != nil {
		r.log.Error("repository: stored configuration does not load; the repository is disabled", "name", name.String(), "error", err)
	}
	withUpstream(&repo, facts)
	return repo, nil
}

// flight shares the result of one lookup among concurrent callers of the same
// key, so that a flood of requests for one unknown key costs one query.
type flight struct {
	mu    sync.Mutex
	calls map[qname.Repo]*flightCall
}

type flightCall struct {
	done chan struct{}
	val  Repository
	err  error
}

func (f *flight) do(key qname.Repo, fn func() (Repository, error)) (Repository, error) {
	f.mu.Lock()
	if c, ok := f.calls[key]; ok {
		f.mu.Unlock()
		<-c.done
		return c.val, c.err
	}
	c := &flightCall{done: make(chan struct{})}
	f.calls[key] = c
	f.mu.Unlock()

	c.val, c.err = fn()

	f.mu.Lock()
	delete(f.calls, key)
	f.mu.Unlock()
	close(c.done)
	return c.val, c.err
}
