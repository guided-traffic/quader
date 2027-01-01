package deb

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
)

// systemHousekeeping is the actor of the removals the housekeeping makes: a removal that no request asked for.
var systemHousekeeping = audit.Actor{Kind: "system", Name: "removal"}

// Remover removes files in the transaction of the caller; *items.Store implements it.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// removalBatch is the number of by-hash files one transaction removes.
const removalBatch = 200

// RunIndex is the handler of the job deb-index for a remote repository (R-DEB-021, R-DEB-020, Q-DEB-33, Q-DEB-42), under its key
// index:<repository id>: it takes the mark from verified releases past their Valid-Until where the run was asked to (indexjob.Args.Dates,
// Q-DEB-91000), verifies again, from the stored bytes, the releases a change of the keys left unverified, and removes what no release
// names any more. It deletes nothing the mirror keeps: package files are never touched, only the by-hash files of
// index generations that neither the stored release nor a release stored within deb.by_hash_keep names, and the rows that remember
// those releases.
func (j *RemoteJobs) RunIndex(ctx context.Context, run *jobs.Run) error {
	id, args, err := indexjob.Target(run)
	if err != nil {
		return err
	}
	info, ok, err := j.repo(ctx, id)
	if err != nil || !ok {
		return err
	}
	if info.Class != "remote" || info.Format != "deb" {
		return nil
	}
	if info.Keys.Set() {
		up, err := j.Background.Upstream(ctx, id, run.ID)
		if err != nil {
			return err
		}
		if args.Dates && !info.AcceptExpiredReleases {
			if err := j.withdrawExpired(ctx, up, j.Store, id); err != nil {
				return err
			}
		}
		// The engine reads nothing for a disabled repository: its releases stay unverified until the repository is enabled, which enqueues
		// this job again (debRepositoryHook).
		if err := j.reverify(ctx, up, info, id); err != nil && !isDisabled(err) {
			return err
		}
	}
	return j.housekeep(ctx, info, id)
}

// verifiedReleases are the releases a remote holds as verified; *Store implements it.
type verifiedReleases interface {
	Verified(ctx context.Context, repoID int64) ([]rows.Release, error)
	Unverify(ctx context.Context, repoID int64, dir, document string, sum [32]byte) error
}

// withdrawExpired takes the mark from the verified releases whose Valid-Until has passed, an InRelease and the Release of a pair alike
// (R-DEB-019, Q-DEB-91000); one within its date keeps it all the time. The stored bytes are read from the cache; a release whose bytes it
// cannot read loses its mark as well, and the next verification or fetch judges it. Those are the answers about the release itself: the repository is disabled,
// so that the engine refuses every read; the cache holds the document no more, or other bytes than the recorded ones; the text does not
// read. Every other error, of the store or of the database, says nothing about the release: it fails the run, whose next attempt reads
// again, so that an outage takes no mark.
//
// The mark is taken from the recorded bytes, so a release that a fetch replaced meanwhile keeps the mark of its new record. The
// re-verification that follows meets what was withdrawn and logs why it is refused.
func (j *RemoteJobs) withdrawExpired(ctx context.Context, up discover.Upstream, st verifiedReleases, repoID int64) error {
	have, err := st.Verified(ctx, repoID)
	if err != nil {
		return err
	}
	now := j.now()
	for _, r := range have {
		body, found, err := storedDocument(ctx, up, join(r.Dir, r.Document))
		if err != nil && !isDisabled(err) {
			return err
		}
		if err == nil && found && sha256.Sum256(body) == r.SHA256 && withinDate(r.Document, body, now) {
			continue
		}
		if err := st.Unverify(ctx, repoID, r.Dir, r.Document, r.SHA256); err != nil {
			return err
		}
	}
	return nil
}

// isDisabled reports the engine's refusal to read for a repository that is disabled.
func isDisabled(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeRepositoryDisabled
}

// withinDate reports whether a stored release document, whose signature was verified before, reads as a release whose Valid-Until has not
// passed; one without a Valid-Until is within it.
func withinDate(doc string, body []byte, now time.Time) bool {
	rel, err := storedRelease(doc, body, now)
	return err == nil && rel.CheckValidUntil("", now, false) == nil
}

