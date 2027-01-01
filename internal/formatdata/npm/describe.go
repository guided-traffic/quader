package npm

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
	"github.com/guided-traffic/quader/internal/formats/npm/tarball"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/reread"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The description of the versions a remote repository cached (R-NPM-050): the job npm-remote-describe writes the row of npm_versions of
// every live version a remote holds of a package from the version's entry in the stored package document, and reads the cached tarball
// once for what only the tarball says (the file count, the unpacked size, the install script, the shrinkwrap and the README, R-NPM-051).
// The fill of a tarball queues it in the fill's transaction, and so does a fill that replaced the stored document while the remote holds
// a version of the package, so that a deprecation the upstream adds later reaches the screens. The job holds no transaction while it
// reads a blob.

// DescribeJobKind is the job that describes the cached versions of one package of a remote repository (queue index, coalesce, key
// "npm-describe:<repository id>:<name>", see [DescribeKey]).
const DescribeJobKind = "npm-remote-describe"

// The bounds of one run: the attempts and the time of one attempt; a document is read up to the size the format stores (the format's
// MaxDocumentBytes, R-NPM-024).
const (
	describeAttempts = 5
	describeTimeout  = 10 * time.Minute
	maxDocumentBytes = 128 << 20
	maxDeprecated    = 1024
)

// BlobReader reads a stored blob whole, verified against its digest by the blob store; the composition root implements it over the
// blob store.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Jobs is the job queue the data port enqueues the job npm-remote-describe into; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// DescribeArgs are the arguments of the job npm-remote-describe.
type DescribeArgs struct {
	RepoID int64  `json:"repoId"`
	Name   string `json:"name"`
}

// DescribeKey is the dedup key of the job of a package of a remote repository.
func DescribeKey(repoID int64, name string) string {
	return "npm-describe:" + strconv.FormatInt(repoID, 10) + ":" + name
}

// RegisterJobs registers the kind npm-remote-describe in the registry the composition root freezes; a nil handler answers the permanent
// failure of a job this replica cannot run.
func RegisterJobs(r *jobs.Registry, describe jobs.Handler) {
	if describe == nil {
		describe = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("npm-remote-describe: this replica has no npm data port"))
		}
	}
	r.Register(describeKind, describe)
}

// describeKind declares DescribeJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var describeKind = jobs.DeclareKind(DescribeJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: describeAttempts, Timeout: describeTimeout})

// DescribeHandler is the handler of npm-remote-describe over the data port; read is the reader of a publish with the publish limits of the
// replica, so that what it refuses is what a publish on this installation refuses.
func DescribeHandler(s *Store, read TarballReader) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("npm-remote-describe: the arguments do not read: %w", err))
		}
		return s.DescribeCached(ctx, read, a.RepoID, a.Name)
	}
}

// QueueDescribe queues the job npm-remote-describe of a package of a remote repository in the transaction tx (R-NPM-050). With ifHeld it
// queues only while the repository holds a live version of the package: the refresh of a document nobody cached a tarball of describes
// nothing. A data port without a queue queues nothing.
func (s *Store) QueueDescribe(ctx context.Context, tx meta.Tx, repoID int64, name string, ifHeld bool) error {
	if s.o.Jobs == nil {
		return nil
	}
	if ifHeld {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		held, err := qs.NPMHoldsPackage(ctx, q.NPMHoldsPackageParams{RepoID: repoID, Name: name})
		if err != nil || !held {
			return err
		}
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Name: name}, DedupKey: DescribeKey(repoID, name),
	})
	return err
}

// QueueDescribeAgain queues npm-remote-describe of a package of a remote repository in a transaction of its own (Q-NPM-132): a copy
// refused for a cached version without its row queues it, since the refusal rolls back the copy's unit, so that the copy works once the
// job ran, also after a job that ended after its attempts, which only the task describe would queue again. A job that waits takes it
// (coalesce). A data port whose queue cannot queue outside a transaction queues nothing.
func (s *Store) QueueDescribeAgain(ctx context.Context, repoID int64, name string) error {
	queue, ok := s.o.Jobs.(ownTxJobs)
	if !ok {
		return nil
	}
	_, err := queue.EnqueueNow(ctx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Name: name}, DedupKey: DescribeKey(repoID, name),
	})
	return err
}

