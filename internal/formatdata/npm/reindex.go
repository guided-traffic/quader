package npm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/formats/npm/tarball"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
)

// The reindex of an npm repository (formats/npm.md R-NPM-035, R-REPO-016; internal/meta/postgres/queries/npm_reindex.sql). On a local
// repository the job npm-reindex walks the packages in packages.id order and reads the stored tarball of every live version again with
// the reader of a publish, outside any transaction. Where the file count, the unpacked size, the install script, the shrinkwrap, the
// README or the server's members of the stored manifest differ from what the tarball says, it writes them; it re-checks the dist-tag
// rules of R-NPM-016 and writes the package's search columns again (R-NPM-037). A step's writes are one short transaction under the
// packages' row locks, and the revision of a package rises only when one of its values changed. The integrity is never written: a
// tarball whose bytes no longer have it is reported, as is one the reader refuses today. The checkpoint, the last package ID of a step,
// is saved after the step commits, so it never runs ahead of the committed writes; a step repeated after a drain or a lost worker
// changes nothing, because the rebuild is idempotent.
//
// On a virtual repository the transaction that records the reindex drops the merged documents on every replica through the change area
// cache_invalidation (R-ARCH-018), and the job has nothing to do. A remote repository has no reindex (api/v1.reindexerOf answers 405).

// ReindexJobKind is the reindex of an npm repository (queue index, coalesce, key "index:<repository id>", the key R-REPO-016 uses for a
// reindex, so a reindex that waits or runs is the conflict of the next request).
const ReindexJobKind = "npm-reindex"

// ReindexDedupKey is the dedup key of the reindex job of a repository.
func ReindexDedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

const (
	// reindexBatch is the number of packages one step reads; their writes are one transaction and its checkpoint.
	reindexBatch    = 50
	reindexAttempts = 5
	reindexTimeout  = 30 * time.Minute
	// reindexFlushBytes bounds the README texts a step holds before it writes them: a step whose changed READMEs reach it writes the
	// packages read so far in a transaction of their own, at a package's end, and goes on.
	reindexFlushBytes = 8 << 20
	// maxListedVersions bounds the versions the result names of each kind; the counts are whole.
	maxListedVersions = 20
)

// reindexProgressUnit is the unit of the job's progress: the packages the job has read of the repository's.
const reindexProgressUnit = jobs.UnitPackages

// TarballReader reads a stored tarball for the reindex with the reader of a publish (R-NPM-007 step 3) and the replica's publish
// limits; the format implements it (formats/npm.StoredTarballs). A refusal is an *errs.Error; an error of r or the context is not.
type TarballReader func(ctx context.Context, r io.Reader) (*tarball.Result, error)

// Raised is called in the step's transaction for every package whose revision the reindex raised, so the composition root can attach
// the early-eviction signal the package writer attaches for a raised package (Q-ARCH-259). nil signals nothing.
type Raised func(tx meta.Tx, repoID int64, name string)

// Notifier records a change of a change area in the transaction that makes it; *cluster.Changes implements it.
type Notifier interface {
	Notify(tx meta.Tx, area string, version int, payload any) error
}

// runningJobs is what the reindex's enqueue needs beyond Jobs: the job that runs under a dedup key. *jobs.Queue implements it; the
// restore's refusing queue does not, and a replica with it has no reindex.
type runningJobs interface {
	Jobs
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// RegisterReindexJob registers the kind npm-reindex; a nil handler answers the permanent failure of a job this replica cannot run.
func RegisterReindexJob(r *jobs.Registry, run jobs.Handler) {
	if run == nil {
		run = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("npm-reindex: this replica does not reindex"))
		}
	}
	r.RegisterKind(ReindexJobKind, jobs.KindSpec{
		Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: reindexAttempts, Timeout: reindexTimeout, Handler: run,
	})
}

// ReindexKind is the kind of the job of the npm reindex (R-REPO-016). It implements api/v1.Reindexer.
func (s *Store) ReindexKind() string { return ReindexJobKind }

