package oci

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of oci.manifest.restored entries after a backup restore (storage.md R-STOR-023, R-OCI-033, Q-OCI-339). The trash journals a
// manifest's deletion and the restore from the trash journals its reversal, so a backup from before both replays the deletion's entry,
// which withholds the manifest, and then this one, which lifts the mark again: the manifest a person brought back stays served. The entry
// is a claim checked as the reinstate command checks it: it lifts only a mark of a manifest whose row and item the restored repository
// stores with exactly the digest, so it brings back the same bytes and never admits other ones.

func init() {
	journal.Register(journal.Handler{Domain: "oci", Events: []string{audit.EventOCIManifestRestored}, Apply: replayManifestRestored})
}

// replayManifestRestored applies one oci.manifest.restored entry.
func replayManifestRestored(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, digest, why := decodeDeleted(o.Entry)
	if why != "" {
		res.Outcome = journal.Skipped
		res.Detail, _ = json.Marshal(map[string]string{"reason": why}) //nolint:errcheck // a map of strings marshals
		return res, nil
	}
	res.Subject = e.Name + "@" + e.Digest
	qs, err := txQueries(tx)
	if err != nil {
		return res, err
	}
	repos, err := qs.OCIReplayRepository(ctx, e.Repository)
	if err != nil || len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	res.Subject = repos[0].Ref + " " + res.Subject
	if _, err := qs.OCITombstoneRead(ctx, q.OCITombstoneReadParams{RepoID: e.Repository, Name: e.Name, Digest: digest[:]}); isNoRows(err) {
		res.Outcome = journal.AlreadyInEffect // nothing withholds it
		return res, nil
	} else if err != nil {
		return res, err
	}
	if _, err := qs.OCIGetManifest(ctx, q.OCIGetManifestParams{RepoID: e.Repository, Name: e.Name, Digest: digest[:]}); isNoRows(err) {
		res.Outcome = journal.SubjectUnknown
		return res, nil
	} else if err != nil {
		return res, err
	}
	stored, err := qs.OCIManifestItemStored(ctx, q.OCIManifestItemStoredParams{
		RepoID: e.Repository, Path: e.Name + "/" + dirManifests + "/" + e.Digest, Digest: digest[:],
	})
	if err != nil || !stored {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	pkgs, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: e.Repository, Name: e.Name})
	if err != nil || len(pkgs) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	n, err := qs.OCIDeleteTombstone(ctx, q.OCIDeleteTombstoneParams{RepoID: e.Repository, Name: e.Name, Digest: digest[:]})
	if err != nil {
		return res, err
	}
	if n == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	if _, err := qs.BumpPackageRevision(ctx, pkgs[0].ID); err != nil {
		return res, err
	}
	if err := notifyWithheld(env, tx, e.Repository, e.Name); err != nil {
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{"lifted": "true", "repository": repos[0].Ref, "name": e.Name, "digest": e.Digest})
	return res, err
}
