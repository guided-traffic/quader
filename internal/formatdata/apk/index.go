package apk

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// IndexJobKind builds the two indexes of every changed architecture directory of a local apk repository on the shared frame
// (indexjob: queue index, coalesce, key "index:<repository id>", R-APK-009). Its handler is [Indexer.Build] (build.go).
const IndexJobKind = "apk-index"

// indexKind is IndexJobKind, declared: the fix-up of a restore writes it outside the registry (Q-ARCH-1392).
var indexKind = indexjob.DeclareKind(IndexJobKind)

// DefaultIndexDelay is apk.index_delay's default, used when Options.IndexDelay is zero.
const DefaultIndexDelay = 2 * time.Second

// KeyCustody is what the data port reads of the platform's custody (internal/repokeys, R-REPO-080): the keys of a repository for its key
// files (R-APK-011) and the keys that sign a build, opened (R-APK-010, R-APK-012).
type KeyCustody interface {
	List(ctx context.Context, repoID int64) (repokeys.Listing, error)
	Signers(ctx context.Context, repoID int64) ([]repokeys.SigningKey, error)
}

// dirSeq is a directory's numbers after a raise.
type dirSeq struct{ change, built int64 }

// DirsChanged raises change_seq of the directories a change of their packages touched, creating a directory's row with its first
// package, and enqueues the build that publishes the change after apk.index_delay, both in the transaction's pre-commit step on the
// shared frame (indexjob.Raiser, R-APK-009).
func (s *Store) DirsChanged(_ context.Context, tx meta.Tx, repoID int64, dirs []string, raised func(dir string, changeSeq int64)) error {
	if len(dirs) == 0 {
		return nil
	}
	var after indexjob.After[dirSeq]
	if raised != nil {
		after = func(_ context.Context, _ meta.Tx, seqs map[string]dirSeq) error {
			for _, d := range dirs {
				if v, ok := seqs[d]; ok {
					raised(d, v.change)
				}
			}
			return nil
		}
	}
	s.raiser().Add(tx, repoID, dirs, true, after)
	return nil
}

// DirsLeft names the directories a package file left in tx: a restore's replay withholds their indexes until the next build (Q-ARCH-1534).
// A virtual repository stores no index and asks its members' holds, so nothing above is written.
func (s *Store) DirsLeft(_ context.Context, tx meta.Tx, repoID int64, dirs []string) error {
	s.raiser().Left(tx, repoID, dirs)
	return nil
}

func (s *Store) raiser() indexjob.Raiser[dirSeq] {
	return indexjob.Raiser[dirSeq]{
		Slot: "apk", Replay: s.o.Replay,
		Raise: func(ctx context.Context, tx meta.Tx, repoID int64, dirs []string) (map[string]dirSeq, error) {
			qs, err := txQueries(tx)
			if err != nil {
				return nil, err
			}
			rs, err := qs.ApkRaiseDirs(ctx, q.ApkRaiseDirsParams{RepoID: repoID, Dirs: dirs})
			if err != nil {
				return nil, err
			}
			out := make(map[string]dirSeq, len(rs))
			for _, r := range rs {
				out[r.Dir] = dirSeq{change: r.ChangeSeq, built: r.BuiltSeq}
			}
			return out, nil
		},
		Enqueue: func(ctx context.Context, tx meta.Tx, repoID int64) error {
			delay := s.o.IndexDelay
			if delay <= 0 {
				delay = DefaultIndexDelay
			}
			return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, delay)
		},
	}
}

// KeysChanged is the format's part of a change of a repository's keys, the custody's hook (repokeys.Format.Changed): it raises
// change_seq of every directory, so the next build signs with the keys now in force (R-APK-012), and enqueues that build without delay
// where the queue runs; a restore's replay raises the sequences only.
func (s *Store) KeysChanged(ctx context.Context, tx meta.Tx, repoID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if _, err := qs.ApkRaiseAllDirs(ctx, repoID); err != nil {
		return err
	}
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, 0)
}

// ReindexKind is the kind of the job Reindex enqueues (R-REPO-016). It implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return IndexJobKind }