// Reindex enqueues the reindex the endpoint asks for (R-REPO-016, R-NPM-035), in the caller's transaction. It implements
// api/v1.Reindexer. A reindex that waits or runs enqueues nothing and is reported as the conflict with that job. The reindex of a
// virtual repository drops its merged documents on every replica in the same transaction: a change of the area cache_invalidation that
// names the repository, which a replica applies at its next change-log poll also when it missed the Valkey message (R-REPO-016).
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	queue, ok := s.o.Jobs.(runningJobs)
	if !ok {
		return jobs.Job{}, false, errs.E(errs.NotImplemented, errs.CodeNotImplemented, "npm: this replica queues no reindex.")
	}
	qs, err := queries(tx)
	if err != nil {
		return jobs.Job{}, false, err
	}
	key := ReindexDedupKey(repoID)
	if running, ok, err := queue.Running(ctx, tx, key); err != nil {
		return jobs.Job{}, false, err
	} else if ok {
		return running, true, nil
	}
	res, err := queue.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: ReindexJobKind, DedupKey: key, TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: by,
	})
	if err != nil || !res.Created {
		return res.Job, err == nil, err
	}
	classes, err := qs.NPMReindexRepository(ctx, repoID)
	if err != nil {
		return jobs.Job{}, false, err
	}
	if len(classes) == 1 && classes[0] == "virtual" && s.o.Notifier != nil {
		if err := s.o.Notifier.Notify(tx, cluster.AreaCacheInvalidation, invalidation.PayloadVersion, invalidation.Payload{
			Kind: invalidation.KindVirtual, Repo: repoID, Prefix: invalidation.EncodePrefix(""), Scope: invalidation.ScopeMetadata,
		}); err != nil {
			return jobs.Job{}, false, err
		}
	}
	return res.Job, false, nil
}

// ReindexResult is what the reindex records: the packages and versions it read, the packages whose rows it changed (their revision
// rose), and the versions it left as stored because the bytes of their tarball no longer have their integrity (damaged: the blob store's
// integrity checks handle the blob, storage.md) or the reader refuses them today (refused), each named up to maxListedVersions times.
type ReindexResult struct {
	Packages        int      `json:"packages"`
	Versions        int      `json:"versions"`
	Rewritten       int      `json:"rewritten"`
	Damaged         int      `json:"damaged"`
	Refused         int      `json:"refused"`
	DamagedVersions []string `json:"damagedVersions,omitempty"`
	RefusedVersions []string `json:"refusedVersions,omitempty"`
}

// add counts a step into a total.
func (r *ReindexResult) add(step ReindexResult) {
	r.Packages += step.Packages
	r.Versions += step.Versions
	r.Rewritten += step.Rewritten
	r.Damaged += step.Damaged
	r.Refused += step.Refused
	r.DamagedVersions = listed(r.DamagedVersions, step.DamagedVersions...)
	r.RefusedVersions = listed(r.RefusedVersions, step.RefusedVersions...)
}

// listed appends names up to maxListedVersions.
func listed(to []string, names ...string) []string {
	for _, n := range names {
		if len(to) >= maxListedVersions {
			break
		}
		to = append(to, n)
	}
	return to
}

// ReindexStep is one step of the reindex: what it did, the cursor to continue from, and whether it reached the last package.
type ReindexStep struct {
	ReindexResult
	Next int64
	Done bool
}

// reindexCheckpoint is where a reindex is: the last package ID of the last step that committed, whether it reached the last package,
// and what it did so far, so that a run released at a drain resumes after it on another worker (R-ARCH-016) and records the whole count.
type reindexCheckpoint struct {
	After int64 `json:"after"`
	Done  bool  `json:"done,omitempty"`
	ReindexResult
}

// ReindexHandler is the handler of npm-reindex over the data port. On a local repository it reads every live version's tarball with
// read and writes what differs (raised signals the packages it changed); the progress counts the packages read. Any other repository
// (a virtual one, whose merged documents the request dropped) has nothing to rebuild: the job ends with nothing done.
func ReindexHandler(s *Store, read TarballReader, raised Raised) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		repoID, err := strconv.ParseInt(run.TargetKey, 10, 64)
		if err != nil {
			return jobs.Permanent(errors.New("npm-reindex: the job names no repository"))
		}
		local, err := s.isLocal(ctx, repoID)
		if err != nil {
			return err
		}
		var cp reindexCheckpoint
		if _, err := run.LoadCheckpoint(&cp); err != nil {
			return err
		}
		if local {
			if read == nil || s.o.Blobs == nil {
				return jobs.Permanent(errors.New("npm-reindex: this replica reads no tarball"))
			}
			total, err := s.reindexCount(ctx, repoID)
			if err != nil {
				return err
			}
			step := func(ctx context.Context, after int64) (ReindexStep, error) {
				return s.ReindexPackages(ctx, repoID, after, reindexBatch, read, raised)
			}
			save := func(c reindexCheckpoint) error { return run.SaveCheckpoint(ctx, c) }
			progress := func(done int64) error { return run.SaveProgress(ctx, done, max(total, done), reindexProgressUnit) }
			if err := reindexPass(ctx, step, &cp, save, progress); err != nil {
				return err
			}
		}
		return run.SetResult(cp.ReindexResult)
	}
}