// ownTxJobs is the queue that inserts a job in a transaction of its own; *jobs.Queue implements it.
type ownTxJobs interface {
	EnqueueNow(ctx context.Context, e jobs.EnqueueSpec) (jobs.Result, error)
}

var _ ownTxJobs = (*jobs.Queue)(nil)

// DescribeCached writes the row of npm_versions of every live version a remote repository holds of the package (R-NPM-050). A version
// without a row gets one in this run, whatever is readable (describedRow): the version's entry in the stored document, else the
// package.json of its cached tarball, else its name and number; and the facts of its tarball when the reader of a publish accepted it. So
// a version is tried once, not for ever. A tarball a publish would refuse is marked beside the row (npm.unread, Q-STOR-2210), which refuses
// a copy of the version; a marked one is read again once this replica's reader has not read it (Options.Unread): the version then gets the
// tarball's facts and loses the mark, or the mark's stamp says who refused it last. A version that has its row takes the entry's manifest,
// deprecation and time again while the document lists it. A blob store that fails is an error, and the job tries again.
func (s *Store) DescribeCached(ctx context.Context, read TarballReader, repoID int64, name string) error {
	if s.o.Blobs == nil {
		return jobs.Permanent(errors.New("npm-remote-describe: this replica reads no blob"))
	}
	var doc []q.NPMDescribeDocumentRow
	var vs []q.NPMDescribeVersionsRow
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if doc, err = qs.NPMDescribeDocument(ctx, q.NPMDescribeDocumentParams{RepoID: repoID, Name: name}); err != nil {
			return err
		}
		mark, stamp := reread.Keys(propPrefix)
		vs, err = qs.NPMDescribeVersions(ctx, q.NPMDescribeVersionsParams{MarkKey: mark, StampKey: stamp, RepoID: repoID, Name: name})
		return err
	})
	if err != nil || len(vs) == 0 {
		return err
	}
	want := make(map[string]bool, len(vs))
	for _, v := range vs {
		want[v.Version] = true
	}
	var entries map[string]json.RawMessage
	var times map[string]string
	if len(doc) > 0 {
		if entries, times, err = s.readEntries(ctx, doc[0].Sha256, doc[0].Size, want); err != nil && !permanent(err) {
			return err
		}
	}
	for _, v := range vs {
		if err := s.describeVersion(ctx, read, repoID, name, v, entries[v.Version], times[v.Version]); err != nil {
			return err
		}
	}
	return nil
}

// describeVersion reads the tarball of one cached version where its row or its mark asks for it, and writes what it found. What the read
// charges to the replica's memory ends with the version (Q-ARCH-179560).
func (s *Store) describeVersion(ctx context.Context, read TarballReader, repoID int64, name string, v q.NPMDescribeVersionsRow, entry json.RawMessage, published string) error {
	again := v.UnreadCode != "" && s.o.Unread.Due(v.UnreadBy)
	if v.Described && entry == nil && !again {
		return nil
	}
	ctx, end := workmem.Scope(ctx)
	defer end()
	var res *tarball.Result
	var refused error
	if (!v.Described || again) && len(v.Sha256) == 32 {
		if res, refused = s.scan(ctx, read, v.Sha256, v.Size); refused != nil && !permanent(refused) {
			return refused
		}
	}
	row, unread, err := describedRow(name, v.Version, entry, published, res, refused)
	if err != nil {
		return err
	}
	row.VersionID = v.VersionID
	taken := res != nil && unread == ""
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		marks := again || unread != ""
		if marks {
			_, held, err := (reread.Files{}).Lock(ctx, tx, v.ItemID, v.Sha256)
			if err != nil || again && !held {
				return err
			}
			marks = held // a tarball that is no longer the one that was read takes no mark
		}
		return packages.Describe(ctx, tx, s.o.Raised, repoID, name, func() (changed bool, err error) {
			if marks {
				if changed, err = s.settleMark(ctx, qs, v, unread, taken); err != nil {
					return false, err
				}
			}
			if again && v.Described && entry == nil && !taken {
				return changed, nil // the row keeps what it says: nothing was learned
			}
			n, err := qs.NPMPutCachedVersion(ctx, row)
			if err != nil {
				return false, err
			}
			// Who depends on what, from the manifest the row holds now (R-API-086), and the runtime it declares (R-VULN-038).
			if err := dependents.Put(ctx, qs, row.VersionID, Dependencies([]byte(row.Manifest))); err != nil {
				return false, err
			}
			return changed || n > 0, runtimes.Put(ctx, qs, row.VersionID, Runtimes([]byte(row.Manifest)))
		})
	})
	if err == nil && again && s.o.Log != nil {
		s.o.Log.InfoContext(ctx, "read a stored tarball again that another release or other limits had left unread",
			"package", name, "version", v.Version, "taken", taken, "code", unread)
	}
	return err
}

