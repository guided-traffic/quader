//go:build integration

package huggingfacevirtual

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
)

// TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers: a model created and committed through the virtual repository lands in
// its deployment target, the create's url and the commit's commitUrl naming the virtual repository, and its file is read back through it
// from the local member; a model of the remote member's upstream is read through the same repository from the remote member; the
// resolution explanation of each file, named by the branch, says the member that served it holds it (R-REPO-019, Q-HF-182); the first
// create of a model the remote member serves is refused 403 shadows_remote_package to a writer, nothing stored, and taken from a manager,
// whose create records repository.remote_package_shadowed with the pair (hf, hf-hub); the model's info is private through the public
// virtual repository, which a caller without a credential may not read for its private remote member, and not at the public local
// member; then the dataset's cases of datasetCases and the former names of movedCase (formats/huggingface.md R-HF-002, R-HF-020, R-HF-022, R-HF-035, R-HF-046, R-REPO-048).
// Integration; files of a few bytes and the stub's files of a few dozen, about two seconds beside the stack's start.
func TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers(t *testing.T) {
	e := newEnv(t)
	const model = "acme/tiny"

	t.Run("R-HF-035 a commit through the virtual repository lands in the target and names the virtual repository", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodPost, e.alice, "api/repos/create", map[string]any{"name": "tiny", "organization": "acme"})
		if a.Status != http.StatusOK || !strings.HasSuffix(string(a.Body), base(models)+model+`"}`) {
			t.Fatalf("create_repo through the virtual repository: %d %s", a.Status, a.Body)
		}
		body := `{"key":"header","value":{"summary":"Add notes","description":""}}` + "\n" +
			`{"key":"file","value":{"path":"notes.txt","content":"` + base64.StdEncoding.EncodeToString([]byte("hello")) + `","encoding":"base64"}}` + "\n"
		a = e.do(http.MethodPost, e.alice, "api/models/"+model+"/commit/main", []byte(body))
		var c struct{ CommitOID, CommitURL string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &c) != nil || !strings.HasSuffix(c.CommitURL, base(models)+model+"/commit/"+c.CommitOID) {
			t.Fatalf("the commit through the virtual repository: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM huggingface_commits c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.commit_id = $2`,
			local, c.CommitOID); n != 1 {
			t.Fatalf("the commit is %d times in the deployment target", n)
		}
		a = e.do(http.MethodGet, e.alice, model+"/resolve/main/notes.txt", nil)
		if a.Status != http.StatusOK || string(a.Body) != "hello" || a.Header.Get("X-Repo-Commit") != c.CommitOID || a.Header.Get("Quader-Resolved-From") != local {
			t.Fatalf("the file through the virtual repository: %d from %q %v %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Header, a.Body)
		}
		e.explained(model+"/resolve/main/notes.txt", local)
	})

	t.Run("R-HF-020 the model's info is private through the virtual repository, which a caller without a credential may not read", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			repo, token string
			status      int
			private     bool
		}{
			{models, "", http.StatusUnauthorized, false},
			{models, e.alice, http.StatusOK, true},
			{local, "", http.StatusOK, false},
			{local, e.alice, http.StatusOK, false},
		} {
			a := e.st.Do(e.r, http.MethodGet, base(c.repo)+"api/models/"+model, c.token, nil)
			var info struct{ Private bool }
			if a.Status != c.status || (a.Status == http.StatusOK && (json.Unmarshal(a.Body, &info) != nil || info.Private != c.private)) {
				t.Errorf("the model info at %s, with a token %v: %d %s, want %d with private %v", c.repo, c.token != "", a.Status, a.Body, c.status, c.private)
			}
		}
	})

	t.Run("R-HF-035 a model of the remote member's upstream is read through the virtual repository", func(t *testing.T) {
		e := e.at(t)
		want, err := e.stub.Commit(hfstub.ModelTiny, hfstub.DefaultBranch)
		if err != nil {
			t.Fatal(err)
		}
		a := e.do(http.MethodGet, e.alice, "api/models/"+hfstub.ModelTiny, nil)
		var info struct{ SHA string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &info) != nil || info.SHA != want.SHA || a.Header.Get("Quader-Resolved-From") != hub {
			t.Fatalf("the remote model's info: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		var config []byte
		for _, f := range want.Files {
			if f.Path == "config.json" {
				config = f.Body
			}
		}
		a = e.do(http.MethodGet, e.alice, hfstub.ModelTiny+"/resolve/main/config.json", nil)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, config) || a.Header.Get("Quader-Resolved-From") != hub {
			t.Fatalf("the remote model's file: %d from %q %s", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		e.explained(hfstub.ModelTiny+"/resolve/main/config.json", hub)
	})

	t.Run("R-REPO-048 the first create of a model the remote serves needs manage and is audited", func(t *testing.T) {
		e := e.at(t)
		create := map[string]any{"name": "tiny-gguf", "organization": "t"}
		a := e.do(http.MethodPost, e.alice, "api/repos/create", create)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "manage") {
			t.Fatalf("a writer's create of a served model: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM huggingface_commits WHERE package = $1`, hfstub.ModelGGUF); n != 0 {
			t.Fatalf("the refused create stored %d commits", n)
		}
		if a := e.do(http.MethodPost, e.maria, "api/repos/create", create); a.Status != http.StatusOK {
			t.Fatalf("a manager's create: %d %s", a.Status, a.Body)
		}
		details := e.st.Text(`SELECT COALESCE(string_agg(details::text, ' '), '') FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND repository = $1`,
			project+"/"+local)
		if !strings.Contains(details, `"virtual": "`+project+`/`+models+`"`) || !strings.Contains(details, `"remote": "`+project+`/`+hub+`"`) ||
			!strings.Contains(details, hfstub.ModelGGUF) {
			t.Errorf("repository.remote_package_shadowed of hf-local: %q", details)
		}
	})

	datasetCases(t, e)
	movedCase(t, e, model)
}

// explained asks the resolution explanation of a client's path (R-REPO-019) and holds that the member that served the path is a hit: a
// file named by a branch reads as the branch's model info, the document the request is decided on (Q-HF-182).
func (e *env) explained(path, member string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+models+"/resolution?path="+url.QueryEscape(path), e.alice, nil)
	var res struct {
		Members []struct{ Key, Decision string } `json:"members"`
	}
	if err := json.Unmarshal(a.Body, &res); a.Status != http.StatusOK || err != nil {
		e.t.Fatalf("the resolution of %s: %d %s", path, a.Status, a.Body)
	}
	for _, m := range res.Members {
		if m.Key == member && m.Decision == "hit" {
			return
		}
	}
	e.t.Errorf("the resolution of %s: %s, want %s a hit", path, a.Body, member)
}