// Reindex enqueues the full build of every directory the reindex endpoint asks for on the shared frame (indexjob.Reindex, R-APK-009,
// R-REPO-016), in the caller's transaction.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable, "apk: this replica runs no index build queue")
	}
	return indexjob.Reindex(ctx, tx, s.o.Jobs, IndexJobKind, repoID, by)
}

// EnqueueFullBuilds enqueues a full build of every local apk repository, in tx: the fix-up of a restore. It needs no queue: the restore
// holds none, and the workers find the rows by polling.
func EnqueueFullBuilds(ctx context.Context, tx meta.Tx) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	ids, err := qs.ApkIndexedRepositories(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := jobs.EnqueueTx(ctx, tx, indexKind, indexjob.Spec(IndexJobKind, id, 0, indexjob.Args{Full: true}, nil, "")); err != nil {
			return err
		}
	}
	return nil
}

// Keys returns the key files a client fetches (R-APK-011): the primary key's and, during a rotation, the next key's, in that order.
func (s *Store) Keys(ctx context.Context, repoID int64) ([]rows.KeyFile, error) {
	if s.o.Keys == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "apk: the data port reads the signing keys from a custody it was not given")
	}
	l, err := s.o.Keys.List(ctx, repoID)
	if err != nil {
		return nil, err
	}
	var out []rows.KeyFile
	for _, state := range []string{repokeys.StatePrimary, repokeys.StateNext} {
		if i := slices.IndexFunc(l.Keys, func(k repokeys.Key) bool { return k.State == state }); i >= 0 && l.Keys[i].KeyName != "" {
			out = append(out, rows.KeyFile{Name: l.Keys[i].KeyName, Public: l.Keys[i].PublicKey})
		}
	}
	return out, nil
}

// Signers opens the keys that sign a repository's indexes, the primary first and the next key during a rotation (R-APK-010, R-APK-012):
// a local repository's build and a virtual repository's merge (R-APK-018). None when the repository has no primary key. Each key is
// handed out as repokeys.Opaque: apk's writers take a crypto.Signer, and this one signs and shows its public part, never its private
// numbers (Q-ARCH-1503).
func (s *Store) Signers(ctx context.Context, repoID int64) ([]dirindex.Signer, error) {
	out, _, err := s.signers(ctx, repoID)
	return out, err
}

// signers is Signers with the keys' fingerprints. The secrets are cleared once read.
func (s *Store) signers(ctx context.Context, repoID int64) ([]dirindex.Signer, []string, error) {
	if s.o.Keys == nil {
		return nil, nil, errors.New("apk: the signing keys are read from a custody the data port was not given")
	}
	keys, err := s.o.Keys.Signers(ctx, repoID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]dirindex.Signer, 0, len(keys))
	fps := make([]string, 0, len(keys))
	defer func() {
		for _, k := range keys {
			clear(k.Secret)
		}
	}()
	for _, k := range keys {
		key, perr := repokeys.OpenRSASigner(k.Secret)
		name, nerr := keyNameOf(k)
		if err := errors.Join(perr, nerr); err != nil {
			return nil, nil, fmt.Errorf("apk: a signing key cannot be read back: %w", err)
		}
		out = append(out, dirindex.Signer{KeyName: name, Key: key})
		fps = append(fps, k.Fingerprint)
	}
	return out, fps, nil
}

// DirPackages are the live package rows of a repository's directory, by name and version: what a remote member a caller may not fill
// has stored of a directory (R-APK-018).
func (s *Store) DirPackages(ctx context.Context, repoID int64, dir string) ([]rows.Package, error) {
	var out []rows.Package
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ApkDirPackages(ctx, q.ApkDirPackagesParams{RepoID: repoID, Dirs: []string{dir}})
		out = make([]rows.Package, 0, len(rs))
		for _, r := range rs {
			out = append(out, packageOf(r))
		}
		return err
	})
	return out, err
}

// Dirs lists the architecture directories of a repository with their index state (R-APK-009, R-API-090).
func (s *Store) Dirs(ctx context.Context, repoID int64) ([]rows.Dir, error) {
	return s.dirStates(ctx, repoID, nil)
}