// pastDate reports whether it reads as a release whose Valid-Until has passed.
func pastDate(doc string, body []byte, now time.Time) bool {
	rel, err := storedRelease(doc, body, now)
	return err == nil && rel.CheckValidUntil("", now, false) != nil
}

// storedRelease parses a stored release document without asking who signed it.
func storedRelease(doc string, body []byte, now time.Time) (*release.Release, error) {
	if doc == rows.DocInRelease {
		rel, _, err := release.Signed(body, nil, now)
		return rel, err
	}
	return release.Parse(body)
}

// reverify verifies the releases that no key verifies now against the keys the remote has now (R-DEB-020, Q-DEB-42). The stored
// bytes are read through the engine: while they are fresh no request is sent. A release no key verifies stays unverified; its next
// revalidation is sent without validators and the fill verifies the upstream's body.
func (j *RemoteJobs) reverify(ctx context.Context, up discover.Upstream, info repoInfo, repoID int64) error {
	certs, err := info.certs()
	if err != nil {
		j.log().Warn("the upstream keys of a remote do not read", "repository", info.Project+"/"+info.Key, "error", err)
		return nil
	}
	todo, err := j.Store.Unverified(ctx, repoID)
	if err != nil {
		return err
	}
	for _, d := range todo {
		dir, doc := d[0], d[1]
		body, found, err := storedDocument(ctx, up, join(dir, doc))
		if err != nil {
			j.signatureFailed(ctx, info, dir, release.SignatureReason(err))
			return err
		}
		if !found {
			continue
		}
		if doc == rows.DocRelease {
			if _, err := j.verifyPair(ctx, up, info, dir, body); err != nil {
				return err
			}
			continue
		}
		rec, reason := j.judgeInRelease(ctx, info, dir, body, certs)
		if reason != "" {
			continue // counted or logged where it was judged; the release stays unverified
		}
		if _, err := j.Store.RecordVerified(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

// housekeep deletes the rows of index generations no parse finished or dropped (a cut parse whose file the release lists no more, or that none continued for a day, Q-DEB-180), forgets
// the files of releases replaced longer ago than deb.by_hash_keep and removes the by-hash files no remembered release names (R-DEB-021).
// A by-hash file younger than the keep period is left whatever the rows say: it may belong to a release that a replica is about to
// record.
func (j *RemoteJobs) housekeep(ctx context.Context, info repoInfo, repoID int64) error {
	if err := j.Store.dropRetired(ctx, repoID, "", "", parseStalled, j.batchRows()); err != nil {
		return err
	}
	before := j.now().Add(-j.ByHashKeep)
	if err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		_, err = qs.DebRemotePruneFiles(ctx, q.DebRemotePruneFilesParams{RepoID: repoID, Before: stamp(before)})
		return err
	}); err != nil {
		return err
	}
	var rm Remover
	if j.Items != nil {
		rm = j.Items()
	}
	if rm == nil {
		return nil
	}
	ref := items.RepoRef{ID: repoID, Name: qname.Repo{Project: info.Project, Key: info.Key}, Class: "remote", Format: "deb"}
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var paths []string
		if err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			paths, err = qs.DebRemoteOrphanByHash(ctx, q.DebRemoteOrphanByHashParams{
				RepoID: repoID, After: after, Before: stamp(before), Batch: removalBatch,
			})
			return err
		}); err != nil {
			return err
		}
		if len(paths) == 0 {
			return nil
		}
		if err := j.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
			return rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: ref, Paths: paths, Actor: systemHousekeeping})
		}); err != nil {
			return err
		}
		after = paths[len(paths)-1]
	}
}

// StoredReader is the optional capability of the upstream of a background run to read a metadata document as the cache holds it, with no
// request to the upstream (formathost's background upstream).
type StoredReader interface {
	StoredDocument(ctx context.Context, path, variant string) (doc []byte, found bool, err error)
}

// storedDocument reads a document from the cache when the upstream can, and through the engine otherwise.
func storedDocument(ctx context.Context, up discover.Upstream, path string) ([]byte, bool, error) {
	if r, ok := up.(StoredReader); ok {
		return r.StoredDocument(ctx, path, "")
	}
	return up.Document(ctx, path, "")
}
