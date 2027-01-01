package rpm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
)

// maxDateWaits bounds the loop that waits for the clock: a revision is never later than the database time minus 59 s, so the wait is at
// most a minute and a half for a key bound a moment ago (Q-DEB-40's rule, R-RPM-012).
const maxDateWaits = 4

// Indexer builds and publishes the metadata of a local rpm repository (R-RPM-005, R-RPM-006, R-RPM-011, R-RPM-012): the handler of the
// job rpm-index.
type Indexer struct {
	// Store holds the rows and reads the keys; Publisher is the publication port of the item store (Q-STOR-182) with its spool, asked
	// when a build runs because the item store is built after the data port.
	Store     *Store
	Publisher func() indexjob.Port
	// MetadataKeep is rpm.metadata_keep: how long a superseded generation's files, and a retired root's, stay; 0 is DefaultMetadataKeep.
	MetadataKeep time.Duration
	Log          *slog.Logger
	// Sleep waits for d or until ctx ends; nil waits on a timer. A test replaces it.
	Sleep func(ctx context.Context, d time.Duration) error
	// clock reads the database's time; nil asks the database. A test replaces it.
	clock func(ctx context.Context) (time.Time, error)
	// Observe receives the shared measurements of the index builds (R-REPO-081); nil records none.
	Observe indexjob.Observer
	// BeforeCommit, if set, runs after a root is rendered and signed and before its publication (fault injection of the tests,
	// R-RPM-012): an error stops the build of the root there.
	BeforeCommit func(root string) error
	// read reads a root and, with spools, writes a local repository's lists; nil is readRoot. A unit test gives the rows without a database.
	read func(ctx context.Context, repoID int64, root string, spools *indexjob.Spools) (rootInput, error)
	// Remote is the runtime of the job rpm-remote-parse (R-RPM-016); nil fails its jobs permanently. A virtual repository's build reads its
	// remote members through its Background and Read.
	Remote *RemoteParse
	// Virtual reads a virtual repository from the repository model and Members the published metadata of its local members; Snapshot
	// reads a remote member's root's repomd.xml as a request does (internal/formats/rpm SnapshotRoot). Nil Virtual builds no virtual
	// repository (R-RPM-021).
	Virtual  VirtualRepos
	Members  MemberFiles
	Snapshot func(ctx context.Context, up discover.Upstream, repoID int64, root string) ([]byte, error)
	// VirtualInterval is rpm.virtual_index_interval: the least time between two builds of a virtual repository by the periodic task;
	// 0 is DefaultVirtualInterval.
	VirtualInterval time.Duration
	// Limits bounds what the build of a virtual repository reads and merges; the zero value is repodata.DefaultLimits. A test lowers it.
	Limits repodata.Limits
}

func (x *Indexer) limits() repodata.Limits {
	if x.Limits == (repodata.Limits{}) {
		return repodata.DefaultLimits()
	}
	return x.Limits
}

// buildRepo is the repository of a build.
type buildRepo struct {
	ref   items.RepoRef
	name  string
	depth int
}

// rootInput is what the build of one root reads in a REPEATABLE READ snapshot of its own: the root's row, the lists of its live packages
// in the order of their paths, written to the spool as they are read, its attached documents, its generations and the database's time.
type rootInput struct {
	row   q.RpmRootRow
	lists spooledLists
	docs  []build.Attached
	gens  []indexbuild.Generation
	now   time.Time
	hold  indexjob.Hold
	found bool
}

func (x *Indexer) log() *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return slog.New(slog.DiscardHandler)
}

func (x *Indexer) keep() time.Duration {
	if x.MetadataKeep > 0 {
		return x.MetadataKeep
	}
	return DefaultMetadataKeep
}

func (x *Indexer) sleep(ctx context.Context, d time.Duration) error {
	if x.Sleep != nil {
		return x.Sleep(ctx, d)
	}
	return indexjob.Sleep(ctx, d)
}

