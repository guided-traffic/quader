package apk

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Indexer builds and publishes the indexes of a local apk repository (R-APK-006 to R-APK-009): the handler of the job apk-index.
type Indexer struct {
	// Store holds the rows and reads the keys; Publisher is the publication port of the item store (Q-STOR-182), asked when a build
	// runs because the item store is built after the data port.
	Store     *Store
	Publisher func() items.Publisher
	Log       *slog.Logger
	// Observe receives the shared measurements of the index builds (R-REPO-081); nil records none.
	Observe indexjob.Observer
	// read reads a directory; nil is readDir. A unit test gives the rows without a database.
	read func(ctx context.Context, repoID int64, dir string, full bool) (dirInput, bool, error)
}

// buildRepo is the repository of a build.
type buildRepo struct {
	ref items.RepoRef
	// name is "<project>/<key>", the start of every index's description (R-APK-007).
	name string
}

// dirInput is what a build reads of one directory in one REPEATABLE READ transaction (R-APK-009): its row, its live packages and the
// database's time.
type dirInput struct {
	row  q.ApkDueDirsRow
	pkgs []rows.Package
	hold indexjob.Hold
	now  time.Time
}

func (x *Indexer) log() *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return slog.New(slog.DiscardHandler)
}

// errNoSigningKey ends the build of a directory whose repository has no primary key (R-APK-009).
var errNoSigningKey = errors.New("apk: the repository has no primary signing key")

func reasonOf(err error) string {
	if errors.Is(err, errNoSigningKey) {
		return indexjob.ReasonNoSigningKey
	}
	return indexjob.Reason(err)
}

// Build runs one build: the directories with changes (every directory when full) are read, rendered from their rows, signed with every
// signing key and published one after the other, each in one transaction of its own, so that a build holds the packages of one directory,
// which its bounds hold (R-APK-009, Q-APK-1593). A directory that holds no live package loses its two indexes and its
// row (R-APK-006). A directory whose build fails keeps its published pair and gets the state failed with the reason; the first failure is
// returned so that the job is retried. A repository without a primary key publishes nothing and fails its directories with
// no_signing_key, which a key change fixes by enqueueing a build again.
func (x *Indexer) Build(ctx context.Context, repoID int64, args indexjob.Args) error {
	args = args.Normalized()
	repo, ok, err := x.repo(ctx, repoID)
	if err != nil || !ok {
		return err
	}
	due, err := x.due(ctx, repoID, args.Full)
	if err != nil || len(due) == 0 {
		if err == nil {
			indexjob.Built(x.Observe, repo.ref.Class, indexbuild.OutcomeUnchanged, time.Now())
		}
		return err
	}
	return x.buildDirs(ctx, repo, due, args.Full)
}

// buildDirs builds the directories due one after the other and returns the first failure. One without a key to sign with is recorded and
// not retried.
func (x *Indexer) buildDirs(ctx context.Context, repo buildRepo, due []q.ApkDueDirsRow, full bool) error {
	read := x.read
	if read == nil {
		read = x.readDir
	}
	var first error
	for _, r := range due {
		started := time.Now()
		d, ok, err := read(ctx, repo.ref.ID, r.Dir, full)
		if err != nil {
			return errors.Join(first, err)
		}
		if !ok {
			continue // another build published it meanwhile, or dropped it
		}
		outcome, err := x.buildDir(ctx, repo, d, full)
		if err == nil {
			indexjob.Built(x.Observe, repo.ref.Class, outcome, started)
			continue
		}
		ferr := x.Store.failDir(ctx, repo.ref.ID, d.row.Dir, indexjob.FailedSeq(d.row.ChangeSeq, d.row.BuiltSeq), reasonOf(err))
		if errors.Is(err, errNoSigningKey) {
			x.log().Warn("the indexes of a directory were not built: its repository has no primary signing key", "repository", repo.name, "dir", d.row.Dir)
			err = ferr
		} else {
			indexjob.Built(x.Observe, repo.ref.Class, outcome, started)
			x.log().Error("the build of a directory failed", "repository", repo.name, "dir", d.row.Dir, "error", err)
			err = errors.Join(err, ferr)
		}
		first = indexjob.FirstFailure(first, err)
	}
	return first
}

// repo looks the repository up; ok is false for one that no longer exists or is no local apk repository, which ends the job quietly
// (a remote's and a virtual repository's indexes are their own, packages APK-4 and APK-5).
func (x *Indexer) repo(ctx context.Context, repoID int64) (buildRepo, bool, error) {
	var rs []q.ApkIndexRepositoryRow
	err := x.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.ApkIndexRepository(ctx, repoID)
		return err
	})
	if err != nil || len(rs) == 0 || rs[0].Class != "local" {
		return buildRepo{}, false, err
	}
	name := qname.Repo{Project: rs[0].Project, Key: rs[0].Key}
	return buildRepo{ref: items.RepoRef{ID: repoID, Name: name, Class: rs[0].Class, Format: "apk"}, name: name.String()}, true, nil
}

// due lists the directories a build is for, by name.
func (x *Indexer) due(ctx context.Context, repoID int64, full bool) (due []q.ApkDueDirsRow, err error) {
	err = x.Store.run(ctx, nil, func(qs *q.Queries) error {
		due, err = qs.ApkDueDirs(ctx, q.ApkDueDirsParams{RepoID: repoID, Every: full})
		return err
	})
	return due, err
}

