package cluster

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// The advisory-lock categories of R-ARCH-017. Every advisory lock uses the
// two-int4 form and its first key is one of these. No category hashes its
// second key. A new category is added here and in R-ARCH-017's table, never as
// an ad-hoc key; the source test of this package fails on any other use.
const (
	// LockLease is a lease of a worker replica: a session lock on a lease-pool
	// connection, second key = the registered lease number (R-HA-006).
	LockLease int32 = 1
	// LockFetchRetired is reserved and never used again: the fetch lock lives
	// in Valkey since 2026-10-28 (R-ARCH-033). The number is never reused.
	LockFetchRetired int32 = 2
	// LockMigration is taken by the migration runner and by backup and restore,
	// second key 0. internal/meta/postgres keeps its own copy of the number
	// (a test of this package compares both) because it must not import this
	// package.
	LockMigration int32 = 3
	// LockConfig is a transaction-scoped configuration lock, second key = the
	// registered object type below.
	LockConfig int32 = 4
	// LockRepository is a transaction-scoped lock of one repository as the
	// pre-commit step of a first publish reads it, second key = the
	// repository's id (repositories.id, which migration 00290 bounds to the
	// int4 range). The step shares the locks of its repository and of every
	// virtual repository above it; a save of a virtual repository takes its
	// own, those of the virtual repositories above it and those of the members
	// it adds exclusively, and an auto claim into a member those of the
	// virtual repositories above the member (R-REPO-048, R-REPO-023,
	// Q-REPO-624). Taken by LockRepositories only.
	LockRepository int32 = 5
	// LockDebCoordinates orders the coordinates of a Debian repository. In a remote, the record of the suites and components its cached
	// files are listed in (R-DEB-025): a fill that records a file shares it, and so does a virtual repository's build that keeps listing
	// one; the parse of an index that writes the same records takes it exclusively. In a local one, the creation of a suite: a write
	// that created one takes it exclusively before its commit and counts the suites (R-DEB-009). Second key = the repository's id.
	// Taken by LockRepositoryKey only.
	LockDebCoordinates int32 = 6
	// LockDebRemoteDirectory serialises the writers of one release directory of a Debian remote: the fill of its release documents,
	// their re-verification and the parse or the drop of an index the release lists (R-DEB-020, R-DEB-023). Second key = the id of the
	// directory's row of lock_names. Taken by LockRepositoryName only.
	LockDebRemoteDirectory int32 = 7
	// LockGoModuleFold serialises the commits of the module paths of one fold in a Go repository (formats/go.md R-GO-003, case
	// confusion): a path and a path that differs from it in case only are checked one after the other. Second key = the id of the
	// fold's row of lock_names. Taken by LockRepositoryName only.
	LockGoModuleFold int32 = 8
	// LockRepositorySettings orders who decides by a repository's settings with who changes them: the pre-commit step of a first
	// publish (its repository, then the remote members and the claims' repositories its check read), the fill of a remote whose
	// documents are checked with settings or are of its address (Q-REPO-85600), the commit step of a Debian or RPM write that goes by a
	// setting (Q-ARCH-180850), each removal of a run that goes by the repository's retention (Q-ARCH-114060) and the write of a
	// signature's verdict, for the remotes whose upstream keys its check read (Q-SIG-80720), share it to their commit, a save and a delete of the repository take it exclusively before the repository's row (R-REPO-011, R-REPO-048,
	// Q-ARCH-97070). A shared request that comes while an exclusive one waits queues behind it, so a save waits only for the holders it met. Second key = the repository's id. Taken by LockSettings only, and never after a lock of the
	// same repository's row in FOR SHARE or a stronger mode.
	LockRepositorySettings int32 = 9
)

