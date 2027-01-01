package rpm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The remote class's tables (migration 00304, formats/rpm.md R-RPM-016, R-RPM-017, Q-RPM-55): the snapshot of each root a remote
// served, repomd.xml and its signature with what verified them, and the rows of the packages its primary lists. They are data as the
// packages' rows are: a restore that left the remote caches out drops them with the caches (PurgeRemoteCaches), so that the first
// request reads the upstream again.
func init() {
	tables.Register("rpm_remote_roots", tables.Data, tables.Options{})
	tables.Register("rpm_remote_packages", tables.Data, tables.Options{})
	// What the version screens show of a cached package (migration 00395, R-RPM-026), as a local file's row holds its entries.
	tables.Register("rpm_remote_descriptions", tables.Data, tables.Options{})
	// That an upstream lacks a root is a recent fact (migration 00306, Q-RPM-70): after a restore the next fetch finds it again.
	tables.Register("rpm_remote_absent_roots", tables.Transient, tables.Options{})
}

// sum32 is a stored SHA-256, zero for NULL.
func sum32(b []byte) [32]byte {
	var out [32]byte
	copy(out[:], b)
	return out
}

// lim is a page size as the statements take it.
func lim(n int) int32 {
	return int32(min(max(n, 0), math.MaxInt32)) //nolint:gosec // G115: clamped to the int32 range
}

// fromMicros is a time the statements read as microseconds since the epoch; zero for 0.
func fromMicros(us int64) time.Time {
	if us == 0 {
		return time.Time{}
	}
	return time.UnixMicro(us).UTC()
}

// orEmpty is a list the statements take: never nil.
func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// RemoteRoot implements the port.
func (s *Store) RemoteRoot(ctx context.Context, tx meta.Tx, repoID int64, root string) (rows.RemoteRoot, bool, error) {
	var out rows.RemoteRoot
	var found bool
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.RpmRemoteRoot(ctx, q.RpmRemoteRootParams{RepoID: repoID, Root: root})
		if err != nil || len(rs) == 0 {
			return err
		}
		r := rs[0]
		out = rows.RemoteRoot{
			Root: root, RepoMD: r.Repomd, Signature: r.Signature, RepoMDSHA256: sum32(r.RepomdSha256), SignatureSHA256: sum32(r.SignatureSha256),
			KeysSHA256: sum32(r.KeysSha256), SignedBy: r.SignedBy, Revision: r.Revision, FetchedAt: fromMicros(r.FetchedUs),
			ParsedSHA256: sum32(r.ParsedSha256), Packages: int(r.Packages), RefusedAt: fromMicros(r.RefusedUs),
			Refusal: rows.Refusal{Code: r.RefusalCode, Detail: r.Refusal, Keys: r.RefusedKeys},
		}
		found = true
		return nil
	})
	return out, found, err
}

// settingsChanging words a wait for the lock of the repository's settings, or for its row under a save, that runs out.
const settingsChanging = "The settings of the repository are being changed"

