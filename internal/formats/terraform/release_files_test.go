package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// repoRoot is the checkout this package lives in.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// releaseFiles runs hack/release/terraform-provider.sh for the tag and platforms with a stand-in executable of a few bytes, and
// returns the directory it wrote and its files by name.
func releaseFiles(t *testing.T, tag string, platforms ...string) (string, map[string][]byte) {
	t.Helper()
	tmp := t.TempDir()
	standIn := filepath.Join(tmp, "stand-in")
	if err := os.WriteFile(standIn, []byte("#!/bin/sh\necho the provider\n"), 0o755); err != nil { //nolint:gosec // G306: an executable
		t.Fatal(err)
	}
	out := filepath.Join(tmp, "out")
	script := filepath.Join(repoRoot(t), "hack/release/terraform-provider.sh")
	cmd := exec.CommandContext(t.Context(), "bash", append([]string{script, tag, out}, platforms...)...) //nolint:gosec // G204: the test's own script
	cmd.Env = append(os.Environ(), "QUADER_PROVIDER_STAND_IN="+standIn, "SOURCE_DATE_EPOCH=1765400000")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the release script: %v\n%s", err, b)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		files[e.Name()] = readFile(t, filepath.Join(out, e.Name()))
	}
	return out, files
}

// installation stands in for GitHub's ID-token endpoint and for the owner's installation over TLS: the token exchange, the
// upload, which the Terraform format's own handler answers, and the revoke. It records what the publish asked of it.
type installation struct {
	srv      *httptest.Server
	caFile   string
	mu       sync.Mutex
	requests int
	uploads  []int
	revoked  int
}

