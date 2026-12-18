package maven

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
)

// A deploy of a snapshot's base-version name, `<a>-<base>-SNAPSHOT[-<c>].<ext>`, as sbt 1 publishes it, is stamped by Quader
// (formats/maven.md R-MVN-028, Q-MVN-54): the file is stored as a file of a build Quader numbers and times.
//
//	PUT …-SNAPSHOT.jar ─▶ openBuild: the version's newest build, when the caller opened it by a base-version deploy and
//	                     │           its path of the file's kind holds no row; else a new build, one above it, now
//	                     ─▶ commit at <a>-<base>-<yyyyMMdd.HHmmss>-<n>.jar ─▶ OnCommit: openBuild again under the package's lock;
//	                                                                         another answer refuses with errRestamp, chosen again
//	PUT …-SNAPSHOT.jar.sha1 ─▶ the caller's newest stamped build's file of the kind ─▶ its checksum declared (Q-MVN-56), else 409

// maxStampRounds bounds how often a base-version deploy chooses its build again after concurrent deploys changed the choice.
const maxStampRounds = 5

// maxBuildNumber is the highest build number the layout reads: nine digits (R-MVN-003).
const maxBuildNumber = 999_999_999

// errRestamp is under the refusal of the commit of a base-version file whose build a concurrent deploy changed or whose stamped path it
// took: the deploy chooses the build again (R-MVN-028). A client meets it only after maxStampRounds.
var errRestamp = errors.New("maven: the build of a base-version file is chosen again")

// restamp is the refusal of a commit at the stamped path p that errRestamp is under.
func restamp(p string) error {
	return errs.E(errs.Conflict, errs.CodeConflict, "Concurrent deploys changed the build "+p+" belongs to; deploy it again.",
		errs.WithCause(errRestamp))
}

// deployStamped takes a PUT of a base-version name (R-MVN-028): deploy on the name's path, then for a checksum file its declaration on
// the stamped file (declareStamped), for a file its build and the commit at the build's path, chosen again when a concurrent deploy
// changed the choice. It answers the status and the stamped path of what it stored or declared.
func (f *Format) deployStamped(ctx context.Context, rq *formats.Request, lp layout.Path, declared formats.Digests) (int, layout.Path, error) {
	if lp.Checksum != "" {
		name := formats.Target{Package: lp.File.Package(), Version: lp.File.Version, Path: lp.String(), Actions: []formats.Action{formats.ActionDeploy}}
		if err := rq.Host.Authorize(ctx, rq, name); err != nil {
			return 0, lp, err
		}
		return declareStamped(ctx, rq, lp)
	}
	in, err := f.admit(ctx, rq, lp, declared)
	if err != nil {
		return 0, lp, err
	}
	repo, file := rq.RepoRef(), lp.File
	for range maxStampRounds {
		b, err := openBuild(ctx, nil, in.st, repo.ID, lp, rq.Subject.ID, time.Now())
		if err != nil {
			return 0, lp, err
		}
		at := stampedAt(lp, b)
		target := formats.Target{Package: file.Package(), Version: file.Version, Path: at.String(), Actions: []formats.Action{formats.ActionDeploy}}
		if err := rq.Host.Authorize(ctx, rq, target); err != nil {
			return 0, at, err
		}
		created, err := f.commit(ctx, rq, in, &upload{file: at, repoKey: rq.Repo.Name.String(), stamped: true, principal: rq.Subject.ID})
		switch {
		case errors.Is(err, errRestamp):
			continue
		case err != nil:
			return 0, at, err
		case created:
			return http.StatusCreated, at, nil
		}
		return http.StatusOK, at, nil
	}
	return 0, lp, errs.E(errs.Unavailable, errs.CodeUnavailable,
		"Concurrent deploys of "+file.Package()+" "+file.Version+" kept changing the build of "+lp.String()+"; try again.",
		errs.WithRetryAfter(time.Second))
}