// reindexPass runs the steps from the checkpoint to the last package, saving the checkpoint and the progress after every step: a step's
// writes are committed when it returns, so the checkpoint never runs ahead of them.
func reindexPass(ctx context.Context, step func(ctx context.Context, after int64) (ReindexStep, error), cp *reindexCheckpoint,
	save func(reindexCheckpoint) error, progress func(done int64) error,
) error {
	for !cp.Done {
		res, err := step(ctx, cp.After)
		if err != nil {
			return err
		}
		cp.After, cp.Done = res.Next, res.Done
		cp.add(res.ReindexResult)
		if err := save(*cp); err != nil {
			return err
		}
		if err := progress(int64(cp.Packages)); err != nil {
			return err
		}
	}
	return nil
}

// isLocal reports whether the repository is a local npm repository.
func (s *Store) isLocal(ctx context.Context, repoID int64) (bool, error) {
	var classes []string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		classes, err = qs.NPMReindexRepository(ctx, repoID)
		return err
	})
	return len(classes) == 1 && classes[0] == "local", err
}

// reindexCount is the number of packages of a repository, the total of the job's progress.
func (s *Store) reindexCount(ctx context.Context, repoID int64) (int64, error) {
	var n int64
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		n, err = qs.NPMReindexCount(ctx, repoID)
		return err
	})
	return n, err
}

// packageRewrite is what the reindex read of one package: the writes of its versions that differ, the versions it read, and the
// versions it left as stored.
type packageRewrite struct {
	id               int64
	name             string
	writes           []q.NPMReindexWriteVersionParams
	readmeBytes      int
	versions         int
	damaged, refused []string
}

// ReindexPackages is one step of the reindex of a local repository: the next packages after the cursor, at most limit. Their tarballs are
// read outside a transaction; their writes, the dist-tag rules and the revision raises are one transaction (two or more only when the
// changed READMEs pass reindexFlushBytes), so a drain between two steps leaves every package either as it was or rebuilt.
func (s *Store) ReindexPackages(ctx context.Context, repoID, after int64, limit int, read TarballReader, raised Raised) (ReindexStep, error) {
	var pkgs []q.NPMReindexPackagesRow
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		pkgs, err = qs.NPMReindexPackages(ctx, q.NPMReindexPackagesParams{
			RepoID: repoID, After: after, RowLimit: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		return err
	}); err != nil {
		return ReindexStep{}, err
	}
	out := ReindexStep{Next: after, Done: len(pkgs) < limit}
	var held []packageRewrite
	heldBytes := 0
	for _, p := range pkgs {
		pr, err := s.rereadPackage(ctx, p.ID, p.Name, read)
		if err != nil {
			return out, err
		}
		out.Packages++
		out.Versions += pr.versions
		out.Damaged += len(pr.damaged)
		out.Refused += len(pr.refused)
		out.DamagedVersions = listed(out.DamagedVersions, pr.damaged...)
		out.RefusedVersions = listed(out.RefusedVersions, pr.refused...)
		held, heldBytes = append(held, pr), heldBytes+pr.readmeBytes
		if heldBytes >= reindexFlushBytes {
			n, err := s.writePackages(ctx, repoID, held, raised)
			if err != nil {
				return out, err
			}
			out.Rewritten += n
			held, heldBytes = nil, 0
		}
	}
	if len(held) > 0 {
		n, err := s.writePackages(ctx, repoID, held, raised)
		if err != nil {
			return out, err
		}
		out.Rewritten += n
	}
	if len(pkgs) > 0 {
		out.Next = pkgs[len(pkgs)-1].ID
	}
	return out, nil
}

