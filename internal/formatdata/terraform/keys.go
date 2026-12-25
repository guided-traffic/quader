package terraform

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/secrets"
)

// SigningKeys is the sealed column of the private keys of the Terraform signing keys (R-TF-008, R-ARCH-021): the key is sealed with the
// stored-secret key ring, bound to its row (the id) and its column, so a sealed key copied to another row does not open. Registering it
// is what makes `quader admin secrets status`, the start-up canary and `secrets-reencrypt` cover it.
var SigningKeys = secrets.Register("tf_signing_keys", "id", "private_key")

// keyLead is how far before the creating transaction a generated key's creation time lies, so that every signature Quader makes with it
// is later than the key on every client whose clock trails the database by less than that (as for the Debian keys, Q-DEB-30).
const keyLead = time.Hour

// CreateFirstKey generates the primary signing key of a new local repository in the transaction that creates it (R-TF-008, R-REPO-009,
// Q-REPO-520): ECDSA on P-256, user ID "Quader <projectKey>/<repoKey>", created an hour before the transaction's time. The private key
// is sealed under the new row's id; the event terraform.signing_key.created names the fingerprint.
func (s *Store) CreateFirstKey(ctx context.Context, tx meta.Tx, repoID int64, ref string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	repo, err := lookupRepo(ctx, qs, repoID)
	if err != nil {
		return err
	}
	if ref != "" {
		repo.Ref = ref
	}
	k, err := generateKey(ctx, qs, repo.Ref)
	if err != nil {
		return err
	}
	defer clear(k.secret)
	return s.insertKey(ctx, tx, qs, repo, k, rows.KeyPrimary, s.actorID(ctx))
}

// keyMaterial is a key about to be stored: its armored secret and public halves and its shape.
type keyMaterial struct {
	secret, public []byte
	fingerprint    string
	algorithm      uint8 // the OpenPGP public-key algorithm number
	bits           int
	created        time.Time
	origin         string
}

// generateKey makes a key as R-TF-008 has it: ECDSA on P-256 (Q-TF-9), created an hour before the transaction's time.
func generateKey(ctx context.Context, qs *q.Queries, ref string) (keyMaterial, error) {
	now, err := dbNow(ctx, qs)
	if err != nil {
		return keyMaterial{}, err
	}
	return newKeyMaterial(ref, now)
}

// newKeyMaterial is generateKey at the transaction's time now.
func newKeyMaterial(ref string, now time.Time) (keyMaterial, error) {
	created := now.Add(-keyLead)
	secret, public, fp, err := openpgp.GenerateECDSA("Quader "+ref, created)
	if err != nil {
		return keyMaterial{}, fmt.Errorf("terraform: generate the signing key: %w", err)
	}
	return keyMaterial{
		secret: secret, public: public, fingerprint: fp, algorithm: openpgp.AlgorithmECDSA, bits: openpgp.GeneratedECDSABits, created: created.UTC().Truncate(time.Second),
		origin: rows.KeyGenerated,
	}, nil
}

// insertKey seals a key under a new row's id, stores it in the state and records terraform.signing_key.created.
func (s *Store) insertKey(ctx context.Context, tx meta.Tx, qs *q.Queries, repo repoRef, k keyMaterial, state, by string) error {
	ring, err := s.ring()
	if err != nil {
		return err
	}
	id := uuid.NewString()
	sealed, err := sealKey(ring, id, k.secret)
	if err != nil {
		return err
	}
	if err := qs.TerraformInsertKey(ctx, q.TerraformInsertKeyParams{
		ID: id, RepoID: repo.ID, Fingerprint: k.fingerprint, Algorithm: int16(k.algorithm), Bits: int32(k.bits), //nolint:gosec // ParseSecret bounds an RSA key
		KeyCreated: stamp(k.created), State: state, Origin: k.origin, PublicKey: string(k.public), PrivateKey: sealed, CreatedBy: uuidOrEmpty(by),
	}); err != nil {
		return err
	}
	return s.record(ctx, tx, audit.Event{
		Type: audit.EventTerraformSigningKeyCreated, Outcome: audit.Success, Actor: s.actorOf(ctx, by),
		Subject:    audit.Subject{Kind: "repository", ID: fmt.Sprint(repo.ID), Name: repo.Ref},
		Repository: repo.Ref, Project: repo.Project,
	}, map[string]any{"fingerprint": k.fingerprint, "state": state, "algorithm": algorithmName(k.algorithm, k.bits), "origin": k.origin})
}

