package npm

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of npm.version.restored entries after a backup restore (storage.md R-STOR-023, Q-STOR-777, R-NPM-047). The trash journals
// a version's deletion as npm.unpublish and the restore from the trash journals its reversal, so a backup from before both replays the
// deletion's entry, which withholds the version by a journal tombstone, and then this one, which lifts it: the version a person brought
// back stays served. The entry is a claim checked as `quader admin npm reinstate` checks it: it lifts only a journal tombstone whose
// integrity is the entry's, of a version the repository stores with exactly that integrity, so it brings back the same bytes and never
// admits other ones; the tombstone of a client's unpublish or a move stays (R-NPM-008).

func init() {
	journal.Register(journal.Handler{Domain: "npm", Events: []string{audit.EventNPMVersionRestored}, Apply: replayRestored})
}

// replayRestored applies one npm.version.restored entry.
func replayRestored(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, why := decodeUnpublish(o.Entry)
	if why != "" {
		return skipped(res, why), nil
	}
	res.Subject = e.Package + "@" + e.Version
	qs, err := queries(tx)
	if err != nil {
		return res, err
	}
	repos, err := qs.BackupNPMReplayRepository(ctx, e.RepositoryID)
	if err != nil || len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	res.Subject = repos[0].Ref + " " + res.Subject
	pkgs, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: e.RepositoryID, Name: e.Package})
	if err != nil || len(pkgs) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	pkg := pkgs[0]
	tomb, err := qs.BackupNPMTombstone(ctx, q.BackupNPMTombstoneParams{RepoID: e.RepositoryID, Name: e.Package, Version: e.Version})
	if err != nil {
		return res, err
	}
	if len(tomb) == 0 {
		res.Outcome = journal.AlreadyInEffect // nothing withholds it
		return res, nil
	}
	stored, err := qs.BackupNPMStoredVersion(ctx, q.BackupNPMStoredVersionParams{PackageID: pkg.ID, Version: e.Version})
	if err != nil {
		return res, err
	}
	if tomb[0].Source != "journal" || len(stored) == 0 || stored[0].Integrity != e.Integrity {
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	n, err := qs.BackupNPMDeleteJournalTombstone(ctx, q.BackupNPMDeleteJournalTombstoneParams{
		RepoID: e.RepositoryID, Name: e.Package, Version: e.Version, Integrity: e.Integrity,
	})
	if err != nil {
		return res, err
	}
	if n == 0 { // another integrity, or a concurrent writer lifted it
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	rev, err := qs.BumpPackageRevision(ctx, pkg.ID)
	if err != nil {
		return res, err
	}
	tags, err := tagsWithLatest(ctx, qs, pkg.ID)
	if err != nil {
		return res, err
	}
	if err := setTags(ctx, qs, pkg.ID, tags, rev.At.Time); err != nil {
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{
		"lifted": "true", "repository": repos[0].Ref, "package": e.Package, "version": e.Version, "integrity": e.Integrity,
	})
	return res, err
}

// tagsWithLatest reads a package's dist-tags and gives a package that has no latest tag one, its highest live version (R-NPM-016): a
// version that comes back after a withdrawal gets no tag that pointed at it back, only a latest where none is.
func tagsWithLatest(ctx context.Context, qs *q.Queries, packageID int64) (map[string]string, error) {
	raw, err := qs.NPMReadTags(ctx, packageID)
	if err != nil {
		return nil, err
	}
	tags := map[string]string{}
	if len(raw) > 0 {
		if tags, err = parseTags(raw[0]); err != nil {
			return nil, err
		}
	}
	if tags["latest"] != "" {
		return tags, nil
	}
	live, err := qs.NPMLiveVersions(ctx, packageID)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(live))
	for i, v := range live {
		names[i] = v.Version
	}
	if best, ok := semver.Highest(names); ok {
		tags["latest"] = best
	}
	return tags, nil
}