// Build runs one build of a local repository, or of a virtual one (buildVirtual, R-RPM-021). It first moves the packages a change of the
// folder depth left in other roots (Q-RPM-35380). Then every root with changes (every root when full) at the repository's folder depth is
// rendered from its rows, its repomd.xml signed by the primary key and published, each root in one transaction of its own. A root that a
// change of the folder depth left (Q-RPM-46) is retired: its files stay for rpm.metadata_keep, then go with its row; a build that succeeded
// enqueues the one that ends it. A root whose build fails keeps its published generation and gets the state failed with the reason; the first
// failure is returned so that the job is retried. A repository without a primary key publishes nothing and fails its roots with no_signing_key, which a key change fixes
// by enqueueing a build again (R-RPM-006).
func (x *Indexer) Build(ctx context.Context, repoID int64, args indexjob.Args) error {
	args = args.Normalized()
	repo, ok, err := x.repo(ctx, repoID)
	if err != nil || !ok {
		return err
	}
	if repo.ref.Class == "virtual" {
		return x.buildVirtual(ctx, repo, args)
	}
	repo, due, now, err := x.settledRoots(ctx, repo, args.Full)
	if err != nil || len(due) == 0 {
		if err == nil {
			indexjob.Built(x.Observe, repo.ref.Class, indexbuild.OutcomeUnchanged, time.Now())
		}
		return err
	}
	var todo, retire []q.RpmDueRootsRow
	for _, d := range due {
		if atDepth(d.Root, repo.depth) {
			todo = append(todo, d)
		} else {
			retire = append(retire, d)
		}
	}
	next, first := x.retireRoots(ctx, repo, retire, now)
	published, err := x.buildRoots(ctx, repo, todo, args.Full)
	first = cmpOr(first, err)
	if published {
		// A local member's new generation is an input of the virtual repositories that list it (R-RPM-021).
		if err := x.Store.EnqueueVirtualBuilds(ctx, nil, repoID, false); err != nil {
			first = cmpOr(first, err)
		}
	}
	return x.enqueueRetired(ctx, repo, next, first)
}

// settledRoots moves the rows a change of the folder depth left in other roots (moveRows), and returns the repository with its depth, the
// roots a build reads and the database's time, read in one snapshot that no unmoved row is in: a change of the depth that commits after
// the move sends it back to the move, so no build publishes a root of a depth whose packages have not all arrived.
func (x *Indexer) settledRoots(ctx context.Context, repo buildRepo, full bool) (at buildRepo, due []q.RpmDueRootsRow, now time.Time, err error) {
	repoID := repo.ref.ID
	for {
		if err := x.Store.moveRows(ctx, repoID); err != nil {
			return repo, nil, now, x.moveFailed(ctx, repo, err, full)
		}
		var moving bool
		err := x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
			at, due = repo, nil
			if err := indexjob.Snapshot(ctx, tx); err != nil {
				return err
			}
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			rs, err := qs.RpmIndexRepository(ctx, repoID)
			if err != nil || len(rs) == 0 {
				moving = false
				return err
			}
			at.depth = int(rs[0].Depth)
			if _, moving, err = unmoved(ctx, qs, repoID, at.depth); err != nil || moving {
				return err
			}
			if due, err = qs.RpmDueRoots(ctx, q.RpmDueRootsParams{RepoID: repoID, Every: full}); err != nil {
				return err
			}
			us, err := qs.RpmDatabaseNow(ctx)
			now = time.UnixMicro(us).UTC()
			return err
		})
		if err != nil || !moving {
			return at, due, now, err
		}
	}
}

// moveFailed records on every root the build is for, except the retired ones, which no build renders, why the packages could not move, which
// holds the builds back, and returns err so that the job is retried.
func (x *Indexer) moveFailed(ctx context.Context, repo buildRepo, err error, full bool) error {
	x.log().Error("the packages could not move to the roots of the folder depth", "repository", repo.name, "error", err)
	var due []q.RpmDueRootsRow
	rerr := x.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		due, err = qs.RpmDueRoots(ctx, q.RpmDueRootsParams{RepoID: repo.ref.ID, Every: full})
		return err
	})
	due = slices.DeleteFunc(due, func(d q.RpmDueRootsRow) bool { return d.RetiredUs != 0 })
	return errors.Join(x.failRoots(ctx, repo, due, err), rerr)
}

