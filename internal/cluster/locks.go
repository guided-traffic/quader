package cluster

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"sync"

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
)

// Object types of LockConfig. A new one gets its name in configObjectNames (lock_list.go), which the lock diagnostics show and
// LockConfigObject accepts.
const (
	// ConfigVirtualMembership serialises virtual-membership changes: the saves of virtual repositories, whose cycle check and
	// nesting depth read the whole graph (R-REPO-018). A first publish does not take it; it is ordered with a save by the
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

// LockConfigObject takes the transaction-scoped configuration lock of an
// object type as the first statement of a configuration transaction. It ends
// with the transaction and works through a transaction-mode pooler.
func LockConfigObject(ctx context.Context, tx meta.Tx, object int32) error {
	return lockConfig(ctx, tx, object, "SELECT pg_advisory_xact_lock($1::int, $2::int)")
}

// LockConfigObjectShared takes the configuration lock of an object type in the shared mode: the transactions that share it do not
// wait for each other, and one that takes it with LockConfigObject waits for all of them and they for it. The pre-commit step of a
// first publish shares the lock of the auto claims, so that a write of manual claims is ordered with it while the first publishes
// run side by side (Q-REPO-624). It ends with the transaction.
func LockConfigObjectShared(ctx context.Context, tx meta.Tx, object int32) error {
	return lockConfig(ctx, tx, object, "SELECT pg_advisory_xact_lock_shared($1::int, $2::int)")
}

func lockConfig(ctx context.Context, tx meta.Tx, object int32, stmt string) error {
	if _, ok := configObjectNames[object]; !ok {
		return fmt.Errorf("cluster: %d is not a registered configuration lock object", object)
	}
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return errors.New("cluster: the transaction does not come from the PostgreSQL store")
	}
	_, err := ptx.Exec(ctx, stmt, LockConfig, object)
	return err
}

// RepositoryLock is one lock of LockRepository a transaction asks for: the repository's id and whether exclusively.
type RepositoryLock struct {
	ID        int64
	Exclusive bool
}

// LockRepositories takes the repository locks of locks (LockRepository), each once in the strongest mode asked for and in
// ascending id order, so that two transactions that take theirs in one call never wait for each other in a cycle. A lock the
// transaction holds already in a mode is taken again, which PostgreSQL counts and ends with the transaction as well. They work
// through a transaction-mode pooler.
func LockRepositories(ctx context.Context, tx meta.Tx, locks []RepositoryLock) error {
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
