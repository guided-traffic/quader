package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// TerraformKeyStore is the part of the Terraform data port the signing-key read uses (formats/terraform.md R-TF-008). The keys come
// without their private part; the data port is the only place that opens one, to sign.
type TerraformKeyStore interface {
	Keys(ctx context.Context, repoID int64) ([]rows.SigningKey, error)
}

// ListTerraformSigningKeys implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys: the keys of a
// local Terraform repository, the primary first. The permission (read) is declared in api/openapi.yaml and enforced before the handler
// runs; a repository that is not a local Terraform repository answers 400 not_applicable.
func (s *Server) ListTerraformSigningKeys(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	store := s.o.TerraformKeys
	if store == nil || s.o.Repositories.Reader == nil {
		httpserver.Problem(w, r, unavailable("The Terraform signing keys"))
		return
	}
	name := qname.Repo{Project: projectKey, Key: repoKey}
	v, err := s.o.Repositories.Reader.ByName(r.Context(), name)
	if err == nil && (v.Format != "terraform" || string(v.Class) != "local") {
		err = errs.E(errs.Invalid, errs.CodeNotApplicable, "Only a local Terraform repository has a signing key; "+
			name.String()+" is a "+string(v.Class)+" "+v.Format+" repository.")
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listTerraformSigningKeys"))
		return
	}
	list, err := store.Keys(r.Context(), v.NumericID())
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

// terraformKeyRep is the answer's form of a key: the key ID is the last 16 digits of the v4 fingerprint (RFC 4880 12.2).
func terraformKeyRep(k rows.SigningKey) gen.TerraformSigningKey {
	keyID := ""
	if len(k.Fingerprint) == 40 {
		keyID = k.Fingerprint[24:]
	}
	return gen.TerraformSigningKey{
		Fingerprint: k.Fingerprint, KeyId: keyID, Algorithm: gen.TerraformSigningKeyAlgorithm("rsa"), Bits: k.Bits,
		KeyCreatedAt: k.KeyCreated, State: gen.TerraformSigningKeyState(k.State), PublicKey: k.PublicKey, CreatedAt: k.CreatedAt,
	}
}