// retireRoots retires the roots a build no longer lists (Q-RPM-46); next is the time until the first of them ends, 0 for none.
func (x *Indexer) retireRoots(ctx context.Context, repo buildRepo, retire []q.RpmDueRootsRow, now time.Time) (next time.Duration, first error) {
	for _, d := range retire {
		started := time.Now()
		outcome, wait, err := x.retireRoot(ctx, repo, d, now)
		indexjob.Built(x.Observe, repo.ref.Class, outcome, started)
		if err != nil {
			x.log().Error("the retirement of a root failed", "repository", repo.name, "root", d.Root, "error", err)
			first = cmpOr(first, err)
		}
		if wait > 0 && (next == 0 || wait < next) {
			next = wait
		}
	}
	return next, first
}

// enqueueRetired ends a build that succeeded: it enqueues the one that ends the first retired root, next from now. A build that failed
// enqueues nothing: it is retried under the same key, and a build waiting there takes the retry's place.
func (x *Indexer) enqueueRetired(ctx context.Context, repo buildRepo, next time.Duration, failed error) error {
	if failed != nil || next == 0 {
		return failed
	}
	return x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		return indexjob.Enqueue(ctx, tx, x.Store.o.Jobs, IndexJobKind, repo.ref.ID, next+time.Second)
	})
}

func cmpOr(first, err error) error {
	if first != nil {
		return first
	}
	return err
}

// atDepth reports whether a root is one of the folder depth, which a build lists.
func atDepth(root string, depth int) bool { return build.AtDepth(root, depth) }

// buildRoots builds the roots at the folder depth, signed by the primary key; published says that one of them published a generation.
func (x *Indexer) buildRoots(ctx context.Context, repo buildRepo, roots []q.RpmDueRootsRow, full bool) (published bool, err error) {
	if len(roots) == 0 {
		return false, nil
	}
	if _, err := x.checkKey(ctx, repo.ref.ID); err != nil {
		return false, x.failRoots(ctx, repo, roots, err)
	}
	var first error
	room := indexjob.NewRoom(x.Log, x.sleep)
	for _, d := range roots {
		started := time.Now()
		var failedSeq int64
		outcome, err := room.Build(ctx, func() (outcome string, err error) {
			outcome, failedSeq, err = x.buildRoot(ctx, repo, d.Root, full)
			return outcome, err
		})
		if errors.Is(err, errNoSigningKey) {
			// The key was withdrawn while the root was read: recorded and not retried, as for a repository without one.
			d.ChangeSeq = max(d.ChangeSeq, failedSeq)
			first = cmpOr(first, x.withoutKey(ctx, repo, []q.RpmDueRootsRow{d}))
			continue
		}
		indexjob.Built(x.Observe, repo.ref.Class, outcome, started)
		published = published || outcome == indexbuild.OutcomePublished
		if err == nil {
			continue
		}
		x.log().Error("the build of a root failed", "repository", repo.name, "root", d.Root, "error", err)
		if failedSeq == 0 {
			failedSeq = indexjob.FailedSeq(d.ChangeSeq, d.BuiltSeq)
		}
		if ferr := x.Store.failRoot(ctx, repo.ref.ID, d.Root, failedSeq, reasonOf(err), ""); ferr != nil {
			err = errors.Join(err, ferr)
		}
		first = cmpOr(first, err)
	}
	return published, first
}

// checkKey returns the fingerprints of the keys that would sign now, and errNoSigningKey when there is none, which ends a build before it
// reads anything; the secrets are cleared at once.
func (x *Indexer) checkKey(ctx context.Context, repoID int64) ([]string, error) {
	signing, err := x.Store.signingKeys(ctx, repoID)
	fps := make([]string, 0, len(signing))
	for _, sk := range signing {
		clear(sk.Secret)
		fps = append(fps, sk.Fingerprint)
	}
	if err == nil && len(signing) == 0 {
		err = errNoSigningKey
	}
	return fps, err
}

// rootKeys opens the keys that sign a root, errNoSigningKey without one.
func (x *Indexer) rootKeys(ctx context.Context, repoID int64) ([]*openpgp.Key, error) {
	keys, err := x.openKeys(ctx, repoID)
	if err == nil && len(keys) == 0 {
		err = errNoSigningKey
	}
	return keys, err
}

