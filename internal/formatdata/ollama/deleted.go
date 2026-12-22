package ollama

import (
	"context"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/meta"
)

// RecordManifestDeleted implements the port: ollama.manifest.deleted, in the transaction of the removal.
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
	ev := s.event(ctx, audit.EventOllamaManifestDeleted, in.RepoKey, in.Name, in.Actor, details)
	if in.Actor == "" {
		// A removal no principal asked for (a retention run, the purge of the trash, a job) is the system's, as OCI's is (Q-OCI-24).
		ev.Actor = audit.Actor{Kind: "system", Name: "removal"}
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}
