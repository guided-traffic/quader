package ollama

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
)

// The replay of ollama.manifest.deleted entries after a restore (R-OLL-020, R-OCI-033 with the format's names). The restore returned the
// repository to the backup's snapshot, so a model deleted afterwards, possibly because it was malicious, is stored again. The replay
// WITHHOLDS it: it writes the mark in ollama_tombstones, raises the package's rev_seq and notifies the change area ollama_tombstones, in
// the one transaction the journal gives a handler. It deletes nothing (R-HA-054): a forged or mistaken entry costs availability until an
// administrator reinstates the manifest or confirms the withdrawal by deleting it, never data, integrity or access.
//
// The entry is a claim to be checked against the restored database, not a fact. It acts only in a local Ollama repository, and only on a
// manifest whose row the repository holds and whose item (its own, or the blob a list's child is stored as) holds exactly the digest.

func init() {
	journal.Register(journal.Handler{
		Domain: "ollama",
		Events: []string{audit.EventOllamaManifestDeleted},
		Apply:  replayManifestDeleted,
	})
}

var (
	digestText = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	uuidText   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// maxNameBytes is the bound of a name, "<namespace>/<model>" (R-OLL-002), applied to an entry before it reaches a statement.
const maxNameBytes = 161

// The layout of R-OLL-005, as the format writes its paths: the replay and the command look for a manifest at both places it is stored.
const (
	dirManifests = "_manifests"
	dirBlobs     = "_blobs"
)

// storedPaths are the paths a manifest of the name is stored at: its own item, and the blob a list's child is fetched as (Q-OLL-8).
func storedPaths(name, digest string) []string {
	return []string{name + "/" + dirManifests + "/" + digest, name + "/" + dirBlobs + "/" + digest}
}

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// decodeDeleted parses an entry; the second result says why it is no entry the replay can act on, "" for a usable one.
func decodeDeleted(raw json.RawMessage) (journalEntry, [32]byte, string) {
	var e journalEntry
	var d [32]byte
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, d, "the entry is not an ollama.manifest.deleted entry"
	}
	switch {
	case e.Repository <= 0:
		return e, d, "the entry is incomplete: no repository"
	case e.Name == "" || len(e.Name) > maxNameBytes:
		return e, d, "the entry is incomplete: no model name"
	case !digestText.MatchString(e.Digest):
		return e, d, "the entry is incomplete: no digest"
	}
	_, _ = hex.Decode(d[:], []byte(e.Digest[len("sha256:"):])) // digestText admits only 64 hexadecimal digits
	return e, d, ""
}

// replayManifestDeleted applies one ollama.manifest.deleted entry.
func replayManifestDeleted(ctx context.Context, tx meta.Tx, env journal.Env, o journal.Object) (journal.Result, error) {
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
	repos, err := qs.OllamaReplayRepository(ctx, e.Repository)
	if err != nil || len(repos) == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	res.Subject = repos[0].Ref + " " + res.Subject
	withheld, err := qs.OllamaWithheldAmong(ctx, q.OllamaWithheldAmongParams{RepoID: e.Repository, Name: e.Name, Digests: [][]byte{digest[:]}})
	if err != nil {
		return res, err
	}
	if len(withheld) > 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	stored, err := qs.OllamaManifestStored(ctx, q.OllamaManifestStoredParams{
		RepoID: e.Repository, Name: e.Name, Digest: digest[:], Paths: storedPaths(e.Name, e.Digest),
	})
	if err != nil || !stored {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	// The package row is locked first, as every writer of the name does, and its revision rises with the mark.
	pkg, err := lockPackage(ctx, qs, e.Repository, e.Name)
	if err != nil || pkg == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	by := ""
	if uuidText.MatchString(e.ActorID) {
		by = e.ActorID
	}
	n, err := qs.OllamaPutTombstone(ctx, q.OllamaPutTombstoneParams{
		RepoID: e.Repository, Name: e.Name, Digest: digest[:], WithheldAt: stamp(env.Now), DeletedBy: by,
	})
	if err != nil {
		return res, err
	}
	if n == 0 { // a concurrent writer withheld it between the check and the insert
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	if _, err := qs.BumpPackageRevision(ctx, pkg); err != nil {
		return res, err
	}
	// The name now carries a mark: every replica reads its set of such names again, so its reads ask the rows.
	if err := notifyWithheld(env, tx, e.Repository, e.Name); err != nil {
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{"withheld": "true", "repository": repos[0].Ref, "name": e.Name, "digest": e.Digest})
	return res, err
}

// lockPackage takes the package row of the name, made when the name has none, and returns its id; 0 when it could not be locked.
func lockPackage(ctx context.Context, qs *q.Queries, repoID int64, name string) (int64, error) {
	if _, err := packages.Insert(ctx, qs, repoID, name, name); err != nil {
		return 0, err
	}
	pkgs, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: repoID, Name: name})
	if err != nil || len(pkgs) == 0 {
		return 0, err
	}
	return pkgs[0].ID, nil
}
