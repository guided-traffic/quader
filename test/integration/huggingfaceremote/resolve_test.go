//go:build integration

package huggingfaceremote

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/hfstub"
)

// cacheWith is the cache section of a repository with a metadata period of ttl seconds.
func cacheWith(ttl int) map[string]any {
	return map[string]any{"cache": map[string]any{
		"storeArtifacts": true, "metadataTtlSeconds": ttl, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
		"maxStaleSeconds": 0, "unusedRetentionHours": 0,
	}}
}

// sha is the member sha of a model info.
func sha(t *testing.T, body []byte) string {
	t.Helper()
	var doc struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("no model info: %v %s", err, body)
	}
	return doc.SHA
}

// TestR_HF_001_TheFormatsListNamesHuggingface: the formats list names huggingface with the classes local, remote and virtual (R-HF-020,
// R-HF-035), its base path and the one preset of huggingface.co. Integration, shard c; one request, no data.
func TestR_HF_001_TheFormatsListNamesHuggingface(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	a := e.st.Do(r, http.MethodGet, "/api/v1/formats", e.admin, nil)
	var list struct {
		Formats []struct {
			Name             string   `json:"name"`
			ProtocolBasePath string   `json:"protocolBasePath"`
			Classes          []string `json:"classes"`
			UpstreamPresets  []struct {
				URL     string `json:"url"`
				Default bool   `json:"default"`
			} `json:"upstreamPresets"`
		} `json:"formats"`
	}
	if err := json.Unmarshal(a.Body, &list); a.Status != http.StatusOK || err != nil {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	for _, f := range list.Formats {
		if f.Name != "huggingface" {
			continue
		}
		if f.ProtocolBasePath != "/api/huggingface/{project}/{key}/" || strings.Join(f.Classes, ",") != "local,remote,virtual" ||
			len(f.UpstreamPresets) != 1 || f.UpstreamPresets[0].URL != "https://huggingface.co/" || !f.UpstreamPresets[0].Default {
			t.Errorf("huggingface: %+v", f)
		}
		return
	}
	t.Fatalf("the formats list names no huggingface: %s", a.Body)
}

// TestR_HF_004_ABranchNamesOneCommitAtATime: the model info and a HEAD of resolve/main name the same commit; after the stub moves main,
// both name the first until the metadata period (2 s here) ends and the second after it. Integration, shard c; about 3 s of it the
// period, documents of a few hundred bytes.
func TestR_HF_004_ABranchNamesOneCommitAtATime(t *testing.T) {
	e := newEnv(t, cacheWith(2))
	r := e.start()
	repo := e.fresh()
	first := e.commit(hfstub.ModelTiny, "main").SHA
	pair := func() (info, head string) {
		t.Helper()
		a := e.get(r, repo, "api/models/"+hfstub.ModelTiny)
		h := e.do(r, http.MethodHead, repo, hfstub.ModelTiny+"/resolve/main/config.json")
		if a.Status != http.StatusOK || h.Status != http.StatusOK {
			t.Fatalf("model info %d, HEAD %d", a.Status, h.Status)
		}
		return sha(t, a.Body), h.Header.Get("X-Repo-Commit")
	}
	if info, head := pair(); info != first || head != first {
		t.Fatalf("before the move: model info %s, HEAD %s, want %s", info, head, first)
	}
	fetched := time.Now()
	second, err := e.stub.MoveBranch(hfstub.ModelTiny, "main")
	if err != nil {
		t.Fatal(err)
	}
	if info, head := pair(); info != first || head != first {
		t.Errorf("within the period: model info %s, HEAD %s, want both %s", info, head, first)
	}
	time.Sleep(time.Until(fetched.Add(2*time.Second + 300*time.Millisecond)))
	if info, head := pair(); info != second || head != second {
		t.Errorf("after the period: model info %s, HEAD %s, want both %s", info, head, second)
	}
}

// TestR_HF_004_AModelTheUpstreamDroppedAnswersItsLastCommit: after a file of commit C was fetched, the stub answers the model as gone
// (404 RepoNotFound to the remote's token, the live Hub's 401 without X-Error-Code to an anonymous remote); once the metadata period
// (1 s) ends, revision/main still answers C, on either remote. Integration, shard c; a file of a few hundred bytes per remote.
func TestR_HF_004_AModelTheUpstreamDroppedAnswersItsLastCommit(t *testing.T) {
	e := newEnv(t, cacheWith(1))
	r := e.start()
	c := e.commit(hfstub.ModelTiny, "main").SHA
	for _, repo := range []string{rToken, e.fresh()} {
		if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/main/config.json"); a.Status != http.StatusOK {
			t.Fatalf("%s: the file: %d %s", repo, a.Status, a.Body)
		}
	}
	e.stub.SetMode(hfstub.Mode{Gone: []string{hfstub.ModelTiny}})
	time.Sleep(1300 * time.Millisecond)
	for _, repo := range []string{rToken, "hf-1"} {
		a := e.get(r, repo, "api/models/"+hfstub.ModelTiny+"/revision/main")
		if a.Status != http.StatusOK || sha(t, a.Body) != c {
			t.Errorf("%s: revision/main after the upstream dropped the model: %d %s, want the commit %s", repo, a.Status, a.Body, c)
		}
	}
	if n := e.stub.Counts().OfKind(hfstub.KindModelInfo, http.MethodGet); n < 2 {
		t.Errorf("the upstream was asked %d times for a model info, want it asked again after the period", n)
	}
}