// rereadPackage reads the tarball of every live version of a package and keeps the writes of those whose rows differ from it.
func (s *Store) rereadPackage(ctx context.Context, packageID int64, name string, read TarballReader) (packageRewrite, error) {
	var vs []q.NPMReindexVersionsRow
	if err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		vs, err = qs.NPMReindexVersions(ctx, packageID)
		return err
	}); err != nil {
		return packageRewrite{}, err
	}
	pr := packageRewrite{id: packageID, name: name, versions: len(vs)}
	for _, v := range vs {
		f, outcome, err := s.rereadVersion(ctx, name, v, read)
		switch {
		case err != nil:
			return pr, err
		case outcome == versionDamaged:
			pr.damaged = append(pr.damaged, name+"@"+v.Version)
		case outcome == versionRefused:
			pr.refused = append(pr.refused, name+"@"+v.Version)
		default:
			if w, changed := rewriteOf(v, f); changed {
				pr.writes = append(pr.writes, w)
				if w.SetReadme {
					pr.readmeBytes += len(w.Readme)
				}
			}
		}
	}
	return pr, nil
}

// What the read of a version's tarball came to.
type versionOutcome int

const (
	versionRead versionOutcome = iota
	// versionDamaged: the bytes of the tarball are not those of its integrity, or the blob store has no readable copy of them.
	versionDamaged
	// versionRefused: the bytes have their integrity, and the reader refuses them today, or they name another package or version.
	versionRefused
)

// versionFacts is what a publish reads from a tarball and stores in npm_versions (R-NPM-007 step 5): the columns, as Store.Publish
// writes them.
type versionFacts struct {
	fileCount                 int32
	unpackedSize              int64
	installScript, shrinkwrap bool
	readme, readmeFilename    string
}

// factsOf is what a publish of the tarball would store.
func factsOf(res *tarball.Result) versionFacts {
	return versionFacts{
		fileCount: clampInt32(res.FileCount), unpackedSize: res.UnpackedSize,
		installScript: manifest.HasInstallScript(res.Manifest, res.Facts), shrinkwrap: res.HasShrinkwrap,
		readme: clean(res.Readme, maxReadme), readmeFilename: clean(res.ReadmeFilename, 255),
	}
}

// rereadVersion reads the stored tarball of a version once, its SHA-512 over every byte of the blob beside the reader's pass. A read that
// cannot finish now (the blob store is unavailable, the context ended) is an error, and the step is tried again; a blob with no readable
// copy or bytes without the version's integrity is damaged; bytes with it that the reader refuses, or that name another package or
// version, are refused.
func (s *Store) rereadVersion(ctx context.Context, name string, v q.NPMReindexVersionsRow, read TarballReader) (versionFacts, versionOutcome, error) {
	if len(v.Sha256) != sha256.Size {
		return versionFacts{}, versionDamaged, nil
	}
	var sum [sha256.Size]byte
	copy(sum[:], v.Sha256)
	body, err := s.o.Blobs.Open(ctx, sum, v.Size)
	if err != nil {
		return versionFacts{}, versionDamaged, unreadable(ctx, err)
	}
	defer func() { _ = body.Close() }()
	h := sha512.New()
	tee := io.TeeReader(body, h)
	res, rerr := read(ctx, tee)
	if _, refusal := errs.As(rerr); rerr != nil && (!refusal || errs.KindOf(rerr) == errs.Unavailable) {
		return versionFacts{}, versionDamaged, unreadable(ctx, rerr)
	}
	if _, err := io.Copy(io.Discard, tee); err != nil {
		return versionFacts{}, versionDamaged, unreadable(ctx, err)
	}
	switch {
	case "sha512-"+base64.StdEncoding.EncodeToString(h.Sum(nil)) != v.Integrity:
		return versionFacts{}, versionDamaged, nil
	case rerr != nil || manifest.CheckIdentity(res.Manifest, name, v.Version) != nil:
		return versionFacts{}, versionRefused, nil
	}
	return factsOf(res), versionRead, nil
}

// unreadable classifies a failed read of a blob: nil (the version is damaged and the job goes on) unless the read can succeed later,
// because the context ended or the blob store is unavailable (errs.Unavailable), which is returned so the step is tried again.
func unreadable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e, ok := errs.As(err); ok && e.Kind == errs.Unavailable {
		return err
	}
	return nil
}