// settleMark ends the read of a tarball a publish would refuse, or of a marked one, whose item the transaction holds: the mark and its
// stamp go when a publish would take it, else both name the refusal and this reader. changed says whether the mark went, came or has
// another code.
func (s *Store) settleMark(ctx context.Context, qs *q.Queries, v q.NPMDescribeVersionsRow, unread string, taken bool) (changed bool, err error) {
	if !taken {
		return reread.Stamp(ctx, qs, v.ItemID, propPrefix, unread, s.o.Unread)
	}
	mark, stamp := reread.Keys(propPrefix)
	return true, qs.RemoveItemPropertyKeys(ctx, q.RemoveItemPropertyKeysParams{ItemIds: []int64{v.ItemID}, Keys: []string{mark, stamp}})
}

// permanent reports whether a read failed for a reason a second read does not change: a refusal of the reader, a document that does not
// read, a stored object that is lost. A blob store that is unavailable (errs.Unavailable) and an error nobody classified are not.
func permanent(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind != errs.Unavailable
}

// propPrefix begins the properties of a cached tarball that a publish would refuse: npm.unread and npm.unreadBy (reread.Keys).
const propPrefix = "npm."

// describedRow is the row of a cached version and the code of its tarball's mark: the facts of its entry in the stored document (entry, nil when the document does not
// list the version or none is stored), else of the tarball's package.json (res, nil when the tarball was not read or the reader refused
// it), else the name and the number alone; and the tarball's facts when it was read. An entry that is no manifest within the bounds of
// R-ARCH-028 counts as none. unread is what a publish of the tarball answers: the code of the reader's refusal (refused), or
// npm_manifest_mismatch for a tarball whose package.json names another package or version, "" for one it takes or nobody read.
func describedRow(name, version string, entry json.RawMessage, published string, res *tarball.Result, refused error) (row q.NPMPutCachedVersionParams, unread string, _ error) {
	if res != nil {
		refused = manifest.CheckIdentity(res.Manifest, name, version)
	}
	unread, _ = untrusted.UnreadCode(refused)
	row, err := factsRow(name, version, entry, published, res)
	return row, unread, err
}

// factsRow is describedRow without the mark.
func factsRow(name, version string, entry json.RawMessage, published string, res *tarball.Result) (q.NPMPutCachedVersionParams, error) {
	var row q.NPMPutCachedVersionParams
	err := errNoEntry
	if entry != nil {
		row, err = cachedRow(entry, published)
	}
	if err != nil && res != nil {
		raw, merr := json.Marshal(res.Manifest)
		if merr != nil {
			return row, merr
		}
		row, err = cachedRow(raw, "")
	}
	if err != nil {
		raw, merr := json.Marshal(map[string]string{"name": name, "version": version})
		if merr != nil {
			return row, merr
		}
		if row, err = cachedRow(raw, ""); err != nil {
			return row, err
		}
	}
	if res != nil {
		row.Scanned = true
		row.FileCount, row.UnpackedSize = clampInt32(res.FileCount), res.UnpackedSize
		row.HasInstallScript = manifest.HasInstallScript(res.Manifest, res.Facts)
		row.HasShrinkwrap = res.HasShrinkwrap
		// The README as a publish of the tarball stores it (R-NPM-051), so that a copy into a local repository carries it (Q-NPM-131);
		// an empty README is none.
		row.Readme, row.ReadmeFilename = "", ""
		if res.Readme != "" {
			row.Readme, row.ReadmeFilename = clean(res.Readme, maxReadme), clean(res.ReadmeFilename, 255)
		}
	}
	return row, nil
}