// TestR_HF_005_AListingOfThreeUpstreamPagesIsServedInOnePage: a model whose tree spans three upstream pages is listed in one page
// without Link; a second request sends nothing upstream. So is a dataset whose first page ends on a path of 1,024 bytes, with the longest
// cursor the format takes in the key of the page after it. Integration, shard c; nine entries and five.
func TestR_HF_005_AListingOfThreeUpstreamPagesIsServedInOnePage(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	repo := e.fresh()
	var entries []struct {
		Type, Path string
	}
	a := e.get(r, repo, "api/models/"+hfstub.ModelPaged+"/tree/main?recursive=true&expand=false")
	if err := json.Unmarshal(a.Body, &entries); a.Status != http.StatusOK || err != nil || len(entries) != 9 || a.Header.Get("Link") != "" {
		t.Fatalf("the tree: %d, Link %q, %s", a.Status, a.Header.Get("Link"), a.Body)
	}
	pages := e.stub.Counts().OfKind(hfstub.KindTree, http.MethodGet)
	if pages != 3 {
		t.Errorf("%d upstream pages fetched, want 3", pages)
	}
	before := e.stub.Counts().Total()
	if a := e.get(r, repo, "api/models/"+hfstub.ModelPaged+"/tree/main?recursive=true&expand=false"); a.Status != http.StatusOK {
		t.Fatalf("the tree again: %d", a.Status)
	}
	if n := e.stub.Counts().Total() - before; n != 0 {
		t.Errorf("the second listing sent %d requests upstream", n)
	}

	// The cursor is part of the stored page's key, an index row of at most 2,704 bytes: the longest one of the longest ID is stored.
	c := e.commit(hfstub.DatasetLongPaths, hfstub.DefaultBranch)
	a = e.get(r, repo, "api/"+hfstub.DatasetLongPaths+"/tree/main?recursive=true&expand=false")
	if err := json.Unmarshal(a.Body, &entries); a.Status != http.StatusOK || err != nil || len(entries) != 5 || entries[3].Path != hfstub.LongPath() {
		t.Fatalf("the tree with a path of 1,024 bytes: %d %v %s", a.Status, err, a.Body)
	}
	if n := e.st.Number(`SELECT max(length(e.variant)) FROM remote_cache_entries e WHERE e.path = $1`,
		"api/"+hfstub.DatasetLongPaths+"/tree/"+c.SHA); n != int64(len("cursor=")+hfstub.LongCursor) {
		t.Errorf("the longest variant of the stored pages has %d bytes", n)
	}
}