// failRoots records on every root why no build of it can begin, and returns err so that the job is retried; one without a key is not.
func (x *Indexer) failRoots(ctx context.Context, repo buildRepo, roots []q.RpmDueRootsRow, err error) error {
	if errors.Is(err, errNoSigningKey) {
		return x.withoutKey(ctx, repo, roots)
	}
	reason := reasonOf(err)
	for _, d := range roots {
		err = errors.Join(err, x.Store.failRoot(ctx, repo.ref.ID, d.Root, indexjob.FailedSeq(d.ChangeSeq, d.BuiltSeq), reason, ""))
	}
	return err
}

// withoutKey fails roots with no_signing_key, which a key change fixes by enqueueing a build again (R-RPM-006).
func (x *Indexer) withoutKey(ctx context.Context, repo buildRepo, roots []q.RpmDueRootsRow) error {
	for _, d := range roots {
		if err := x.Store.failRoot(ctx, repo.ref.ID, d.Root, indexjob.FailedSeq(d.ChangeSeq, d.BuiltSeq), reasonOf(errNoSigningKey), ""); err != nil {
			return err
		}
	}
	x.log().Warn("the metadata of a repository were not built: it has no primary signing key", "repository", repo.name)
	return nil
}

// errNoSigningKey ends the build of a root whose repository has no primary key (R-RPM-006).
var errNoSigningKey = errors.New("rpm: the repository has no primary signing key")

func reasonOf(err error) string {
	var me *memberError
	if errors.As(err, &me) {
		if me.detail != "" {
			return me.reason + ": " + me.detail
		}
		return me.reason
	}
	if errors.Is(err, errNoSigningKey) {
		return indexjob.ReasonNoSigningKey
	}
	if errors.Is(err, openpgp.ErrTooEarly) {
		return "key_too_young"
	}
	return indexjob.Reason(err)
}

// repo looks the repository up; ok is false for one that no longer exists or is no local or virtual rpm repository, which ends the job
// quietly.
func (x *Indexer) repo(ctx context.Context, repoID int64) (buildRepo, bool, error) {
	var rs []q.RpmIndexRepositoryRow
	err := x.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.RpmIndexRepository(ctx, repoID)
		return err
	})
	if err != nil || len(rs) == 0 || rs[0].Class != "local" && rs[0].Class != "virtual" {
		return buildRepo{}, false, err
	}
	name := qname.Repo{Project: rs[0].Project, Key: rs[0].Key}
	return buildRepo{
		ref:  items.RepoRef{ID: repoID, Name: name, Class: rs[0].Class, Format: "rpm"},
		name: name.String(), depth: int(rs[0].Depth),
	}, true, nil
}

// openKeys opens the keys that sign: under the rotation model announce the primary alone (R-RPM-006, R-RPM-008). The secrets are cleared
// as soon as the keys are parsed.
func (x *Indexer) openKeys(ctx context.Context, repoID int64) ([]*openpgp.Key, error) {
	return x.Store.openKeys(ctx, repoID)
}

// openKeys opens the keys that sign a repository's repomd.xml, for a build (Indexer) or for the generation of an endpoint with exposure
// rules (SignRepoMD); the secrets are cleared as soon as the keys are parsed.
func (s *Store) openKeys(ctx context.Context, repoID int64) ([]*openpgp.Key, error) {
	signing, err := s.signingKeys(ctx, repoID)
	if err != nil {
		return nil, err
	}
	out := make([]*openpgp.Key, 0, len(signing))
	for _, sk := range signing {
		k, err := openpgp.ParseSecret(sk.Secret, nil, time.Now(), openpgp.DefaultLimits())
		clear(sk.Secret)
		if err != nil {
			return nil, fmt.Errorf("rpm: a signing key cannot be read back: %w", err)
		}
		out = append(out, k)
	}
	return out, nil
}

// signingKeys returns the keys that sign a repository's roots with their secrets, which the caller clears.
func (s *Store) signingKeys(ctx context.Context, repoID int64) ([]repokeys.SigningKey, error) {
	if s.o.Keys == nil {
		return nil, errors.New("rpm: the data port reads the signing keys from a custody it was not given")
	}
	return s.o.Keys.Signers(ctx, repoID)
}