// rewriteOf compares the stored row of a version with what its tarball says and answers the write and whether anything differs: a
// column, the README (by its SHA-256, so the stored text is not read), or a server's member of the stored manifest as manifest.Stored
// writes it (dist.fileCount, dist.unpackedSize, hasInstallScript only while true, _hasShrinkwrap). The README's text is in the write only
// when it differs.
func rewriteOf(v q.NPMReindexVersionsRow, f versionFacts) (q.NPMReindexWriteVersionParams, bool) {
	readme := sha256.Sum256([]byte(f.readme))
	install := ""
	if f.installScript {
		install = "true"
	}
	w := q.NPMReindexWriteVersionParams{
		VersionID: v.VersionID, Integrity: v.Integrity, FileCount: f.fileCount, UnpackedSize: f.unpackedSize,
		HasInstallScript: f.installScript, HasShrinkwrap: f.shrinkwrap, ReadmeFilename: f.readmeFilename,
		SetReadme: !bytes.Equal(readme[:], v.ReadmeSha256),
	}
	if w.SetReadme {
		w.Readme = f.readme
	}
	same := v.FileCount == int64(f.fileCount) && v.UnpackedSize == f.unpackedSize && v.HasInstallScript == f.installScript &&
		v.HasShrinkwrap == f.shrinkwrap && !w.SetReadme && v.ReadmeFilename == f.readmeFilename &&
		v.ManifestFileCount == strconv.FormatInt(int64(f.fileCount), 10) && v.ManifestUnpackedSize == strconv.FormatInt(f.unpackedSize, 10) &&
		v.ManifestInstallScript == install && v.ManifestShrinkwrap == strconv.FormatBool(f.shrinkwrap)
	return w, !same
}

// writePackages writes what a step read of its packages, in one transaction: under each package's row lock the versions whose rows
// differ, the dist-tag rules and the search columns; then it raises the revision of every package whose rows changed. It answers the
// number of packages raised.
func (s *Store) writePackages(ctx context.Context, repoID int64, pkgs []packageRewrite, raised Raised) (int, error) {
	rewritten := 0
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		rewritten = 0
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		var changed []int64
		for _, p := range pkgs {
			locked, err := qs.NPMReindexLockPackage(ctx, p.id)
			if err != nil {
				return err
			}
			if len(locked) == 0 {
				continue // the package is gone since it was read
			}
			wrote := false
			for _, w := range p.writes {
				n, err := qs.NPMReindexWriteVersion(ctx, w)
				if err != nil {
					return err
				}
				wrote = wrote || n > 0
			}
			moved, err := repairTags(ctx, qs, p.id)
			if err != nil {
				return err
			}
			if wrote || moved {
				changed = append(changed, p.id)
			}
		}
		if len(changed) == 0 {
			return nil
		}
		names, err := qs.NPMReindexRaise(ctx, changed)
		if err != nil {
			return err
		}
		rewritten = len(names)
		if raised != nil {
			for _, name := range names {
				raised(tx, repoID, name)
			}
		}
		return nil
	})
	return rewritten, err
}

// repairTags applies the dist-tag rules of R-NPM-016 to the tags of a locked package and its live versions, and writes its search
// columns (R-NPM-037): through the write of the tags when a tag moved, which it reports, else alone. A package without its npm row has
// neither.
func repairTags(ctx context.Context, qs *q.Queries, packageID int64) (bool, error) {
	raw, err := qs.NPMReadTags(ctx, packageID)
	if err != nil || len(raw) == 0 {
		return false, err
	}
	tags := map[string]string{}
	unreadable := json.Unmarshal([]byte(raw[0]), &tags) != nil
	if unreadable {
		tags = map[string]string{} // tags that do not read are none: the rules give the package its latest again
	}
	live, err := qs.NPMLiveVersions(ctx, packageID)
	if err != nil {
		return false, err
	}
	versions := make([]string, len(live))
	for i, v := range live {
		versions[i] = v.Version
	}
	fixed := repairedTags(tags, versions)
	if maps.Equal(tags, fixed) && !unreadable {
		return false, setSearch(ctx, qs, packageID, tags["latest"])
	}
	return true, setTags(ctx, qs, packageID, fixed, time.Now())
}

// repairedTags are the tags of a package as R-NPM-016 holds them: a tag names a live version, and a package with a live version has
// latest, the highest release, or the highest version when all are pre-releases (semver.Highest). The result is a new map.
func repairedTags(tags map[string]string, live []string) map[string]string {
	alive := make(map[string]bool, len(live))
	for _, v := range live {
		alive[v] = true
	}
	out := make(map[string]string, len(tags))
	for tag, v := range tags {
		if alive[v] {
			out[tag] = v
		}
	}
	if _, ok := out["latest"]; !ok {
		if v, ok := semver.Highest(live); ok {
			out["latest"] = v
		}
	}
	return out
}
