package huggingface

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// localHost is a kit host of a local repository over the port's twin, seeded with the model of two commits on main, the first tagged
// v1.0.
func localHost(t *testing.T) *formattest.Host {
	t.Helper()
	h := formattest.NewHost(Format{}, formattest.HostOptions{
		Class: formats.Local, Data: &memStore{}, Uploads: newMemUploads(1024, 64<<10), Resolver: proceedResolver{}, XetTokens: fixedXetTokens{},
	})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	tagLocal(h, testModel, "v1.0", keptCommit)
	return h
}

// get serves a GET of a local host.
func get(t *testing.T, h *formattest.Host, method, path string) *formattest.Response {
	t.Helper()
	resp, err := h.Serve(context.Background(), method, path, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// The vectors of `git hash-object`: the file config.json of keptCommit, and the LFS pointer of its model.gguf, 26 bytes whose SHA-256 is
// lfsSHA256Kept; the pointer is 127 bytes.
const (
	gitOIDConfigKept  = "cd31464c20f76ae1d473e0d77b056f2747507c1e"
	gitOIDPointerKept = "d12348d4e57deff7ce5e434fc8dd620786eb1c51"
	lfsSHA256Kept     = "437b42f371e2f34c74a74ac32a9daef3d87f3fd993c4b1788d72e06a6377dc0f"
)

// TestR_HF_020_LocalReadsAnswerFromTheCommitRows: a local repository answers L1's read routes from its rows: the model info of main
// with its siblings and the repository's privacy, a tree whose regular file names its git blob SHA-1 and whose LFS file names the git
// blob SHA-1 of its pointer as `git hash-object` computes it, the refs with a tag and pull requests only when asked, a file by a tag with
// its commit, a HEAD from the listing, and RepoNotFound and RevisionNotFound for what the rows lack (R-HF-020). Unit tier, milliseconds;
// two commits of three files of a few dozen bytes.
func TestR_HF_020_LocalReadsAnswerFromTheCommitRows(t *testing.T) {
	h := localHost(t)

	resp := get(t, h, http.MethodGet, "api/models/"+testModel)
	var info localInfo
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &info) != nil {
		t.Fatalf("model info: %d %s", resp.Code, resp.Body.String())
	}
	if info.ID != testModel || info.ModelID != testModel || info.Author != "acme" || info.SHA != refusedCommit || !info.Private ||
		len(info.Siblings) != 3 || info.Tags == nil || info.LastModified == "" || info.CreatedAt == "" {
		t.Errorf("model info: %+v", info)
	}
	for _, member := range []string{`"disabled":false`, `"gated":false`, `"downloads":0`, `"likes":0`, `"tags":[]`} {
		if !strings.Contains(resp.Body.String(), member) {
			t.Errorf("model info lacks %s: %s", member, resp.Body.String())
		}
	}
	// A public repository is read without a credential, and its model is no private one.
	h.Repo().Visibility.Artifacts = repository.LevelPublic
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel); !strings.Contains(resp.Body.String(), `"private":false`) {
		t.Errorf("a public repository's model info: %d %s", resp.Code, resp.Body.String())
	}
	h.Repo().Visibility.Artifacts = ""

	resp = get(t, h, http.MethodGet, "api/models/"+testModel+"/tree/v1.0?recursive=true")
	var tree []Entry
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &tree) != nil || resp.Header().Get(headerRepoCommit) != keptCommit {
		t.Fatalf("tree of the tag: %d %v %s", resp.Code, resp.Header(), resp.Body.String())
	}
	byPath := map[string]Entry{}
	for _, e := range tree {
		byPath[e.Path] = e
	}
	if e := byPath["config.json"]; e.OID != gitOIDConfigKept || e.LFS != nil {
		t.Errorf("regular file: %+v, want the oid %s", e, gitOIDConfigKept)
	}
	if e := byPath["model.gguf"]; e.OID != gitOIDPointerKept || e.Size != 26 || e.LFS == nil ||
		*e.LFS != (LFS{OID: lfsSHA256Kept, Size: 26, PointerSize: 127}) {
		t.Errorf("LFS file: %+v %+v, want the pointer's oid %s", e, e.LFS, gitOIDPointerKept)
	}

	resp = get(t, h, http.MethodGet, "api/models/"+testModel+"/refs")
	want := `{"branches":[{"name":"main","ref":"refs/heads/main","targetCommit":"` + refusedCommit + `"}],` +
		`"tags":[{"name":"v1.0","ref":"refs/tags/v1.0","targetCommit":"` + keptCommit + `"}],"converts":[]}`
	if resp.Code != http.StatusOK || resp.Body.String() != want {
		t.Errorf("refs: %d %s, want %s", resp.Code, resp.Body.String(), want)
	}
	resp = get(t, h, http.MethodGet, "api/models/"+testModel+"/refs?include_prs=1")
	if !strings.HasSuffix(resp.Body.String(), `"converts":[],"pullRequests":[]}`) {
		t.Errorf("refs with include_prs: %s", resp.Body.String())
	}

	resp = get(t, h, http.MethodGet, testModel+"/resolve/v1.0/config.json")
	if resp.Code != http.StatusOK || resp.Body.String() != string(commitFiles(keptCommit)[0].data) || resp.Header().Get(headerRepoCommit) != keptCommit {
		t.Errorf("file by the tag: %d %v %q", resp.Code, resp.Header(), resp.Body.String())
	}
	resp = get(t, h, http.MethodHead, testModel+"/resolve/"+keptCommit+"/model.gguf")
	if resp.Code != http.StatusOK || resp.Header().Get("ETag") != `"`+lfsSHA256Kept+`"` || resp.Header().Get("X-Linked-Size") != "26" {
		t.Errorf("HEAD of the LFS file: %d %v", resp.Code, resp.Header())
	}

	for path, code := range map[string]string{
		"api/models/acme/nope":                                 codeRepoNotFound,
		"api/models/" + testModel + "/revision/nope":           codeRevisionNotFound,
		"api/models/" + testModel + "/revision/" + otherCommit: codeRevisionNotFound,
		testModel + "/resolve/main/nope.bin":                   codeEntryNotFound,
		"api/models/acme/nope/refs":                            codeRepoNotFound,
	} {
		resp := get(t, h, http.MethodGet, path)
		if resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != code {
			t.Errorf("%s: %d %s, want 404 %s", path, resp.Code, resp.Header().Get(headerErrorCode), code)
		}
	}
}