// earliestOf is the first time every key can sign (Q-DEB-40).
func earliestOf(keys []*openpgp.Key) time.Time {
	var t time.Time
	for _, k := range keys {
		if e := k.EarliestSignature(); e.After(t) {
			t = e
		}
	}
	return t
}

// reader is what reads a root.
func (x *Indexer) reader() func(context.Context, int64, string, *indexjob.Spools) (rootInput, error) {
	if x.read != nil {
		return x.read
	}
	return x.readRoot
}

// readRoot reads a root in a REPEATABLE READ snapshot of its own and holds no transaction afterwards. With spools it writes the root's
// lists there and reads its attached documents: all of one moment, so the lists name the same packages and their number. The transaction
// waits for nothing but the replica's own disk (R-ARCH-019): the spool refuses a file it has no room for at once.
func (x *Indexer) readRoot(ctx context.Context, repoID int64, root string, spools *indexjob.Spools) (rootInput, error) {
	var in rootInput
	err := x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		in = rootInput{}
		if err := indexjob.Snapshot(ctx, tx); err != nil {
			return err
		}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		rs, err := qs.RpmRoot(ctx, q.RpmRootParams{RepoID: repoID, Root: root})
		if err != nil || len(rs) == 0 {
			return err
		}
		in.row, in.found = rs[0], true
		holds, err := indexjob.ReadHolds(ctx, tx, repoID)
		if err != nil {
			return err
		}
		in.hold = indexjob.Hold{Unit: root, Token: holds[root]}
		if spools != nil {
			spools.Close() // the files of an attempt the transaction repeats
			if in.lists, err = readLists(ctx, qs, spools, repoID, root); err != nil {
				return err
			}
			docs, err := qs.RpmRootDocuments(ctx, q.RpmRootDocumentsParams{RepoID: repoID, Root: root})
			if err != nil {
				return err
			}
			for _, d := range docs {
				in.docs = append(in.docs, build.Attached{Name: d.Name, Body: d.Body})
			}
		}
		gens, err := qs.RpmRootGenerations(ctx, q.RpmRootGenerationsParams{RepoID: repoID, Root: root})
		if err != nil {
			return err
		}
		for _, g := range gens {
			files := map[string]string{}
			if err := json.Unmarshal(g.Files, &files); err != nil {
				return fmt.Errorf("rpm: generation %d of root %q: %w", g.Generation, root, err)
			}
			in.gens = append(in.gens, indexbuild.Generation{Number: g.Generation, Files: files, SupersededAt: indexjob.MicrosTime(g.SupersededUs)})
		}
		now, err := qs.RpmDatabaseNow(ctx)
		in.now = time.UnixMicro(now).UTC()
		return err
	})
	return in, err
}

func (x *Indexer) databaseNow(ctx context.Context) (time.Time, error) {
	if x.clock != nil {
		return x.clock(ctx)
	}
	var us int64
	err := x.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		us, err = qs.RpmDatabaseNow(ctx)
		return err
	})
	return time.UnixMicro(us).UTC(), err
}

// signersAndDate opens the keys that sign a root, once it was read or merged, and chooses the revision of its generation (R-RPM-012). When the
// rules ask for a time that would run ahead of the database's clock, it waits and opens the keys again, so a key withdrawn meanwhile signs
// nothing (Q-DEB-63060). The wait holds no transaction.
func (x *Indexer) signersAndDate(ctx context.Context, repoID int64, in rootInput) ([]*openpgp.Key, time.Time, error) {
	now := in.now
	for range maxDateWaits {
		keys, err := x.rootKeys(ctx, repoID)
		if err != nil {
			return nil, time.Time{}, err
		}
		date, wait := indexbuild.PickDate(now, indexjob.MicrosTime(in.row.PublishedUs), earliestOf(keys))
		if wait <= 0 {
			return keys, date, nil
		}
		if err := x.sleep(ctx, wait+10*time.Millisecond); err != nil {
			return nil, time.Time{}, err
		}
		if now, err = x.databaseNow(ctx); err != nil {
			return nil, time.Time{}, err
		}
	}
	return nil, time.Time{}, errors.New("rpm: the clock of the database does not reach the time a revision may carry")
}