// Object types of LockConfig. A new one gets its name, which the lock diagnostics show, and the words of a wait for it in configObjects
// (lock_list.go); LockConfigObject accepts no other.
const (
	// ConfigVirtualMembership serialises virtual-membership changes: the saves of virtual repositories, whose cycle check and
	// nesting depth read the whole graph (R-REPO-018), and every configuration change whose shadowing check compares the routing
	// (R-REPO-048, Q-REPO-166360). It comes before every row. A first publish does not take it; it is ordered with a save by the
	// repository locks (LockRepository, Q-REPO-624).
	ConfigVirtualMembership int32 = 1
	// ConfigDocuments serialises the apply of configuration documents.
	ConfigDocuments int32 = 2
	// 3 was the creation of projects, retired with the overlap rule of their keys
	// (Q-AUTHZ-209); never reused.
	// ConfigBastionRegistrations serialises the creation of Bastion registrations, so that two creates on
	// different replicas cannot both pass bastions.max_registrations (R-BAS-004).
	ConfigBastionRegistrations int32 = 4
	// ConfigAutoClaims orders the writes of manual claims, which take it exclusively first, with the pre-commit step of every first
	// publish, which shares it, so that such a write is ordered with what the step reads of the claims (R-REPO-023, Q-REPO-624).
	// Two auto claims of one name into two members of a virtual repository are ordered by the repository lock of that virtual
	// repository, which each takes exclusively (LockRepository).
	ConfigAutoClaims int32 = 5
)

// Every function below that takes an advisory lock words its own wait (postgres.LockWait): a wait that runs out is 503
// repository_busy for the repository locks and 503 change_in_progress for every other lock, never the database's timeout (Q-ARCH-48850).

// LockConfigObject takes the transaction-scoped configuration lock of an
// object type as the first statement of a configuration transaction. It ends
// with the transaction and works through a transaction-mode pooler.
func LockConfigObject(ctx context.Context, tx meta.Tx, object int32) error {
	return lockConfig(ctx, tx, object, false)
}

// LockConfigObjectShared takes the configuration lock of an object type in the shared mode: the transactions that share it do not
// wait for each other, and one that takes it with LockConfigObject waits for all of them and they for it. The pre-commit step of a
// first publish shares the lock of the auto claims, so that a write of manual claims is ordered with it while the first publishes
// run side by side (Q-REPO-624). It ends with the transaction.
func LockConfigObjectShared(ctx context.Context, tx meta.Tx, object int32) error {
	return lockConfig(ctx, tx, object, true)
}

func lockConfig(ctx context.Context, tx meta.Tx, object int32, shared bool) error {
	o, ok := configObjects[object]
	if !ok || shared && o.busyShared == "" {
		return fmt.Errorf("cluster: %d is not a registered configuration lock object of this mode (shared: %t)", object, shared)
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("cluster: the transaction does not come from the PostgreSQL store")
	}
	stmt, clause := "SELECT pg_advisory_xact_lock($1::int, $2::int)", o.busy
	if shared {
		stmt, clause = "SELECT pg_advisory_xact_lock_shared($1::int, $2::int)", o.busyShared
	}
	return postgres.ChangeWait(o.name, clause).Take(ctx, func() error {
		_, err := ptx.Exec(ctx, stmt, LockConfig, object)
		return err
	})
}

// RepositoryLock is one lock of LockRepository a transaction asks for: the repository's id and whether exclusively.
type RepositoryLock struct {
	ID        int64
	Exclusive bool
}

// LockRepositories takes the repository locks of locks (LockRepository), each once in the strongest mode asked for and in
// ascending id order, so that two transactions that take theirs in one call never wait for each other in a cycle. A lock the
// transaction holds already in a mode is taken again, which PostgreSQL counts and ends with the transaction as well. They work
// through a transaction-mode pooler. busy is the clause a wait that runs out is answered with (postgres.RepositoryWait), from the caller,
// who knows the subject.
func LockRepositories(ctx context.Context, tx meta.Tx, locks []RepositoryLock, busy string) error {
	if len(locks) == 0 {
		return nil
	}
	mode := make(map[int64]bool, len(locks))
	for _, l := range locks {
		if l.ID < 1 || l.ID > math.MaxInt32 {
			return fmt.Errorf("cluster: repository id %d is outside the int4 range of the repository locks", l.ID)
		}
		mode[l.ID] = mode[l.ID] || l.Exclusive
	}
	ids := make([]int64, 0, len(mode))
	for id := range mode {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("cluster: the transaction does not come from the PostgreSQL store")
	}
	return postgres.RepositoryWait(busy).Take(ctx, func() error {
		for _, id := range ids {
			stmt := "SELECT pg_advisory_xact_lock_shared($1::int, $2::int)"
			if mode[id] {
				stmt = "SELECT pg_advisory_xact_lock($1::int, $2::int)"
			}
			if _, err := ptx.Exec(ctx, stmt, LockRepository, int32(id)); err != nil { //nolint:gosec // checked above: 1 to math.MaxInt32
				return err
			}
		}
		return nil
	})
}

