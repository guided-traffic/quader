package terraform

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The rotation of a local repository's signing key (R-TF-021, Q-TF-56): an administrator creates the next key (generated or imported);
// from then on every publish signs with both keys, and the job terraform-resign signs every stored provider version with the next key.
// The promotion waits until the next key has signed every version the repository serves; it retires the old primary key, whose private
// key is erased, and makes the next key the primary. The changes of the keys lock the keys' rows (TerraformLockKeys); a publish's commit
// and a step of the job share-lock them (TerraformShareSigners), so a change waits for them and they for it.

// keyState is a key of a repository that is not retired, as the changes of the keys plan with it.
type keyState struct {
	ID, Fingerprint, State string
}

func keyStatesOf(list []q.TerraformLockKeysRow) []keyState {
	out := make([]keyState, 0, len(list))
	for _, r := range list {
		out = append(out, keyState{ID: r.ID, Fingerprint: r.Fingerprint, State: r.State})
	}
	return out
}

func inState(keys []keyState, state string) (keyState, bool) {
	for _, k := range keys {
		if k.State == state {
			return k, true
		}
	}
	return keyState{}, false
}

// planNext checks that a next key may be added: the repository has its primary key and no next key yet.
func planNext(keys []keyState) error {
	if _, ok := inState(keys, rows.KeyPrimary); !ok {
		return errs.E(errs.Conflict, errs.CodeTerraformKeyState,
			"The repository has no primary signing key, so there is nothing to rotate. A repository created through the management API has one.")
	}
	if _, ok := inState(keys, rows.KeyNext); ok {
		return errs.E(errs.Conflict, errs.CodeTerraformKeyState, "The repository has a next key already: promote it or remove it first.")
	}
	return nil
}

// planPromote picks the next key to promote and the primary key it retires. unsigned is the number of the provider versions the
// repository serves that the next key has not signed: the promotion waits until it is 0, so that no download answer names a key whose
// signature it cannot serve.
func planPromote(keys []keyState, unsigned int64) (next, old keyState, err error) {
	next, ok := inState(keys, rows.KeyNext)
	if !ok {
		return keyState{}, keyState{}, errs.E(errs.Conflict, errs.CodeTerraformNoNextKey, "The repository has no next key to promote.")
	}
	if unsigned > 0 {
		return keyState{}, keyState{}, errs.E(errs.Conflict, errs.CodeTerraformResignIncomplete, fmt.Sprintf(
			"The next key has not signed %d provider version(s) yet: run the re-signing and promote it when it has finished.", unsigned))
	}
	old, _ = inState(keys, rows.KeyPrimary)
	return next, old, nil
}

// planRetire picks the key to remove: the next key alone. The primary key leaves only by a promotion.
func planRetire(keys []keyState, fingerprint string) (keyState, error) {
	for _, k := range keys {
		if k.Fingerprint != fingerprint {
			continue
		}
		if k.State != rows.KeyNext {
			return keyState{}, errs.E(errs.Conflict, errs.CodeTerraformKeyState,
				"Only the next key can be removed; the primary key leaves by the promotion of a next key.")
		}
		return k, nil
	}
	return keyState{}, errs.E(errs.NotFound, errs.CodeNotFound, "The repository has no primary or next key with this fingerprint.")
}

// importKey reads and opens an imported key before any transaction: opening a protected key costs what its protection asks for, and no
// row lock is held while it runs. A key the rules of openpgp.ParseSecret refuse, or one that is not RSA, answers 422
// terraform_key_unsupported: the Terraform repository signs with RSA (Q-TF-9, Q-TF-58).
func (s *Store) importKey(ctx context.Context, in rows.NewKey) (keyMaterial, error) {
	var now time.Time
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		now, err = dbNow(ctx, qs)
		return err
	}); err != nil {
		return keyMaterial{}, err
	}
	k, err := openpgp.ParseSecret(in.Armored, in.Passphrase, now, openpgp.Limits{})
	if err != nil {
		if errors.Is(err, openpgp.ErrInvalid) || errors.Is(err, openpgp.ErrUnsupportedKey) {
			return keyMaterial{}, keyUnsupported(err.Error())
		}
		return keyMaterial{}, err
	}
	if k.Algorithm != openpgp.AlgorithmRSA {
		return keyMaterial{}, keyUnsupported(fmt.Sprintf("a Terraform repository signs with RSA of at least 3072 bits, not with algorithm %d", k.Algorithm))
	}
	secret, err := k.SecretArmored()
	if err != nil {
		return keyMaterial{}, fmt.Errorf("terraform: serialize the imported key: %w", err)
	}
	return keyMaterial{
		secret: secret, public: openpgp.ArmorCertificates(k.Certificate()), fingerprint: k.Fingerprint, bits: k.Bits,
		created: k.Created, origin: rows.KeyImported,
	}, nil
}

