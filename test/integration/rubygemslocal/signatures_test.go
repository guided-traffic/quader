//go:build integration

package rubygemslocal

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_GEMS_027_ASignedGemIsJudgedByAnAnchorOfItsKey: a gem signed as gem build signs it with gem cert's key and certificate, pushed to a
// local repository, names its signature, which the worker checks as gem-x509 and the trust step finds known to a public-key anchor of the
// signer's key; the version's signatures read Verified · internal (R-GEMS-027, signatures.md R-SIG-002). Integration, about 1 s beside
// the stack's start, a gem of 5 KB signed with a key made in the test.
func TestR_GEMS_027_ASignedGemIsJudgedByAnAnchorOfItsKey(t *testing.T) {
	e := newEnv(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := gemtest.Certificate(key, "release@example.com", false, nil, nil)
	s := gemtest.Spec{Name: "acme-signed", Version: "1.0.0"}
	status(t, e.push(e.tokA, gemtest.Signed(s, gemtest.Signing{Key: key, Chain: []string{cert}})), http.StatusOK, "")

	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	anchor, _ := json.Marshal(map[string]any{
		"key": "gem-release", "title": "Gem release key", "kind": "public-key",
		"publicKey": map[string]any{"keys": []map[string]string{{"pem": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}}},
	})
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/signatures/anchors", e.admin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}

	path := gemtest.Path(s)
	trust := `SELECT o.scheme || ' ' || s.state || ' ' || t.state || ' ' || a.key FROM signature_trust t
		JOIN signatures s ON s.id = t.signature_id JOIN signature_objects o ON o.sha256 = s.object_sha256
		JOIN signature_anchors a ON a.id = ANY(t.anchor_ids)
		JOIN items i ON i.blob_sha256 = s.subject_sha256 JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = $2 AND t.project_id IS NULL`
	testenv.WaitForExplained(t, "the gem's signature checked and trusted", 20*time.Second, func() bool {
		got, _ := e.st.TryText(trust, repo, path)
		return got == "gem-x509 valid internal gem-release"
	}, func() string { return e.st.SignatureDiagnosis(repo, path) })

	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("rubygems", "acme-signed")+"/versions/1.0.0/signatures?repository="+
		url.QueryEscape(project+"/"+repo), e.tokC, nil)
	var rep struct {
		Repositories []struct {
			State      string `json:"state"`
			Signatures []struct {
				Scheme string `json:"scheme"`
				Role   string `json:"role"`
			} `json:"signatures"`
		} `json:"repositories"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rep) != nil || len(rep.Repositories) != 1 {
		t.Fatalf("the version's signatures: %d %s", a.Status, a.Body)
	}
	if v := rep.Repositories[0]; v.State != "verified_internal" || len(v.Signatures) != 1 || v.Signatures[0].Scheme != "gem-x509" ||
		v.Signatures[0].Role != "publisher" {
		t.Fatalf("the version's signatures read %s", a.Body)
	}
}
