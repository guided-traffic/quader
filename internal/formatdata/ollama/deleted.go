package ollama

import (
	"context"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// journalEntry is the entry of ollama.manifest.deleted (R-OLL-020): the repository, the model's name, the digest and the principal of the
// deletion, and no secret. The replay treats it as a claim to be checked against the restored database.
type journalEntry struct {
	Repository int64  `json:"repository"`
	Name       string `json:"name"`
	Digest     string `json:"digest"`
	ActorID    string `json:"actorId"`
}

// RecordManifestDeleted implements the port: ollama.manifest.deleted with its journal entry, in the transaction of the removal.
func (s *Store) RecordManifestDeleted(ctx context.Context, tx meta.Tx, in rows.ManifestDeleted) error {
	if s.o.Recorder == nil {
		return nil
	}
	digest := "sha256:" + hex.EncodeToString(in.Digest[:])
	// The model is the unit the removed files' events name, so that the audit log shows the delete as one row (R-OPS-056).
	details, err := json.Marshal(map[string]any{"name": in.Name, "digest": digest, "deleted": in.Deleted, "unit": in.Name})
	if err != nil {
		return err
	}
	entry, err := json.Marshal(journalEntry{Repository: in.RepoID, Name: in.Name, Digest: digest, ActorID: in.Actor})
	if err != nil {
		return err
	}
	ev := s.event(ctx, audit.EventOllamaManifestDeleted, in.RepoKey, in.Name, in.Actor, details)
	if in.Actor == "" {
		// A removal no principal asked for (a retention run, the purge of the trash, a job) is the system's, as OCI's is (Q-OCI-24).
		ev.Actor = audit.Actor{Kind: "system", Name: "removal"}
	}
	ev.Journal = entry
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// RecordManifestRestored implements the port: ollama.manifest.restored with its journal entry, in the transaction of the restore
// (storage.md R-STOR-023): a replay after a backup restore lifts the mark the deletion's entry wrote.
func (s *Store) RecordManifestRestored(ctx context.Context, tx meta.Tx, in rows.ManifestRestored) error {
	if s.o.Recorder == nil {
		return nil
	}
	digest := "sha256:" + hex.EncodeToString(in.Digest[:])
	details, err := json.Marshal(map[string]any{"name": in.Name, "digest": digest, "unit": in.Name})
	if err != nil {
		return err
	}
	entry, err := json.Marshal(journalEntry{Repository: in.RepoID, Name: in.Name, Digest: digest, ActorID: in.Actor})
	if err != nil {
		return err
	}
	ev := s.event(ctx, audit.EventOllamaManifestRestored, in.RepoKey, in.Name, in.Actor, details)
	ev.Journal = entry
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}