func keyUnsupported(why string) error {
	return errs.E(errs.Unprocessable, errs.CodeTerraformKeyUnsupported, "The signing key is refused: "+why+".")
}

// CreateNext adds the next key, generated or imported (R-TF-021, Q-TF-58), and enqueues the job terraform-resign in the same transaction.
// A repository has at most one next key: a second answers 409 terraform_key_state. A fingerprint any Terraform repository holds in any
// state answers 409 terraform_key_in_use, so a retired key never comes back by an import.
func (s *Store) CreateNext(ctx context.Context, in rows.NewKey) (rows.SigningKey, error) {
	var imported keyMaterial
	if !in.Generate {
		var err error
		if imported, err = s.importKey(ctx, in); err != nil {
			return rows.SigningKey{}, err
		}
		defer clear(imported.secret)
	}
	var fingerprint string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		repo, err := lookupRepo(ctx, qs, in.RepoID)
		if err != nil {
			return err
		}
		locked, err := qs.TerraformLockKeys(ctx, in.RepoID)
		if err != nil {
			return err
		}
		if err := planNext(keyStatesOf(locked)); err != nil {
			return err
		}
		k := imported
		if in.Generate {
			if k, err = generateKey(ctx, qs, repo.Ref); err != nil {
				return err
			}
			defer clear(k.secret)
		}
		known, err := qs.TerraformFingerprintKnown(ctx, k.fingerprint)
		if err != nil {
			return err
		}
		if known {
			return errs.E(errs.Conflict, errs.CodeTerraformKeyInUse, "This key is known to Quader already, in this or another Terraform repository.")
		}
		if err := s.insertKey(ctx, tx, qs, repo, k, rows.KeyNext, in.Actor); err != nil {
			if postgres.IsState(err, "23505") {
				return errs.E(errs.Conflict, errs.CodeTerraformKeyState, "The repository's keys changed meanwhile: look at them again and try again.")
			}
			return err
		}
		fingerprint = k.fingerprint
		_, err = s.enqueueResign(ctx, tx, in.RepoID, in.Actor)
		return err
	})
	if err != nil {
		return rows.SigningKey{}, err
	}
	return s.keyByFingerprint(ctx, in.RepoID, fingerprint)
}

// keyByFingerprint reads one key of a repository as the management read shows it.
func (s *Store) keyByFingerprint(ctx context.Context, repoID int64, fingerprint string) (rows.SigningKey, error) {
	list, err := s.Keys(ctx, repoID)
	if err != nil {
		return rows.SigningKey{}, err
	}
	for _, k := range list {
		if k.Fingerprint == fingerprint {
			return k, nil
		}
	}
	return rows.SigningKey{}, errs.E(errs.Conflict, errs.CodeTerraformKeyState, "The repository's keys changed meanwhile: look at them again.")
}

// Promote makes the next key the primary one and retires the old primary key, whose private key is erased (R-TF-021). The stored
// signatures of every other key are deleted: the download answer names the new primary key from then on. Without a next key it answers
// 409 terraform_no_next_key; while the next key has not signed every provider version the repository serves, 409
// terraform_resign_incomplete.
func (s *Store) Promote(ctx context.Context, repoID int64, actor string) (rows.SigningKey, error) {
	var fingerprint string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		repo, err := lookupRepo(ctx, qs, repoID)
		if err != nil {
			return err
		}
		locked, err := qs.TerraformLockKeys(ctx, repoID)
		if err != nil {
			return err
		}
		keys := keyStatesOf(locked)
		var unsigned int64
		if next, ok := inState(keys, rows.KeyNext); ok {
			if unsigned, err = qs.TerraformUnsignedCount(ctx, q.TerraformUnsignedCountParams{RepoID: repoID, Fingerprint: next.Fingerprint}); err != nil {
				return err
			}
		}
		next, old, err := planPromote(keys, unsigned)
		if err != nil {
			return err
		}
		details := map[string]any{"newFingerprint": next.Fingerprint}
		if old.ID != "" {
			if _, err := qs.TerraformRetireKey(ctx, q.TerraformRetireKeyParams{ID: old.ID, RetiredBy: uuidOrEmpty(actor)}); err != nil {
				return err
			}
			details["oldFingerprint"] = old.Fingerprint
		}
		if n, err := qs.TerraformPromoteKey(ctx, next.ID); err != nil || n != 1 {
			return errors.Join(err, errChanged(n))
		}
		if _, err := qs.TerraformDeleteSignaturesBut(ctx, q.TerraformDeleteSignaturesButParams{RepoID: repoID, Keep: next.Fingerprint}); err != nil {
			return err
		}
		fingerprint = next.Fingerprint
		return s.recordKeyEvent(ctx, tx, repo, audit.EventTerraformSigningKeyPromoted, actor, details)
	})
	if err != nil {
		return rows.SigningKey{}, err
	}
	return s.keyByFingerprint(ctx, repoID, fingerprint)
}

