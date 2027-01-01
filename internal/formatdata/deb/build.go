package deb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/index"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/repository"
)

// The media types of the generated files (R-DEB-005).
const (
	mediaRelease   = "text/plain; charset=utf-8"
	mediaSignature = "application/pgp-signature"
	mediaGzip      = "application/gzip"
	mediaXZ        = "application/x-xz"
)

// classLocal is the class of a repository whose publication triggers the builds of the virtual repositories that list it.
const classLocal = "local"

// maxDateWaits bounds the loop that waits for the clock: a Release Date is never later than the database time minus 59 s, so the wait
// is at most a minute and a half for a key bound a moment ago (Q-DEB-40).
const maxDateWaits = 4

// IndexRepo is what a build needs of its repository: the reference the publication port writes to and the settings of its indexes.
type IndexRepo struct {
	Ref items.RepoRef
	// Project and Key are the repository's names; Settings are the Release fields and the compression (R-DEB-008).
	Project, Key string
	Settings     index.Settings
}

// Repos looks a repository up for a build. found is false for a repository that no longer exists or is no local Debian repository,
// which ends the job quietly.
type Repos interface {
	IndexRepo(ctx context.Context, id int64) (IndexRepo, bool, error)
}

// Indexer builds and publishes the indexes of a local repository (R-DEB-010): the handler of the job deb-index.
type Indexer struct {
	// Store holds the rows and the keys; Publisher is the publication port of the item store (Q-STOR-182) with its spool, asked when a
	// build runs because the item store is built after the data port.
	Store     *Store
	Publisher func() indexjob.Port
	Repos     Repos
	// ByHashKeep is deb.by_hash_keep.
	ByHashKeep time.Duration
	Log        *slog.Logger
	// Sleep waits for d or until ctx ends; nil waits on a timer. A test replaces it.
	Sleep func(ctx context.Context, d time.Duration) error
	// clock reads the database's time; nil asks the database. A test replaces it.
	clock func(ctx context.Context) (time.Time, error)
	// Virtual finds a virtual repository and the members that serve a name; Local reads the index files of a local member; Remote gives a
	// remote member's release and index through the background path. Without Virtual the indexer builds local repositories only.
	Virtual VirtualRepos
	Local   MemberIndexes
	Remote  *RemoteJobs
	// VirtualInterval is deb.virtual_index_interval: the least time between two builds of a virtual repository that a member's
	// publication triggers (R-DEB-026).
	VirtualInterval time.Duration
	// Observe receives the measurements of R-DEB-033; nil records none.
	Observe indexjob.Observer
	// BeforeCommit, if set, runs after the blobs are written and before the commit's transaction would run (fault injection of the
	// tests, R-DEB-010): an error stops the build there.
	BeforeCommit func(suite string) error
}

func (x *Indexer) built(class, outcome string, started time.Time) {
	indexjob.Built(x.Observe, class, outcome, started)
}

// runIndexJob is the handler of the job deb-index (R-DEB-010): one build of the indexes of a local or virtual repository from the rows of
// a snapshot, signed and published through the publication port. indexer gives the Indexer of the registry the handler was built for
// (Handlers.Indexer), asked when a job runs because the replica builds it after the registry; nil, or a nil result, fails the job
// permanently.
func runIndexJob(ctx context.Context, run *jobs.Run, indexer func() *Indexer) error {
	var x *Indexer
	if indexer != nil {
		x = indexer()
	}
	if x == nil {
		return jobs.Permanent(errors.New("deb: this process builds no indexes"))
	}
	repoID, args, err := indexjob.Target(run)
	if err != nil {
		return err
	}
	return x.Build(ctx, repoID, args)
}

func (x *Indexer) sleep(ctx context.Context, d time.Duration) error {
	if x.Sleep != nil {
		return x.Sleep(ctx, d)
	}
	return indexjob.Sleep(ctx, d)
}

func (x *Indexer) log() *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return slog.New(slog.DiscardHandler)
}

// snapshotSuite reads one suite a build is for in one REPEATABLE READ snapshot and holds no transaction afterwards.
func (x *Indexer) snapshotSuite(ctx context.Context, repoID int64, suite string, full bool) (in rows.BuildSuite, due bool, err error) {
	err = x.Store.buildStore.o.DB.InTx(ctx, func(tx meta.Tx) (err error) {
		in, due, err = x.Store.SuiteInputs(ctx, tx, repoID, suite, full)
		return err
	})
	return in, due, err
}

