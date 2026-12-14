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
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// lfsEntry is an object of the batch's answer, as huggingface_hub reads it.
type lfsEntry struct {
	OID     string `json:"oid"`
	Size    int64  `json:"size"`
	Actions *struct {
		Upload *struct {
			Href   string            `json:"href"`
			Header map[string]string `json:"header"`
		} `json:"upload"`
		Verify *struct {
			Href string `json:"href"`
		} `json:"verify"`
	} `json:"actions"`
}

// TestR_HF_028_ObjectsAreUploadedByLFSAndCommitted: a writer's batch answers a basic object of 2 KiB with its URL and one of 5 MiB and
// 1 KiB with two parts of the least part size; the URLs carry the upload grant, so the object, its parts and the completion are sent
// without a credential, the second part before the first, and the same URL without its grant is 401; verify answers 200 with the token;
// a commit names both by lfsFile, links them and both read back whole; the batch then answers the stored object with no action
// (formats/huggingface.md R-HF-027, R-HF-028, R-HF-025). Integration; 2 KiB and 5 MiB and 1 KiB, about 2 s beside the stack's start.
func TestR_HF_028_ObjectsAreUploadedByLFSAndCommitted(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) testenv.Answer {
		t.Helper()
		return e.st.Do(e.r, method, path, token, body)
	}
	// granted is the path and query of a URL the batch answered: the grant travels in the query.
	granted := func(href string) string {
		t.Helper()
		u, err := url.Parse(href)
		if err != nil || u.Query().Get("qdr_sig") == "" {
			t.Fatalf("the URL %q carries no upload grant", href)
		}
		return u.RequestURI()
	}
	if a := do(http.MethodPost, base+"api/repos/create", e.writer, map[string]any{"name": "tiny", "organization": "acme"}); a.Status != http.StatusOK {
		t.Fatalf("create_repo: %d %s", a.Status, a.Body)
	}
	small, large := make([]byte, 2<<10), make([]byte, partSize+1<<10)
	_, _ = rand.Read(small)
	_, _ = rand.Read(large)
	oid := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	batchPath := base + model + ".git/info/lfs/objects/batch"
	batch := func(objects ...[]byte) []lfsEntry {
		t.Helper()
		ask := map[string]any{"operation": "upload", "transfers": []string{"basic", "multipart"}, "hash_algo": "sha256", "ref": map[string]string{"name": "main"}}
		var list []map[string]any
		for _, o := range objects {
			list = append(list, map[string]any{"oid": oid(o), "size": len(o)})
		}
		ask["objects"] = list
		a := do(http.MethodPost, batchPath, e.writer, ask)
		var got struct {
			Transfer string     `json:"transfer"`
			Objects  []lfsEntry `json:"objects"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || len(got.Objects) != len(objects) {
			t.Fatalf("batch: %d %s", a.Status, a.Body)
		}
		return got.Objects
	}
	entries := batch(small, large)
	basic, multi := entries[0].Actions, entries[1].Actions
	if basic == nil || basic.Upload == nil || basic.Upload.Header != nil || multi == nil || multi.Upload == nil ||
		multi.Upload.Header["chunk_size"] != strconv.Itoa(partSize) || len(multi.Upload.Header) != 3 {
		t.Fatalf("the batch's actions: %+v", entries)
	}

	if a := do(http.MethodPut, mustPath(t, basic.Upload.Href), "", small); a.Status != http.StatusUnauthorized {
		t.Errorf("the object's URL without its grant: %d, want 401", a.Status)
	}
	if a := do(http.MethodPut, granted(basic.Upload.Href), "", small); a.Status != http.StatusOK {
		t.Fatalf("the basic object: %d %s", a.Status, a.Body)
	}
	second := make(chan testenv.Answer, 1)
	go func() { second <- do(http.MethodPut, granted(multi.Upload.Header["00002"]), "", large[partSize:]) }()
	first := do(http.MethodPut, granted(multi.Upload.Header["00001"]), "", large[:partSize])
	last := <-second
	if first.Status != http.StatusOK || last.Status != http.StatusOK || first.Header.Get("ETag") == "" || last.Header.Get("ETag") == "" {
		t.Fatalf("the parts: %d %s, %d %s", first.Status, first.Body, last.Status, last.Body)
	}
	completion := map[string]any{"oid": oid(large), "parts": []map[string]any{
		{"partNumber": 1, "etag": first.Header.Get("ETag")}, {"partNumber": 2, "etag": last.Header.Get("ETag")},
	}}
	if a := do(http.MethodPost, granted(multi.Upload.Href), "", completion); a.Status != http.StatusOK {
		t.Fatalf("the completion: %d %s", a.Status, a.Body)
	}
	for _, o := range [][]byte{small, large} {
		verify := base + model + ".git/info/lfs/objects/" + oid(o) + "/" + strconv.Itoa(len(o)) + "/verify"
		if a := do(http.MethodPost, verify, e.writer, map[string]any{"oid": oid(o), "size": len(o)}); a.Status != http.StatusOK {
			t.Errorf("verify of %d bytes: %d %s", len(o), a.Status, a.Body)
		}
	}

	line := func(path string, o []byte) string {
		return `{"key":"lfsFile","value":{"path":"` + path + `","algo":"sha256","oid":"` + oid(o) + `","size":` + strconv.Itoa(len(o)) + `}}`
	}
	if a := do(http.MethodPost, base+"api/models/"+model+"/commit/main", e.writer, ndjson(
		`{"key":"header","value":{"summary":"Add the weights","description":""}}`, line("small.bin", small), line("weights/large.bin", large))); a.Status != http.StatusOK {
		t.Fatalf("the commit: %d %s", a.Status, a.Body)
	}
	for path, want := range map[string][]byte{"small.bin": small, "weights/large.bin": large} {
		if a := do(http.MethodGet, base+model+"/resolve/main/"+path, e.token, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
			t.Errorf("resolve %s: %d, %d bytes", path, a.Status, len(a.Body))
		}
	}
	if again := batch(small); again[0].Actions != nil {
		t.Errorf("the batch of a stored object: %+v, want no action", again[0])
	}
	if n := e.st.Number(`SELECT count(*) FROM upload_sessions WHERE state NOT IN ('done', 'aborted')`); n != 0 {
		t.Errorf("%d upload sessions left live", n)
	}
}

// mustPath is the path of a URL, without its query.
func mustPath(t *testing.T, href string) string {
	t.Helper()
	u, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	return u.EscapedPath()
}

// TestR_HF_027_ABatchLooksItsObjectsUpOnce: a batch of 20 objects, 10 files the model stores and 10 it does not, answers the stored ones
// with no action and the others with their URLs, in a constant number of statements: the caller's sessions and the model's files by
// SHA-256 are one lookup each, no object is looked up alone, and the whole batch runs at most 8 statements (4, and a cache's refresh
// that may fall into it), where one lookup an object would run 20 or more (formats/huggingface.md R-HF-027). A first batch fills the
// replica's caches. Integration; 10 files of a few bytes, about 0.3 s beside the stack's start.
func TestR_HF_027_ABatchLooksItsObjectsUpOnce(t *testing.T) {
	e := newEnv(t)
	var stored []file
	objects := make([]map[string]any, 0, 20)
	for i := range 20 {
		body := "object " + strconv.Itoa(i)
		sum := sha256.Sum256([]byte(body))
		objects = append(objects, map[string]any{"oid": hex.EncodeToString(sum[:]), "size": len(body)})
		if i%2 == 0 {
			stored = append(stored, file{path: "weights/" + strconv.Itoa(i) + ".bin", body: body, lfs: true})
		}
	}
	e.commit(first, "", "main", stored...)

	ask := map[string]any{"operation": "upload", "transfers": []string{"basic"}, "hash_algo": "sha256", "objects": objects}
	_ = e.st.Do(e.r, http.MethodPost, base+model+".git/info/lfs/objects/batch", e.writer, ask)
	e.rt.Count(true)
	a := e.st.Do(e.r, http.MethodPost, base+model+".git/info/lfs/objects/batch", e.writer, ask)
	e.rt.Count(false)
	var got struct {
		Objects []lfsEntry `json:"objects"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || len(got.Objects) != 20 {
		t.Fatalf("batch: %d %s", a.Status, a.Body)
	}
	for i, o := range got.Objects {
		if (o.Actions == nil) != (i%2 == 0) {
			t.Errorf("object %d: actions %+v, want none only for a stored file", i, o.Actions)
		}
	}
	ran := e.rt.Of(a.Header.Get("X-Request-Id")).Statements()
	total := 0
	for _, n := range ran {
		total += n
	}
	if total > 8 || ran["UploadFindDeclaredMany"] != 1 || ran["HuggingFaceLocalFilesBySHA256"] != 1 || ran["UploadFindDeclared"]+ran["GetLiveItem"] != 0 {
		t.Errorf("one batch of 20 objects ran %d statements, %v; want at most 8, the two lookups once each", total, ran)
	}
}
