//go:build integration

package huggingfacelocal

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// ndjson is a commit's body as huggingface_hub writes it: one JSON object of a key and a value per line.
func ndjson(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// fileLine is a regular file's line of a commit.
func fileLine(path, body string) string {
	return `{"key":"file","value":{"path":"` + path + `","content":"` + base64.StdEncoding.EncodeToString([]byte(body)) + `","encoding":"base64"}}`
}

// TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes: a writer creates a model (409 with its URL the second time), asks the preupload,
// passes the card's check, commits two regular files, commits again with an LFS file the model stores and a deleted file on the head it
// names, while a stale parentCommit answers 412 and writes nothing; preupload then names the unchanged file's oid; a tag and a branch
// from it are created and deleted, main is kept; a reader's commit is refused; delete_repo removes the model to the trash, its restore
// brings back main at the last commit with its files; the platform journals both, so a backup from before the deletion replays the
// deletion's entries, which withhold the model, and the restore's, which serve it again, a second replay of which is already in effect;
// and a restore once the ID was created again restores nothing and names package_exists (formats/huggingface.md R-HF-022, R-HF-024,
// R-HF-025, R-HF-026, R-HF-036; storage.md R-STOR-023, Q-STOR-792). Integration; files of a few dozen bytes, about 2.5 s beside the
// stack's start.
func TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) (int, http.Header, string) {
		t.Helper()
		a := e.st.Do(e.r, method, base+path, token, body)
		return a.Status, a.Header, string(a.Body)
	}
	api := "api/models/" + model
	create := map[string]any{"name": "tiny", "organization": "acme"}
	if status, _, body := do(http.MethodPost, "api/repos/create", e.writer, create); status != http.StatusOK || !strings.HasSuffix(body, base+model+`"}`) {
		t.Fatalf("create_repo: %d %s", status, body)
	}
	if status, _, body := do(http.MethodPost, "api/repos/create", e.writer, create); status != http.StatusConflict || !strings.Contains(body, `"url":"`) {
		t.Errorf("create_repo again: %d %s, want 409 with the url", status, body)
	}
	// The model's URL a person copies from the client's output redirects to the model's page on the web interface, which a browser
	// opens (R-HF-037, Q-HF-129).
	if status, loc := e.st.Redirect(e.r, base+model, e.token); status != http.StatusFound ||
		loc != "http://"+testenv.DefaultHost+"/ui/projects/"+project+"/packages/huggingface/"+model {
		t.Errorf("the model's URL: %d to %q", status, loc)
	} else {
		e.st.OpenPage(e.r, loc)
	}
	preupload := map[string]any{"files": []map[string]any{
		{"path": "README.md", "sample": base64.StdEncoding.EncodeToString([]byte("# tiny\n")), "size": 7},
		{"path": "model.gguf", "sample": base64.StdEncoding.EncodeToString([]byte{'G', 0}), "size": 17},
	}}
	if status, _, body := do(http.MethodPost, api+"/preupload/main", e.writer, preupload); status != http.StatusOK ||
		body != `{"files":[{"path":"README.md","uploadMode":"regular","shouldIgnore":false},{"path":"model.gguf","uploadMode":"lfs","shouldIgnore":false}]}` {
		t.Errorf("preupload of the new model: %d %s", status, body)
	}
	if status, _, body := do(http.MethodPost, "api/validate-yaml", e.writer, map[string]string{"content": "---\nlicense: mit\n---\n", "repoType": "model"}); status != http.StatusOK ||
		body != `{"errors":[],"warnings":[]}` {
		t.Errorf("validate-yaml: %d %s", status, body)
	}
	status, _, body := do(http.MethodPost, api+"/commit/main", e.writer, ndjson(
		`{"key":"header","value":{"summary":"Add the card","description":""}}`, fileLine("README.md", "# tiny\n"), fileLine("config.json", `{"v":1}`)))
	var c1 struct{ CommitOID, CommitURL string }
	if status != http.StatusOK || json.Unmarshal([]byte(body), &c1) != nil || len(c1.CommitOID) != 40 || !strings.HasSuffix(c1.CommitURL, model+"/commit/"+c1.CommitOID) {
		t.Fatalf("first commit: %d %s", status, body)
	}

	// An LFS file the model stores, seeded through the item store as the commit route writes it; an uploaded one is lfs_test.go's.
	const seeded = "3333333333333333333333333333333333333333"
	weights := "GGUF tiny weights"
	e.commit(seeded, c1.CommitOID, "main", file{path: "README.md", body: "# tiny\n"}, file{path: "config.json", body: `{"v":1}`},
		file{path: "model.gguf", body: weights, lfs: true})
	sum := sha256.Sum256([]byte(weights))
	if status, _, body = do(http.MethodPost, api+"/commit/main", e.writer, ndjson(
		`{"key":"header","value":{"summary":"Stale","parentCommit":"`+c1.CommitOID+`"}}`, fileLine("x.txt", "x"))); status != http.StatusPreconditionFailed {
		t.Errorf("a stale parentCommit: %d %s, want 412", status, body)
	}
	status, _, body = do(http.MethodPost, api+"/commit/main", e.writer, ndjson(
		`{"key":"header","value":{"summary":"Copy the weights","parentCommit":"`+seeded[:7]+`"}}`,
		`{"key":"lfsFile","value":{"path":"copy/model.gguf","algo":"sha256","oid":"`+hex.EncodeToString(sum[:])+`","size":17}}`,
		`{"key":"deletedFile","value":{"path":"config.json"}}`))
	var c2 struct{ CommitOID string }
	if status != http.StatusOK || json.Unmarshal([]byte(body), &c2) != nil {
		t.Fatalf("second commit: %d %s", status, body)
	}
	for path, want := range map[string]string{"copy/model.gguf": weights, "model.gguf": weights, "README.md": "# tiny\n"} {
		if status, hdr, body := do(http.MethodGet, model+"/resolve/main/"+path, e.token, nil); status != http.StatusOK || body != want || hdr.Get("X-Repo-Commit") != c2.CommitOID {
			t.Errorf("resolve %s: %d %s %q", path, status, hdr.Get("X-Repo-Commit"), body)
		}
	}
	if status, _, _ := do(http.MethodGet, model+"/resolve/main/config.json", e.token, nil); status != http.StatusNotFound {
		t.Errorf("the deleted file: %d, want 404", status)
	}
	if status, _, body = do(http.MethodPost, api+"/preupload/main", e.writer, preupload); status != http.StatusOK || !strings.Contains(body, `"oid":"`+hex.EncodeToString(sum[:])+`"`) ||
		!strings.Contains(body, `{"path":"README.md","uploadMode":"regular","shouldIgnore":false,"oid":"`) {
		t.Errorf("preupload names no oid of the head's files: %d %s", status, body)
	}

	for _, c := range []struct {
		method, path string
		body         any
		want         int
	}{
		{http.MethodPost, api + "/tag/main", map[string]string{"tag": "v1.0", "message": "first"}, http.StatusOK},
		{http.MethodPost, api + "/branch/dev", map[string]string{"startingPoint": "v1.0"}, http.StatusOK},
		{http.MethodDelete, api + "/branch/main", nil, http.StatusConflict},
	} {
		if status, _, body := do(c.method, c.path, e.writer, c.body); status != c.want {
			t.Errorf("%s %s: %d %s, want %d", c.method, c.path, status, body, c.want)
		}
	}
	want := `{"branches":[{"name":"dev","ref":"refs/heads/dev","targetCommit":"` + c2.CommitOID + `"},{"name":"main","ref":"refs/heads/main","targetCommit":"` +
		c2.CommitOID + `"}],"tags":[{"name":"v1.0","ref":"refs/tags/v1.0","targetCommit":"` + c2.CommitOID + `"}],"converts":[]}`
	if status, _, body = do(http.MethodGet, api+"/refs", e.token, nil); body != want {
		t.Errorf("refs: %d %s", status, body)
	}
	for _, p := range []string{api + "/tag/v1.0", api + "/branch/dev"} {
		if status, _, body := do(http.MethodDelete, p, e.writer, nil); status != http.StatusOK {
			t.Errorf("DELETE %s: %d %s", p, status, body)
		}
	}
	if status, _, _ = do(http.MethodPost, api+"/commit/main", e.token, ndjson(`{"key":"header","value":{"summary":"Read only"}}`)); status != http.StatusForbidden {
		t.Errorf("a reader's commit: %d, want 403", status)
	}

	// A commit deleted by its folder is one deletion of the trash can, which says the commit's time beside its version (R-UI-283).
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/models/"+model+"/"+c1.CommitOID+"/", e.writer, nil); a.Status != http.StatusNoContent {
		t.Fatalf("delete of the first commit's folder: %d %s", a.Status, a.Body)
	}
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/trash-can/operations?repository="+project+"/"+repo, e.admin, nil)
	var list struct {
		Items []struct {
			ID, Format, Package, Version string
			CommittedAt                  time.Time
		}
	}
	if err := json.Unmarshal(a.Body, &list); err != nil || len(list.Items) != 1 || list.Items[0].Format != "huggingface" || list.Items[0].Package != model ||
		list.Items[0].Version != c1.CommitOID || time.Since(list.Items[0].CommittedAt).Abs() > time.Hour {
		t.Fatalf("the trash can after the first commit's deletion: %d %s (%v)", a.Status, a.Body, err)
	}
	// Each of its files says the same time, by which a deletion of several commits tells them apart.
	a = e.st.Do(e.r, http.MethodGet, "/api/v1/trash-can/items?operationId="+list.Items[0].ID, e.admin, nil)
	var held struct {
		Items []struct{ CommittedAt time.Time }
	}
	if err := json.Unmarshal(a.Body, &held); err != nil || len(held.Items) == 0 {
		t.Fatalf("the files of the first commit's deletion: %d %s (%v)", a.Status, a.Body, err)
	}
	for _, f := range held.Items {
		if !f.CommittedAt.Equal(list.Items[0].CommittedAt) {
			t.Errorf("a file's commit time %v, want %v", f.CommittedAt, list.Items[0].CommittedAt)
		}
	}

	trashed := func() string {
		t.Helper()
		if status, _, body := do(http.MethodDelete, "api/repos/delete", e.writer, create); status != http.StatusOK {
			t.Fatalf("delete_repo: %d %s", status, body)
		}
		if status, hdr, _ := do(http.MethodGet, api, e.token, nil); status != http.StatusNotFound || hdr.Get("X-Error-Code") != "RepoNotFound" {
			t.Errorf("model info after delete_repo: %d %s, want 404 RepoNotFound", status, hdr.Get("X-Error-Code"))
		}
		return e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
	}
	restore := func(op string) (int, string) {
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op})
		return a.Status, string(a.Body)
	}
	// The create's auto claim is journaled (repository.claims_changed); what the deletion and the restore add is counted from here.
	journaled := map[string]bool{}
	for _, j := range e.st.Journal(t, "") {
		journaled[j.ID] = true
	}
	if status, body := restore(trashed()); status != http.StatusOK {
		t.Fatalf("restore of the model: %d %s", status, body)
	}
	if status, _, body = do(http.MethodGet, api, e.token, nil); status != http.StatusOK || !strings.Contains(body, `"sha":"`+c2.CommitOID+`"`) {
		t.Errorf("model info after the restore: %d %s", status, body)
	}
	if status, hdr, body := do(http.MethodGet, model+"/resolve/main/copy/model.gguf", e.token, nil); status != http.StatusOK || body != weights ||
		hdr.Get("X-Repo-Commit") != c2.CommitOID {
		t.Errorf("a file through main after the restore: %d %s %q", status, hdr.Get("X-Repo-Commit"), body)
	}
	// The platform journals the deletion and the restore (storage.md Q-STOR-792). A backup from before the deletion holds the model as it
	// is live now: its replay withholds the model with every commit, listing and name, and the replay of the restore serves it again.
	entries := func(event string) []string {
		t.Helper()
		var out []string
		for _, j := range e.st.Journal(t, event) {
			if !journaled[j.ID] {
				out = append(out, string(j.Raw))
			}
		}
		if len(out) == 0 {
			t.Fatalf("delete_repo and its restore journaled no %s", event)
		}
		return out
	}
	removed, restored := entries(audit.EventArtifactDeleted), entries(audit.EventArtifactRestored)
	for _, step := range []struct {
		event   string
		entries []string
		info    int
	}{{audit.EventArtifactDeleted, removed, http.StatusNotFound}, {audit.EventArtifactRestored, restored, http.StatusOK}} {
		for _, entry := range step.entries {
			if res := e.st.Replay(step.event, entry); res.Outcome != journal.Applied {
				t.Fatalf("the replay of %s: %q %s", step.event, res.Outcome, res.Detail)
			}
		}
		status, _, _ := do(http.MethodGet, api, e.token, nil)
		file, _, _ := do(http.MethodGet, model+"/resolve/main/copy/model.gguf", e.token, nil)
		if status != step.info || file != step.info {
			t.Errorf("after the replay of %s: model info %d, a file through main %d, want %d", step.event, status, file, step.info)
		}
	}
	if res := e.st.Replay(audit.EventArtifactRestored, restored[0]); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("a second replay of the restore: %q %s", res.Outcome, res.Detail)
	}
	op := trashed()
	if status, _, body := do(http.MethodPost, "api/repos/create", e.writer, create); status != http.StatusOK {
		t.Fatalf("create_repo after delete_repo: %d %s", status, body)
	}
	// The trash can answers a refused unit as a message of its own per file, with the hook's code, and restores none of it.
	if status, body := restore(op); status != http.StatusOK || !strings.Contains(body, `"code":"package_exists"`) || !strings.Contains(body, `"restored":0`) {
		t.Errorf("restore over the model created again: %d %s, want nothing restored, package_exists", status, body)
	}
	if status, _, body := do(http.MethodGet, api, e.token, nil); status != http.StatusOK || strings.Contains(body, c2.CommitOID) {
		t.Errorf("model info of the model created again: %d %s", status, body)
	}
}

