//go:build integration

package helmlocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// index is what a test reads of an index.yaml: the versions by chart, and serverInfo.
type index struct {
	Entries map[string][]struct {
		Version string `yaml:"version"`
		Digest  string `yaml:"digest"`
	} `yaml:"entries"`
	ServerInfo struct {
		ContextPath string `yaml:"contextPath"`
	} `yaml:"serverInfo"`
}

// getIndex reads the index on a replica as a reader with any headers.
func (e *env) getIndex(r *testenv.Replica, token string, hdr ...string) (testenv.Answer, index) {
	e.t.Helper()
	a := e.st.Do(r, http.MethodGet, base+"index.yaml", token, nil, hdr...)
	var ix index
	if a.Status == http.StatusOK {
		if err := yaml.Unmarshal(a.Body, &ix); err != nil {
			e.t.Fatalf("the index does not read: %v\n%s", err, a.Body)
		}
	}
	return a, ix
}

// TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository: the empty repository's index; an upload on one replica, then the index on another
// lists it with its digest, the repository's contextPath and the headers of R-HELM-006; its ETag answers 304; a reader whose grant excludes
// charts/secret/ does not see that chart; a reader whose grant names nginx alone reads an index of nginx with its own validator, which a
// new version of secret does not move; a delete through the chart repository API drops the version on the other replica (R-HELM-006,
// R-HELM-007, R-HELM-012, Q-HELM-43). Two replicas, about fifteen requests of archives below 600 bytes.
func TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository(t *testing.T) {
	e := newEnv(t)
	other := e.st.Start(t, testenv.ReplicaOptions{Name: "web-2", Role: "web"})

	a, ix := e.getIndex(other, e.tokC)
	if a.Status != http.StatusOK || len(ix.Entries) != 0 || !bytes.Contains(a.Body, []byte("entries: {}")) {
		t.Fatalf("the empty index: %d %s", a.Status, a.Body)
	}

	nginx := chart(t, "nginx", "1.0.0", "a")
	wantSaved(t, e.push(e.tokA, "", "nginx-1.0.0.tgz", nginx))
	wantSaved(t, e.push(e.tokA, "", "secret-0.1.0.tgz", chart(t, "secret", "0.1.0", "b")))
	a, ix = e.getIndex(other, e.tokC)
	sum := sha256.Sum256(nginx)
	if a.Status != http.StatusOK || len(ix.Entries["nginx"]) != 1 || ix.Entries["nginx"][0].Digest != hex.EncodeToString(sum[:]) ||
		len(ix.Entries["secret"]) != 1 {
		t.Fatalf("the index on the other replica after the uploads: %d %s", a.Status, a.Body)
	}
	if ix.ServerInfo.ContextPath != strings.TrimSuffix(base, "/") {
		t.Errorf("serverInfo.contextPath is %q, want %q", ix.ServerInfo.ContextPath, strings.TrimSuffix(base, "/"))
	}
	etag := a.Header.Get("ETag")
	if a.Header.Get("Content-Type") != "application/yaml" || a.Header.Get("Cache-Control") != "private, max-age=0, must-revalidate" ||
		etag == "" || a.Header.Get("Last-Modified") == "" {
		t.Errorf("the index's headers: %v", a.Header)
	}
	if a, _ := e.getIndex(other, e.tokC, "If-None-Match", etag); a.Status != http.StatusNotModified || a.Header.Get("ETag") != etag {
		t.Errorf("If-None-Match of the ETag: %d %q", a.Status, a.Header.Get("ETag"))
	}

	if a, ix := e.getIndex(e.r, e.tokD); a.Status != http.StatusOK || len(ix.Entries["nginx"]) != 1 || len(ix.Entries["secret"]) != 0 {
		t.Errorf("the index of a reader whose grant excludes charts/secret/: %d %s", a.Status, a.Body)
	}

	// erin's grant names the chart nginx: the index lists it and nothing of secret, after carol's rendering was kept on the replica, and
	// its validator is erin's own on both replicas; a new version of secret moves carol's ETag and not erin's (Q-HELM-43, Q-HELM-44).
	a, ix = e.getIndex(other, e.tokE)
	narrow := a.Header.Get("ETag")
	if a.Status != http.StatusOK || len(ix.Entries) != 1 || len(ix.Entries["nginx"]) != 1 || bytes.Contains(a.Body, []byte("secret")) ||
		narrow == etag {
		t.Fatalf("the index of a reader of nginx: %d, ETag %q (carol's %q)\n%s", a.Status, narrow, etag, a.Body)
	}
	if a, _ := e.getIndex(e.r, e.tokE, "If-None-Match", narrow); a.Status != http.StatusNotModified {
		t.Errorf("erin's ETag on the other replica: %d, want 304", a.Status)
	}
	wantSaved(t, e.push(e.tokA, "", "secret-0.2.0.tgz", chart(t, "secret", "0.2.0", "c")))
	if a, _ := e.getIndex(other, e.tokC, "If-None-Match", etag); a.Status != http.StatusOK {
		t.Errorf("carol's index after a new version of secret: %d, want 200", a.Status)
	}
	if a, _ := e.getIndex(other, e.tokE, "If-None-Match", narrow); a.Status != http.StatusNotModified {
		t.Errorf("erin's index after a new version of secret: %d, want 304", a.Status)
	}
	if a, ix := e.getIndex(e.r, e.tokC); len(ix.Entries["secret"]) != 2 {
		t.Errorf("carol's index after erin's: %d %s", a.Status, a.Body)
	}

	del := e.send(http.MethodDelete, base+"api/charts/nginx/1.0.0", e.tokA, "", nil, false)
	if del.Status != http.StatusOK || string(del.Body) != `{"deleted":true}` {
		t.Fatalf("the delete: %d %s", del.Status, del.Body)
	}
	a, ix = e.getIndex(other, e.tokC, "If-None-Match", etag)
	if a.Status != http.StatusOK || len(ix.Entries["nginx"]) != 0 || len(ix.Entries["secret"]) != 2 {
		t.Fatalf("the index on the other replica after the delete: %d %s", a.Status, a.Body)
	}
}

// TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified: the committed fixture's archive and its .prov uploaded in the plugin's form
// are stored and served with their headers, a Range of the archive is served, a version without a .prov answers 404; the worker checks
// the .prov against an OpenPGP anchor of the fixture's public key and the signature is valid; a .prov naming another digest is 400;
// DELETE api/charts takes the archive and its .prov (R-HELM-008, R-HELM-009, R-HELM-012, R-HELM-023). Two replicas (one worker), a
// 211-byte archive and its 556-byte .prov.
func TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified(t *testing.T) {
	e := newEnv(t)
	e.st.Exec(`UPDATE storage_settings SET trash_enabled = false WHERE id = 1`) // the delete leaves the tombstone of a permanent removal; the trash keeps the version (storage.md R-STOR-022)
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", Env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}})
	read := func(name string) []byte {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	archive, prov, public := read("signed-0.1.0.tgz"), read("signed-0.1.0.tgz.prov"), read("publisher.asc")

	anchor, _ := json.Marshal(map[string]any{"key": "chart-publisher", "title": "Chart publisher", "kind": "openpgp", "openpgp": map[string]string{"keys": string(public)}})
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/signatures/anchors", e.tokAdmin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}

	other := chart(t, "other", "1.0.0", "x")
	ct, body := formTwo(t, "other-1.0.0.tgz", other, prov)
	wantError(t, e.send(http.MethodPost, base+"api/charts", e.tokA, ct, body, true), http.StatusBadRequest, "signs signed-0.1.0.tgz")

	ct, body = formTwo(t, "signed-0.1.0.tgz", archive, prov)
	wantSaved(t, e.send(http.MethodPost, base+"api/charts", e.tokA, ct, body, true))

	a := e.send(http.MethodGet, base+"charts/signed/signed-0.1.0.tgz.prov", e.tokC, "", nil, false)
	if a.Status != http.StatusOK || !bytes.Equal(a.Body, prov) || a.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
		a.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" || a.Header.Get("ETag") == "" {
		t.Fatalf("the .prov reads back %d, %d bytes, %v", a.Status, len(a.Body), a.Header)
	}
	if a := e.st.Do(e.r, http.MethodGet, base+"charts/signed/signed-0.1.0.tgz", e.tokC, nil, "Range", "bytes=0-9"); a.Status != http.StatusPartialContent ||
		!bytes.Equal(a.Body, archive[:10]) {
		t.Errorf("a Range of the archive: %d, %d bytes", a.Status, len(a.Body))
	}
	wantSaved(t, e.push(e.tokA, "", "plain-1.0.0.tgz", chart(t, "plain", "1.0.0", "y")))
	wantError(t, e.send(http.MethodGet, base+"charts/plain/plain-1.0.0.tgz.prov", e.tokC, "", nil, false), http.StatusNotFound, errs.DetailNotFound)

	sum := sha256.Sum256(archive)
	state := ""
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && state != "valid"; time.Sleep(200 * time.Millisecond) {
		state = e.st.Text(`SELECT coalesce((SELECT string_agg(state, ',') FROM signatures WHERE subject_sha256 = $1), '')`, sum[:])
	}
	if state != "valid" {
		t.Fatalf("the .prov's signature is %q, want valid", state)
	}

	del := e.send(http.MethodDelete, base+"api/charts/signed/0.1.0", e.tokA, "", nil, false)
	if del.Status != http.StatusOK {
		t.Fatalf("the delete: %d %s", del.Status, del.Body)
	}
	for _, p := range []string{"charts/signed/signed-0.1.0.tgz", "charts/signed/signed-0.1.0.tgz.prov"} {
		if a := e.send(http.MethodGet, base+p, e.tokC, "", nil, false); a.Status != http.StatusNotFound {
			t.Errorf("%s after the delete: %d", p, a.Status)
		}
	}
	if e.row("signed", "0.1.0") != "deleted" {
		t.Errorf("the version's row is %q after the delete, want its tombstone", e.row("signed", "0.1.0"))
	}
}

// formTwo is the push plugin's form with an archive and its provenance file (helm cm-push --sign).
func formTwo(t *testing.T, filename string, archive, prov []byte) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range []struct {
		field, file string
		data        []byte
	}{{"chart", filename, archive}, {"prov", filename + ".prov", prov}} {
		pw, err := w.CreateFormFile(p.field, p.file)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = pw.Write(p.data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), b.Bytes()
}
