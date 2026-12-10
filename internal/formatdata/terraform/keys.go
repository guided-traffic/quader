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

// rsaAlgorithm is the OpenPGP public-key algorithm number of RSA, the one algorithm of a generated key (Q-TF-9).
const rsaAlgorithm = 1

// CreateFirstKey generates the primary signing key of a new local repository in the transaction that creates it (R-TF-008, R-REPO-009,
// Q-REPO-520): RSA 3072 bits, user ID "Quader <projectKey>/<repoKey>", created an hour before the transaction's time. The private key
// is sealed under the new row's id; the event terraform.signing_key.created names the fingerprint.
func (s *Store) CreateFirstKey(ctx context.Context, tx meta.Tx, repoID int64, ref string) error {
	ring, err := s.ring()
	if err != nil {
		return err
	}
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
	now, err := dbNow(ctx, qs)
	if err != nil {
		return err
	}
	created := now.Add(-keyLead)
	secret, public, fp, err := openpgp.GenerateRSA("Quader "+repo.Ref, created)
	if err != nil {
		return fmt.Errorf("terraform: generate the signing key: %w", err)
	}
	id := uuid.NewString()
	sealed, err := sealKey(ring, id, secret)
	clear(secret)
	if err != nil {
		return err
	}
	by := s.actorID(ctx)
	if err := qs.TerraformInsertKey(ctx, q.TerraformInsertKeyParams{
		ID: id, RepoID: repoID, Fingerprint: fp, Algorithm: rsaAlgorithm, Bits: openpgp.GeneratedRSABits,
		KeyCreated: stamp(created), State: rows.KeyPrimary, PublicKey: string(public), PrivateKey: sealed, CreatedBy: uuidOrEmpty(by),
	}); err != nil {
		return err
	}
	return s.record(ctx, tx, audit.Event{
		Type: audit.EventTerraformSigningKeyCreated, Outcome: audit.Success, Actor: s.actorOf(ctx, by),
		Subject:    audit.Subject{Kind: "repository", ID: fmt.Sprint(repo.ID), Name: repo.Ref},
		Repository: repo.Ref, Project: repo.Project,
	}, map[string]any{"fingerprint": fp, "state": rows.KeyPrimary, "algorithm": "rsa3072"})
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
	k, err := openpgp.ParseSecret(secret, nil, now, openpgp.Limits{})
	if err != nil {
		return nil, fmt.Errorf("terraform: parse the signing key: %w", err)
	}
	return k, nil
}

// Sign implements the port (R-TF-008): a binary detached signature of data (a rendered SHA256SUMS) with the repository's primary key,
// SHA-512, at the time of the call. The private key is opened for this one call and never leaves the package. A repository without a
// primary key answers 409: it was not created by the repository service, which generates one.
func (s *Store) Sign(ctx context.Context, repoID int64, data []byte) (rows.Signature, error) {
	ring, err := s.ring()
	if err != nil {
		return rows.Signature{}, err
	}
	var list []q.TerraformPrimaryKeySecretRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.TerraformPrimaryKeySecret(ctx, repoID)
		return err
	}); err != nil {
		return rows.Signature{}, err
	}
	if len(list) == 0 || list[0].PrivateKey == "" {
		return rows.Signature{}, errs.E(errs.Conflict, errs.CodeConflict,
			"The repository has no signing key, so a provider version cannot be signed. A repository created through the management API has one.")
	}
	now := time.Now()
	k, err := openKey(ring, list[0].ID, list[0].PrivateKey, now)
	if err != nil {
		return rows.Signature{}, err
	}
	sig, err := openpgp.DetachSignBinary(data, []*openpgp.Key{k}, now)
	if err != nil {
		return rows.Signature{}, fmt.Errorf("terraform: sign: %w", err)
	}
	return rows.Signature{Signature: sig, Fingerprint: list[0].Fingerprint}, nil
}

// PublicKey implements the port: the armored public key of one key of the repository; found is false for a fingerprint it does not hold.
func (s *Store) PublicKey(ctx context.Context, repoID int64, fingerprint string) (armored string, found bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformPublicKey(ctx, q.TerraformPublicKeyParams{RepoID: repoID, Fingerprint: fingerprint})
		if err == nil && len(list) > 0 {
			armored, found = list[0], true
		}
		return err
	})
	return armored, found, err
}

// Keys implements the port: the keys of a repository without their private part, the primary first (R-TF-008).
func (s *Store) Keys(ctx context.Context, repoID int64) ([]rows.SigningKey, error) {
	var list []q.TerraformKeysRow
	if err := s.read(ctx, nil, func(qs *q.Queries) (err error) {
		list, err = qs.TerraformKeys(ctx, repoID)
		return err
	}); err != nil {
		return nil, err
	}
	out := make([]rows.SigningKey, 0, len(list))
	for _, r := range list {
		out = append(out, rows.SigningKey{
			Fingerprint: r.Fingerprint, Algorithm: int(r.Algorithm), Bits: int(r.Bits), KeyCreated: parseTime(r.KeyCreated), State: r.State,
			PublicKey: r.PublicKey, CreatedAt: parseTime(r.CreatedAt),
		})
	}
	return out, nil
}

// RecordPublished implements the port: package.published of a publish in its transaction (R-TF-004, R-TF-006), the files at their
// stored paths with their SHA-256 and size.
func (s *Store) RecordPublished(ctx context.Context, tx meta.Tx, p rows.Published) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	repo, err := lookupRepo(ctx, qs, p.RepoID)
	if err != nil {
		return err
	}
	files := make([]map[string]any, 0, len(p.Files))
	for _, f := range p.Files {
		files = append(files, map[string]any{"path": f.Path, "sha256": fmt.Sprintf("%x", f.SHA256), "size": f.Size})
	}
	return s.record(ctx, tx, audit.Event{
		Type: audit.EventPackagePublished, Outcome: audit.Success, Actor: s.actorOf(ctx, p.Actor),
		Subject:    audit.Subject{Kind: "package", Name: repo.Ref + "/" + p.Package},
		Repository: repo.Ref, Project: repo.Project,
	}, map[string]any{"package": p.Package, "version": p.Version, "files": files, "format": "terraform"})
}

// record writes an event in tx with its details; without a recorder (a tool that composes no audit) it writes none.
func (s *Store) record(ctx context.Context, tx meta.Tx, ev audit.Event, details map[string]any) error {
	if s.o.Recorder == nil {
		return nil
	}
	raw, err := json.Marshal(details)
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
