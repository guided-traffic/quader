package cluster

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The lock diagnostics of R-OPS-026: the advisory locks of the categories of R-ARCH-017 that are held or awaited in the database,
// named, each with the replica and the connection class its session's application_name carries.

// The names of the categories as the diagnostics show them and as ?category= takes them.
const (
	LockCategoryLease                = "lease"
	LockCategoryMigration            = "migration"
	LockCategoryConfig               = "config"
	LockCategoryRepository           = "repository"
	LockCategoryDebRemoteCoordinates = "deb_remote_coordinates"
	LockCategoryDebRemoteDirectory   = "deb_remote_directory"
	LockCategoryGoModuleFold         = "go_module_fold"
	LockCategoryRepositorySettings   = "repository_settings"
)

// LockCategories are the names of the categories the diagnostics show, in the order of their numbers.
func LockCategories() []string {
	return []string{
		LockCategoryLease, LockCategoryMigration, LockCategoryConfig, LockCategoryRepository, LockCategoryDebRemoteCoordinates,
		LockCategoryDebRemoteDirectory, LockCategoryGoModuleFold, LockCategoryRepositorySettings,
	}
}

// configObject is a registered object of LockConfig: its name, and what a request that waited for its lock in vain is told is going on
// (postgres.LockWait).
type configObject struct {
	name string
	// busy is the clause of LockConfigObject.
	busy string
	// busyShared is the clause of LockConfigObjectShared, which waits for the exclusive holders only; empty for a lock nobody shares.
	busyShared string
}

// configObjects are the registered objects of LockConfig.
var configObjects = map[int32]configObject{
	ConfigVirtualMembership: {
		name: "virtual_membership",
		busy: "Another virtual repository is being saved or deleted, and these changes are made one after the other",
	},
	ConfigDocuments: {name: "config_documents", busy: "A configuration document is being applied"},
	ConfigBastionRegistrations: {
		name: "bastion_registrations",
		busy: "Another Bastion is being registered, and Bastions are registered one after the other",
	},
	ConfigAutoClaims: {
		name:       "auto_claims",
		busy:       "Packages are being published for the first time or other namespace claims are being changed, which a change of claims waits for",
		busyShared: "Namespace claims are being changed",
	},
}

// LockItem is one held or awaited advisory lock.
type LockItem struct {
	Category string
	// Key is the lease's registered name, the configuration object's name, the repository's id of a repository lock, of the lock of
	// a repository's settings and of a Debian remote's coordinates, "<repository id>:<name>" of the lock of a name (a Debian remote's release directory, a Go module path's
	// fold), or the migration lock's second key (the step, "0"); an unregistered number, or a name whose row is not committed yet (its
	// first lock) or gone, is shown as its digits.
	Key string
	// Replica and Class come from the session's application_name (quader:<replica>:<class>, R-ARCH-019); both are empty for a
	// session that does not name itself so.
	Replica string
	Class   string
	PID     int32
	Granted bool
	// WaitStart is when a waiter began to wait; zero for a held lock.
	WaitStart time.Time
	// HeldSince is when the holding replica acquired a lease, from the replica registry (R-OPS-003); zero for every other lock and for
	// a lease the registry does not list.
	HeldSince time.Time
}

// LockSnapshot is one reading of the locks.
type LockSnapshot struct {
	SnapshotAt time.Time
	Items      []LockItem
}

// LockSource reads the lock diagnostics over a replica's database; it is the API's reader of R-OPS-026.
type LockSource struct {
	DB  *postgres.DB
	Sys config.System
}

// Locks runs [ListLocks] in one transaction on the request pool.
func (l LockSource) Locks(ctx context.Context, category string) (LockSnapshot, error) {
	var snap LockSnapshot
	err := l.DB.InPgxTx(ctx, func(tx pgx.Tx) (err error) {
		snap, err = ListLocks(ctx, tx, l.Sys, category)
		return err
	})
	return snap, err
}