// RetireNext removes the next key before a promotion (R-TF-021): its private key is erased and its stored signatures are deleted; the
// public half stays in the list as a retired key. The primary key answers 409 terraform_key_state, an unknown fingerprint 404.
func (s *Store) RetireNext(ctx context.Context, repoID int64, fingerprint, actor string) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		repo, err := lookupRepo(ctx, qs, repoID)
		if err != nil {
			return err
		}
		locked, err := qs.TerraformLockKeys(ctx, repoID)
		if err != nil {
			return err
		}
		k, err := planRetire(keyStatesOf(locked), fingerprint)
		if err != nil {
			return err
		}
		if n, err := qs.TerraformRetireKey(ctx, q.TerraformRetireKeyParams{ID: k.ID, RetiredBy: uuidOrEmpty(actor)}); err != nil || n != 1 {
			return errors.Join(err, errChanged(n))
		}
		if _, err := qs.TerraformDeleteKeySignatures(ctx, q.TerraformDeleteKeySignaturesParams{RepoID: repoID, Fingerprint: k.Fingerprint}); err != nil {
			return err
		}
		return s.recordKeyEvent(ctx, tx, repo, audit.EventTerraformSigningKeyRetired, actor, map[string]any{"fingerprint": k.Fingerprint})
	})
}

// errChanged is the error of a change that found its row changed although it held the row's lock; nil when it changed one row.
func errChanged(n int64) error {
	if n == 1 {
		return nil
	}
	return errs.E(errs.Conflict, errs.CodeTerraformKeyState, "The repository's keys changed meanwhile: look at them again and try again.")
}

func (s *Store) recordKeyEvent(ctx context.Context, tx meta.Tx, repo repoRef, event, actor string, details map[string]any) error {
	return s.record(ctx, tx, audit.Event{
		Type: event, Outcome: audit.Success, Actor: s.actorOf(ctx, actor),
		Subject:    audit.Subject{Kind: "repository", ID: fmt.Sprint(repo.ID), Name: repo.Ref},
		Repository: repo.Ref, Project: repo.Project,
	}, details)
}

// ResignJobKind signs every stored provider version of a repository with its next key (R-TF-021): queue index, coalesce, key
// "terraform-resign:<repository id>".
const ResignJobKind = "terraform-resign"

// ResignDedupKey is the dedup key of the re-signing of a repository.
func ResignDedupKey(repoID int64) string { return ResignJobKind + ":" + strconv.FormatInt(repoID, 10) }

// Resign enqueues the job terraform-resign of a repository with a next key, or answers the job that waits or runs already (R-TF-021).
// Without a next key it answers 409 terraform_no_next_key.
func (s *Store) Resign(ctx context.Context, repoID int64, actor string) (jobs.Job, error) {
	var job jobs.Job
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		secrets, err := qs.TerraformSigningKeySecrets(ctx, repoID)
		if err != nil {
			return err
		}
		if _, ok := nextOf(secrets); !ok {
			return errs.E(errs.Conflict, errs.CodeTerraformNoNextKey, "The repository has no next key to sign with: create one first.")
		}
		job, err = s.enqueueResign(ctx, tx, repoID, actor)
		return err
	})
	return job, err
}

func (s *Store) enqueueResign(ctx context.Context, tx meta.Tx, repoID int64, actor string) (jobs.Job, error) {
	if s.o.Jobs == nil {
		return jobs.Job{}, errNotBuilt("the re-signing queue")
	}
	key := ResignDedupKey(repoID)
	if running, ok, err := s.o.Jobs.Running(ctx, tx, key); err != nil || ok {
		return running, err
	}
	res, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: ResignJobKind, DedupKey: key, TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: uuidOrEmpty(actor),
	})
	return res.Job, err
}

func nextOf(list []q.TerraformSigningKeySecretsRow) (q.TerraformSigningKeySecretsRow, bool) {
	for _, r := range list {
		if r.State == rows.KeyNext {
			return r, true
		}
	}
	return q.TerraformSigningKeySecretsRow{}, false
}