// PutRemoteRoot implements the port. The lock of the repository's settings is shared before the root is written; the update of the address
// takes it exclusively and then drops every root (DropRemoteTree): a pair of the address before is stored before the drop, or refused here.
func (s *Store) PutRemoteRoot(ctx context.Context, tx meta.Tx, repoID int64, upstream string, r rows.RemoteRoot) (bool, error) {
	var stored bool
	var wentBack string // the repository of a root that went back with this pair
	err := s.runTx(ctx, tx, func(tx meta.Tx, qs *q.Queries) error {
		stored, wentBack = false, "" // a retry of the transaction decides anew
		if err := cluster.LockSettings(ctx, tx, []int64{repoID}, false, settingsChanging); err != nil {
			return err
		}
		now, err := postgres.TakeRows(ctx, postgres.RepositoryWait(settingsChanging), func() ([]q.ProxyRepositoryKeyShareRow, error) {
			return qs.ProxyRepositoryKeyShare(ctx, repoID)
		})
		if err != nil {
			return err
		}
		if len(now) > 0 && now[0].Url != upstream {
			return errs.E(errs.Unavailable, errs.CodeUnavailable,
				"The address of the repository's upstream changed while its repomd.xml was fetched from the one before; retry.", errs.WithRetryAfter(time.Second))
		}
		p := q.RpmRemotePutRootParams{
			RepoID: repoID, Root: r.Root, Repomd: r.RepoMD, RepomdSha256: r.RepoMDSHA256[:], KeysSha256: r.KeysSHA256[:], SignedBy: r.SignedBy,
			Revision: r.Revision, FetchedUs: r.FetchedAt.UnixMicro(),
		}
		if r.Signature != nil {
			p.Signature, p.SignatureSha256 = r.Signature, r.SignatureSHA256[:]
		}
		if !r.MadeAt.IsZero() {
			p.MadeUs = r.MadeAt.UnixMicro()
		}
		put, err := qs.RpmRemotePutRoot(ctx, p)
		if err != nil || len(put) == 0 {
			return err
		}
		stored = true
		if put[0] {
			if wentBack, err = nameOf(ctx, qs, repoID); err != nil {
				return err
			}
		}
		if err := qs.RpmRemoteClearAbsent(ctx, q.RpmRemoteClearAbsentParams{RepoID: repoID, Root: r.Root}); err != nil {
			return err
		}
		rs, err := qs.RpmRemoteRoot(ctx, q.RpmRemoteRootParams{RepoID: repoID, Root: r.Root})
		if err != nil || len(rs) == 0 || sum32(rs[0].ParsedSha256) == r.RepoMDSHA256 {
			return err
		}
		if err := s.enqueueParse(ctx, tx, repoID, nil); err != nil {
			return err
		}
		// A remote member's changed repomd.xml is an input of the virtual repositories that list it (R-RPM-021).
		return s.enqueueVirtualsOf(ctx, tx, qs, repoID)
	})
	if count := s.rollbacks.Load(); err == nil && wentBack != "" && count != nil {
		(*count)(wentBack)
	}
	return stored, err
}

// nameOf is a repository's qualified name, "" for one that is gone.
func nameOf(ctx context.Context, qs *q.Queries, repoID int64) (string, error) {
	rs, err := qs.RpmRemoteRepo(ctx, repoID)
	if err != nil || len(rs) == 0 {
		return "", err
	}
	return qname.Repo{Project: rs[0].Project, Key: rs[0].Key}.String(), nil
}

// BindRollbackCounter implements the port.
func (s *Store) BindRollbackCounter(count func(repo string)) { s.rollbacks.Store(&count) }

// MarkRemoteRootAbsent records that the upstream at the address had no repomd.xml in a root when it was asked (Q-RPM-70), so that the
// shadowing lookup counts the root as serving nothing until the remote's period of a missing file has passed since, or an invalidation
// covers the asking (Q-REPO-206350). It records nothing once the repository has left the address, and nothing for a zero time, which no
// upstream was asked at.
func (s *Store) MarkRemoteRootAbsent(ctx context.Context, repoID int64, upstream, root string, asked time.Time) error {
	if asked.IsZero() {
		return nil
	}
	return s.runTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
		if err := cluster.LockSettings(ctx, tx, []int64{repoID}, false, settingsChanging); err != nil {
			return err
		}
		return qs.RpmRemoteAbsent(ctx, q.RpmRemoteAbsentParams{RepoID: repoID, Root: root, Upstream: upstream, AskedUs: asked.UnixMicro()})
	})
}

// RefuseRemoteRoot implements the port.
func (s *Store) RefuseRemoteRoot(ctx context.Context, repoID int64, root string, why rows.Refusal) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.RpmRemoteRefuseRoot(ctx, q.RpmRemoteRefuseRootParams{
			Refusal: why.Detail, RefusalCode: why.Code, RefusedKeys: orEmpty(why.Keys), RepoID: repoID, Root: root,
		})
	})
}