// errNoEntry stands for a version its stored document does not list.
var errNoEntry = errors.New("npm-remote-describe: the document lists no entry of the version")

// QueueUndescribed queues npm-remote-describe for at most limit packages of npm remote repositories after the cursor that hold a live
// version without its row, or a tarball marked npm.unread that this replica's reader has not read (Q-STOR-8750), at the priority given, in
// one transaction (the task describe, R-NPM-050). It returns the cursor of the last package read,
// how many it queued, and done when it read fewer than limit.
func (s *Store) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err := s.undescribed(ctx, qs, after, limit)
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, p := range list {
			if s.o.Jobs != nil {
				r, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
					Kind: DescribeJobKind, Args: DescribeArgs{RepoID: p.RepoID, Name: p.Name}, DedupKey: DescribeKey(p.RepoID, p.Name),
					Priority: priority,
				})
				if err != nil {
					return err
				}
				if r.Created {
					queued++ // a package whose job waits already is not queued again
				}
			}
			next = p.ID
		}
		return nil
	})
	return next, queued, done, err
}

// readEntries reads the stored document by streaming it and keeps the entries of the wanted versions and the time map. The document
// passed the checks of R-NPM-024 when it was stored; one that does not read now (a blob store that fails) is an error, and the job tries
// again.
func (s *Store) readEntries(ctx context.Context, sha256 []byte, size int64, want map[string]bool) (map[string]json.RawMessage, map[string]string, error) {
	var sum [32]byte
	copy(sum[:], sha256)
	body, err := s.o.Blobs.Open(ctx, sum, size)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = body.Close() }()
	dec := json.NewDecoder(bufio.NewReaderSize(io.LimitReader(body, maxDocumentBytes), 64<<10))
	entries, times := map[string]json.RawMessage{}, map[string]string{}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, undecodable(err)
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		switch keyTok {
		case "versions":
			err = readObject(dec, func(k string) error {
				var raw json.RawMessage
				if err := dec.Decode(&raw); err != nil {
					return err
				}
				if want[k] {
					entries[k] = raw
				}
				return nil
			})
		case "time":
			err = readObject(dec, func(k string) error {
				var v any
				if err := dec.Decode(&v); err != nil {
					return err
				}
				if s, ok := v.(string); ok && want[k] {
					times[k] = s
				}
				return nil
			})
		default:
			var skip json.RawMessage
			err = dec.Decode(&skip)
		}
		if err != nil {
			return nil, nil, undecodable(err)
		}
	}
	return entries, times, nil
}

// undecodable classifies an error of the read of a stored document: a document that is no JSON (a syntax error, a member of another
// shape, a cut stream) is a permanent refusal, as a tarball the reader refuses; any other error (the blob store's) is returned as it came,
// and the job tries again.
func undecodable(err error) error {
	var syntax *json.SyntaxError
	var shape *json.UnmarshalTypeError
	if err == nil || errors.Is(err, errNotObject) || errors.As(err, &syntax) || errors.As(err, &shape) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errs.E(errs.Internal, errs.CodeInternal, "npm-remote-describe: the stored document does not read as JSON", errs.WithCause(err))
	}
	return fmt.Errorf("npm-remote-describe: the stored document does not read: %w", err)
}

// errNotObject is a member of the document that should be an object and is not.
var errNotObject = errors.New("not an object")

