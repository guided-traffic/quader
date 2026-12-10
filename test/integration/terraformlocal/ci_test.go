//go:build integration

package terraformlocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// TestR_TF_009_ACITokenReadsThroughTheGrant: the token a CI job gets from the exchange (ci-federation.md R-CI-007) is a token like any
// other on the bound host: it reads the version list and the download answer, and the archive is read through the grant
// X-Terraform-Get carries, without a credential, the way the clients fetch it (formats/terraform.md R-TF-009, endpoints.md R-EP-021).
// The token's grant names the CI token's ID, so the revocation at the end of the job ends it.
//
// Integration, area terraformlocal: one archive of about 300 bytes, an issuer double on the loopback; a few seconds with the replica's
// start.
func TestR_TF_009_ACITokenReadsThroughTheGrant(t *testing.T) {
	e := newEnvWith(t, envOptions{env: []string{
		// the issuer double of the CI token's test listens on the loopback address, which the egress policy denies by default
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.0/8"]`, "QUADER_CLUSTER_EPOCH_POLL_INTERVAL=300ms",
	}})
	tgz := fixture(t, "module.tar.gz")
	e.mustPublish("1.0.0", tgz)
	cit := e.moduleCIToken()
	if !strings.HasPrefix(cit, "qdr_cit_") {
		t.Fatalf("the exchange answered a token of another type")
	}

	if a := e.bound(http.MethodGet, base+"v1/modules/"+module+"/versions", cit); a.Status != http.StatusOK {
		t.Fatalf("the version list with the CI token: %d %s", a.Status, a.Body)
	}
	d := e.bound(http.MethodGet, base+"v1/modules/"+module+"/1.0.0/download", cit)
	u, err := url.Parse(d.Header.Get("X-Terraform-Get"))
	if d.Status != http.StatusNoContent || err != nil || u.Host != boundHost || u.Query().Get("qdr_sig") == "" {
		t.Fatalf("the download answer to the CI token: %d %q, want a URL on %s with a grant", d.Status, d.Header.Get("X-Terraform-Get"), boundHost)
	}
	if a := e.bound(http.MethodGet, u.RequestURI(), ""); a.Status != http.StatusOK || !bytes.Equal(a.Body, tgz) {
		t.Fatalf("the archive through the CI token's grant: %d, %d bytes, want the %d published", a.Status, len(a.Body), len(tgz))
	}

	// the job's last step (R-CI-017)
	if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/tokens/current", cit, nil); a.Status != http.StatusNoContent {
		t.Fatalf("the revocation of the CI token: %d %s", a.Status, a.Body)
	}
	waitFor(t, "the refusal of the revoked CI token's grant", 10*time.Second, func() bool {
		return e.bound(http.MethodGet, u.RequestURI(), "").Status == http.StatusUnauthorized
	})
}

// moduleCIToken is the token of a CI job: an issuer of the double of test/oidcstub, a mapping of the project that grants read on the
// repository, and the exchange of a subject token of the double.
func (e *env) moduleCIToken() string {
	t := e.t
	t.Helper()
	stub, err := oidcstub.New(oidcstub.Config{Audience: "http://quader.test"})
	if err != nil {
		t.Fatal(err)
	}
	run, ca, err := stub.StartSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	bundle := filepath.Join(t.TempDir(), "gitlab-ca.crt")
	if err := os.WriteFile(bundle, ca.CAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/ci/issuers", e.tokAdmin, map[string]any{
		"name": "gitlab-main", "kind": "gitlab", "issuer": stub.Issuer(), "publicIssuer": false, "caBundleRef": "file:" + bundle,
		"availableToProjects": true,
	}); a.Status != http.StatusCreated {
		t.Fatalf("issuer: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/ci/mappings", e.tokAdmin, map[string]any{
		"name": "provision", "priority": 100, "issuer": "gitlab-main",
		"match":  map[string]any{"all": []any{map[string]any{"claim": "project_id", "equals": "1234"}}},
		"grants": map[string]any{"inline": []any{map[string]any{"repositories": []string{repo}, "packages": map[string]any{"include": []string{"**"}}, "actions": []string{"read"}}}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("mapping: %d %s", a.Status, a.Body)
	}
	want := e.st.Number(`SELECT epoch FROM cluster_epoch WHERE area = $1`, cluster.AreaAuthz)
	eng, _ := e.r.App.Authorizer().(*authz.Engine)
	if eng == nil {
		t.Fatal("the replica has no grant index")
	}
	testenv.WaitFor(t, "the grant index at the epoch of the database", 10*time.Second, func() bool { return eng.Epoch() >= want })

	subject, err := stub.Mint(oidcstub.MintOptions{})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"grant_type": {ci.GrantTypeTokenExchange}, "subject_token_type": {ci.TokenTypeIDToken}, "subject_token": {subject}}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/auth/oidc/token", "", []byte(form.Encode()), "Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		Token string `json:"access_token"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.Token == "" {
		t.Fatalf("exchange: %d %s", a.Status, a.Body)
	}
	return tok.Token
}