// TestR_HF_021_WriteRoutesServeTheClassesLocalAndVirtual: every write route of R-HF-021 serves the classes local and virtual (R-HF-035),
// so the dispatcher answers it 405 on a remote; on a local repository every write of a model is built, none answers 501, every write of a
// dataset answers 501 until a local repository takes datasets (R-HF-042, Q-HF-88), and every write answers 400 with create_pr; git's
// smart HTTP and other paths below a model's .git match no route (R-HF-021). Unit tier, milliseconds, no data.
func TestR_HF_021_WriteRoutesServeTheClassesLocalAndVirtual(t *testing.T) {
	h := localHost(t)
	writes, notBuilt, datasetWrites := 0, 0, 0
	for _, rt := range (Format{}).Routes() {
		write := rt.Kind == formats.Upload || rt.Kind == formats.Delete || rt.Kind == formats.Admin
		if write != slices.Equal(rt.Classes, []formats.Class{formats.Local, formats.Virtual}) {
			t.Errorf("route %s (%s) serves the classes %v", rt.Name, rt.Kind, rt.Classes)
		}
		if !write {
			continue
		}
		resp := get(t, h, rt.Method, rt.Examples[0]+"?create_pr=1")
		if resp.Code != http.StatusBadRequest {
			t.Errorf("%s %s?create_pr=1: %d, want 400", rt.Method, rt.Examples[0], resp.Code)
		}
		resp = get(t, h, rt.Method, rt.Examples[0])
		if strings.HasPrefix(rt.Name, "huggingface.dataset.") {
			datasetWrites++
			if resp.Code != http.StatusNotImplemented {
				t.Errorf("%s %s: %d, want 501 until a local repository takes datasets", rt.Method, rt.Examples[0], resp.Code)
			}
			continue
		}
		writes++
		if resp.Code == http.StatusNotImplemented {
			notBuilt++
		}
	}
	if datasetWrites != 13 {
		t.Errorf("%d write routes of a dataset, R-HF-042 has 13", datasetWrites)
	}
	if writes != 16 || notBuilt != 0 {
		t.Errorf("%d write routes of which %d answer 501, R-HF-021 has 16 and every one is built", writes, notBuilt)
	}
	for _, p := range []string{
		"acme/tiny.git/info/refs", "acme/tiny.git/info/lfs/objects/" + exampleSHA256, "acme/tiny.git/info/lfs/objects/nothex/12",
		"api/xet/write/acme/tiny/short/v1/xorbs/default/" + exampleSHA256, "api/models/acme/tiny/lfs-files/duplicate",
	} {
		for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			if r, _, err := (Format{}).Match(m, p); err == nil {
				t.Errorf("%s %s matches %s", m, p, r.Name)
			}
		}
	}
}