func newInstallation(t *testing.T, h *formattest.Host) *installation {
	t.Helper()
	in := &installation{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /id-token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "bearer request-token" || r.URL.Query().Get("audience") != in.srv.URL {
			http.Error(w, "not this request token or audience", http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, `{"value":"id-token"}`)
	})
	mux.HandleFunc("POST /api/v1/auth/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:token-exchange" ||
			r.PostForm.Get("subject_token_type") != "urn:ietf:params:oauth:token-type:id_token" || r.PostForm.Get("subject_token") != "id-token" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"invalid_request","requestId":"r1"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"ci-token","token_type":"Bearer"}`)
	})
	mux.HandleFunc("PUT /api/terraform/tf/tf-local/upload/providers/quader/quader/{version}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ci-token" {
			http.Error(w, "not the CI token", http.StatusUnauthorized)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := h.Serve(r.Context(), http.MethodPut, "upload/providers/quader/quader/"+r.PathValue("version"), bytes.NewReader(body), false,
			func(q *http.Request) {
				q.ContentLength = int64(len(body))
				q.Header.Set("Content-Type", r.Header.Get("Content-Type"))
			})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		in.mu.Lock()
		in.uploads = append(in.uploads, res.Code)
		in.mu.Unlock()
		w.WriteHeader(res.Code)
		_, _ = w.Write(res.Body.Bytes())
	})
	mux.HandleFunc("DELETE /api/v1/tokens/current", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer ci-token" {
			in.mu.Lock()
			in.revoked++
			in.mu.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	in.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in.mu.Lock()
		in.requests++
		in.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(in.srv.Close)
	in.caFile = filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(in.caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: in.srv.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return in
}

// publish runs hack/release/terraform-provider-publish.sh as the release job does, against the stand-in, with the repository
// variables given (none, both).
func (in *installation) publish(t *testing.T, dir, tag string, variables bool) string {
	t.Helper()
	script := filepath.Join(repoRoot(t), "hack/release/terraform-provider-publish.sh")
	cmd := exec.CommandContext(t.Context(), "bash", script, dir, tag) //nolint:gosec // G204: the test's own script
	cmd.Env = append(os.Environ(), "CURL_CA_BUNDLE="+in.caFile, "SSL_CERT_FILE="+in.caFile,
		"ACTIONS_ID_TOKEN_REQUEST_URL="+in.srv.URL+"/id-token?api-version=2.0", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=request-token",
		"QUADER_URL=", "QUADER_TERRAFORM_REPOSITORY=")
	if variables {
		cmd.Env = append(cmd.Env, "QUADER_URL="+in.srv.URL+"/", "QUADER_TERRAFORM_REPOSITORY=tf/tf-local")
	}
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the publish script: %v\n%s", err, b)
	}
	return string(b)
}

func needTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
}

// TestR_TFP_002_TheReleaseFilesAreWhatTheUploadAccepts: the release script's files of a tag, with a stand-in executable for two
// platforms, are what the Terraform format's upload takes when the publish script sends them: the zips and their executable's name,
// the manifest's protocol 6.0 and the release's own SHA256SUMS, which the upload compares with the bytes it received. The publish
// exchanges the job's ID token, whose audience is the installation's URL, for a CI token, uploads with it and revokes it.
// Quader's SHA256SUMS of the version names each zip with the hash the release wrote. The script run again gives the same bytes,
// and the upload answers them with 200, so a release job that runs again is safe. About half a second: two runs of each script
// against a TLS stand-in in process, files of a few hundred bytes, no build of the provider.
func TestR_TFP_002_TheReleaseFilesAreWhatTheUploadAccepts(t *testing.T) {
	needTools(t, "bash", "curl", "jq")
	dir, files := releaseFiles(t, "v0.250.0", "linux_amd64", "windows_amd64")
	const prefix = "terraform-provider-quader_0.250.0_"
	want := []string{prefix + "SHA256SUMS", prefix + "linux_amd64.zip", prefix + "manifest.json", prefix + "windows_amd64.zip"}
	got := make([]string, 0, len(files))
	for n := range files {
		got = append(got, n)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("the release files %v, want %v (no signature: the installation signs, Q-TFP-35)", got, want)
	}

	h := formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Grants: grantOf{}})
	in := newInstallation(t, h)
	log := in.publish(t, dir, "v0.250.0", true)
	if !slices.Equal(in.uploads, []int{http.StatusCreated}) || in.revoked != 1 || !strings.Contains(log, "Terraform provider published") {
		t.Fatalf("the uploads %v, revoked %d, the log:\n%s", in.uploads, in.revoked, log)
	}

	served, err := h.Serve(context.Background(), http.MethodGet, "v1/"+ProviderFilePath("quader/quader", "0.250.0", prefix+"SHA256SUMS"), nil, false)
	if err != nil || served.Code != http.StatusOK {
		t.Fatalf("Quader's SHA256SUMS: %v %d", err, served.Code)
	}
	lines := strings.Split(strings.TrimSuffix(served.Body.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Errorf("Quader's SHA256SUMS %q, want a line per zip", served.Body.String())
	}
	for _, line := range lines {
		name := line[strings.LastIndex(line, " ")+1:]
		sum := sha256.Sum256(files[name])
		if !strings.Contains(string(files[prefix+"SHA256SUMS"]), line+"\n") || !strings.HasPrefix(line, hex.EncodeToString(sum[:])) {
			t.Errorf("Quader's line %q is not the release's", line)
		}
	}
	var manifest struct {
		Metadata struct {
			Protocols []string `json:"protocol_versions"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(files[prefix+"manifest.json"], &manifest); err != nil || !slices.Equal(manifest.Metadata.Protocols, []string{"6.0"}) {
		t.Errorf("the manifest %s: %v", files[prefix+"manifest.json"], err)
	}

	againDir, again := releaseFiles(t, "v0.250.0", "linux_amd64", "windows_amd64")
	for n, b := range files {
		if !bytes.Equal(again[n], b) {
			t.Errorf("%s differs between two runs of the script", n)
		}
	}
	in.publish(t, againDir, "v0.250.0", true)
	if !slices.Equal(in.uploads, []int{http.StatusCreated, http.StatusOK}) || in.revoked != 2 {
		t.Errorf("the second publish: uploads %v, revoked %d", in.uploads, in.revoked)
	}
}

// TestR_TFP_002_WithoutTheVariablesThePublishSendsNothing: without the repository variables the publish says so in the job's log
// and asks neither GitHub nor an installation for anything (Q-TFP-36). Milliseconds, no files beyond a stand-in release.
func TestR_TFP_002_WithoutTheVariablesThePublishSendsNothing(t *testing.T) {
	needTools(t, "bash", "curl", "jq")
	dir, _ := releaseFiles(t, "v0.250.0", "linux_amd64")
	in := newInstallation(t, formattest.NewHost(Format{}, formattest.HostOptions{Data: newMem(), RepoKey: "tf-local", Resolver: noShadow{}, Grants: grantOf{}}))
	log := in.publish(t, dir, "v0.250.0", false)
	if !strings.Contains(log, "::notice title=Terraform provider not published::") || in.requests != 0 {
		t.Errorf("%d requests, the log:\n%s", in.requests, log)
	}
}