func (s *Store) dirStates(ctx context.Context, repoID int64, dir *string) ([]rows.Dir, error) {
	var out []rows.Dir
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		arg := q.ApkDirStatesParams{RepoID: repoID}
		if dir != nil {
			arg.Dir.String, arg.Dir.Valid = *dir, true
		}
		rs, err := qs.ApkDirStates(ctx, arg)
		if err != nil {
			return err
		}
		out = make([]rows.Dir, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Dir{
				Dir: r.Dir, ChangeSeq: r.ChangeSeq, BuiltSeq: r.BuiltSeq, Generation: r.Generation, PublishedAt: publishedAt(r.PublishedUs),
				State: indexjob.StateOf(r.State, r.ChangeSeq, r.BuiltSeq), Reason: r.Reason, SignedBy: r.SignedBy, Packages: r.Packages,
			})
		}
		return nil
	})
	return out, err
}

func publishedAt(us int64) *time.Time {
	if us == 0 {
		return nil
	}
	return indexjob.MicrosTime(us)
}

// WaitDir returns a directory once its published number has reached seq, or after maxWait with the state it has reached; found is
// false for a directory the repository does not have. It holds no transaction.
func (s *Store) WaitDir(ctx context.Context, repoID int64, dir string, seq int64, maxWait time.Duration) (rows.Dir, bool, error) {
	read := func(ctx context.Context) (rows.Dir, bool, error) {
		ds, err := s.dirStates(ctx, repoID, &dir)
		if err != nil || len(ds) == 0 {
			return rows.Dir{}, false, err
		}
		return ds[0], true, nil
	}
	return indexjob.Wait(ctx, read, func(d rows.Dir) int64 { return d.BuiltSeq }, seq, maxWait)
}

// failDir records a failed build of a directory: its published pair stays, its state says why (R-REPO-081).
func (s *Store) failDir(ctx context.Context, repoID int64, dir string, readSeq int64, reason string) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		if err := s.run(ctx, tx, func(qs *q.Queries) error {
			return qs.ApkFailDir(ctx, q.ApkFailDirParams{Reason: reason, RepoID: repoID, Dir: dir, ReadSeq: readSeq})
		}); err != nil {
			return err
		}
		return indexjob.Failed(ctx, tx, repoID, dir, reason)
	})
}

var errNoBuilder = errors.New("apk: this process builds no indexes")

// RegisterJobs registers the kind apk-index in the registry the composition root freezes. indexer gives the builder of the replica,
// asked when a job runs; nil, or a nil result, fails the job permanently.
func RegisterJobs(r *jobs.Registry, indexer func() *Indexer) {
	r.Register(indexKind, func(ctx context.Context, run *jobs.Run) error {
		var x *Indexer
		if indexer != nil {
			x = indexer()
		}
		if x == nil {
			return jobs.Permanent(errNoBuilder)
		}
		repoID, args, err := indexjob.Target(run)
		if err != nil {
			return err
		}
		return x.Build(ctx, repoID, args)
	})
}

// keyNameOf is a signing key's file name; a key of the kind rsa always has one.
func keyNameOf(k repokeys.SigningKey) (string, error) {
	if k.KeyName == "" {
		return "", fmt.Errorf("apk: the signing key %s has no key file name", k.Fingerprint)
	}
	return k.KeyName, nil
}

// HoldPendingIndexes withholds, in tx, the indexes of every directory whose build was outstanding in the database a restore brought back,
// and enqueues the builds (indexjob.HoldPending, Q-ARCH-1535).
func HoldPendingIndexes(ctx context.Context, tx meta.Tx) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	rs, err := qs.ApkPendingDirs(ctx)
	if err != nil {
		return err
	}
	pending := make([]indexjob.PendingUnit, len(rs))
	for i, r := range rs {
		pending[i] = indexjob.PendingUnit{RepoID: r.RepoID, Unit: r.Dir}
	}
	return indexjob.HoldPending(ctx, tx, indexKind, pending, nil)
}