// TestR_HF_036_ACommitIsRemovedWholeAndNotWhileNamed: a commit goes with its version as a whole: a removal of some of its files answers
// 409, a commit a branch or a tag names answers 409 naming them unless the whole model goes, a trashed commit is gone from every route and
// its restore brings it back, and a cleanup rule keeps every named commit (R-HF-036, Q-HF-80, Q-HF-86). Unit tier, milliseconds; two
// commits of three files of a few dozen bytes.
func TestR_HF_036_ACommitIsRemovedWholeAndNotWhileNamed(t *testing.T) {
	ctx := context.Background()
	files := func(commits ...string) []string {
		var out []string
		for _, c := range commits {
			for _, f := range commitFiles(c) {
				out = append(out, FilePath(testModel, c, f.path))
			}
		}
		return out
	}
	h := localHost(t)
	if err := h.Remove(ctx, nil, "delete", files(keptCommit)[:1]...); errs.KindOf(err) != errs.Conflict {
		t.Errorf("some files of a commit: %v, want 409", err)
	}
	err := h.Remove(ctx, nil, "delete", files(refusedCommit)...)
	if errs.KindOf(err) != errs.Conflict || !strings.Contains(err.Error(), "main") {
		t.Errorf("the commit main names: %v, want 409 naming main", err)
	}
	protOf, err := (Format{}).CleanupProtected(ctx, h, h.Ref(), []string{testModel})
	prot := protOf[testModel]
	if err != nil || len(prot[keptCommit]) != 1 || prot[keptCommit][0].Detail != "v1.0" || len(prot[refusedCommit]) != 1 || prot[refusedCommit][0].Detail != "main" {
		t.Errorf("cleanup protection: %v %v", prot, err)
	}

	tagLocal(h, testModel, "v1.0", refusedCommit)
	if err := h.Remove(ctx, nil, "trash", files(keptCommit)...); err != nil {
		t.Fatalf("the trash of an unnamed commit: %v", err)
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/revision/"+keptCommit); resp.Code != http.StatusNotFound {
		t.Errorf("a trashed commit: %d", resp.Code)
	}
	if err := h.Restore(ctx, nil, files(keptCommit)...); err != nil {
		t.Fatal(err)
	}
	if resp := get(t, h, http.MethodGet, testModel+"/resolve/"+keptCommit+"/config.json"); resp.Code != http.StatusOK {
		t.Errorf("a restored commit: %d %s", resp.Code, resp.Body.String())
	}

	if err := h.Remove(ctx, nil, "trash", files(keptCommit, refusedCommit)...); err != nil {
		t.Fatalf("the whole model: %v", err)
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel); resp.Code != http.StatusNotFound || resp.Header().Get(headerErrorCode) != codeRepoNotFound {
		t.Errorf("a trashed model: %d %v", resp.Code, resp.Header())
	}
}

// TestR_HF_037_TheModelsAndTheCommitsURLRedirectToTheirPages: the model's URL create_repo answers and the commit URL hf upload prints
// redirect a browser to the model's and the commit's page of the addressed repository's project, below /ui/ on the web interface's
// origin the host's Page names, on a local and on a remote repository, whether or not the model exists (R-HF-021, R-HF-037, Q-HF-129).
// Unit tier, milliseconds, no data.
func TestR_HF_037_TheModelsAndTheCommitsURLRedirectToTheirPages(t *testing.T) {
	remote := remoteHost(upstream(), formattest.HostOptions{})
	for _, h := range []*formattest.Host{localHost(t), remote} {
		page := formattest.DefaultBaseURL + "/ui/projects/" + h.Ref().Name.Project + "/packages/huggingface/"
		for p, want := range map[string]string{
			testModel:                           page + "acme/tiny",
			testModel + "/commit/" + keptCommit: page + "acme/tiny@" + keptCommit,
			"acme/nope":                         page + "acme/nope",
		} {
			resp := get(t, h, http.MethodGet, p)
			if loc := resp.Header().Get("Location"); resp.Code != http.StatusFound || loc != want {
				t.Errorf("%s %s: %d to %q, want 302 to %s", h.Ref().Class, p, resp.Code, loc, want)
			}
		}
	}
	if got := pageRoute("ml", "a b/c", ""); got != "projects/ml/packages/huggingface/a%20b/c" {
		t.Errorf("pageRoute escapes to %s", got)
	}
	// An endpoint that names no page of the web interface (endpoints.md Q-EP-112) has no page to send the browser to.
	sealed := remoteHost(upstream(), formattest.HostOptions{NoPageLinks: true})
	if resp := get(t, sealed, http.MethodGet, testModel); resp.Code != http.StatusNotFound || resp.Header().Get("Location") != "" {
		t.Errorf("without page links: %d to %q, want 404", resp.Code, resp.Header().Get("Location"))
	}
}