// TestR_HF_036_AnEmptiedModelComesBackFromTheTrashWithItsNames: a model whose main and a tag name a commit that holds no file (a commit
// deleted its one file) is deleted with delete_repo and restored from the trash can: its model info answers main at that commit and its
// refs name main and the tag again, also after a model created again under its ID had taken both names and was purged; deleted once more and
// purged from the trash can, it leaves no commit row behind (formats/huggingface.md
// R-HF-036, Q-HF-126; storage.md R-STOR-023). Integration; two files of 5 bytes, about 1 s beside the stack's start.
func TestR_HF_036_AnEmptiedModelComesBackFromTheTrashWithItsNames(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) (int, string) {
		t.Helper()
		a := e.st.Do(e.r, method, base+path, token, body)
		return a.Status, string(a.Body)
	}
	api, create := "api/models/"+model, map[string]any{"name": "tiny", "organization": "acme"}
	if status, body := do(http.MethodPost, "api/repos/create", e.writer, create); status != http.StatusOK {
		t.Fatalf("create_repo: %d %s", status, body)
	}
	if status, body := do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Add"}}`, fileLine("a.txt", "hello"))); status != http.StatusOK {
		t.Fatalf("the commit of a file: %d %s", status, body)
	}
	status, body := do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Empty it"}}`, `{"key":"deletedFile","value":{"path":"a.txt"}}`))
	var emptied struct{ CommitOID string }
	if status != http.StatusOK || json.Unmarshal([]byte(body), &emptied) != nil || len(emptied.CommitOID) != 40 {
		t.Fatalf("the commit that empties the model: %d %s", status, body)
	}
	if status, body := do(http.MethodPost, api+"/tag/main", e.writer, map[string]string{"tag": "v0"}); status != http.StatusOK {
		t.Fatalf("a tag on the empty commit: %d %s", status, body)
	}
	refs := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + emptied.CommitOID + `"}],"tags":[{"name":"v0","ref":"refs/tags/v0","targetCommit":"` +
		emptied.CommitOID + `"}],"converts":[]}`
	operation := func() string {
		t.Helper()
		if status, body := do(http.MethodDelete, "api/repos/delete", e.writer, create); status != http.StatusOK {
			t.Fatalf("delete_repo: %d %s", status, body)
		}
		return e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			ORDER BY t.trashed_at DESC LIMIT 1`, repo)
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": operation()})
	if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"restored":1`) {
		t.Fatalf("restore of the model: %d %s", a.Status, a.Body)
	}
	if status, body := do(http.MethodGet, api, e.token, nil); status != http.StatusOK || !strings.Contains(body, `"sha":"`+emptied.CommitOID+`"`) {
		t.Errorf("model info after the restore: %d %s, want main at the empty commit %s", status, body, emptied.CommitOID)
	}
	if status, body := do(http.MethodGet, api+"/refs", e.token, nil); status != http.StatusOK || body != refs {
		t.Errorf("refs after the restore: %d %s, want %s", status, body, refs)
	}
	purge := func(op string) {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+op, e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the purge of the model: %d %s", a.Status, a.Body)
		}
	}

	// A model created again under the ID takes the names, v0 as a branch; once it is gone the first one's restore has them again.
	first := operation()
	if status, body := do(http.MethodPost, "api/repos/create", e.writer, create); status != http.StatusOK {
		t.Fatalf("create_repo again: %d %s", status, body)
	}
	if status, body := do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Another"}}`, fileLine("b.txt", "other"))); status != http.StatusOK {
		t.Fatalf("a commit of the model created again: %d %s", status, body)
	}
	if status, body := do(http.MethodPost, api+"/branch/v0", e.writer, map[string]string{}); status != http.StatusOK {
		t.Fatalf("the branch v0: %d %s", status, body)
	}
	if status, body := do(http.MethodGet, api+"/refs", e.token, nil); status != http.StatusOK || !strings.Contains(body, `"ref":"refs/heads/v0"`) {
		t.Errorf("refs of the model created again: %d %s, want the branch v0", status, body)
	}
	purge(operation())
	a = e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": first})
	if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"restored":1`) {
		t.Fatalf("restore of the first model: %d %s", a.Status, a.Body)
	}
	if status, body := do(http.MethodGet, api+"/refs", e.token, nil); status != http.StatusOK || body != refs {
		t.Errorf("refs after the restore of the first model: %d %s, want %s", status, body, refs)
	}
	purge(operation())
	if n := e.st.Number(`SELECT count(*) FROM huggingface_commits WHERE package = $1`, model); n != 0 {
		t.Errorf("%d commit rows of the purged model, want none", n)
	}
}

// TestR_HF_036_AModelRemovedOnTheScreenGoesToTheTrashWhole: a model whose main names a commit that holds no file (a commit deleted its
// one file) is removed as the screen removes it, by deleting its folder: the removal takes its last file, so the commits that hold no file
// go to the trash with it and the model answers 404 RepoNotFound; its restore brings main back at the empty commit. A backup from before
// the removal replays it through the same hook, which withholds the empty commits too, and the replay of the restore brings them back
// (formats/huggingface.md R-HF-036, Q-HF-128; storage.md Q-STOR-792). Integration; one file of 5 bytes, about 1 s beside the stack's start.
func TestR_HF_036_AModelRemovedOnTheScreenGoesToTheTrashWhole(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) (int, http.Header, string) {
		t.Helper()
		a := e.st.Do(e.r, method, base+path, token, body)
		return a.Status, a.Header, string(a.Body)
	}
	api, create := "api/models/"+model, map[string]any{"name": "tiny", "organization": "acme"}
	if status, _, body := do(http.MethodPost, "api/repos/create", e.writer, create); status != http.StatusOK {
		t.Fatalf("create_repo: %d %s", status, body)
	}
	if status, _, body := do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Add"}}`, fileLine("a.txt", "hello"))); status != http.StatusOK {
		t.Fatalf("the commit of a file: %d %s", status, body)
	}
	status, _, body := do(http.MethodPost, api+"/commit/main", e.writer, ndjson(`{"key":"header","value":{"summary":"Empty it"}}`, `{"key":"deletedFile","value":{"path":"a.txt"}}`))
	var emptied struct{ CommitOID string }
	if status != http.StatusOK || json.Unmarshal([]byte(body), &emptied) != nil || len(emptied.CommitOID) != 40 {
		t.Fatalf("the commit that empties the model: %d %s", status, body)
	}
	journaled := map[string]bool{}
	for _, j := range e.st.Journal(t, "") {
		journaled[j.ID] = true
	}
	gone := func(when string) {
		t.Helper()
		if status, hdr, body := do(http.MethodGet, api, e.token, nil); status != http.StatusNotFound || hdr.Get("X-Error-Code") != "RepoNotFound" {
			t.Errorf("model info %s: %d %s %s, want 404 RepoNotFound", when, status, hdr.Get("X-Error-Code"), body)
		}
	}
	back := func(when string) {
		t.Helper()
		if status, _, body := do(http.MethodGet, api, e.token, nil); status != http.StatusOK || !strings.Contains(body, `"sha":"`+emptied.CommitOID+`"`) {
			t.Errorf("model info %s: %d %s, want main at the empty commit %s", when, status, body, emptied.CommitOID)
		}
	}
	if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+repo+"/models/"+model, e.writer, nil); a.Status != http.StatusNoContent && a.Status != http.StatusOK {
		t.Fatalf("the removal of the model's folder: %d %s", a.Status, a.Body)
	}
	gone("after the removal of its folder")
	op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
		ORDER BY t.trashed_at DESC LIMIT 1`, repo)
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK ||
		!strings.Contains(string(a.Body), `"restored":1`) {
		t.Fatalf("restore of the model: %d %s", a.Status, a.Body)
	}
	back("after the restore")
	// A backup from before the removal holds the model as it is live now. Its replay passes the same hook: the replay of the removal
	// withholds the model whole, the replay of the restore serves it again.
	for _, step := range []struct {
		event string
		check func(string)
	}{{audit.EventArtifactDeleted, gone}, {audit.EventArtifactRestored, back}} {
		var replayed int
		for _, j := range e.st.Journal(t, step.event) {
			if journaled[j.ID] {
				continue
			}
			if res := e.st.Replay(step.event, string(j.Raw)); res.Outcome != journal.Applied {
				t.Fatalf("the replay of %s: %q %s", step.event, res.Outcome, res.Detail)
			}
			replayed++
		}
		if replayed == 0 {
			t.Fatalf("the removal and its restore journaled no %s", step.event)
		}
		step.check("after the replay of " + step.event)
	}
}

// TestR_HF_026_ABranchWithASlashIsWrittenAndReadByItsEncodedName: as hf upload --revision feature/x does, a writer creates the branch
// feature/x and commits a file on it, each route naming the branch as one encoded segment (feature%2Fx); the file, the model info and the
// tree read back by that encoded name at the commit, the refs name refs/heads/feature/x, and main is unmoved. The create and the commit
// are each recorded as a publish, the branch is not (formats/huggingface.md R-HF-026, R-HF-025, R-HF-022, Q-HF-117). Integration; a file
// of a few bytes, about 0.3 s beside the stack's start.
func TestR_HF_026_ABranchWithASlashIsWrittenAndReadByItsEncodedName(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) (int, http.Header, string) {
		t.Helper()
		a := e.st.Do(e.r, method, base+path, token, body)
		return a.Status, a.Header, string(a.Body)
	}
	api, rev := "api/models/"+model, "feature%2Fx"
	if status, _, body := do(http.MethodPost, "api/repos/create", e.writer, map[string]any{"name": "tiny", "organization": "acme"}); status != http.StatusOK {
		t.Fatalf("create_repo: %d %s", status, body)
	}
	if status, _, body := do(http.MethodPost, api+"/branch/"+rev, e.writer, map[string]any{}); status != http.StatusOK {
		t.Fatalf("create_branch feature/x: %d %s", status, body)
	}
	preupload := map[string]any{"files": []map[string]any{{"path": "notes.txt", "sample": base64.StdEncoding.EncodeToString([]byte("on x")), "size": 4}}}
	if status, _, body := do(http.MethodPost, api+"/preupload/"+rev, e.writer, preupload); status != http.StatusOK {
		t.Fatalf("preupload on feature/x: %d %s", status, body)
	}
	status, _, body := do(http.MethodPost, api+"/commit/"+rev, e.writer, ndjson(`{"key":"header","value":{"summary":"On x","description":""}}`, fileLine("notes.txt", "on x")))
	var c struct{ CommitOID string }
	if status != http.StatusOK || json.Unmarshal([]byte(body), &c) != nil || len(c.CommitOID) != 40 {
		t.Fatalf("commit on feature/x: %d %s", status, body)
	}
	if status, hdr, body := do(http.MethodGet, model+"/resolve/"+rev+"/notes.txt", e.token, nil); status != http.StatusOK || body != "on x" ||
		hdr.Get("X-Repo-Commit") != c.CommitOID {
		t.Errorf("resolve by feature%%2Fx: %d %q %s", status, body, hdr.Get("X-Repo-Commit"))
	}
	if status, _, body := do(http.MethodGet, api+"/revision/"+rev, e.token, nil); status != http.StatusOK || !strings.Contains(body, `"sha":"`+c.CommitOID+`"`) {
		t.Errorf("model info of feature/x: %d %s", status, body)
	}
	if status, hdr, body := do(http.MethodGet, api+"/tree/"+rev, e.token, nil); status != http.StatusOK || hdr.Get("X-Repo-Commit") != c.CommitOID ||
		!strings.Contains(body, `"notes.txt"`) {
		t.Errorf("tree of feature/x: %d %s %s", status, hdr.Get("X-Repo-Commit"), body)
	}
	if status, _, body := do(http.MethodGet, api+"/refs", e.token, nil); status != http.StatusOK ||
		!strings.Contains(body, `{"name":"feature/x","ref":"refs/heads/feature/x","targetCommit":"`+c.CommitOID+`"}`) {
		t.Errorf("refs: %d %s", status, body)
	}
	if status, _, _ := do(http.MethodGet, model+"/resolve/main/notes.txt", e.token, nil); status != http.StatusNotFound {
		t.Errorf("main serves the file of feature/x: %d", status)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1`, project+"/"+repo); n != 2 {
		t.Errorf("%d package.published events, want the create's and the commit's", n)
	}
}