// LockSettings takes the lock of the settings (LockRepositorySettings) of the repositories ids, each once and in ascending id order,
// shared or exclusive, to the end of the transaction. What the caller decides by is read in a later statement: a statement that waited
// for the lock reads as of its start, before the change it waited for committed. It works through a transaction-mode pooler. busy is the
// clause a wait that runs out is answered with (postgres.RepositoryWait).
func LockSettings(ctx context.Context, tx meta.Tx, ids []int64, exclusive bool, busy string) error {
	keys, err := settingsKeys(ids)
	if err != nil || len(keys) == 0 {
		return err
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("cluster: the transaction does not come from the PostgreSQL store")
	}
	// unnest returns the array's elements in their order, and the lock is taken row by row.
	stmt := "SELECT pg_advisory_xact_lock_shared($1::int, id) FROM unnest($2::int[]) AS id"
	if exclusive {
		stmt = "SELECT pg_advisory_xact_lock($1::int, id) FROM unnest($2::int[]) AS id"
	}
	return postgres.RepositoryWait(busy).Take(ctx, func() error {
		_, err := ptx.Exec(ctx, stmt, LockRepositorySettings, keys)
		return err
	})
}

// settingsKeys are the second keys of the settings' locks of ids: each once, ascending.
func settingsKeys(ids []int64) ([]int32, error) {
	keys := make([]int32, 0, len(ids))
	for _, id := range ids {
		if id < 1 || id > math.MaxInt32 {
			return nil, fmt.Errorf("cluster: repository id %d is outside the int4 range of the settings' locks", id)
		}
		keys = append(keys, int32(id))
	}
	slices.Sort(keys)
	return slices.Compact(keys), nil
}

// The waits for the locks keyed by a repository's id or by a name in it. A name's lock may insert the name's row first, whose foreign key
// waits for a change of the repository, so their clauses say both.
var (
	waitDebCoordinates = postgres.ChangeWait(LockCategoryDebCoordinates, "Another package or index of the same Debian repository is being stored")
	nameLockWaits      = map[int32]postgres.LockWait{
		LockDebRemoteDirectory: postgres.ChangeWait(LockCategoryDebRemoteDirectory,
			"The same directory of the Debian repository, or the repository itself, is being changed"),
		LockGoModuleFold: postgres.ChangeWait(LockCategoryGoModuleFold,
			"Another version of the same Go module is being stored, or the repository is being changed"),
	}
)

// LockRepositoryKey takes the lock of a category whose second key is a repository's id (LockDebCoordinates), shared or exclusive, to the
// end of the transaction. It works through a transaction-mode pooler.
func LockRepositoryKey(ctx context.Context, tx meta.Tx, category int32, repoID int64, exclusive bool) error {
	if category != LockDebCoordinates {
		return fmt.Errorf("cluster: category %d is not keyed by a repository's id", category)
	}
	if repoID < 1 || repoID > math.MaxInt32 {
		return fmt.Errorf("cluster: repository id %d is outside the int4 range of the repository's locks", repoID)
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("cluster: the transaction does not come from the PostgreSQL store")
	}
	stmt := "SELECT pg_advisory_xact_lock_shared($1::int, $2::int)"
	if exclusive {
		stmt = "SELECT pg_advisory_xact_lock($1::int, $2::int)"
	}
	return waitDebCoordinates.Take(ctx, func() error {
		_, err := ptx.Exec(ctx, stmt, category, int32(repoID)) //nolint:gosec // checked above: 1 to math.MaxInt32
		return err
	})
}