// algorithmName is a key's algorithm as the audit log names it: ecdsa-p256, ecdsa-p384, ecdsa-p521 or rsa<bits>.
func algorithmName(algorithm uint8, bits int) string {
	if algorithm == openpgp.AlgorithmECDSA {
		return fmt.Sprintf("ecdsa-p%d", bits)
	}
	return fmt.Sprintf("rsa%d", bits)
}

// sealKey seals an armored secret key for the row id: the AAD binds it to the row and to the column.
func sealKey(ring *secrets.KeyRing, id string, secret []byte) (string, error) {
	sealed, err := ring.Seal(SigningKeys, secrets.Row(id), secret)
	if err != nil {
		return "", fmt.Errorf("terraform: seal the signing key: %w", err)
	}
	return sealed, nil
}

// openKey opens the sealed secret key of the row id and parses it; it opens only with the ring and the row it was sealed for.
func openKey(ring *secrets.KeyRing, id, sealed string, now time.Time) (*openpgp.Key, error) {
	secret, err := ring.Open(SigningKeys, secrets.Row(id), sealed)
	if err != nil {
		return nil, fmt.Errorf("terraform: open the signing key: %w", err)
	}
	defer clear(secret)
	k, err := openpgp.ParseSecret(secret, nil, now, openpgp.Limits{Keys: openpgp.ProviderKeys})
	if err != nil {
		return nil, fmt.Errorf("terraform: parse the signing key: %w", err)
	}
	return k, nil
}

// Sign implements the port (R-TF-008, R-TF-021): binary detached signatures of data (a rendered SHA256SUMS), SHA-512, at the time of the
// call, one by each key that signs: the primary key first, then the next key while a rotation runs. The private keys are opened for
// this one call and never leave the package. A repository without a primary key answers 409: it was not created by the repository
// service, which generates one.
func (s *Store) Sign(ctx context.Context, repoID int64, data []byte) ([]rows.Signature, error) {
	ring, err := s.ring()
	if err != nil {
		return nil, err
	}
	var list []q.TerraformSigningKeySecretsRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.TerraformSigningKeySecrets(ctx, repoID)
		return err
	}); err != nil {
		return nil, err
	}
	if len(list) == 0 || list[0].State != rows.KeyPrimary {
		return nil, errs.E(errs.Conflict, errs.CodeConflict,
			"The repository has no signing key, so a provider version cannot be signed. A repository created through the management API has one.")
	}
	now := time.Now()
	out := make([]rows.Signature, 0, len(list))
	for _, r := range list {
		sig, err := signWith(ring, r.ID, r.PrivateKey, data, now)
		if err != nil {
			return nil, err
		}
		out = append(out, rows.Signature{Signature: sig, Fingerprint: r.Fingerprint})
	}
	return out, nil
}

// CanSign implements the port (Q-HA-587): whether the store holds the key ring; the item store of a backup's restore binds none.
func (s *Store) CanSign() bool { return s.o.Ring != nil }

// signWith opens one sealed key and makes the binary detached signature of data at now.
func signWith(ring *secrets.KeyRing, id, sealed string, data []byte, now time.Time) ([]byte, error) {
	k, err := openKey(ring, id, sealed, now)
	if err != nil {
		return nil, err
	}
	sig, err := openpgp.DetachSignBinary(data, []*openpgp.Key{k}, now)
	if err != nil {
		return nil, fmt.Errorf("terraform: sign: %w", err)
	}
	return sig, nil
}

// PutSignatures implements the port (R-TF-021, Q-TF-56, Q-TF-59, Q-TF-84): in the transaction of a publish, a copy or a restore, it holds
// the keys that sign against a change and checks that the signatures were made with exactly those, then stores every one but that of
// fileKey, whose signature is the version's file; one the version has stays. The keys changed between the signing and the commit answer
// 409: the publish or the copy is sent again.
func (s *Store) PutSignatures(ctx context.Context, tx meta.Tx, repoID int64, name, ver string, sigs []rows.Signature, fileKey string) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	// The first read takes the share locks and waits for a change of the keys that holds them; the second sees a next key that change
	// committed, which the first statement's snapshot did not, and locks it as well.
	if _, err := qs.TerraformShareSigners(ctx, repoID); err != nil {
		return err
	}
	signers, err := qs.TerraformShareSigners(ctx, repoID)
	if err != nil {
		return err
	}
	if !sameSigners(signers, sigs) {
		return errs.E(errs.Conflict, errs.CodeConflict,
			"The repository's signing keys changed during the publish: send it again, and it is signed with the keys the repository has now.")
	}
	for _, sig := range sigs {
		if sig.Fingerprint == fileKey {
			continue
		}
		if _, err := qs.TerraformPutSignature(ctx, q.TerraformPutSignatureParams{
			RepoID: repoID, Name: name, Version: ver, Fingerprint: sig.Fingerprint, Signature: sig.Signature,
		}); err != nil {
			return err
		}
	}
	return nil
}

