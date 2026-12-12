package sigstore

import (
	"testing"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
)

// TestR_SIG_080_AGitHubEnterpriseCloudIssuerNamesGitHubComRepositories: an enterprise of GitHub Enterprise Cloud issues its jobs' tokens
// as https://token.actions.githubusercontent.com/<slug>, and its repositories are github.com's; the statement an upload of such a job
// carries (claims.issuer, R-SIG-082) holds the certificate to github.com, and a certificate of another enterprise's issuer differs.
// Unit, milliseconds, attestations of the virtual Sigstore made in the test.
func TestR_SIG_080_AGitHubEnterpriseCloudIssuerNamesGitHubComRepositories(t *testing.T) {
	v := newVirtual(t)
	const enterprise = "https://token.actions.githubusercontent.com/acme-corp"
	statement := `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":{"issuer":"` + enterprise + `"}}`
	id := sigstoretest.GitHub("acme/tools", "release.yml", "push")
	id.Issuer = enterprise
	wantState(t, check(t, v.attestation(t, id, nil, statement)), signatures.StateValid, "")

	other := id
	other.Issuer = "https://token.actions.githubusercontent.com/other-corp"
	wantState(t, check(t, v.attestation(t, other, nil, statement)), signatures.StateInvalid, signatures.ReasonPublisherMismatch)
}