// readDir reads a directory and its live rows in one REPEATABLE READ snapshot and holds no transaction afterwards; ok is false for a
// directory that is due no more.
func (x *Indexer) readDir(ctx context.Context, repoID int64, dir string, full bool) (d dirInput, ok bool, err error) {
	err = x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		d, ok = dirInput{}, false
		if err := indexjob.Snapshot(ctx, tx); err != nil {
			return err
		}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		holds, err := indexjob.ReadHolds(ctx, tx, repoID)
		if err != nil {
			return err
		}
		arg := q.ApkDueDirsParams{RepoID: repoID, Every: full}
		arg.Dir.String, arg.Dir.Valid = dir, true
		due, err := qs.ApkDueDirs(ctx, arg)
		if err != nil || len(due) == 0 {
			return err
		}
		pkgs, err := qs.ApkDirPackages(ctx, q.ApkDirPackagesParams{RepoID: repoID, Dir: dir})
		if err != nil {
			return err
		}
		now, err := qs.ApkDatabaseNow(ctx)
		if err != nil {
			return err
		}
		d = dirInput{
			row: due[0], pkgs: make([]rows.Package, len(pkgs)), hold: indexjob.Hold{Unit: dir, Token: holds[dir]},
			now: time.UnixMicro(now).UTC(),
		}
		for i, p := range pkgs {
			d.pkgs[i] = packageOf(p)
		}
		ok = true
		return nil
	})
	return d, ok, err
}

func packageOf(r q.ApkDirPackagesRow) rows.Package {
	return rows.Package{
		Dir: r.Dir, Name: r.Name, Version: r.Version, PackageArch: r.PackageArch, Format: r.Format, Identity: r.Identity, Size: r.Size,
		InstalledSize: r.InstalledSize, Description: r.Description, URL: r.Url, License: r.License, Origin: r.Origin, Maintainer: r.Maintainer,
		Commit: r.Commit, BuildTime: r.BuildTime, ProviderPriority: r.ProviderPriority, Depends: r.Depends, Provides: r.Provides,
		InstallIf: r.InstallIf, Replaces: r.Replaces, State: rows.StateLive,
	}
}

// indexPaths are the paths of a directory's two indexes.
func indexPaths(dir string) (v2, v3 string) {
	return dir + "/" + dirindex.FileV2, dir + "/" + dirindex.FileV3
}

// buildDir renders, signs and publishes one directory, or drops it when it holds no live package. The keys, the primary first (R-APK-012),
// are opened after the directory was read, since a change of the keys raises its change_seq: a build that read the raised number signs with
// the new ones, and one whose key is withdrawn by then ends with errNoSigningKey. No transaction is held while it renders and signs; the
// publication writes the blobs before its one transaction.
func (x *Indexer) buildDir(ctx context.Context, repo buildRepo, d dirInput, full bool) (string, error) {
	signers, fps, err := x.Store.signers(ctx, repo.ref.ID)
	if err == nil && len(signers) == 0 {
		err = errNoSigningKey
	}
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	pub := x.publisher()
	v2, v3 := indexPaths(d.row.Dir)
	if len(d.pkgs) == 0 {
		return indexjob.Publish(ctx, pub, repo.ref, nil, []repository.Cleaned{{Path: v2}, {Path: v3}}, d.hold, func(ctx context.Context, tx meta.Tx) (bool, error) {
			qs, err := txQueries(tx)
			if err != nil {
				return false, err
			}
			n, err := qs.ApkDropDir(ctx, q.ApkDropDirParams{RepoID: repo.ref.ID, Dir: d.row.Dir, ReadSeq: d.row.ChangeSeq})
			return n > 0, err
		})
	}
	ix, err := dirindex.Render(dirindex.Description(repo.name, d.row.Dir), d.row.Dir, d.pkgs, signers)
	if err != nil {
		return indexbuild.OutcomeFailed, err
	}
	at := modifiedAt(d.now, d.row.PublishedUs)
	files := []items.GeneratedFile{
		indexjob.Generated(v2, ix.V2, dirindex.MediaV2, at),
		indexjob.Generated(v3, ix.V3, dirindex.MediaV3, at),
	}
	outcome, err := indexjob.Publish(ctx, pub, repo.ref, files, nil, d.hold, func(ctx context.Context, tx meta.Tx) (bool, error) {
		qs, err := txQueries(tx)
		if err != nil {
			return false, err
		}
		n, err := qs.ApkApplyBuild(ctx, q.ApkApplyBuildParams{
			ReadSeq: d.row.ChangeSeq, PublishedUnix: at.Unix(), SignedBy: fps, RepoID: repo.ref.ID, Dir: d.row.Dir,
			PrevGeneration: d.row.Generation, Rebuild: full,
		})
		return n > 0, err
	})
	if err == nil && outcome == indexbuild.OutcomePublished && d.row.DirtyUs > 0 && x.Observe != nil {
		x.Observe.Delay(repo.ref.Class, time.Since(time.UnixMicro(d.row.DirtyUs)).Seconds())
	}
	return outcome, err
}

func (x *Indexer) publisher() items.Publisher {
	if x.Publisher == nil {
		return nil
	}
	return x.Publisher()
}

// modifiedAt is the time a published pair carries (R-APK-009): the database's time to the second, and at least a second after the
// previous pair's, so that a path's modified_at never goes backwards and apk's If-Modified-Since sees every new pair.
func modifiedAt(now time.Time, previousUs int64) time.Time {
	at := now.Truncate(time.Second)
	if previousUs > 0 {
		if floor := time.UnixMicro(previousUs).Truncate(time.Second).Add(time.Second); at.Before(floor) {
			at = floor
		}
	}
	return at.UTC()
}