// ClearRemoteRootRefusal implements the port.
func (s *Store) ClearRemoteRootRefusal(ctx context.Context, repoID int64, root string, repomd [32]byte) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.RpmRemoteClearRefusal(ctx, q.RpmRemoteClearRefusalParams{RepoID: repoID, Root: root, RepomdSha256: repomd[:]})
	})
}

// RemoteRootStates reads what a remote holds of at most limit roots, by root: the composition root's read of a remote's index state
// (api-and-ui.md R-API-090).
func (s *Store) RemoteRootStates(ctx context.Context, repoID int64, limit int) ([]rows.RootState, error) {
	var out []rows.RootState
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmRemoteRootStates(ctx, q.RpmRemoteRootStatesParams{RepoID: repoID, Lim: lim(limit)})
		out = make([]rows.RootState, len(rs))
		for i, r := range rs {
			out[i] = rows.RootState{
				Root: r.Root, Revision: r.Revision, StoredAt: fromMicros(r.FetchedUs), RefusedAt: fromMicros(r.RefusedUs),
				Refusal: rows.Refusal{Code: r.RefusalCode, Detail: r.Refusal, Keys: r.RefusedKeys},
			}
			if r.WentBackUs != 0 {
				out[i].WentBack = rows.WentBack{Since: fromMicros(r.WentBackUs), Newest: fromMicros(r.NewestUs)}
			}
		}
		return err
	})
	return out, err
}

// SetRemoteRootKeys implements the port.
func (s *Store) SetRemoteRootKeys(ctx context.Context, repoID int64, root string, repomd, keys [32]byte, signedBy string) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.RpmRemoteRootKeys(ctx, q.RpmRemoteRootKeysParams{
			KeysSha256: keys[:], SignedBy: signedBy, RepoID: repoID, Root: root, RepomdSha256: repomd[:],
		})
	})
}

// DropRemoteRoots implements the port.
func (s *Store) DropRemoteRoots(ctx context.Context, tx meta.Tx, repoID int64, roots []string) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		return qs.RpmRemoteDropRoots(ctx, q.RpmRemoteDropRootsParams{RepoID: repoID, Roots: orEmpty(roots)})
	})
}

// DropRemoteTree implements the port.
func (s *Store) DropRemoteTree(ctx context.Context, tx meta.Tx, repoID int64) error {
	return s.run(ctx, tx, func(qs *q.Queries) error {
		if err := qs.RpmRemoteDropRepo(ctx, repoID); err != nil {
			return err
		}
		return qs.RpmRemoteDropAbsent(ctx, repoID)
	})
}

// RemotePackageAt implements the port.
func (s *Store) RemotePackageAt(ctx context.Context, tx meta.Tx, repoID int64, path string) ([]rows.RemotePackage, error) {
	var out []rows.RemotePackage
	err := s.run(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.RpmRemotePackageAt(ctx, q.RpmRemotePackageAtParams{RepoID: repoID, Path: path})
		out = make([]rows.RemotePackage, len(rs))
		for i, r := range rs {
			out[i] = rows.RemotePackage{
				Root: r.Root, Path: path, Name: r.Name, EVR: r.Evr, Arch: r.Arch, Size: r.Size, ChecksumType: r.ChecksumType, Checksum: r.Checksum,
			}
		}
		return err
	})
	return out, err
}

// RemoteNameRows implements the port.
func (s *Store) RemoteNameRows(ctx context.Context, repoID int64, name string, roots []string, limit int) ([]rows.RemotePackage, error) {
	var out []rows.RemotePackage
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmRemoteNameRows(ctx, q.RpmRemoteNameRowsParams{RepoID: repoID, Name: name, Roots: orEmpty(roots), PageSize: lim(limit)})
		out = make([]rows.RemotePackage, len(rs))
		for i, r := range rs {
			out[i] = rows.RemotePackage{Root: r.Root, Path: r.Path, Name: name, EVR: r.Evr, Arch: r.Arch, Size: r.Size}
		}
		return err
	})
	return out, err
}