func (x *Indexer) publisher() (indexjob.Port, error) {
	var pub indexjob.Port
	if x.Publisher != nil {
		pub = x.Publisher()
	}
	if pub == nil {
		return nil, errors.New("rpm: the publication port is not available on this replica")
	}
	return pub, nil
}

// buildRoot renders, signs and publishes one root (R-RPM-005, R-RPM-006, R-RPM-011): the generation's content-addressed files, its
// repomd.xml and repomd.xml.asc, and the removal of the files of the generations the retention gives up, in the one transaction of the
// publication with the record of the generation. No transaction is held while it signs or waits. The keys are opened after the root was read,
// since a change of the keys raises its change_seq: a build that read the raised number signs with the new ones, and one whose key is
// withdrawn by then ends with errNoSigningKey. failedSeq is the number a failure is recorded under, 0 when the root was not read.
func (x *Indexer) buildRoot(ctx context.Context, repo buildRepo, root string, full bool) (outcome string, failedSeq int64, err error) {
	pub, err := x.publisher()
	if err != nil {
		return indexbuild.OutcomeFailed, 0, err
	}
	spools := indexjob.NewSpools(pub, x.Log)
	defer spools.Close()
	in, err := x.reader()(ctx, repo.ref.ID, root, spools)
	if err != nil {
		return indexbuild.OutcomeFailed, 0, err
	}
	if !in.found {
		return indexbuild.OutcomeUnchanged, 0, nil
	}
	failedSeq = indexjob.FailedSeq(in.row.ChangeSeq, in.row.BuiltSeq)
	keys, date, err := x.signersAndDate(ctx, repo.ref.ID, in)
	if err != nil {
		return indexbuild.OutcomeFailed, failedSeq, err
	}
	outcome, err = x.publishRoot(ctx, pub, repo, root, in, in.row.ChangeSeq, assemble(in.lists, in.docs, date), date, keys, full, nil)
	return outcome, failedSeq, err
}

