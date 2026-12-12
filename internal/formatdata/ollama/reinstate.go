package ollama

import (
	"context"
	"encoding/hex"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// ReinstateInput names the manifest `quader admin ollama reinstate` puts back (R-OLL-020).
type ReinstateInput struct {
	// Project and Repository are the keys of the repository, Name the model's name folded to lower case, Digest the manifest's.
	Project, Repository, Name string
	Digest                    [32]byte
	// Actor is the administrator's command.
	Actor audit.Actor
}

// Reinstated is what a reinstate did.
type Reinstated struct {
	// Revision is packages.rev_seq after the change.
	Revision int64
}

// Reinstate reverses the withdrawal of a manifest that a restore's journal replay withheld. It removes the mark only while the manifest's
// row and an item with the digest are stored, so it brings back the same bytes and never admits new ones; it raises packages.rev_seq,
// notifies the change area ollama_tombstones and writes ollama.reinstate, all in one transaction.
//
// Every refusal changes nothing: a manifest without a mark (nothing is withheld), and a manifest an administrator deleted to confirm the
// withdrawal (the bytes are gone, and the mark stays so the digest stays refused).
func (s *Store) Reinstate(ctx context.Context, in ReinstateInput) (Reinstated, error) {
	var out Reinstated
	digest := "sha256:" + hex.EncodeToString(in.Digest[:])
	label := in.Name + "@" + digest
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out = Reinstated{}
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		repos, err := qs.BackupRepositoryByRef(ctx, q.BackupRepositoryByRefParams{ProjectKey: in.Project, RepoKey: in.Repository})
		if err != nil {
			return err
		}
		if len(repos) == 0 {
			return errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "There is no repository "+in.Project+"/"+in.Repository+".")
		}
		repo := repos[0]
		if repo.Format != "ollama" || repo.Class != "local" {
			return errs.E(errs.Invalid, errs.CodeInvalid, in.Project+"/"+in.Repository+" is not a local Ollama repository.")
		}
		pkg, err := lockPackage(ctx, qs, repo.ID, in.Name)
		if err != nil {
			return err
		}
		if pkg == 0 {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The repository holds no model "+in.Name+".")
		}
		marked, err := qs.OllamaWithheldAmong(ctx, q.OllamaWithheldAmongParams{RepoID: repo.ID, Name: in.Name, Digests: [][]byte{in.Digest[:]}})
		if err != nil {
			return err
		}
		if len(marked) == 0 {
			return errs.E(errs.NotFound, errs.CodeNotFound, label+" is not withheld: it has no mark.")
		}
		stored, err := qs.OllamaManifestStored(ctx, q.OllamaManifestStoredParams{
			RepoID: repo.ID, Name: in.Name, Digest: in.Digest[:], Paths: storedPaths(in.Name, digest),
		})
		if err != nil {
			return err
		}
		if !stored {
			return errs.E(errs.Conflict, errs.CodeConflict, label+" is no longer stored: its withdrawal was confirmed by deleting it, and its bytes are gone.")
		}
		if _, err := qs.OllamaDeleteTombstone(ctx, q.OllamaDeleteTombstoneParams{RepoID: repo.ID, Name: in.Name, Digest: in.Digest[:]}); err != nil {
			return err
		}
		rev, err := qs.BumpPackageRevision(ctx, pkg)
		if err != nil {
			return err
		}
		// Every replica reads its set of names with a mark again: the model is served at once.
		if err := notifyWithheld(s.o.Notifier, tx, repo.ID, in.Name); err != nil {
			return err
		}
		if s.o.Recorder != nil {
			details, err := json.Marshal(map[string]any{"name": in.Name, "digest": digest})
			if err != nil {
				return err
			}
			ev := s.event(ctx, audit.EventOllamaReinstate, in.Project+"/"+in.Repository, in.Name, "", details)
			ev.Actor = in.Actor
			if err := s.o.Recorder.RecordTx(ctx, tx, ev); err != nil {
				return err
			}
		}
		out = Reinstated{Revision: rev.RevSeq}
		return nil
	})
	return out, err
}