// TestR_HF_026_AModelsNamesAreCountedWhileTheirCommitIsLive: the count a new name is held to, and the names a cleanup run reads, are those
// of a package whose commit is live: a model's branches and tags do not count for the model beside it, and the names a deleted model left
// on its commits in the trash do not count for the model created again under its ID, so they cannot fail the cleanup run of the
// repository (formats/huggingface.md R-HF-026, R-HF-004, Q-HF-185). Integration; two models of a file of 5 bytes and five names, under a
// second beside the stack's start.
func TestR_HF_026_AModelsNamesAreCountedWhileTheirCommitIsLive(t *testing.T) {
	e := newEnv(t)
	do := func(method, path string, body any) {
		t.Helper()
		if a := e.st.Do(e.r, method, base+path, e.writer, body); a.Status != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, a.Status, a.Body)
		}
	}
	const other = "acme/other"
	create := func(name string) {
		do(http.MethodPost, "api/repos/create", map[string]any{"name": name, "organization": "acme"})
	}
	for _, id := range []string{model, other} {
		create(strings.TrimPrefix(id, "acme/"))
		do(http.MethodPost, "api/models/"+id+"/commit/main", ndjson(`{"key":"header","value":{"summary":"Add"}}`, fileLine("a.txt", "hello")))
		do(http.MethodPost, "api/models/"+id+"/branch/dev", map[string]any{})
	}
	do(http.MethodPost, "api/models/"+other+"/tag/main", map[string]any{"tag": "v1"})
	do(http.MethodDelete, "api/repos/delete", map[string]any{"name": "other", "organization": "acme"})
	create("other")

	ctx := context.Background()
	repoID := e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, project, repo)
	if n := e.st.Number(`SELECT count(*) FROM huggingface_refs WHERE package = $1`, other); n != 3 {
		t.Errorf("%d rows of names of %s, want main and the two the trash keeps", n, other)
	}
	names, err := e.port.LocalPackageNames(ctx, repoID, []string{model, other})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{model: 2, other: 1} {
		var n int
		if err := e.db.InTx(ctx, func(tx meta.Tx) (err error) {
			n, err = e.port.CountLocalRefs(ctx, tx, repoID, id)
			return err
		}); err != nil || n != want {
			t.Errorf("the names of %s: %d (%v), want %d", id, n, err, want)
		}
		if len(names[id]) != want {
			t.Errorf("the names a cleanup run reads of %s: %+v, want %d", id, names[id], want)
		}
	}
}