// lockByName takes the lock of a name's row of lock_names, if the row exists; insertName inserts the row.
const (
	lockByName = `SELECT pg_advisory_xact_lock($1::int, id)::text FROM lock_names WHERE repo_id = $2 AND category = $1 AND name = $3`
	insertName = `INSERT INTO lock_names (category, repo_id, name) VALUES ($1, $2, $3) ON CONFLICT (repo_id, category, name) DO NOTHING`
)

// LockRepositoryName takes the exclusive lock of a category whose subject is a name within a repository (LockDebRemoteDirectory,
// LockGoModuleFold) to the end of the transaction. The second key is the id of the name's row of lock_names, which the first lock of
// the name inserts: no key hashes the name (R-ARCH-017). An insert that meets the row of a transaction that is not committed waits for
// it, as the lock would. It works through a transaction-mode pooler.
func LockRepositoryName(ctx context.Context, tx meta.Tx, category int32, repoID int64, name string) error {
	wait, ok := nameLockWaits[category]
	if !ok {
		return fmt.Errorf("cluster: category %d is not keyed by a name", category)
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("cluster: the transaction does not come from the PostgreSQL store")
	}
	return wait.Take(ctx, func() error { return lockName(ctx, ptx, category, repoID, name) })
}

// lockName takes the lock of the name's row, which it inserts when it is missing.
func lockName(ctx context.Context, ptx pgx.Tx, category int32, repoID int64, name string) error {
	for range 2 {
		var done string
		err := ptx.QueryRow(ctx, lockByName, category, repoID, name).Scan(&done)
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := ptx.Exec(ctx, insertName, category, repoID, name); err != nil {
			return err
		}
	}
	return fmt.Errorf("cluster: the name of category %d in repository %d has no row of lock_names after its insert", category, repoID)
}

// LeaseID names a lease and carries its registered number, the second key of
// LockLease.
type LeaseID struct {
	name   string
	number int32
}

// Name is the lease's name as the replica registry and the metrics show it.
func (l LeaseID) Name() string { return l.name }

// Number is the registered lease number.
func (l LeaseID) Number() int32 { return l.number }

// leaseRegistry holds the registered leases. The process has one (leaseIDs), filled by the package initialisation of the owners;
// a test builds its own, so a repeated run does not meet the registrations of the one before.
type leaseRegistry struct {
	mu     sync.Mutex
	byName map[string]LeaseID
	byNum  map[int32]LeaseID
}

func newLeaseRegistry() *leaseRegistry {
	return &leaseRegistry{byName: map[string]LeaseID{}, byNum: map[int32]LeaseID{}}
}

var leaseIDs = newLeaseRegistry()

// RegisterLease registers a lease number. It panics on a duplicate name or
// number or on a number below 1. Package initialisation of the owning package
// calls it.
func RegisterLease(name string, number int32) LeaseID { return leaseIDs.register(name, number) }

func (r *leaseRegistry) register(name string, number int32) LeaseID {
	if !areaPattern.MatchString(name) {
		panic(fmt.Sprintf("cluster: invalid lease name %q", name))
	}
	if number < 1 {
		panic(fmt.Sprintf("cluster: lease %q needs a number of 1 or more", name))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byName[name]; ok {
		panic(fmt.Sprintf("cluster: lease %q is registered twice", name))
	}
	if o, ok := r.byNum[number]; ok {
		panic(fmt.Sprintf("cluster: lease number %d is taken by %q", number, o.name))
	}
	id := LeaseID{name: name, number: number}
	r.byName[name] = id
	r.byNum[number] = id
	return id
}

// RegisteredLeases lists the registered leases by number.
func RegisteredLeases() []LeaseID { return leaseIDs.list() }

func (r *leaseRegistry) list() []LeaseID {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]LeaseID, 0, len(r.byNum))
	for _, id := range r.byNum {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].number < out[j].number })
	return out
}

// LeaseScheduler is the lease of the job scheduler (R-ARCH-016): lease number 1.
var LeaseScheduler = RegisterLease("scheduler", 1)