// LiveDigests implements the port (R-TF-021): the SHA-256 of the live files at the paths, read in tx.
func (s *Store) LiveDigests(ctx context.Context, tx meta.Tx, repoID int64, paths []string) (map[string][]byte, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return nil, err
	}
	list, err := qs.ItemsAtPaths(ctx, q.ItemsAtPathsParams{RepoID: repoID, Paths: paths})
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(list))
	for _, it := range list {
		if len(it.BlobSha256) > 0 {
			out[it.Path] = it.BlobSha256
		}
	}
	return out, nil
}

// sameSigners reports whether the signatures were made by the keys, in their order.
func sameSigners(keys []string, sigs []rows.Signature) bool {
	if len(keys) == 0 || len(keys) != len(sigs) {
		return false
	}
	for i, k := range keys {
		if sigs[i].Fingerprint != k {
			return false
		}
	}
	return true
}

// ServedKey implements the port (R-TF-007, R-TF-021, Q-TF-55): the key a version's download answer names.
func (s *Store) ServedKey(ctx context.Context, repoID int64, name, ver, signedBy string) (rows.ServedKey, bool, error) {
	var out rows.ServedKey
	var found bool
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformServedKey(ctx, q.TerraformServedKeyParams{SignedBy: signedBy, RepoID: repoID, Name: name, Version: ver})
		if err == nil && len(list) > 0 {
			out, found = rows.ServedKey{Fingerprint: list[0].Fingerprint, PublicKey: list[0].PublicKey, Stored: list[0].Stored}, true
		}
		return err
	})
	return out, found, err
}

// StoredSignature implements the port (Q-TF-55): the stored signature of a version's SHA256SUMS by the key with the 64-bit ID, while the
// version is served.
func (s *Store) StoredSignature(ctx context.Context, repoID int64, name, ver, keyID string) ([]byte, bool, error) {
	var out []byte
	var found bool
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformStoredSignature(ctx, q.TerraformStoredSignatureParams{RepoID: repoID, Name: name, Version: ver, KeyID: keyID})
		if err == nil && len(list) > 0 {
			out, found = list[0], true
		}
		return err
	})
	return out, found, err
}

// Keys implements the port: the keys of a repository without their private part, the primary first, then the next key with the number
// of the provider versions it has not signed yet (R-TF-008, R-TF-021).
func (s *Store) Keys(ctx context.Context, repoID int64) ([]rows.SigningKey, error) {
	var out []rows.SigningKey
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformKeys(ctx, repoID)
		if err != nil {
			return err
		}
		out = make([]rows.SigningKey, 0, len(list))
		for _, r := range list {
			k := rows.SigningKey{
				Fingerprint: r.Fingerprint, Algorithm: int(r.Algorithm), Bits: int(r.Bits), KeyCreated: parseTime(r.KeyCreated), State: r.State,
				Origin: r.Origin, PublicKey: r.PublicKey, CreatedAt: parseTime(r.CreatedAt),
				PromotedAt: optionalTime(r.PromotedAt), RetiredAt: optionalTime(r.RetiredAt),
			}
			if k.State == rows.KeyNext {
				if k.Unsigned, err = qs.TerraformUnsignedCount(ctx, q.TerraformUnsignedCountParams{RepoID: repoID, Fingerprint: k.Fingerprint}); err != nil {
					return err
				}
			}
			out = append(out, k)
		}
		return nil
	})
	return out, err
}

// optionalTime reads a time of the statements' text form that may be absent.
func optionalTime(text string) *time.Time {
	if text == "" {
		return nil
	}
	t := parseTime(text)
	return &t
}

