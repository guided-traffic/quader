package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	terraformdata "github.com/guided-traffic/quader/internal/formatdata/terraform"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/qname"
)

// The signing-key operations of the Terraform format (formats/terraform.md R-TF-008, R-TF-021). The permission of each is declared in
// api/openapi.yaml and enforced before the handler runs: `read` for the list, `manage` for every change. The handlers are thin: the data
// port (internal/formatdata/terraform) validates, seals, writes, records and queues the re-signing. No answer, error or log line holds a
// private key; the passphrase of an import is used once and not kept.

// TerraformKeyStore is the part of the Terraform data port the key operations use. The keys come without their private part; the data
// port is the only place that opens one, to sign.
type TerraformKeyStore interface {
	Keys(ctx context.Context, repoID int64) ([]rows.SigningKey, error)
	CreateNext(ctx context.Context, in terraformdata.NewKey) (rows.SigningKey, error)
	Resign(ctx context.Context, repoID int64, actor string) (jobs.Job, error)
	Promote(ctx context.Context, repoID int64, actor string) (rows.SigningKey, error)
	RetireNext(ctx context.Context, repoID int64, fingerprint, actor string) error
}

// terraformKeyTarget resolves the repository of a key operation: the data port, then the repository of the path. A repository that is
// not a local Terraform repository answers 422 not_applicable.
func (s *Server) terraformKeyTarget(w http.ResponseWriter, r *http.Request, project, repo, op string) (TerraformKeyStore, int64, bool) {
	store := s.o.TerraformKeys
	if store == nil || s.o.Repositories.Reader == nil {
		httpserver.Problem(w, r, unavailable("The Terraform signing keys"))
		return nil, 0, false
	}
	name := qname.Repo{Project: project, Key: repo}
	v, err := s.o.Repositories.Reader.ByName(r.Context(), name)
	if err == nil && (v.Format != "terraform" || string(v.Class) != "local") {
		err = errs.E(errs.Unprocessable, errs.CodeNotApplicable, "Only a local Terraform repository has a signing key; "+
			name.String()+" is a "+string(v.Class)+" "+v.Format+" repository.")
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, op))
		return nil, 0, false
	}
	return store, v.NumericID(), true
}

// ListTerraformSigningKeys implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys: the keys of a
// local Terraform repository, the primary first, then the next key, then the retired ones.
func (s *Server) ListTerraformSigningKeys(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	store, id, ok := s.terraformKeyTarget(w, r, projectKey, repoKey, "api.listTerraformSigningKeys")
	if !ok {
		return
	}
	list, err := store.Keys(r.Context(), id)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listTerraformSigningKeys"))
		return
	}
	out := gen.TerraformSigningKeyList{Keys: make([]gen.TerraformSigningKey, 0, len(list))}
	for _, k := range list {
		out.Keys = append(out.Keys, terraformKeyRep(k))
	}
	writeJSON(w, r, http.StatusOK, out)
}

// CreateTerraformSigningKey implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys: the next key,
// generated or imported, with the re-signing queued.
func (s *Server) CreateTerraformSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	store, id, ok := s.terraformKeyTarget(w, r, projectKey, repoKey, "api.createTerraformSigningKey")
	if !ok {
		return
	}
	var body gen.TerraformSigningKeyCreate
	if err := DecodeJSON(w, r, &body, s.bodyLimit()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	generate := body.Generate != nil && *body.Generate
	imported := body.PrivateKey != nil && strings.TrimSpace(*body.PrivateKey) != ""
	if generate == imported {
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeValidation, `Give either {"generate": true} or a "privateKey" to import, not both and not neither.`,
			errs.WithFields(errs.InvalidValue("/privateKey", errs.ReasonExactlyOne, "excludes generate, and one of the two is given"))))
		return
	}
	in := terraformdata.NewKey{RepoID: id, Generate: generate, Actor: terraformKeyActor(r)}
	if imported {
		in.Armored = []byte(*body.PrivateKey)
		if body.Passphrase != nil {
			in.Passphrase = []byte(*body.Passphrase)
		}
	}
	k, err := store.CreateNext(r.Context(), in)
	clear(in.Armored)
	clear(in.Passphrase)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.createTerraformSigningKey"))
		return
	}
	writeJSON(w, r, http.StatusCreated, terraformKeyRep(k))
}

// ResignTerraformSigningKey implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys/resign: the job
// terraform-resign, queued or the one that waits or runs.
func (s *Server) ResignTerraformSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	store, id, ok := s.terraformKeyTarget(w, r, projectKey, repoKey, "api.resignTerraformSigningKey")
	if !ok {
		return
	}
	job, err := store.Resign(r.Context(), id, terraformKeyActor(r))
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.resignTerraformSigningKey"))
		return
	}
	w.Header().Set("Location", jobLocation(r, job.ID))
	writeJSON(w, r, http.StatusAccepted, gen.JobReferenceEnvelope{Job: jobReference(job.ID, job.Kind, job.State)})
}

// PromoteTerraformSigningKey implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys/promote.
func (s *Server) PromoteTerraformSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	store, id, ok := s.terraformKeyTarget(w, r, projectKey, repoKey, "api.promoteTerraformSigningKey")
	if !ok {
		return
	}
	k, err := store.Promote(r.Context(), id, terraformKeyActor(r))
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.promoteTerraformSigningKey"))
		return
	}
	writeJSON(w, r, http.StatusOK, terraformKeyRep(k))
}

// RetireTerraformSigningKey implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys/{fingerprint}:
// it removes the next key; the primary key answers 409 terraform_key_state.
func (s *Server) RetireTerraformSigningKey(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, fingerprint gen.TerraformFingerprint) {
	store, id, ok := s.terraformKeyTarget(w, r, projectKey, repoKey, "api.retireTerraformSigningKey")
	if !ok {
		return
	}
	if err := store.RetireNext(r.Context(), id, fingerprint, terraformKeyActor(r)); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.retireTerraformSigningKey"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func terraformKeyActor(r *http.Request) string {
	return ActorFrom(httpcaller.PrincipalFrom(r.Context())).ID
}

// terraformKeyAlgorithm names an OpenPGP public-key algorithm number of a stored key; its table holds ECDSA and RSA alone.
func terraformKeyAlgorithm(algorithm int) gen.TerraformSigningKeyAlgorithm {
	if algorithm == int(openpgp.AlgorithmECDSA) {
		return "ecdsa"
	}
	return "rsa"
}

// terraformKeyRep is the answer's form of a key: the key ID is the last 16 digits of the v4 fingerprint (RFC 4880 12.2).
func terraformKeyRep(k rows.SigningKey) gen.TerraformSigningKey {
	keyID := ""
	if len(k.Fingerprint) == 40 {
		keyID = k.Fingerprint[24:]
	}
	out := gen.TerraformSigningKey{
		Fingerprint: k.Fingerprint, KeyId: keyID, Algorithm: terraformKeyAlgorithm(k.Algorithm), Bits: k.Bits,
		KeyCreatedAt: k.KeyCreated, State: gen.TerraformSigningKeyState(k.State), Origin: gen.TerraformSigningKeyOrigin(k.Origin),
		PublicKey: k.PublicKey, CreatedAt: k.CreatedAt, PromotedAt: k.PromotedAt, RetiredAt: k.RetiredAt,
	}
	if k.State == rows.KeyNext {
		out.UnsignedVersions = &k.Unsigned
	}
	return out
}