// openBuild chooses the build a base-version file of lp's kind belongs to when principal deploys it (R-MVN-028, Q-MVN-55), reading in tx
// when it is not nil: the snapshot version's newest build when a base-version deploy of principal opened it and its path of the file's
// kind holds no row, neither a live file nor the tombstone of a removed one; else a new build, its number one above the newest's and its
// time now in UTC to the second. A build a client stamped, a copied one and another principal's are never chosen.
func openBuild(ctx context.Context, tx formats.Tx, st Store, repoID int64, lp layout.Path, principal string, now time.Time) (layout.Build, error) {
	c := lp.File.Coordinates
	nb, found, err := st.NewestBuild(ctx, tx, repoID, c.GroupID, c.ArtifactID, c.Version)
	if err != nil {
		return layout.Build{}, err
	}
	if !found {
		return layout.Build{Time: now.UTC().Truncate(time.Second), Number: 1}, nil
	}
	if nb.Stamped && nb.Uploader == principal {
		b := layout.Build{Time: nb.Time, Number: nb.Number}
		_, taken, err := st.File(ctx, tx, repoID, stampedAt(lp, b).String())
		if err != nil || !taken {
			return b, err
		}
	}
	if nb.Number >= maxBuildNumber {
		return layout.Build{}, errs.E(errs.Conflict, errs.CodeConflict,
			c.Package()+" "+c.Version+" holds build "+layout.Build{Time: nb.Time, Number: nb.Number}.String()+", the highest number a build takes.")
	}
	return layout.Build{Time: now.UTC().Truncate(time.Second), Number: nb.Number + 1}, nil
}

// checkStamp chooses the build of a base-version file again in OnCommit's transaction, under the package's lock that the sweep takes too
// (R-MVN-028, R-MVN-009): a deploy that committed meanwhile may have opened a build or filled the file's kind, and a choice that differs
// from the one up was committed with refuses the commit with errRestamp, so the deploy places the file by the rule once more. A new build
// keeps the time the deploy gave it; only its number is the rule's.
func checkStamp(ctx context.Context, tx formats.Tx, st Store, repoID int64, up *upload) error {
	chosen := up.file.File.Build
	b, err := openBuild(ctx, tx, st, repoID, up.file, up.principal, chosen.Time)
	if err != nil {
		return err
	}
	if b.Number != chosen.Number || !b.Time.Equal(chosen.Time) {
		return restamp(up.file.String())
	}
	return nil
}

// declareStamped takes a base-version checksum file (R-MVN-028, Q-MVN-56): the checksum of the file of its kind in the newest build the
// caller opened by a base-version deploy, declared as R-STOR-010 declares one (201, or 409 checksum_mismatch). Without such a live file it
// is 409 snapshot_checksum_without_file: no client sends the checksum before its file.
func declareStamped(ctx context.Context, rq *formats.Request, lp layout.Path) (int, layout.Path, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return 0, lp, err
	}
	c, repoID := lp.File.Coordinates, rq.RepoRef().ID
	b, found, err := st.NewestStampedBuild(ctx, nil, repoID, c.GroupID, c.ArtifactID, c.Version, rq.Subject.ID)
	if err != nil {
		return 0, lp, err
	}
	at := stampedAt(lp, layout.Build{Time: b.Time, Number: b.Number})
	file := at
	file.Checksum = ""
	if found {
		row, held, err := st.File(ctx, nil, repoID, file.String())
		switch {
		case err != nil:
			return 0, lp, err
		case held && !row.Removed:
			status, err := declareChecksum(ctx, rq, at.String())
			return status, at, err
		}
	}
	return 0, lp, errs.E(errs.Conflict, errs.CodeSnapshotChecksumWithoutFile,
		lp.String()+" belongs to no file of "+c.Package()+" "+c.Version+" that your newest deploy by its -SNAPSHOT name stored; send the file first.")
}

// stampedAt is the path of lp's file in build b, `<a>-<base>-<yyyyMMdd.HHmmss>-<n>[-<c>].<ext>`, with lp's `.asc` and checksum extension.
func stampedAt(lp layout.Path, b layout.Build) layout.Path {
	out := lp
	out.Kind, out.File.Build = layout.KindFile, b
	return out
}
