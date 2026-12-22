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
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of ansible.version.deleted and ansible.tombstone.cleared entries after a restore (R-ANS-029, R-HA-054). The two mirror one
// thing, the tombstone of a version number, which the platform does not know: the number a deletion took stays taken, also where the
// restored database never held its archive, and a number an administrator or a restore from the trash freed is free again. The archives
// themselves, with their version rows, follow the platform's journal of files (internal/items/journal.go, Q-ANS-172): the item store
// moves a deleted archive into the trash again and brings back what the source restored or published again. At the source an event of
// these two is recorded before the file's own in the same transaction, so the replay sets the tombstone before the storage hooks of the
// file run, and they find it as the source's did.
//
// An entry is a claim to be checked against the restored database, not a fact: it acts only on a local Ansible Galaxy repository the
// entry names and on a collection name, a version and a digest of the valid forms.

func init() {
	journal.Register(journal.Handler{Domain: "ansible", Events: []string{audit.EventAnsibleVersionDeleted}, Apply: replayVersionDeleted})
	journal.Register(journal.Handler{Domain: "ansible", Events: []string{audit.EventAnsibleTombstoneCleared}, Apply: replayTombstoneCleared})
}

// entry is the journal entry of both events: the number and the digest its tombstone holds.
type entry struct {
	Repository int64  `json:"repository"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	SHA256     string `json:"sha256"`
	ActorID    string `json:"actorId,omitempty"`
}

var (
	sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uuidText   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func decode(raw json.RawMessage) (entry, string) {
	var e entry
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, "the entry is not an Ansible Galaxy entry"
	}
	if _, _, ok := collection.SplitName(e.Name); !ok || e.Repository <= 0 || !version.Valid(e.Version) {
		return e, "the entry is incomplete: no repository, collection or version"
	}
	if !sha256Text.MatchString(e.SHA256) {
		return e, "the entry is incomplete: no digest"
	}
	return e, ""
}

func skipped(res journal.Result, why string) journal.Result {
	res.Outcome = journal.Skipped
	res.Detail, _ = json.Marshal(map[string]string{"reason": why}) //nolint:errcheck // a map of strings marshals
	return res
}

// replaying is what both handlers start from: the entry, the queries of the transaction and the repository's name.
type replaying struct {
	entry
	qs  *q.Queries
	sum []byte
	ref string
}

// begin checks an entry against the restored database; done says that res is the entry's result already.
func begin(ctx context.Context, tx meta.Tx, o journal.Object) (r replaying, res journal.Result, done bool, err error) {
	res = journal.Result{ID: o.ID, Event: o.Event}
	e, why := decode(o.Entry)
	if why != "" {
		return r, skipped(res, why), true, nil
	}
	res.Subject = e.Name + " " + e.Version
	qs, err := txQueries(tx)
	if err != nil {
		return r, res, true, err
	}
	repos, err := qs.AnsibleReplayRepository(ctx, e.Repository)
	if err != nil {
		return r, res, true, err
	}
	if len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return r, res, true, nil
	}
	sum, _ := hex.DecodeString(e.SHA256) // sha256Text admits only 64 hexadecimal digits
	res.Subject = repos[0].Ref + " " + res.Subject
	if in, err := held.Event(ctx, qs, o); err != nil || in {
		res.Outcome = journal.AlreadyInEffect // the number is as the acts after this one left it (Q-ARCH-1524)
		return r, res, true, err
	}
	return replaying{entry: e, qs: qs, sum: sum, ref: repos[0].Ref}, res, false, nil
}

// replayVersionDeleted applies one ansible.version.deleted entry: the number is taken again. The first tombstone of a number stays.
func replayVersionDeleted(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	e, res, done, err := begin(ctx, tx, o)
	if err != nil || done {
		return res, err
	}
	by := noActor
	if uuidText.MatchString(e.ActorID) {
		by = e.ActorID
	}
	n, err := e.qs.AnsibleInsertTombstone(ctx, q.AnsibleInsertTombstoneParams{RepoID: e.Repository, Name: e.Name, Version: e.Version, Sha256: e.sum, DeletedBy: by})
	if err != nil {
		return res, err
	}
	if n == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{"withheld": "true", "repository": e.ref, "name": e.Name, "version": e.Version, "sha256": e.SHA256})
	return res, err
}

// replayTombstoneCleared applies one ansible.tombstone.cleared entry: the tombstone the source cleared goes, whoever cleared it
// ([clearingOf] says when it stays). An archive the source restored or published again after the clearing comes back by the platform's
// journal, not here. A live archive of the number that the tombstone withheld is listed again by the narrowed reindex, queued in the
// entry's transaction (jobs.DeclaredQueue, Q-ARCH-1515).
func replayTombstoneCleared(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	e, res, done, err := begin(ctx, tx, o)
	if err != nil || done {
		return res, err
	}
	tomb, err := e.qs.AnsibleGetTombstone(ctx, q.AnsibleGetTombstoneParams{RepoID: e.Repository, Name: e.Name, Version: e.Version})
	if err != nil {
		return res, err
	}
	if len(tomb) == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	live, err := liveArchivesOf(ctx, e.qs, e.Repository, e.Name, e.Version)
	if err != nil {
		return res, err
	}
	detail := map[string]string{"repository": e.ref, "name": e.Name, "version": e.Version}
	act := clearingOf(e.sum, tomb[0].Sha256, live)
	switch act {
	case clearForeign:
		res.Outcome = journal.SubjectUnknown
		detail["reason"] = "the tombstone is of other bytes than the one that was cleared"
	case clearKeep:
		res.Outcome = journal.Skipped
		detail["reason"] = "the deleted archive is stored live, so its deletion was not replayed: it stays withheld until an administrator clears the tombstone"
	case clearFree, clearList:
		if _, err := e.qs.AnsibleDeleteTombstone(ctx, q.AnsibleDeleteTombstoneParams{RepoID: e.Repository, Name: e.Name, Version: e.Version}); err != nil {
			return res, err
		}
		res.Outcome = journal.Applied
		detail["cleared"] = "true"
		if act == clearList {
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

// clearing is what the replay of a clearing does with the tombstone the restored database holds (Q-ANS-172).
type clearing int

const (
	// clearFree deletes the tombstone: no archive of the number is stored live.
	clearFree clearing = iota
	// clearList deletes the tombstone and queues the narrowed reindex, which lists the live archive of the number.
	clearList
	// clearKeep keeps the tombstone whose own bytes are stored live: at the source they lay in the trash can when it was cleared, so the
	// replay did not get to withhold them, and it serves no byte the source did not serve.
	clearKeep
	// clearForeign leaves a tombstone of other bytes than the cleared one's.
	clearForeign
)

// clearingOf decides the replay of a clearing from the digest of the cleared tombstone, the digest of the one the restored database
// holds, and the digests of the live archives of the number.
func clearingOf(cleared, tomb []byte, live [][]byte) clearing {
	switch {
	case !bytes.Equal(cleared, tomb):
		return clearForeign
	case slices.ContainsFunc(live, func(l []byte) bool { return bytes.Equal(l, tomb) }):
		return clearKeep
	case len(live) > 0:
		return clearList
	}
	return clearFree
}
