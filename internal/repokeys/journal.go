package repokeys

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// The replay of the key events after a restore (R-REPO-080, Q-DEB-22, Q-DEB-31). The restore returned the repository to the backup's
// snapshot, so a key that was retired or replaced afterwards is live again. The replay only restricts: it sets such a key withheld (it
// neither signs nor is served), keeps its sealed private key and deletes nothing, because the entries come from the journal in the
// object store, which a holder of the runtime S3 credential could write (R-HA-054). A forged entry costs availability until an
// administrator reinstates the key, never a key. The entry is a claim to be checked against the restored database, not a fact: it acts
// on the key the restored repository holds with that fingerprint, in the state the entry assumes, and on a repository with keys only.
// Every change raises the format's index sequence through its hook, so the next build signs with what is left.

func init() {
	journal.Register(journal.Handler{
		Domain: "repokeys",
		Events: []string{audit.EventRepoSigningKeyPromoted, audit.EventRepoSigningKeyRetired},
		Apply:  applyEntry,
	})
}

// replayRows is the rowStore of the replay's transaction; the unit tests put a map in its place.
var replayRows = pgRowsOf

// entry is the entry of repository.signing_key.promoted and .retired (Custody.record): the repository, the fingerprints and the actor,
// and no key material. A promotion of a repository that had no primary key names no old fingerprint.
type entry struct {
	RepositoryID   int64  `json:"repositoryId"`
	Fingerprint    string `json:"fingerprint"`
	OldFingerprint string `json:"oldFingerprint"`
	NewFingerprint string `json:"newFingerprint"`
}

func skipped(res journal.Result, why string) journal.Result {
	res.Outcome, res.Note = journal.Skipped, why
	return res
}

// applyEntry is the handler of the journal replay for both events.
func applyEntry(ctx context.Context, tx meta.Tx, _ journal.Env, o journal.Object) (journal.Result, error) {
	res := journal.Result{ID: o.ID, Event: o.Event}
	var e entry
	if json.Unmarshal(o.Entry, &e) != nil {
		return skipped(res, "the entry is not a signing key entry"), nil //nolint:nilerr // a malformed entry is skipped, not a failure of the replay
	}
	if e.RepositoryID <= 0 {
		return skipped(res, "the entry names no repository"), nil
	}
	rs, err := replayRows(tx)
	if err != nil {
		return res, err
	}
	repo, ok, err := rs.repo(ctx, e.RepositoryID, true)
	if err != nil {
		return res, err
	}
	f, keyed := repo.keyed()
	if !ok || !keyed {
		// An entry about any other repository, a forged one included, finds nothing.
		res.Outcome = journal.SubjectUnknown
		return res, nil
	}
	var out Outcome
	switch o.Event {
	case audit.EventRepoSigningKeyRetired:
		if !f.Kind.ValidFingerprint(e.Fingerprint) {
			return skipped(res, "the entry names no fingerprint"), nil
		}
		res.Subject = repo.Ref + " " + e.Fingerprint
		out, err = replayRetired(ctx, tx, rs, f, repo, e.Fingerprint)
	default:
		if !f.Kind.ValidFingerprint(e.NewFingerprint) || (e.OldFingerprint != "" && !f.Kind.ValidFingerprint(e.OldFingerprint)) {
			return skipped(res, "the entry names no fingerprint"), nil
		}
		res.Subject = repo.Ref + " " + e.NewFingerprint
		out, err = replayPromoted(ctx, tx, rs, f, repo, e.OldFingerprint, e.NewFingerprint)
	}
	if err != nil {
		return res, err
	}
	res.Outcome = journal.Outcome(out)
	if out == Applied {
		ks, err := rs.keys(ctx, repo.ID, false)
		if err != nil {
			return res, err
		}
		if _, has := ks.inState(StatePrimary); !has {
			// The replay output lists every repository it left without a primary (R-DEB-032).
			res.Note = repo.Ref + " has no primary signing key: its builds fail with no_signing_key until an administrator reinstates " +
				"a withheld key or promotes a new one"
		}
	}
	return res, nil
}

// replayRetired withholds the key of a retirement that the restored repository still holds as primary or next.
func replayRetired(ctx context.Context, tx meta.Tx, rs rowStore, f Format, repo repoRef, fp string) (Outcome, error) {
	ks, err := rs.keys(ctx, repo.ID, true)
	if err != nil {
		return "", err
	}
	k, out := ks.planReplayRetired(fp)
	if k == nil {
		return out, nil
	}
	if err := rs.setState(ctx, k.ID, StateWithheld, ""); err != nil {
		return "", err
	}
	return out, f.changed(ctx, tx, repo.ID)
}

// replayPromoted applies a promotion (keyset.go planReplayPromoted).
func replayPromoted(ctx context.Context, tx meta.Tx, rs rowStore, f Format, repo repoRef, oldFP, newFP string) (Outcome, error) {
	ks, err := rs.keys(ctx, repo.ID, true)
	if err != nil {
		return "", err
	}
	withhold, promote, out := ks.planReplayPromoted(oldFP, newFP)
	if out != Applied {
		return out, nil
	}
	if withhold != nil {
		if err := rs.setState(ctx, withhold.ID, StateWithheld, ""); err != nil {
			return "", err
		}
	}
	if promote != nil {
		if err := rs.setState(ctx, promote.ID, StatePrimary, ""); err != nil {
			return "", err
		}
	}
	return out, f.changed(ctx, tx, repo.ID)
}
