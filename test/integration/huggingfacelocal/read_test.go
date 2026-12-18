//go:build integration

package huggingfacelocal

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The two commits of the model: first on main, then second on main with config.json changed, first tagged v1.0.
const (
	first  = "1111111111111111111111111111111111111111"
	second = "2222222222222222222222222222222222222222"
)

// TestR_HF_020_TheReadRoutesAnswerFromLocalCommits: a local repository's model of two commits, seeded through the item store and the
// data port, answers the model info of main, the model info and the tree of a tag, the refs, and a file by its branch, its tag and its
// commit, each with the commit it resolved to; a HEAD names the LFS file's SHA-256; an unknown model and an unknown revision answer
// RepoNotFound and RevisionNotFound (formats/huggingface.md R-HF-020). Integration; two commits of two files of a few dozen bytes, about
// 1 s beside the stack's start.
func TestR_HF_020_TheReadRoutesAnswerFromLocalCommits(t *testing.T) {
	e := newEnv(t)
	weights := file{path: "model.gguf", body: "GGUF tiny weights", lfs: true}
	e.commit(first, "", "main", file{path: "config.json", body: `{"model_type":"tiny","v":1}`}, weights)
	e.commit(second, first, "main", file{path: "config.json", body: `{"model_type":"tiny","v":2}`}, weights)
	e.tag("v1.0", first)

	get := func(method, path string) (int, http.Header, string) {
		a := e.st.Do(e.r, method, base+path, e.token, nil)
		return a.Status, a.Header, string(a.Body)
	}
	var hdr http.Header
	status, _, body := get(http.MethodGet, "api/models/"+model)
	var info struct {
		ID, SHA  string
		Siblings []struct{ RFilename string }
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &info) != nil || info.ID != model || info.SHA != second || len(info.Siblings) != 2 {
		t.Fatalf("model info: %d %s", status, body)
	}
	if status, _, body = get(http.MethodGet, "api/models/"+model+"/revision/v1.0"); status != http.StatusOK || !strings.Contains(body, `"sha":"`+first+`"`) {
		t.Errorf("model info of the tag: %d %s", status, body)
	}
	if status, hdr, body = get(http.MethodGet, "api/models/"+model+"/tree/v1.0?recursive=true"); status != http.StatusOK ||
		hdr.Get("X-Repo-Commit") != first || !strings.Contains(body, `"lfs":{"oid":"`) {
		t.Errorf("tree of the tag: %d %v %s", status, hdr, body)
	}
	want := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + second + `"}],"tags":[{"name":"v1.0","ref":"refs/tags/v1.0","targetCommit":"` + first + `"}],"converts":[]}`
	if status, _, body = get(http.MethodGet, "api/models/"+model+"/refs"); status != http.StatusOK || body != want {
		t.Errorf("refs: %d %s", status, body)
	}
	for rev, w := range map[string]struct{ commit, body string }{
		"main": {second, `{"model_type":"tiny","v":2}`}, "v1.0": {first, `{"model_type":"tiny","v":1}`}, first: {first, `{"model_type":"tiny","v":1}`},
	} {
		status, hdr, body := get(http.MethodGet, model+"/resolve/"+rev+"/config.json")
		if status != http.StatusOK || body != w.body || hdr.Get("X-Repo-Commit") != w.commit {
			t.Errorf("resolve by %s: %d %s %q", rev, status, hdr.Get("X-Repo-Commit"), body)
		}
	}
	if status, hdr, _ = get(http.MethodHead, model+"/resolve/main/model.gguf"); status != http.StatusOK || len(hdr.Get("X-Linked-Etag")) != 66 ||
		hdr.Get("X-Linked-Size") != "17" {
		t.Errorf("HEAD of the LFS file: %d %v", status, hdr)
	}
	for path, code := range map[string]string{"api/models/acme/nope": "RepoNotFound", "api/models/" + model + "/revision/dev": "RevisionNotFound"} {
		if status, hdr, _ := get(http.MethodGet, path); status != http.StatusNotFound || hdr.Get("X-Error-Code") != code {
			t.Errorf("%s: %d %s, want 404 %s", path, status, hdr.Get("X-Error-Code"), code)
		}
	}
}

// TestR_HF_020_AModelInfoIsPrivateWhereACallerWithoutATokenIsRefused: a public local repository is no private one on the default endpoint,
// which reads it without a credential, and is on the endpoint hub, which admits no request without one and answers it 401: the model
// info's private is whether a caller without a credential may read the repository on the endpoint the request came on
// (formats/huggingface.md R-HF-020, R-EP-010, R-AUTHZ-033 rule 5). Integration; a commit of one file of a few dozen bytes, four reads,
// milliseconds beside the stack's start.
func TestR_HF_020_AModelInfoIsPrivateWhereACallerWithoutATokenIsRefused(t *testing.T) {
	e := newEnvWith(t, func(st *testenv.Stack) {
		st.Exec("UPDATE project SET visibility = 'public' WHERE key = $1", project)
		st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = $1", repo)
	}, "QUADER_SERVER_ENDPOINTS="+hubEndpoint)
	e.commit(first, "", "main", file{path: "config.json", body: `{"model_type":"tiny"}`})

	for _, c := range []struct {
		name, addr, host, token string
		status                  int
		private                 bool
	}{
		{"the default endpoint without a token", e.r.Addr("default"), testenv.DefaultHost, "", http.StatusOK, false},
		{"the default endpoint with a token", e.r.Addr("default"), testenv.DefaultHost, e.token, http.StatusOK, false},
		{"hub without a token", e.r.Addr("hub"), hubHost, "", http.StatusUnauthorized, false},
		{"hub with a token", e.r.Addr("hub"), hubHost, e.token, http.StatusOK, true},
	} {
		a := e.st.DoAt(c.addr, c.host, http.MethodGet, base+"api/models/"+model, c.token, nil)
		var info struct {
			ID      string
			Private bool
		}
		if a.Status != c.status || (a.Status == http.StatusOK && (json.Unmarshal(a.Body, &info) != nil || info.ID != model || info.Private != c.private)) {
			t.Errorf("%s: %d %s, want %d with private %v", c.name, a.Status, a.Body, c.status, c.private)
		}
	}
}