func (x *Indexer) databaseNow(ctx context.Context) (time.Time, error) {
	if x.clock != nil {
		return x.clock(ctx)
	}
	var now time.Time
	err := x.Store.buildStore.read(ctx, nil, func(qs *q.Queries) error {
		t, err := qs.DebDatabaseNow(ctx)
		now = time.UnixMicro(t).UTC()
		return err
	})
	return now, err
}

// Build runs one build: the suites with changes (every suite when full), one after another, each read, rendered, signed and published for
// itself (R-DEB-010). A suite whose build fails keeps its generation and gets the state failed with the reason; the first failure is
// returned so that the job is retried. A repository without a usable primary key publishes nothing and fails its suites with
// no_signing_key, which a key change or a restore's replay fixes by enqueueing a build again (R-DEB-016).
func (x *Indexer) Build(ctx context.Context, repoID int64, args indexjob.Args) error {
	args = args.Normalized()
	if x.Virtual != nil {
		vr, ok, err := x.Virtual.Virtual(ctx, repoID)
		if err != nil {
			return err
		}
		if ok {
			return x.buildVirtual(ctx, vr, args)
		}
	}
	repo, found, err := x.Repos.IndexRepo(ctx, repoID)
	if err != nil || !found {
		return err
	}
	due, err := x.Store.DueSuites(ctx, repoID, args.Full)
	if err != nil {
		return err
	}
	if len(due) == 0 {
		x.built(repo.Ref.Class, indexbuild.OutcomeUnchanged, time.Now())
	}
	var first error
	room := indexjob.NewRoom(x.Log, x.sleep)
	for _, suite := range due {
		if err := x.buildSuite(ctx, repoID, suite, args.Full, room); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// buildSuite reads one suite in a snapshot and publishes it. The repository's settings are read after the snapshot, its signing keys once
// the suite's index files are written: a change of either raises the suite's change_seq in its own transaction, so a build that read the
// raised number has read the change too, however long the suites before it took. A build that finds no temporary room waits in room and
// reads the suite anew.
func (x *Indexer) buildSuite(ctx context.Context, repoID int64, suite string, full bool, room *indexjob.Room) error {
	started := time.Now()
	var repo IndexRepo
	var in rows.BuildSuite
	var unread error // what kept the suite from being read, which its row does not record
	outcome, err := room.Build(ctx, func() (string, error) {
		var due, found bool
		if in, due, unread = x.snapshotSuite(ctx, repoID, suite, full); unread != nil || !due {
			return "", unread
		}
		if repo, found, unread = x.Repos.IndexRepo(ctx, repoID); unread != nil || !found {
			return "", unread
		}
		return x.publishSuite(ctx, x.publisher(), repo, in, x.entriesOf(repoID), full)
	})
	if unread != nil || outcome == "" {
		return unread
	}
	return x.endSuite(ctx, repo, in.Suite, outcome, err, started)
}

// endSuite records how the build of a suite ended. A suite that failed keeps its generation and the failure is returned, so that the job
// is retried; one without a key to sign with is recorded and not retried, since the change that brings a key enqueues a build.
func (x *Indexer) endSuite(ctx context.Context, repo IndexRepo, row rows.Suite, outcome string, err error, started time.Time) error {
	if err == nil {
		x.built(repo.Ref.Class, outcome, started)
		return nil
	}
	name, failure := repo.Project+"/"+repo.Key, rows.BuildFailure{
		RepoID: row.RepoID, Suite: row.Suite, ReadSeq: indexjob.FailedSeq(row.ChangeSeq, row.BuiltSeq), Reason: reasonOf(err),
	}
	if errors.Is(err, errNoSigningKey) {
		x.log().Warn("the index of a suite was not built: its repository has no primary signing key", "repository", name, "suite", row.Suite)
		return x.Store.FailBuild(ctx, failure)
	}
	x.built(repo.Ref.Class, indexbuild.OutcomeFailed, started)
	x.log().Error("the build of a suite failed", "repository", name, "suite", row.Suite, "error", err)
	if ferr := x.Store.FailBuild(ctx, failure); ferr != nil {
		err = errors.Join(err, ferr)
	}
	return err
}

// publisher is the publication port with its spool, nil on a replica that has none.
func (x *Indexer) publisher() indexjob.Port {
	if x.Publisher == nil {
		return nil
	}
	return x.Publisher()
}

// entriesOf reads the paragraphs of a repository's files a batch at a time.
func (x *Indexer) entriesOf(repoID int64) entrySource {
	return func(ctx context.Context, items []int64) (map[int64]rows.IndexEntry, error) {
		return x.Store.IndexEntries(ctx, repoID, items)
	}
}

func reasonOf(err error) string {
	var me *memberError
	switch {
	case errors.As(err, &me):
		return me.reason + ": " + me.member

	case errors.Is(err, errNoSigningKey):
		return indexjob.ReasonNoSigningKey

	case errors.Is(err, openpgp.ErrTooEarly):
		return "key_too_young"
	}
	return indexjob.Reason(err)
}

// errNoSigningKey ends the build of a suite whose repository has no primary key (R-DEB-016).
var errNoSigningKey = errors.New("deb: the repository has no primary signing key")

// checkKey returns the fingerprints of the keys that would sign now, and errNoSigningKey when there is none, which ends a build before it
// writes anything; the secrets are cleared at once.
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

// signersAndDate opens the keys that sign a suite, once its index files are written, and chooses the date of its Release (Q-DEB-30). Both go by
// the database's time now, not the snapshot's: a key made since then is not one of the future. When the rules ask for a date that would run
// ahead of that time, it waits and opens the keys again, so a key withdrawn meanwhile signs nothing (Q-DEB-63060). The wait holds no
// transaction.
func (x *Indexer) signersAndDate(ctx context.Context, row rows.Suite) ([]*openpgp.Key, time.Time, error) {
	for range maxDateWaits {
		now, err := x.databaseNow(ctx)
		if err != nil {
			return nil, time.Time{}, err
		}
		keys, err := x.suiteKeys(ctx, row.RepoID, now)
		if err != nil {
			return nil, time.Time{}, err
		}
		date, wait := indexbuild.PickDate(now, row.ReleaseDate, earliestOf(keys))
		if wait <= 0 {
			return keys, date, nil
		}
		if err := x.sleep(ctx, wait+10*time.Millisecond); err != nil {
			return nil, time.Time{}, err
		}
	}
	return nil, time.Time{}, errors.New("deb: the clock of the database does not reach the time a Release may be dated")
}

// suiteKeys opens the keys that sign a suite, errNoSigningKey without one.
func (x *Indexer) suiteKeys(ctx context.Context, repoID int64, now time.Time) ([]*openpgp.Key, error) {
	keys, err := x.openKeys(ctx, repoID, now)
	if err == nil && len(keys) == 0 {
		err = errNoSigningKey
	}
	return keys, err
}

// openKeys opens the secrets of the keys that sign. The secrets are cleared as soon as the keys are parsed.
func (x *Indexer) openKeys(ctx context.Context, repoID int64, now time.Time) ([]*openpgp.Key, error) {
	signing, err := x.Store.signingKeys(ctx, repoID)
	if err != nil {
		return nil, err
	}
	var out []*openpgp.Key
	for _, sk := range signing {
		k, err := openpgp.ParseSecret(sk.Secret, nil, now, openpgp.DefaultLimits())
		clear(sk.Secret)
		if err != nil {
			return nil, fmt.Errorf("deb: a signing key cannot be read back: %w", err)
		}
		out = append(out, k)
	}
	return out, nil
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

func componentsOf(files map[string]string) []string {
	var out []string
	for p := range files {
		if c, _, ok := strings.Cut(p, "/binary-"); ok && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out
}

func generationsOf(rs []rows.GenerationRow) []indexbuild.Generation {
	out := make([]indexbuild.Generation, 0, len(rs)+1)
	for _, g := range rs {
		out = append(out, indexbuild.Generation{Number: g.Generation, Files: g.Files, SupersededAt: g.SupersededAt})
	}
	return out
}

func mediaOf(path string) string {
	switch {
	case strings.HasSuffix(path, ".xz"):
		return mediaXZ
	case strings.HasSuffix(path, ".gz"):
		return mediaGzip
	}
	return mediaRelease
}

// publishSuite renders, signs and publishes one suite (R-DEB-010, R-DEB-016): its index files go into the spool one after another, their
// paragraphs read in batches through read, and the spool is empty again when it returns. A repository without a key ends before the
// first file. The signing keys are opened and the date chosen after the last, so a key withdrawn meanwhile signs nothing and no secret is
// held while a suite is compressed. The blobs are written by the port before its transaction; no transaction is held while this function
// renders, compresses, signs or waits.
func (x *Indexer) publishSuite(
	ctx context.Context, pub indexjob.Port, repo IndexRepo, bs rows.BuildSuite, read entrySource, full bool,
) (string, error) {
	suite := bs.Suite.Suite
	if pub == nil {
		return indexbuild.OutcomeFailed, errors.New("deb: the publication port is not available on this replica")
	}
	if _, err := x.checkKey(ctx, bs.Suite.RepoID); err != nil {
		return indexbuild.OutcomeFailed, err
	}
	if len(bs.Keys) == 0 && full {
		return indexbuild.OutcomePublished, x.dropSuite(ctx, pub, repo, bs.Suite, generationsOf(bs.Generations))
	}
	current := currentFiles(bs.Generations)
	set := repo.Settings
	set.Description = repo.Project + "/" + repo.Key + " " + suite
	archs, comps, err := index.Lists(suite, bs.Keys, componentsOf(current), set)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	spools := indexjob.NewSpools(pub, x.log())
	defer spools.Close()
	files, err := writeIndexes(ctx, spools, bs.Keys, archs, comps, set.XZ, read)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	keys, date, err := x.signersAndDate(ctx, bs.Suite)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	built, err := files.assemble(suite, archs, comps, set, date, nil)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	return x.publishBuilt(ctx, pub, repo, bs.Suite, bs.Generations, bs.Now, built, nil, date, keys, full, nil, bs.Suite.DirtySince, current)
}

// publishBuilt signs a rendered suite and publishes it through the port in one transaction with the record of its generation (R-DEB-010,
// R-DEB-016). row is the suite's row as the snapshot read it, gens its generations, currentFiles the index files of the generation it
// replaces; inputs is what a virtual build compared (R-DEB-026). cachedOnly is a virtual suite's cached-only index or nil (Q-DEB-148): it
// is signed like the suite and published below dists/<suite>/_cached/, and its files are the generation's under that prefix, so retention
// keeps and gives up its by-hash copies as the suite's. The blobs are written by the port before its transaction, the index files from the
// spool, which the caller empties afterwards.
func (x *Indexer) publishBuilt(ctx context.Context, pub items.Publisher, repo IndexRepo, row rows.Suite, genRows []rows.GenerationRow, now time.Time,
	built, cachedOnly *builtSuite, date time.Time, keys []*openpgp.Key, full bool, inputs json.RawMessage, dirty *time.Time, currentFiles map[string]string,
) (string, error) {
	suite := row.Suite
	gens := generationsOf(genRows)
	prefix := "dists/" + suite + "/"
	newFiles := make(map[string]string, len(built.Files))
	files, err := signedSuite(prefix, "", built, keys, date, newFiles)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	var gone []repository.Cleaned
	if cachedOnly != nil {
		cached, err := signedSuite(prefix, index.CachedOnlyDir+"/", cachedOnly, keys, date, newFiles)
		if err != nil {
			return indexbuild.OutcomeFailed, err
		}
		files = append(files, cached...)
	} else if hasCachedOnly(currentFiles) {
		// The cached-only index is no longer built: its release documents go with its index files (GivenUp).
		for _, doc := range releaseDocs {
			gone = append(gone, repository.Cleaned{Path: prefix + index.CachedOnlyDir + "/" + doc})
		}
	}

	// Retention runs here and nowhere else (Q-DEB-33): the generation this build replaces is superseded now, the new one is current.
	next := row.Generation + 1
	all := make([]indexbuild.Generation, 0, len(gens)+1)
	for _, g := range gens {
		if g.SupersededAt == nil {
			t := now
			g.SupersededAt = &t
		}
		all = append(all, g)
	}
	all = append(all, indexbuild.Generation{Number: next, Files: newFiles})
	kept, dropped := indexbuild.Retain(all, now, x.ByHashKeep)
	given := index.GivenUp(kept, dropped, currentFiles, newFiles)
	remove := make([]repository.Cleaned, 0, len(given)+len(gone))
	for _, p := range given {
		remove = append(remove, repository.Cleaned{Path: prefix + p})
	}
	remove = append(remove, gone...)
	rec := rows.GenerationRecord{
		RepoID: row.RepoID, Suite: suite, ReadSeq: row.ChangeSeq, Generation: next, PrevGeneration: row.Generation, Full: full, Inputs: inputs,
		ReleaseDate: date, Files: newFiles,
		SignedBy: fingerprints(keys),
	}
	for _, g := range dropped {
		rec.DropGenerations = append(rec.DropGenerations, g.Number)
	}
	if x.BeforeCommit != nil {
		if err := x.BeforeCommit(suite); err != nil {
			return indexbuild.OutcomeFailed, err
		}
	}
	outcome, err := indexjob.Publish(ctx, pub, repo.Ref, files, remove, indexjob.Hold{Unit: suite, Token: row.Hold}, func(ctx context.Context, tx meta.Tx) (bool, error) {
		published, err := x.Store.RecordGeneration(ctx, tx, rec)
		if err != nil || !published || repo.Ref.Class != classLocal {
			return published, err
		}
		// The virtual repositories that list a local member build in the transaction that commits its generation (Q-DEB-174).
		return true, x.Store.EnqueueMemberVirtuals(ctx, tx, repo.Ref.ID, x.VirtualInterval)
	})
	if err != nil || outcome == indexbuild.OutcomeUnchanged {
		if outcome == indexbuild.OutcomeUnchanged {
			x.log().Info("a newer build published the suite first", "repository", repo.Project+"/"+repo.Key, "suite", suite)
		}
		return outcome, err
	}
	if x.Observe != nil && dirty != nil {
		if dbNow, nerr := x.databaseNow(ctx); nerr == nil {
			x.Observe.Delay(repo.Ref.Class, dbNow.Sub(*dirty).Seconds())
		}
	}
	return indexbuild.OutcomePublished, nil
}

// releaseDocs are the release documents of a suite, relative to dists/<suite>/ (or to the cached-only index's directory below it).
var releaseDocs = [...]string{"Release", "InRelease", "Release.gpg"}

// signedSuite signs a rendered suite and returns its generated files below prefix+dir: the release documents, then each index file and
// its by-hash copy, two paths of one spooled body, which it records in files by its path relative to prefix.
func signedSuite(prefix, dir string, s *builtSuite, keys []*openpgp.Key, date time.Time, files map[string]string) ([]items.GeneratedFile, error) {
	inRelease, err := openpgp.ClearSign(s.Release, keys, date)
	if err != nil {
		return nil, err
	}
	detached, err := openpgp.DetachSign(s.Release, keys, date)
	if err != nil {
		return nil, err
	}
	out := []items.GeneratedFile{
		indexjob.Generated(prefix+dir+"Release", s.Release, mediaRelease, date),
		indexjob.Generated(prefix+dir+"InRelease", inRelease, mediaRelease, date),
		indexjob.Generated(prefix+dir+"Release.gpg", detached, mediaSignature, date),
	}
	for _, f := range s.Files {
		files[dir+f.Path] = f.SHA256
		out = append(out,
			indexjob.GeneratedSpooled(prefix+dir+f.Path, s.bodies[f.Path], mediaOf(f.Path), date),
			indexjob.GeneratedSpooled(prefix+index.ByHashPath(dir+f.Path, f.SHA256), s.bodies[f.Path], mediaOf(f.Path), date))
	}
	return out, nil
}

// hasCachedOnly reports whether a generation's files hold a cached-only index (Q-DEB-148).
func hasCachedOnly(files map[string]string) bool {
	for f := range files {
		if strings.HasPrefix(f, index.CachedOnlyDir+"/") {
			return true
		}
	}
	return false
}

// dropSuite removes a suite that has no files from a full build: its generated items and its rows, the suite's own unless a file in the
// trash can names it (R-DEB-014).
func (x *Indexer) dropSuite(ctx context.Context, pub items.Publisher, repo IndexRepo, row rows.Suite, gens []indexbuild.Generation) error {
	suite := row.Suite
	prefix := "dists/" + suite + "/"
	paths := map[string]bool{}
	for _, doc := range releaseDocs {
		paths[doc] = true
	}
	for _, g := range gens {
		for file, sum := range g.Files {
			paths[file] = true
			paths[index.ByHashPath(file, sum)] = true
		}
		if hasCachedOnly(g.Files) {
			for _, doc := range releaseDocs {
				paths[index.CachedOnlyDir+"/"+doc] = true
			}
		}
	}
	remove := make([]repository.Cleaned, 0, len(paths))
	for p := range paths {
		remove = append(remove, repository.Cleaned{Path: prefix + p})
	}
	slices.SortFunc(remove, func(a, b repository.Cleaned) int { return strings.Compare(a.Path, b.Path) })
	rec := rows.GenerationRecord{RepoID: row.RepoID, Suite: suite, ReadSeq: row.ChangeSeq, Drop: true}
	err := pub.Publish(ctx, repo.Ref, nil, remove, func(ctx context.Context, tx meta.Tx) error {
		if _, err := x.Store.RecordGeneration(ctx, tx, rec); err != nil {
			return err
		}
		if err := (indexjob.Hold{Unit: suite, Token: row.Hold}).Lift(ctx, tx, repo.Ref.ID); err != nil || repo.Ref.Class != classLocal {
			return err
		}
		// What the member lost leaves the virtual repositories above it, as a generation it published reaches them (Q-DEB-174).
		return x.Store.EnqueueMemberVirtuals(ctx, tx, repo.Ref.ID, x.VirtualInterval)
	})
	if errors.Is(err, items.ErrSuperseded) {
		return nil
	}
	return err
}

func fingerprints(keys []*openpgp.Key) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k.Fingerprint)
	}
	return out
}