// readObject reads the object at the decoder's position member by member; a null is an empty object.
func readObject(dec *json.Decoder, member func(key string) error) error {
	tok, err := dec.Token()
	if err != nil || tok == nil {
		return err
	}
	if tok != json.Delim('{') {
		return errNotObject
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := k.(string)
		if err := member(key); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// cachedRow is the row of a version's entry: the entry without what the screens do not read from it (the README a version entry of an
// old document may carry, read from the tarball instead, and the upstream's tarball address), its deprecation, its time, and the facts
// of the tarball the entry announces, which the read of the tarball replaces.
func cachedRow(raw json.RawMessage, published string) (q.NPMPutCachedVersionParams, error) {
	m, err := manifest.Parse(raw, manifest.Limits{})
	if err != nil {
		return q.NPMPutCachedVersionParams{}, err
	}
	delete(m, "readme")
	delete(m, "readmeFilename")
	dist, _ := m["dist"].(map[string]any)
	if dist != nil {
		delete(dist, "tarball")
	}
	stored, err := json.Marshal(m)
	if err != nil {
		return q.NPMPutCachedVersionParams{}, err
	}
	row := q.NPMPutCachedVersionParams{
		Manifest: string(stored), HasInstallScript: m["hasInstallScript"] == true || manifest.HasInstallScript(m, manifest.Facts{}),
		HasShrinkwrap: m["_hasShrinkwrap"] == true, FileCount: clampInt32(count(dist["fileCount"])), UnpackedSize: count(dist["unpackedSize"]),
	}
	if d, ok := m["deprecated"].(string); ok {
		row.Deprecated = clean(d, maxDeprecated)
	}
	if t, err := time.Parse(time.RFC3339Nano, published); err == nil {
		row.PublishedAt = stamp(t)
	}
	return row, nil
}

// count reads a count of a dist member: a JSON number that is a whole number not below zero, else 0.
func count(v any) int64 {
	n, ok := v.(json.Number)
	if !ok {
		return 0
	}
	i, err := n.Int64()
	if err != nil || i < 0 {
		return 0
	}
	return i
}

// scan reads the cached tarball once with the reader of a publish (R-NPM-007 step 3) for the facts only the tarball holds. A tarball the
// reader refuses (an upstream's archive may break a rule Quader applies to a publish) is a permanent error (permanent): the version keeps
// the facts its entry announces; a blob store that fails is another error, and the job tries again.
func (s *Store) scan(ctx context.Context, read TarballReader, sha256 []byte, size int64) (*tarball.Result, error) {
	var sum [32]byte
	copy(sum[:], sha256)
	body, err := s.o.Blobs.Open(ctx, sum, size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	return read(ctx, body)
}

// undescribed are the first limit packages after the cursor with a version without its row or with a tarball that is due, by package id. The
// two are statements of their own: one that asks for either walks every version's properties.
func (s *Store) undescribed(ctx context.Context, qs *q.Queries, after int64, limit int) ([]q.NPMUndescribedPackagesRow, error) {
	rows := int32(min(limit, 1<<20)) //nolint:gosec // bounded above
	list, err := qs.NPMUndescribedPackages(ctx, q.NPMUndescribedPackagesParams{After: after, RowLimit: rows})
	if err != nil {
		return nil, err
	}
	settled, err := reread.Settled(ctx, qs, s.o.Unread, propPrefix)
	if err != nil {
		return nil, err
	}
	mark, stamp := reread.Keys(propPrefix)
	unread, err := qs.NPMUnreadPackages(ctx, q.NPMUnreadPackagesParams{After: after, MarkKey: mark, StampKey: stamp, Settled: settled, RowLimit: rows})
	if err != nil {
		return nil, err
	}
	for _, p := range unread {
		list = append(list, q.NPMUndescribedPackagesRow(p))
	}
	slices.SortFunc(list, func(a, b q.NPMUndescribedPackagesRow) int { return cmp.Compare(a.ID, b.ID) })
	list = slices.CompactFunc(list, func(a, b q.NPMUndescribedPackagesRow) bool { return a.ID == b.ID })
	return list[:min(len(list), int(rows))], nil
}

// HasUndescribed reports whether an npm remote repository holds a version [Store.QueueUndescribed] would queue (the start of the task
// describe).
func (s *Store) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		list, err := s.undescribed(ctx, qs, 0, 1)
		left = len(list) > 0
		return err
	})
	return left, err
}
