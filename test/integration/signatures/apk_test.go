//go:build integration

package signatures

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_APK_024_AnAlpinePackageReadsVerifiedPublicUnderTheShippedAnchor: Alpine's libjpeg-9f-r0.apk, uploaded to a local apk
// repository, names its signature member, which the worker checks as apk-rsa and the trust step finds known to the shipped anchor
// alpine-keys; the version's signatures read Verified · public (formats/alpine.md R-APK-024, signatures.md R-SIG-017). Integration, about
// 1 s beside the stack's start, the real package of 1,268 bytes.
func TestR_APK_024_AnAlpinePackageReadsVerifiedPublicUnderTheShippedAnchor(t *testing.T) {
	const repo = "alpine-local"
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigapk", Env: []string{
		"QUADER_VULNERABILITIES_SOURCES_OSV_MODE=off", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	alice := st.User("alice")
	st.Repository(repo, "local", "apk", "")
	st.Policy("apk-writers", []string{"read", "deploy"}, []string{repo}, alice)
	tok := st.Token(alice, scope.Default())
	r := st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "all"})
	// quader migrate applies the release's shipped anchors, alpine-keys among them (R-SIG-017).
	if err := st.DeclareWith(func(*config.Config) {}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	body, err := os.ReadFile("../../../internal/formats/apk/apkfile/testdata/libjpeg-9f-r0.apk")
	if err != nil {
		t.Fatal(err)
	}
	const path = "v3.25/main/x86_64/libjpeg-9f-r0.apk"
	if a := st.Do(r, http.MethodPut, "/api/apk/"+testenv.DefaultProject+"/"+repo+"/"+path, tok, body,
		"Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
		t.Fatalf("the upload: %d %s", a.Status, a.Body)
	}

	trust := `SELECT o.scheme || ' ' || s.state || ' ' || t.state || ' ' || a.key FROM signature_trust t
		JOIN signatures s ON s.id = t.signature_id JOIN signature_objects o ON o.sha256 = s.object_sha256
		JOIN signature_anchors a ON a.id = ANY(t.anchor_ids)
		JOIN items i ON i.blob_sha256 = s.subject_sha256 JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path = $2 AND t.project_id IS NULL`
	testenv.WaitForExplained(t, "the package's signature checked and trusted", 20*time.Second, func() bool {
		got, _ := st.TryText(trust, repo, path)
		return got == "apk-rsa valid public alpine-keys"
	}, func() string { return st.SignatureDiagnosis(repo, path) })

	a := st.Do(r, http.MethodGet, "/api/v1/packages/"+view.ID("apk", "libjpeg")+"/versions/9f-r0/signatures?repository="+
		url.QueryEscape(testenv.DefaultProject+"/"+repo), tok, nil)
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
	if v := rep.Repositories[0]; v.State != "verified_public" || len(v.Signatures) != 1 || v.Signatures[0].Scheme != "apk-rsa" ||
		v.Signatures[0].Role != "publisher" {
		t.Fatalf("the version's signatures read %s", a.Body)
	}
}
