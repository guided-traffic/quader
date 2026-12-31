// Package meta holds what every layer shares about the metadata store without
// knowing PostgreSQL: the transaction interface that domain code is handed and
// the revision-column registry (R-ARCH-009, R-BAK-022).
//
// It is a leaf package. It imports nothing from the module and no driver, so
// formats and the domain stay free of SQL; internal/meta/postgres implements
// the interfaces.
package meta

import (
	"context"
	"errors"
)

// Roles a replica or a command runs in (R-ARCH-001). The class of a connection
// follows from the role (R-ARCH-019).
const (
	RoleAPI      = "api"
	RolePackages = "packages"
	RoleWeb      = "web"
	RoleWorker   = "worker"
	RoleAll      = "all"
	RoleBackup   = "backup"
)

// RunsWorkers reports whether a role runs singleton work and therefore holds a
// lease pool (R-ARCH-017): worker and all.
func RunsWorkers(role string) bool { return role == RoleWorker || role == RoleAll }

// Tx is one database transaction at READ COMMITTED (R-ARCH-019). It is only
// valid inside the function passed to the runner that created it.
//
// Tx is opaque on purpose: it has no way to run SQL, so a format or any other
// caller that is handed one cannot (R-ARCH-008). It carries what the code
// around a transaction needs: hooks that run around the commit and a slot for
// per-transaction state. The packages that own SQL (internal/meta/postgres,
// internal/cluster, the stores of internal/blob and internal/jobs) reach the
// transaction behind it with postgres.Unwrap and run sqlc queries on it.
type Tx interface {
	// Before registers fn to run after the transaction function returned nil
	// and before COMMIT, on the same transaction, at StageWork: in registration
	// order, before every hook of a later stage. An error rolls the transaction
	// back.
	Before(fn func(ctx context.Context, tx Tx) error)
	// BeforeAt registers fn like Before, at a stage of the pre-commit step: the
	// hooks run stage by stage and, within a stage, in registration order. A
	// hook that a hook registers runs once the stages before its own are done;
	// a hook registers none of a stage earlier than its own (it panics).
	// The later stages take the rows that many writers take, so that each is
	// held for the commit only and none is held while the transaction waits for
	// another writer's row of an earlier kind (Q-REPO-624).
	BeforeAt(stage Stage, fn func(ctx context.Context, tx Tx) error)
	// After registers fn to run once the transaction has committed, in
	// registration order. It does not run after a rollback, and a retried
	// transaction registers its hooks again. This is where signal areas are
	// published (R-ARCH-018).
	After(fn func())
	// OnRollback registers fn to run when this attempt ends without a commit:
	// the function or a Before hook failed, COMMIT failed, or the attempt was
	// cut short. It runs once per attempt, after the rollback, and never after
	// a commit. State that must not outlive the attempt is released here.
	OnRollback(fn func())
	// Value returns what SetValue stored for key in this attempt, or nil. The
	// slot belongs to the attempt: a retried transaction starts empty. key
	// should be a value of a package-private type so that packages cannot
	// collide.
	Value(key any) any
	// SetValue stores v for key in this attempt.
	SetValue(key, v any)
}

// Stage is a stage of a transaction's pre-commit step (Tx.BeforeAt). A row that every writer of one repository, or of the instance,
// writes is taken in a stage after the work that waits for nothing of that kind: the row is held from there to the commit, and the
// writers of that row wait for each other for that time only (Q-ARCH-1118, Q-REPO-624).
type Stage int

// The stages, in the order they run.
const (
	// StageWork is the stage of Before: checks, reads and writes whose rows no other writer of the repository takes.
	StageWork Stage = iota
	// StageRepositorySettings takes the shared lock of the settings a write goes by, before any row of the repository that other writers
	// wait for, and reads them again (Q-ARCH-180850).
	StageRepositorySettings
	// StageRepositoryRows takes a row that every write of a kind into one repository takes: a Debian suite's change_seq and the
	// repository's waiting index build (Q-DEB-157), the row of an RPM folder (Q-RPM-72130), the index revision of a Conda repository
	// (Q-CONDA-87330), the claims version of an auto claim (Q-REPO-624).
	StageRepositoryRows
	// StageInstanceRows takes a row that every write of a kind on the whole instance takes: the waiting malware scan (R-MAL-004).
	StageInstanceRows
	// StageChangeLog writes the change log after every other change, so that the row of a change area is held for the commit only
	// (R-ARCH-018 step 1), and runs the hooks that read the epoch it wrote, registered after the Notify (they record the audit events
	// of authorization and of projects and store an idempotent answer that carries the epoch).
	StageChangeLog
	// StageAudit writes the rows of the audit events the transaction recorded, last and nothing else, so that their time is the
	// commit's but for the commit itself (Q-BAS-52670).
	StageAudit
	// stages is the number of stages.
	stages
)

// Runner runs a function in a transaction and retries serialization failures,
// deadlocks and ErrConcurrentChange (R-ARCH-019). Host.InTx of the formats
// contract is this method.
type Runner interface {
	InTx(ctx context.Context, fn func(tx Tx) error) error
}

// ErrConcurrentChange is what a transaction function or a Before hook returns,
// wrapped or not, when a transaction that committed meanwhile changed what it
// decided on without a lock: the runner rolls the attempt back and runs it
// again, as after a serialization failure, and the next attempt decides on the
// new state (Q-ARCH-1118).
var ErrConcurrentChange = errors.New("meta: a concurrent transaction changed what this one decided on")