// RecordPublished implements the port: package.published of a publish in its transaction (R-TF-004, R-TF-006), the files at their
// stored paths with their SHA-256 and size, with the guards of a first version (audit.PublishGuards: the auto claim's outcome, an
// undetermined shadowing check); and repository.remote_package_shadowed when the first version shadows a remote member's name on the
// strength of manage (R-REPO-048, R-TF-020).
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, p rows.Published) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	repo, err := lookupRepo(ctx, qs, p.RepoID)
	if err != nil {
		return err
	}
	files := make([]audit.PublishedFile, 0, len(p.Files))
	for _, f := range p.Files {
		files = append(files, audit.File(f.Path, f.SHA256, f.Size))
	}
	details := audit.Published{Package: p.Package, Version: p.Version, Files: files, Format: "terraform", CopiedFrom: p.CopiedFrom}
	details.Guards(p.Claim, p.ShadowUndetermined)
	subject := audit.Subject{Kind: "package", Name: repo.Ref + "/" + p.Package}
	if err := s.record(ctx, tx, audit.Event{
		Type: audit.EventPackagePublished, Outcome: audit.Success, Actor: s.actorOf(ctx, p.Actor),
		Subject: subject, Repository: repo.Ref, Project: repo.Project,
	}, details); err != nil || len(p.Shadowed) == 0 {
		return err
	}
	exposure := make([]map[string]string, len(p.Shadowed))
	for i, x := range p.Shadowed {
		exposure[i] = map[string]string{"virtual": x.Virtual, "remote": x.Remote}
	}
	return s.record(ctx, tx, audit.Event{
		Type: audit.EventRepositoryRemotePackageShadowed, Outcome: audit.Success, Actor: s.actorOf(ctx, p.Actor),
		Subject: subject, Repository: repo.Ref, Project: repo.Project,
	}, map[string]any{"package": p.Package, "exposure": exposure})
}

// record writes an event in tx with its details; without a recorder (a tool that composes no audit) it writes none.
func (s *Store) record(ctx context.Context, tx meta.Tx, ev audit.Event, details any) error {
	if s.o.Recorder == nil {
		return nil
	}
	var raw []byte
	var err error
	if p, ok := details.(audit.Published); ok {
		raw, err = p.Data()
	} else {
		raw, err = json.Marshal(details)
	}
	if err != nil {
		return err
	}
	ev.Details = raw
	if s.o.Source != nil {
		ev.Source = s.o.Source(ctx)
	}
	return s.o.Recorder.RecordTx(ctx, tx, ev)
}

// actorID is the id of the request's actor, "" outside a request.
func (s *Store) actorID(ctx context.Context) string {
	if s.o.Actor == nil {
		return ""
	}
	return s.o.Actor(ctx).ID
}

// actorOf describes the actor of an event by the principal's id: the actor of the request when it is that principal, else a user with
// that id, else the system.
func (s *Store) actorOf(ctx context.Context, id string) audit.Actor {
	if s.o.Actor != nil {
		if a := s.o.Actor(ctx); a.Kind != "" && (id == "" || a.ID == id) {
			return a
		}
	}
	if id == "" || id == nobody {
		return audit.Actor{Kind: "system", Name: "terraform"}
	}
	return audit.Actor{Kind: "user", ID: id}
}

// nobody is the principal the format records for a commit without one.
const nobody = "00000000-0000-0000-0000-000000000000"

func (s *Store) ring() (*secrets.KeyRing, error) {
	if s.o.Ring == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "terraform: the signing keys need the stored-secret key ring")
	}
	return s.o.Ring, nil
}

// repoRef is the repository of a key or an event: its id, its project and its reference "<project>/<key>".
type repoRef struct {
	ID           int64
	Project, Ref string
}

func lookupRepo(ctx context.Context, qs *q.Queries, repoID int64) (repoRef, error) {
	list, err := qs.TerraformRepoRef(ctx, repoID)
	if err != nil {
		return repoRef{}, err
	}
	if len(list) == 0 {
		return repoRef{}, errs.E(errs.NotFound, errs.CodeNotFound, "The repository does not exist.")
	}
	return repoRef{ID: list[0].ID, Project: list[0].Project, Ref: list[0].Ref}, nil
}

func dbNow(ctx context.Context, qs *q.Queries) (time.Time, error) {
	text, err := qs.TerraformNowText(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, text)
}

// stamp renders a time for a statement that casts it to timestamptz.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// parseTime reads a time of the statements' text form; the empty string or a malformed one is no time.
func parseTime(text string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// uuidOrEmpty keeps an actor id for a uuid column: the empty string is no actor, anything that is no uuid is none as well.
func uuidOrEmpty(id string) string {
	if _, err := uuid.Parse(id); err != nil || id == nobody {
		return ""
	}
	return id
}