// publishRoot signs a rendered generation of a root and publishes it (R-RPM-006, R-RPM-012): the generation's content-addressed files,
// its repomd.xml and repomd.xml.asc, and the removal of the files of the generations the retention gives up, in the one transaction of
// the publication with the record of the generation and, for a virtual repository, of its inputs (record).
func (x *Indexer) publishRoot(
	ctx context.Context, pub items.Publisher, repo buildRepo, root string, in rootInput, readSeq int64, gen generation, date time.Time,
	keys []*openpgp.Key, full bool, record func(ctx context.Context, tx meta.Tx) error,
) (string, error) {
	sig, err := openpgp.DetachSign(gen.RepoMD, keys, date)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	files := make([]items.GeneratedFile, 0, len(gen.Hashed)+2)
	for k, d := range gen.lists.data {
		files = append(files, indexjob.GeneratedSpooled(build.Under(root, d.Location), gen.lists.bodies[k], build.MediaZstd, date))
	}
	for _, f := range gen.Files {
		files = append(files, indexjob.Generated(build.Under(root, f.Path), f.Body, f.Media, date))
	}
	files = append(files,
		indexjob.Generated(build.Under(root, build.RepoMD), gen.RepoMD, build.MediaRepoMD, date),
		indexjob.Generated(build.Under(root, build.RepoMDSig), sig, build.MediaSignature, date))

	// Retention runs here and nowhere else (R-RPM-012): the generation this build replaces is superseded now, the new one is current.
	next := in.row.Generation + 1
	all := make([]indexbuild.Generation, 0, len(in.gens)+1)
	for _, g := range in.gens {
		if g.SupersededAt == nil {
			t := in.now
			g.SupersededAt = &t
		}
		all = append(all, g)
	}
	all = append(all, indexbuild.Generation{Number: next, Files: gen.Hashed})
	kept, dropped := indexbuild.Retain(all, in.now, x.keep())
	given := build.GivenUp(kept, dropped)
	remove := make([]repository.Cleaned, 0, len(given))
	for _, p := range given {
		remove = append(remove, repository.Cleaned{Path: build.Under(root, p)})
	}
	drop := make([]int64, 0, len(dropped))
	for _, g := range dropped {
		drop = append(drop, g.Number)
	}
	hashed, err := json.Marshal(gen.Hashed)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	if x.BeforeCommit != nil {
		if err := x.BeforeCommit(root); err != nil {
			return indexbuild.OutcomeFailed, err
		}
	}
	fps := make([]string, 0, len(keys))
	for _, k := range keys {
		fps = append(fps, k.Fingerprint)
	}
	outcome, err := indexjob.Publish(ctx, pub, repo.ref, files, remove, in.hold, func(ctx context.Context, tx meta.Tx) (bool, error) {
		qs, err := txQueries(tx)
		if err != nil {
			return false, err
		}
		n, err := qs.RpmApplyBuild(ctx, q.RpmApplyBuildParams{
			ReadSeq: readSeq, PublishedUnix: date.Unix(), SignedBy: fps, RepoID: repo.ref.ID, Root: root,
			PrevGeneration: in.row.Generation, Rebuild: full,
		})
		if err != nil || n == 0 {
			return false, err
		}
		if err := qs.RpmSupersedeGenerations(ctx, q.RpmSupersedeGenerationsParams{RepoID: repo.ref.ID, Root: root, Generation: next}); err != nil {
			return false, err
		}
		if err := qs.RpmInsertGeneration(ctx, q.RpmInsertGenerationParams{
			RepoID: repo.ref.ID, Root: root, Generation: next, BuiltSeq: readSeq, Files: hashed,
		}); err != nil {
			return false, err
		}
		if len(drop) > 0 {
			if err := qs.RpmDeleteGenerations(ctx, q.RpmDeleteGenerationsParams{RepoID: repo.ref.ID, Root: root, Generations: drop}); err != nil {
				return false, err
			}
		}
		if record != nil {
			if err := record(ctx, tx); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	if err == nil && outcome == indexbuild.OutcomePublished && in.row.DirtyUs > 0 && x.Observe != nil {
		x.Observe.Delay(repo.ref.Class, in.now.Sub(time.UnixMicro(in.row.DirtyUs)).Seconds())
	}
	return outcome, err
}

// retireRoot handles a root that a change of the folder depth left (Q-RPM-46): first it is marked retired, which keeps its files and
// builds nothing for it; once rpm.metadata_keep has passed since, its files go with its row in one publication. wait is the time until
// a retired root may go.
func (x *Indexer) retireRoot(ctx context.Context, repo buildRepo, d q.RpmDueRootsRow, now time.Time) (outcome string, wait time.Duration, err error) {
	keep := x.keep()
	if d.RetiredUs == 0 {
		err := x.Store.run(ctx, nil, func(qs *q.Queries) error {
			_, err := qs.RpmRetireRoot(ctx, q.RpmRetireRootParams{RepoID: repo.ref.ID, Root: d.Root, ReadSeq: d.ChangeSeq})
			return err
		})
		if err != nil {
			return indexbuild.OutcomeFailed, 0, err
		}
		return indexbuild.OutcomeUnchanged, keep, nil
	}
	gone, wait := build.Retired(time.UnixMicro(d.RetiredUs), now, keep)
	if !gone {
		return indexbuild.OutcomeUnchanged, wait, nil
	}
	in, err := x.readRoot(ctx, repo.ref.ID, d.Root, nil)
	if err != nil || !in.found {
		return indexbuild.OutcomeFailed, 0, err
	}
	pub, err := x.publisher()
	if err != nil {
		return indexbuild.OutcomeFailed, 0, err
	}
	paths := build.AllFiles(in.gens)
	remove := make([]repository.Cleaned, len(paths))
	for i, p := range paths {
		remove[i] = repository.Cleaned{Path: build.Under(d.Root, p)}
	}
	outcome, err = indexjob.Publish(ctx, pub, repo.ref, nil, remove, in.hold, func(ctx context.Context, tx meta.Tx) (bool, error) {
		qs, err := txQueries(tx)
		if err != nil {
			return false, err
		}
		n, err := qs.RpmDropRoot(ctx, q.RpmDropRootParams{RepoID: repo.ref.ID, Root: d.Root, ReadSeq: in.row.ChangeSeq})
		return n > 0, err
	})
	return outcome, 0, err
}
