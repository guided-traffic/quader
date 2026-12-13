package ollama

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The replay of ollama.manifest.restored entries after a backup restore (storage.md R-STOR-023, R-OLL-020, Q-OLL-60): the reversal of a
// deletion's entry, as OCI's (formatdata/oci journal_restored.go). It lifts only a mark of a manifest whose row the restored repository
// holds and whose item holds exactly the digest.

func init() {
	journal.Register(journal.Handler{Domain: "ollama", Events: []string{audit.EventOllamaManifestRestored}, Apply: replayManifestRestored})
}

// replayManifestRestored applies one ollama.manifest.restored entry.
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
	if len(withheld) == 0 {
		res.Outcome = journal.AlreadyInEffect // nothing withholds it
		return res, nil
	}
	stored, err := qs.OllamaManifestStored(ctx, q.OllamaManifestStoredParams{
		RepoID: e.Repository, Name: e.Name, Digest: digest[:], Paths: storedPaths(e.Name, e.Digest),
	})
	if err != nil || !stored {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	pkg, err := lockPackage(ctx, qs, e.Repository, e.Name)
	if err != nil || pkg == 0 {
		res.Outcome = journal.SubjectUnknown
		return res, err
	}
	n, err := qs.OllamaDeleteTombstone(ctx, q.OllamaDeleteTombstoneParams{RepoID: e.Repository, Name: e.Name, Digest: digest[:]})
	if err != nil {
		return res, err
	}
	if n == 0 {
		res.Outcome = journal.AlreadyInEffect
		return res, nil
	}
	if _, err := qs.BumpPackageRevision(ctx, pkg); err != nil {
		return res, err
	}
	if err := notifyWithheld(env, tx, e.Repository, e.Name); err != nil {
		return res, err
	}
	res.Outcome = journal.Applied
	res.Detail, err = json.Marshal(map[string]string{"lifted": "true", "repository": repos[0].Ref, "name": e.Name, "digest": e.Digest})
	return res, err
}
