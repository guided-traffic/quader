package ansible

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of ansible.version.deleted and ansible.tombstone.cleared entries after a restore (R-ANS-029, R-HA-054). The restore
// returned the repository to its snapshot, so a version that was deleted afterwards, possibly because its archive was malicious, is
// stored again. The replay only restricts: a deleted number is WITHHELD again by its tombstone and the restored row is dropped, so the
// documents do not list it and the serve check refuses the archive. Nothing is deleted from the store (R-HA-054): a forged or mistaken
// entry costs the availability of one version until an administrator clears the tombstone, never data or access.
//
// An entry is a claim to be checked against the restored database, not a fact: it acts only on a local Ansible Galaxy repository the
// entry names and on a collection name, a version and a digest of the valid forms.

func init() {
	journal.Register(journal.Handler{Domain: "ansible", Events: []string{audit.EventAnsibleVersionDeleted}, Apply: replayVersionDeleted})
	journal.Register(journal.Handler{Domain: "ansible", Events: []string{audit.EventAnsibleTombstoneCleared}, Apply: replayTombstoneCleared})
}

type entry struct {
	Repository int64  `json:"repository"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	Stored     string `json:"stored"`
	SHA256     string `json:"sha256"`
	// Restored is the digest of the archive a restore from the trash can brought back, in its clearing's entry; an administrator's
	// clearing has none (Q-ANS-170).
	Restored string `json:"restored"`
	ActorID  string `json:"actorId"`
}

var (
	sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uuidText   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func decode(raw json.RawMessage, needDigest bool) (entry, string) {
	var e entry
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, "the entry is not an Ansible Galaxy entry"
	}
	if _, _, ok := collection.SplitName(e.Name); !ok || e.Repository <= 0 || !version.Valid(e.Version) {
		return e, "the entry is incomplete: no repository, collection or version"
	}
	if needDigest && !sha256Text.MatchString(e.SHA256) {
		return e, "the entry is incomplete: no digest"
	}
	return e, ""
}

func skipped(res journal.Result, why string) journal.Result {
	res.Outcome = journal.Skipped
	res.Detail, _ = json.Marshal(map[string]string{"reason": why}) //nolint:errcheck // a map of strings marshals
	return res
}

// replayVersionDeleted applies one ansible.version.deleted entry.
func replayVersionDeleted(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, why := decode(o.Entry, true)
	if why != "" {
		return skipped(res, why), nil
	}
	res.Subject = e.Name + " " + e.Version
	qs, err := txQueries(tx)
	if err != nil {
		return res, err
	}
	repos, err := qs.AnsibleReplayRepository(ctx, e.Repository)
	if err != nil {
		return res, err
	}
	if len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	ref := repos[0].Ref
	res.Subject = ref + " " + e.Name + " " + e.Version
	sum, _ := hex.DecodeString(e.SHA256) // sha256Text admits only 64 hexadecimal digits
	by := noActor
	if uuidText.MatchString(e.ActorID) {
		by = e.ActorID
	}
	// The restored row of the number is withheld: dropped, so no document lists it.
	stored := e.Stored
	if stored == "" {
		stored = e.Version
	}
	rowsGone, err := qs.AnsibleDeleteVersion(ctx, q.AnsibleDeleteVersionParams{RepoID: e.Repository, Name: e.Name, Version: stored})
	if err != nil {
		return res, err
	}
	n, err := qs.AnsibleInsertTombstone(ctx, q.AnsibleInsertTombstoneParams{RepoID: e.Repository, Name: e.Name, Version: e.Version, Sha256: sum, DeletedBy: by})
	if err != nil {
		return res, err
	}
	if n == 0 && len(rowsGone) == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	if len(rowsGone) > 0 {
		if _, err := qs.AnsibleBumpPackage(ctx, q.AnsibleBumpPackageParams{RepoID: e.Repository, Name: e.Name}); err != nil {
			return res, err
		}
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{"withheld": "true", "repository": ref, "name": e.Name, "version": e.Version, "sha256": e.SHA256})
	return res, err
}

// replayTombstoneCleared applies one ansible.tombstone.cleared entry (Q-ANS-170). The replay of the deletion withheld the number, so the
// clearing lifts what it lifted at the source and nothing more:
//   - a restore's clearing names the archive it brought back (restored): the tombstone of those bytes goes and the narrowed reindex is
//     queued in the entry's transaction (jobs.DeclaredQueue, Q-ARCH-1515), whose run writes the version's row and documentation, so the
//     version is listed and served as at the source. Where the restored database holds those bytes only in the trash can, the tombstone
//     stays: the version waits there, and its restore from the trash can clears the tombstone as at the source.
//   - an administrator's clearing freed the number while the deleted archive lay in the trash can: the tombstone goes, unless the
//     restored database holds the deleted bytes live again, which the clearing never served; that archive stays withheld (Q-ANS-171). A
//     live archive of other bytes, published after the clearing, is listed again by the narrowed reindex.
func replayTombstoneCleared(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	e, why := decode(o.Entry, false)
	if why == "" && e.Restored != "" && !sha256Text.MatchString(e.Restored) {
		why = "the entry is incomplete: no digest of the restored archive"
	}
	if why != "" {
		return skipped(res, why), nil
	}
	res.Subject = e.Name + " " + e.Version
	qs, err := txQueries(tx)
	if err != nil {
		return res, err
	}
	repos, err := qs.AnsibleReplayRepository(ctx, e.Repository)
	if err != nil {
		return res, err
	}
	if len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	ref := repos[0].Ref
	res.Subject = ref + " " + e.Name + " " + e.Version
	tomb, err := qs.AnsibleGetTombstone(ctx, q.AnsibleGetTombstoneParams{RepoID: e.Repository, Name: e.Name, Version: e.Version})
	if err != nil {
		return res, err
	}
	if len(tomb) == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	live, err := liveArchivesOf(ctx, qs, e.Repository, e.Name, e.Version)
	if err != nil {
		return res, err
	}
	act := clearingOf(e.restoredSum(), tomb[0].Sha256, live)
	detail := map[string]string{"repository": ref, "name": e.Name, "version": e.Version}
	switch act {
	case clearForeign:
		res.Outcome = journal.SubjectUnknown
		detail["reason"] = "the tombstone holds other bytes than the restore brought back"
	case clearKeepTrashed:
		res.Outcome = journal.Skipped
		detail["reason"] = "the restored archive is in the trash can: the number stays withheld until the archive is restored from it"
	case clearKeepDeleted:
		res.Outcome = journal.Skipped
		detail["reason"] = "the deleted archive is stored again: it stays withheld until an administrator clears the tombstone"
	case clearFree, clearLift:
		if _, err := qs.AnsibleDeleteTombstone(ctx, q.AnsibleDeleteTombstoneParams{RepoID: e.Repository, Name: e.Name, Version: e.Version}); err != nil {
			return res, err
		}
		res.Outcome = journal.Applied
		detail["cleared"] = "true"
		if act == clearLift {
			// The narrowed reindex writes the row and the documentation of the archive without a row and reads no other (Q-ANS-159). The
			// replay's process has no registry: the declared kind is written in the entry's transaction, and a replica's worker runs it.
			if _, err := (jobs.DeclaredQueue{}).Enqueue(ctx, tx, missingSpec(e.Repository, "", 0)); err != nil {
				return res, err
			}
			detail["reindex"] = "queued"
		}
	}
	res.Detail, err = json.Marshal(detail)
	return res, err
}

// liveArchivesOf reads the digests of the live archives of a number, at its path or at a path with build metadata.
func liveArchivesOf(ctx context.Context, qs *q.Queries, repoID int64, name, number string) ([][]byte, error) {
	ns, coll, _ := collection.SplitName(name)
	path := archivePath(ns, coll, number)
	return qs.AnsibleLiveArchivesOfNumber(ctx, q.AnsibleLiveArchivesOfNumberParams{
		RepoID: repoID, Path: path, BuildPrefix: strings.TrimSuffix(path, collection.ArchiveSuffix) + "+",
	})
}

// restoredSum is the digest of the archive a restore's clearing brought back, nil for an administrator's clearing.
func (e entry) restoredSum() []byte {
	if e.Restored == "" {
		return nil
	}
	sum, _ := hex.DecodeString(e.Restored) // the handler admits only 64 hexadecimal digits
	return sum
}

// clearing is what the replay of a clearing does with the tombstone the restored database holds (Q-ANS-170, Q-ANS-171).
type clearing int

const (
	// clearFree deletes the tombstone: no archive of the number is stored live, so the number is free as at the source.
	clearFree clearing = iota
	// clearLift deletes the tombstone and queues the narrowed reindex: the live archive comes back into the documents.
	clearLift
	// clearKeepTrashed keeps the tombstone of a restore's clearing whose archive the restored database holds only in the trash can.
	clearKeepTrashed
	// clearKeepDeleted keeps the tombstone of an administrator's clearing while the deleted bytes are stored live again.
	clearKeepDeleted
	// clearForeign leaves a tombstone of other bytes than the restore's clearing names.
	clearForeign
)

// clearingOf decides the replay of a clearing from the digest of the archive a restore brought back (nil for an administrator's
// clearing), the digest the tombstone holds, and the digests of the live archives of the number.
func clearingOf(restored, tomb []byte, live [][]byte) clearing {
	holds := func(sum []byte) bool {
		return slices.ContainsFunc(live, func(l []byte) bool { return bytes.Equal(l, sum) })
	}
	switch {
	case restored != nil && !bytes.Equal(restored, tomb):
		return clearForeign
	case restored != nil && holds(restored):
		return clearLift
	case restored != nil:
		return clearKeepTrashed
	case holds(tomb):
		return clearKeepDeleted
	case len(live) > 0:
		return clearLift
	}
	return clearFree
}