// TestR_HF_006_AFileIsFetchedByItsCommitThroughTheUpstreamsRedirects: once the listing is stored a HEAD sends nothing upstream; a GET of
// resolve/main fetches resolve/<commit> from the Hub with the remote's token, follows the Hub's 302 to the CDN host (an LFS file) or its
// 307 to resolve-cache on the same host (a file in git), the CDN receiving no Authorization; a range of the stored file answers 206 from
// the store. Integration, shard c; two files of a few hundred bytes.
func TestR_HF_006_AFileIsFetchedByItsCommitThroughTheUpstreamsRedirects(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	c := e.commit(hfstub.ModelTiny, "main")
	if a := e.do(r, http.MethodHead, rToken, hfstub.ModelTiny+"/resolve/main/tokenizer.json"); a.Status != http.StatusOK {
		t.Fatalf("the first HEAD: %d %s", a.Status, a.Body)
	}
	e.stub.Reset()
	if a := e.do(r, http.MethodHead, rToken, hfstub.ModelTiny+"/resolve/main/config.json"); a.Status != http.StatusOK || a.Header.Get("X-Repo-Commit") != c.SHA {
		t.Fatalf("a HEAD from the stored listing: %d %v", a.Status, a.Header)
	}
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("a HEAD with the listing stored sent %d requests upstream", n)
	}

	for _, p := range []string{"model.safetensors", "config.json"} {
		f := file(c, p)
		a := e.get(r, rToken, hfstub.ModelTiny+"/resolve/main/"+p)
		if a.Status != http.StatusOK || string(a.Body) != string(f.Body) || a.Header.Get("X-Repo-Commit") != c.SHA {
			t.Errorf("%s: %d, %d bytes, %v", p, a.Status, len(a.Body), a.Header)
		}
	}
	counts := e.stub.Counts()
	for _, want := range []struct {
		path string
		n    int
	}{
		{"/" + hfstub.ModelTiny + "/resolve/" + c.SHA + "/model.safetensors", 1},
		{"/" + hfstub.ModelTiny + "/resolve/" + c.SHA + "/config.json", 1},
		{"/api/resolve-cache/models/" + hfstub.ModelTiny + "/" + c.SHA + "/config.json", 1},
	} {
		if n := counts.Requests(http.MethodGet, want.path); n != want.n {
			t.Errorf("GET %s: %d requests, want %d", want.path, n, want.n)
		}
	}
	if n := counts.OfKind(hfstub.KindResolve, "") - counts.Requests(http.MethodGet, "/"+hfstub.ModelTiny+"/resolve/"+c.SHA+"/model.safetensors") -
		counts.Requests(http.MethodGet, "/"+hfstub.ModelTiny+"/resolve/"+c.SHA+"/config.json"); n != 0 {
		t.Errorf("%d other requests of resolve, by a branch or a HEAD", n)
	}
	if n := counts.OfKind(hfstub.KindCDN, http.MethodGet); n != 1 {
		t.Errorf("%d GETs of the CDN, want 1", n)
	}
	if n := counts.WithAuth(hfstub.DefaultCDNHost, "Bearer"); n != 0 {
		t.Errorf("the CDN received the remote's token %d times", n)
	}
	if n := counts.WithAuth(hfstub.HubLoopbackHost, "Bearer"); n == 0 {
		t.Error("the Hub never received the remote's token")
	}

	e.stub.Reset()
	f := file(c, "model.safetensors")
	a := e.get(r, rToken, hfstub.ModelTiny+"/resolve/main/model.safetensors", "Range", "bytes=4-")
	if a.Status != http.StatusPartialContent || string(a.Body) != string(f.Body[4:]) ||
		a.Header.Get("Content-Range") != "bytes 4-"+strconv.Itoa(len(f.Body)-1)+"/"+strconv.Itoa(len(f.Body)) {
		t.Errorf("a range of the stored file: %d %v", a.Status, a.Header)
	}
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("a range of the stored file sent %d requests upstream", n)
	}
}
