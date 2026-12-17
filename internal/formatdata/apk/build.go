package apk

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/guided-traffic/quader/internal/repokeys"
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
}

// buildRepo is the repository of a build.
type buildRepo struct {
	ref items.RepoRef
	// name is "<project>/<key>", the start of every index's description (R-APK-007).
	name string
}

// dirInput is one directory of a build's snapshot with its live packages.
type dirInput struct {
	row  q.ApkDueDirsRow
	pkgs []rows.Package
}

// snapshot is what a build reads in one REPEATABLE READ transaction (R-APK-009): the directories due, their live rows and the database's
// time.
type snapshot struct {
	dirs []dirInput
	now  time.Time
}

func (x *Indexer) log() *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return slog.New(slog.DiscardHandler)
}

// Build runs one build: the directories with changes (every directory when full) are rendered from their rows, signed with every
// signing key and published, each in one transaction of its own. A directory that holds no live package loses its two indexes and its
// row (R-APK-006). A directory whose build fails keeps its published pair and gets the state failed with the reason; the first failure is
// returned so that the job is retried. A repository without a primary key publishes nothing and fails its directories with
// no_signing_key, which a key change fixes by enqueueing a build again.
func (x *Indexer) Build(ctx context.Context, repoID int64, args indexjob.Args) error {
	args = args.Normalized()
	repo, ok, err := x.repo(ctx, repoID)
	if err != nil || !ok {
		return err
	}
	in, err := x.snapshot(ctx, repoID, args.Full)
	if err != nil || len(in.dirs) == 0 {
		if err == nil {
			indexjob.Built(x.Observe, repo.ref.Class, indexbuild.OutcomeUnchanged, time.Now())
		}
		return err
	}
	signers, fingerprints, err := x.signers(ctx, repoID)
	if err != nil {
		return err
	}
	if len(signers) == 0 {
		for _, d := range in.dirs {
			if err := x.Store.failDir(ctx, repoID, d.row.Dir, d.row.ChangeSeq, indexjob.ReasonNoSigningKey); err != nil {
				return err
			}
		}
		x.log().Warn("the indexes of a repository were not built: it has no primary signing key", "repository", repo.name)
		return nil
	}
	var first error
	for _, d := range in.dirs {
		started := time.Now()
		outcome, err := x.buildDir(ctx, repo, d, in.now, signers, fingerprints, args.Full)
		indexjob.Built(x.Observe, repo.ref.Class, outcome, started)
		if err == nil {
			continue
		}
		x.log().Error("the build of a directory failed", "repository", repo.name, "dir", d.row.Dir, "error", err)
		if ferr := x.Store.failDir(ctx, repoID, d.row.Dir, d.row.ChangeSeq, indexjob.Reason(err)); ferr != nil {
			err = errors.Join(err, ferr)
		}
		if first == nil {
			first = err
		}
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

// snapshot reads the directories a build is for and their live rows in one REPEATABLE READ snapshot and holds no transaction afterwards.
func (x *Indexer) snapshot(ctx context.Context, repoID int64, full bool) (snapshot, error) {
	var out snapshot
	err := x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = snapshot{}
		if err := indexjob.Snapshot(ctx, tx); err != nil {
			return err
		}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		due, err := qs.ApkDueDirs(ctx, q.ApkDueDirsParams{RepoID: repoID, Every: full})
		if err != nil || len(due) == 0 {
			return err
		}
		names := make([]string, len(due))
		for i, d := range due {
			names[i] = d.Dir
		}
		pkgs, err := qs.ApkDirPackages(ctx, q.ApkDirPackagesParams{RepoID: repoID, Dirs: names})
		if err != nil {
			return err
		}
		byDir := map[string][]rows.Package{}
		for _, p := range pkgs {
			byDir[p.Dir] = append(byDir[p.Dir], packageOf(p))
		}
		for _, d := range due {
			out.dirs = append(out.dirs, dirInput{row: d, pkgs: byDir[d.Dir]})
		}
		now, err := qs.ApkDatabaseNow(ctx)
		out.now = time.UnixMicro(now).UTC()
		return err
	})
	return out, err
}

func packageOf(r q.ApkDirPackagesRow) rows.Package {
	return rows.Package{
		Dir: r.Dir, Name: r.Name, Version: r.Version, PackageArch: r.PackageArch, Format: r.Format, Identity: r.Identity, Size: r.Size,
		InstalledSize: r.InstalledSize, Description: r.Description, URL: r.Url, License: r.License, Origin: r.Origin, Maintainer: r.Maintainer,
		Commit: r.Commit, BuildTime: r.BuildTime, ProviderPriority: r.ProviderPriority, Depends: r.Depends, Provides: r.Provides,
		InstallIf: r.InstallIf, Replaces: r.Replaces, State: rows.StateLive,
	}
}

// signers opens the keys that sign, the primary first (R-APK-012), with their fingerprints. The secrets are cleared once parsed.
func (x *Indexer) signers(ctx context.Context, repoID int64) ([]dirindex.Signer, []string, error) {
	if x.Store.o.Keys == nil {
		return nil, nil, errors.New("apk: the index build reads the signing keys from a custody it was not given")
	}
	keys, err := x.Store.o.Keys.Signers(ctx, repoID)
	if err != nil {
		return nil, nil, err
	}
	out := make([]dirindex.Signer, 0, len(keys))
	fps := make([]string, 0, len(keys))
	for _, k := range keys {
		priv, perr := repokeys.ParseRSASecret(k.Secret)
		clear(k.Secret)
		name, nerr := keyNameOf(k)
		if err := errors.Join(perr, nerr); err != nil {
			return nil, nil, fmt.Errorf("apk: a signing key cannot be read back: %w", err)
		}
		out = append(out, dirindex.Signer{KeyName: name, Key: priv})
		fps = append(fps, k.Fingerprint)
	}
	return out, fps, nil
}

// indexPaths are the paths of a directory's two indexes.
func indexPaths(dir string) (v2, v3 string) {
	return dir + "/" + dirindex.FileV2, dir + "/" + dirindex.FileV3
}

// buildDir renders, signs and publishes one directory, or drops it when it holds no live package. Nothing is held while it renders and
// signs; the publication writes the blobs before its one transaction.
func (x *Indexer) buildDir(ctx context.Context, repo buildRepo, d dirInput, now time.Time, signers []dirindex.Signer, fps []string, full bool) (string, error) {
	pub := x.publisher()
	v2, v3 := indexPaths(d.row.Dir)
	if len(d.pkgs) == 0 {
		return indexjob.Publish(ctx, pub, repo.ref, nil, []repository.Cleaned{{Path: v2}, {Path: v3}}, func(ctx context.Context, tx meta.Tx) (bool, error) {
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
	at := modifiedAt(now, d.row.PublishedUs)
	files := []items.GeneratedFile{
		indexjob.Generated(v2, ix.V2, dirindex.MediaV2, at),
		indexjob.Generated(v3, ix.V3, dirindex.MediaV3, at),
	}
	outcome, err := indexjob.Publish(ctx, pub, repo.ref, files, nil, func(ctx context.Context, tx meta.Tx) (bool, error) {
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