// RemoteSearch implements the port.
func (s *Store) RemoteSearch(ctx context.Context, repoID int64, roots, words []string, after string, limit int) ([]string, error) {
	patterns := make([]string, 0, len(words))
	for _, w := range words {
		if p := textfold.Pattern(w); p != "" {
			patterns = append(patterns, p)
		}
	}
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.RpmRemoteSearch(ctx, q.RpmRemoteSearchParams{
			RepoID: repoID, After: after, Roots: orEmpty(roots), Patterns: patterns, Lim: lim(limit),
		})
		return err
	})
	return out, err
}

// RemoteRootsParsed implements the port.
func (s *Store) RemoteRootsParsed(ctx context.Context, repoID int64, roots []string, name string) ([]rows.RootParsed, error) {
	var out []rows.RootParsed
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmRemoteRootsParsed(ctx, q.RpmRemoteRootsParsedParams{RepoID: repoID, Roots: orEmpty(roots), Name: name})
		out = make([]rows.RootParsed, len(rs))
		for i, r := range rs {
			out[i] = rows.RootParsed{Root: r.Root, Parsed: r.Parsed, Snapshot: r.Snapshot, Renewed: r.Renewed, Serves: r.Serves}
			if r.ParsedUs > 0 {
				out[i].ParsedAt = time.UnixMicro(r.ParsedUs).UTC()
			}
		}
		return err
	})
	return out, err
}

// RemoteStoresAny implements the port.
func (s *Store) RemoteStoresAny(ctx context.Context, repoID int64, paths []string) (stored bool, err error) {
	err = s.run(ctx, nil, func(qs *q.Queries) (err error) {
		stored, err = qs.RpmRemoteStoresAny(ctx, q.RpmRemoteStoresAnyParams{RepoID: repoID, Paths: orEmpty(paths)})
		return err
	})
	return stored, err
}

// RemoteHoldsName implements the port.
func (s *Store) RemoteHoldsName(ctx context.Context, repoID int64, name string, roots []string) (held bool, err error) {
	err = s.run(ctx, nil, func(qs *q.Queries) (err error) {
		held, err = qs.RpmRemoteHoldsName(ctx, q.RpmRemoteHoldsNameParams{RepoID: repoID, Name: name, Roots: orEmpty(roots)})
		return err
	})
	return held, err
}

// RemoteSignatures reads the stored repomd.xml.asc of at most limit roots of a remote, by root: the composition root's read of the
// notice of a remote whose upstream signs while it holds no upstream keys (api-and-ui.md Q-UI-2379).
func (s *Store) RemoteSignatures(ctx context.Context, repoID int64, limit int) ([]rows.RootSignature, error) {
	var out []rows.RootSignature
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.RpmRemoteSignatures(ctx, q.RpmRemoteSignaturesParams{RepoID: repoID, Lim: lim(limit)})
		out = make([]rows.RootSignature, len(rs))
		for i, r := range rs {
			out[i] = rows.RootSignature{Root: r.Root, Signature: r.Signature}
		}
		return err
	})
	return out, err
}

// EnqueueRemoteParse implements the port.
func (s *Store) EnqueueRemoteParse(ctx context.Context, tx meta.Tx, repoID int64, fetch []string) error {
	return s.runTx(ctx, tx, func(tx meta.Tx, _ *q.Queries) error { return s.enqueueParse(ctx, tx, repoID, fetch) })
}

// RenewRemoteRoots implements the port.
func (s *Store) RenewRemoteRoots(ctx context.Context, repoID int64, roots []string) error {
	return s.runTx(ctx, nil, func(tx meta.Tx, _ *q.Queries) error {
		return s.enqueueParseArgs(ctx, tx, RemoteParseArgs{RepoID: repoID, Renew: roots})
	})
}

