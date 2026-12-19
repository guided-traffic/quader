//go:build integration

package huggingfacelocal

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HF_045_ALocalDatasetIsWrittenBesideTheModelOfItsID: beside the model acme/tiny a writer creates the dataset of the same ID, whose
// create answers the dataset's URL; a text file inline and a binary of 1 KiB by LFS are committed to it, the batch's URLs and the commit's
// URL below the dataset's address; the recorded xorb and shard are posted into the casUrl of the dataset's Xet write token, which the
// model's Xet token cannot reach, and committed; every file reads back by branch and by commit, the model holds none of them and the
// rows name the package datasets/acme/tiny; delete_repo with the type dataset removes the dataset and leaves the model
// (formats/huggingface.md R-HF-045, R-HF-041). Integration; 1 KiB by LFS, the recorded xorb of 51 KiB and shard of 1 KiB, two files of
// 185 KiB read back, about 3 s.
func TestR_HF_045_ALocalDatasetIsWrittenBesideTheModelOfItsID(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) testenv.Answer {
		t.Helper()
		return e.st.Do(e.r, method, path, token, body)
	}
	const dataset = "datasets/" + model
	api := base + "api/" + dataset
	model1 := map[string]any{"name": "tiny", "organization": "acme"}
	set := map[string]any{"name": "tiny", "organization": "acme", "type": "dataset"}
	if a := do(http.MethodPost, base+"api/repos/create", e.writer, model1); a.Status != http.StatusOK {
		t.Fatalf("create_repo of the model: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodPost, base+"api/models/"+model+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Add"}}`,
		fileLine("README.md", "# the model\n"))); a.Status != http.StatusOK {
		t.Fatalf("the model's commit: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodPost, base+"api/repos/create", e.writer, set); a.Status != http.StatusOK || !strings.HasSuffix(string(a.Body), base+dataset+`"}`) {
		t.Fatalf("create_repo of the dataset: %d %s", a.Status, a.Body)
	}

	// LFS: the batch, the granted PUT, verify and the commit, all at the dataset's addresses.
	blob := make([]byte, 1<<10)
	_, _ = rand.Read(blob)
	s := sha256.Sum256(blob)
	oid := hex.EncodeToString(s[:])
	a := do(http.MethodPost, base+dataset+".git/info/lfs/objects/batch", e.writer, map[string]any{
		"operation": "upload", "transfers": []string{"basic", "multipart"}, "hash_algo": "sha256", "ref": map[string]string{"name": "main"},
		"objects": []map[string]any{{"oid": oid, "size": len(blob)}},
	})
	var got struct {
		Objects []lfsEntry `json:"objects"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || len(got.Objects) != 1 || got.Objects[0].Actions == nil ||
		got.Objects[0].Actions.Upload == nil || got.Objects[0].Actions.Verify == nil {
		t.Fatalf("the dataset's batch: %d %s", a.Status, a.Body)
	}
	up, verify := got.Objects[0].Actions.Upload.Href, got.Objects[0].Actions.Verify.Href
	if !strings.Contains(up, base+dataset+".git/info/lfs/objects/") || !strings.Contains(verify, base+dataset+".git/info/lfs/objects/") {
		t.Errorf("the batch's URLs are not the dataset's: %s, %s", up, verify)
	}
	if a := do(http.MethodPut, requestURI(t, up), "", blob); a.Status != http.StatusOK {
		t.Fatalf("the object: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodPost, requestURI(t, verify), e.writer, map[string]any{"oid": oid, "size": len(blob)}); a.Status != http.StatusOK {
		t.Errorf("verify: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodPost, base+model+".git/info/lfs/objects/"+oid+"/"+strconv.Itoa(len(blob))+"/verify", e.writer,
		map[string]any{"oid": oid, "size": len(blob)}); a.Status != http.StatusNotFound {
		t.Errorf("the dataset's object verified for the model: %d, want 404", a.Status)
	}
	lfs := func(path, oid string, size int) string {
		return `{"key":"lfsFile","value":{"path":"` + path + `","algo":"sha256","oid":"` + oid + `","size":` + strconv.Itoa(size) + `}}`
	}
	a = do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Add the split","description":""}}`,
		fileLine("README.md", "# the dataset\n"), lfs("data/train.bin", oid, len(blob))))
	var c1 struct{ CommitOID, CommitURL string }
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &c1) != nil || !strings.HasSuffix(c1.CommitURL, dataset+"/commit/"+c1.CommitOID) {
		t.Fatalf("the dataset's LFS commit: %d %s", a.Status, a.Body)
	}

	// Xet: the dataset's write token names a casUrl below the dataset; the model's Xet token reaches no session of it.
	xetToken := func(path string) (string, string) {
		t.Helper()
		a := do(http.MethodGet, base+path+"/xet-write-token/main", e.writer, nil)
		var tok struct {
			AccessToken string `json:"accessToken"`
			CasURL      string `json:"casUrl"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.AccessToken == "" {
			t.Fatalf("the Xet write token of %s: %d %s", path, a.Status, a.Body)
		}
		u, err := url.Parse(tok.CasURL)
		if err != nil {
			t.Fatal(err)
		}
		return tok.AccessToken, u.EscapedPath() + "/"
	}
	tok, cas := xetToken("api/" + dataset)
	if !strings.Contains(cas, "/"+dataset+"/") {
		t.Errorf("the dataset's casUrl %s names no dataset", cas)
	}
	xorb := xetFixture(t, "two-files.xorb")
	modelTok, _ := xetToken("api/models/" + model)
	if a := do(http.MethodPost, cas+"v1/xorbs/default/"+xetXorb, modelTok, xorb); a.Status != http.StatusNotFound {
		t.Errorf("the model's Xet token in the dataset's session: %d, want 404", a.Status)
	}
	if a := do(http.MethodPost, cas+"v1/xorbs/default/"+xetXorb, tok, xorb); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"was_inserted":true`)) {
		t.Fatalf("the xorb: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodPost, cas+"v1/shards", tok, xetFixture(t, "two-files.shard")); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"result":1`)) {
		t.Fatalf("the shard: %d %s", a.Status, a.Body)
	}
	a = do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Add by Xet"}}`,
		lfs("data/samples.f32", xetSamples, 16384), lfs("data/notes.txt", xetNotes, 172160)))
	var c2 struct{ CommitOID string }
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &c2) != nil || len(c2.CommitOID) != 40 {
		t.Fatalf("the dataset's Xet commit: %d %s", a.Status, a.Body)
	}

	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	files := map[string]string{"README.md": sum([]byte("# the dataset\n")), "data/train.bin": oid, "data/samples.f32": xetSamples, "data/notes.txt": xetNotes}
	for path, want := range files {
		for _, rev := range []string{"main", c2.CommitOID} {
			if a := do(http.MethodGet, base+dataset+"/resolve/"+rev+"/"+path, e.token, nil); a.Status != http.StatusOK || sum(a.Body) != want ||
				a.Header.Get("X-Repo-Commit") != c2.CommitOID {
				t.Errorf("the dataset's %s at %s: %d %s, %d bytes", path, rev, a.Status, a.Header.Get("X-Repo-Commit"), len(a.Body))
			}
		}
		// The model holds its own README.md and none of the dataset's other files.
		status := http.StatusNotFound
		if path == "README.md" {
			status = http.StatusOK
		}
		if a := do(http.MethodGet, base+model+"/resolve/main/"+path, e.token, nil); a.Status != status || (status == http.StatusOK && string(a.Body) != "# the model\n") {
			t.Errorf("the model's %s: %d %q, want %d and the model's own", path, a.Status, a.Body, status)
		}
	}
	if a := do(http.MethodGet, base+dataset+"/resolve/"+c1.CommitOID+"/data/samples.f32", e.token, nil); a.Status != http.StatusNotFound {
		t.Errorf("a Xet file at the LFS commit before it: %d, want 404", a.Status)
	}
	// Each package has its first commit of create_repo (Q-HF-73) and its own: the dataset two, the model one.
	if n := e.st.Number(`SELECT count(*) FROM huggingface_commits WHERE package = $1`, dataset); n != 3 {
		t.Errorf("%d commit rows of the dataset, want 3", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM huggingface_commits WHERE package = $1`, model); n != 2 {
		t.Errorf("%d commit rows of the model, want 2", n)
	}

	if a := do(http.MethodDelete, base+"api/repos/delete", e.writer, set); a.Status != http.StatusOK {
		t.Fatalf("delete_repo of the dataset: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodGet, api, e.token, nil); a.Status != http.StatusNotFound || a.Header.Get("X-Error-Code") != "RepoNotFound" {
		t.Errorf("the dataset's info after delete_repo: %d %s, want 404 RepoNotFound", a.Status, a.Header.Get("X-Error-Code"))
	}
	if a := do(http.MethodGet, base+model+"/resolve/main/README.md", e.token, nil); a.Status != http.StatusOK || string(a.Body) != "# the model\n" {
		t.Errorf("the model after the dataset's delete_repo: %d %q", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM upload_sessions WHERE state NOT IN ('done', 'aborted')`); n != 0 {
		t.Errorf("%d upload sessions left live", n)
	}
}