// ListLocks reads the advisory locks and the replica registry in one transaction on the request pool, so it works through a
// transaction-mode pooler (R-OPS-026); it never asks another replica. category is one of [LockCategories], or empty for all. The
// result is a point-in-time snapshot, not atomic: PostgreSQL does not read pg_locks under the transaction's snapshot.
func ListLocks(ctx context.Context, tx pgx.Tx, sys config.System, category string) (LockSnapshot, error) {
	qs := q.New(tx)
	now, err := qs.DatabaseNow(ctx)
	if err != nil {
		return LockSnapshot{}, fmt.Errorf("reading the database's time: %w", err)
	}
	rows, err := qs.ListAdvisoryLocks(ctx)
	if err != nil {
		return LockSnapshot{}, fmt.Errorf("reading pg_locks: %w", err)
	}
	reps, err := ListReplicas(ctx, tx, sys)
	if err != nil {
		return LockSnapshot{}, err
	}
	since := map[string]map[string]time.Time{}
	for _, r := range reps {
		for _, l := range r.Leases {
			if since[r.Name] == nil {
				since[r.Name] = map[string]time.Time{}
			}
			since[r.Name][l.Name] = l.Since
		}
	}
	out := LockSnapshot{SnapshotAt: now.Time.UTC(), Items: []LockItem{}}
	for _, r := range rows {
		it, ok := lockItemOf(r)
		if !ok || category != "" && it.Category != category {
			continue
		}
		if it.Category == LockCategoryLease && it.Granted {
			it.HeldSince = leaseSince(since, it.Replica, it.Key)
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// lockItemOf names one row; a row of a category that is not registered (or the retired fetch category) is not shown.
func lockItemOf(r q.ListAdvisoryLocksRow) (LockItem, bool) {
	it := LockItem{Key: strconv.FormatInt(r.Object, 10), PID: r.Pid, Granted: r.Granted}
	if r.WaitStart.Valid && !r.Granted {
		it.WaitStart = r.WaitStart.Time.UTC()
	}
	category, ok := lockNumber(r.Category)
	if !ok {
		return LockItem{}, false
	}
	object, known := lockNumber(r.Object)
	switch category {
	case LockLease:
		it.Category = LockCategoryLease
		if id, ok := leaseIDs.byNumber(object); known && ok {
			it.Key = id.Name()
		}
	case LockMigration:
		it.Category = LockCategoryMigration
	case LockConfig:
		it.Category = LockCategoryConfig
		if o, ok := configObjects[object]; known && ok {
			it.Key = o.name
		}
	case LockRepository:
		it.Category = LockCategoryRepository
	case LockDebRemoteCoordinates:
		it.Category = LockCategoryDebRemoteCoordinates
	case LockRepositorySettings:
		it.Category = LockCategoryRepositorySettings
	case LockDebRemoteDirectory, LockGoModuleFold:
		it.Category = LockCategoryDebRemoteDirectory
		if category == LockGoModuleFold {
			it.Category = LockCategoryGoModuleFold
		}
		if r.LockName != "" {
			it.Key = r.LockName
		}
	default:
		return LockItem{}, false
	}
	it.Replica, it.Class = splitApplicationName(r.ApplicationName)
	return it, true
}

// lockNumber reads a key column (an oid, 0..2^32-1) as the int4 Quader locks with; every number Quader registers is positive, so a
// value above the int4 range is no registered key.
func lockNumber(v int64) (int32, bool) {
	if v < 0 || v > math.MaxInt32 {
		return 0, false
	}
	return int32(v), true
}

// splitApplicationName reads quader:<replica>:<class>; a replica name may itself hold a colon, the class never does.
func splitApplicationName(s string) (replica, class string) {
	rest, ok := strings.CutPrefix(s, "quader:")
	if !ok {
		return "", ""
	}
	i := strings.LastIndexByte(rest, ':')
	if i <= 0 || i == len(rest)-1 {
		return "", ""
	}
	return rest[:i], rest[i+1:]
}

// leaseSince finds when the replica acquired the lease. application_name cuts a long replica name (postgres.ApplicationName), so a
// name that is a prefix of exactly one registered replica's name is that replica.
func leaseSince(since map[string]map[string]time.Time, replica, lease string) time.Time {
	if t, ok := since[replica][lease]; ok {
		return t
	}
	var found time.Time
	n := 0
	for name, leases := range since {
		if t, ok := leases[lease]; ok && replica != "" && strings.HasPrefix(name, replica) {
			found, n = t, n+1
		}
	}
	if n == 1 {
		return found
	}
	return time.Time{}
}

// byNumber returns the lease registered under a number.
func (r *leaseRegistry) byNumber(n int32) (LeaseID, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.byNum[n]
	return id, ok
}