// RemoteParseArgs are the arguments of the job rpm-remote-parse: the repository, the roots whose snapshot the run fetches first when it
// has none (the shadowing lookup's, R-RPM-018), those it asks for although one is stored (Renew: the engine sends a request for what is
// past its period or covered by an invalidation), and the roots a read of the index parsed whose stored packages the run holds to their
// rows (ReadRemoteRoot).
type RemoteParseArgs struct {
	RepoID int64    `json:"repoId"`
	Fetch  []string `json:"fetch,omitempty"`
	Renew  []string `json:"renew,omitempty"`
	Check  []string `json:"check,omitempty"`
}

// enqueueParse enqueues the job under its key parse:<repository id>; a job that waits already takes the roots to fetch as well.
func (s *Store) enqueueParse(ctx context.Context, tx meta.Tx, repoID int64, fetch []string) error {
	return s.enqueueParseArgs(ctx, tx, RemoteParseArgs{RepoID: repoID, Fetch: fetch})
}

// enqueueParseArgs enqueues the job with args; a job that waits already takes their roots as well.
func (s *Store) enqueueParseArgs(ctx context.Context, tx meta.Tx, args RemoteParseArgs) error {
	if s.o.Jobs == nil {
		return nil
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: RemoteParseJobKind, Args: args, DedupKey: "parse:" + strconv.FormatInt(args.RepoID, 10), KeepRetry: true,
		MergeArgs: func(waiting json.RawMessage) (json.RawMessage, bool) {
			var w RemoteParseArgs
			if json.Unmarshal(waiting, &w) != nil {
				w = RemoteParseArgs{RepoID: args.RepoID}
			}
			changed := false
			for _, l := range []struct {
				waiting *[]string
				more    []string
			}{{&w.Fetch, args.Fetch}, {&w.Renew, args.Renew}, {&w.Check, args.Check}} {
				for _, r := range l.more {
					if !slices.Contains(*l.waiting, r) {
						*l.waiting, changed = append(*l.waiting, r), true
					}
				}
			}
			out, err := json.Marshal(w)
			if err != nil {
				return waiting, false
			}
			return out, changed
		},
	})
	return err
}

// EraseFunc empties one remote repository's cached items through the storage delete path (R-STOR-018, the trash bypassed), so the
// format's storage hook drops their versions. It is idempotent.
type EraseFunc func(ctx context.Context, repoID int64, name qname.Repo, format string) error

// PurgeRemoteCaches empties the cache of every rpm remote repository after a restore from a backup that left the remote caches out
// (R-BAK-008, R-RPM-016): per repository the cached files through erase, then its cache entries and the snapshots of its roots with
// their rows, so that the first request reads the upstream as on an empty remote. It leaves local and virtual repositories alone. A
// resumed restore runs it again; every step finds what is left.
func PurgeRemoteCaches(ctx context.Context, db meta.Runner, erase EraseFunc) error {
	type remote struct {
		id   int64
		name qname.Repo
	}
	var repos []remote
	err := db.InTx(ctx, func(tx meta.Tx) error {
		repos = repos[:0]
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.BackupRemoteRepositories(ctx, "rpm")
		for _, r := range rs {
			repos = append(repos, remote{id: r.ID, name: qname.Repo{Project: r.ProjectKey, Key: r.Key}})
		}
		return err
	})
	if err != nil {
		return fmt.Errorf("rpm remote caches: list the repositories: %w", err)
	}
	for _, r := range repos {
		if err := erase(ctx, r.id, r.name, "rpm"); err != nil {
			return fmt.Errorf("rpm remote caches: empty %s/%s: %w", r.name.Project, r.name.Key, err)
		}
		err := db.InTx(ctx, func(tx meta.Tx) error {
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			if _, err := qs.BackupDeleteCacheEntries(ctx, r.id); err != nil {
				return err
			}
			return qs.RpmRemoteDropRepo(ctx, r.id)
		})
		if err != nil {
			return fmt.Errorf("rpm remote caches: drop the rows of %s/%s: %w", r.name.Project, r.name.Key, err)
		}
	}
	return nil
}
