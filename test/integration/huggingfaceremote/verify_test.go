//go:build integration

package huggingfaceremote

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/hfstub"
)

// TestR_HF_007_AFileWithOneWrongByteIsNeverStored: the stub serves an LFS file (verified by its SHA-256) and a file in git (by its git
// blob SHA-1) with one wrong byte; the client's connection is cut before the body's end, nothing is stored, and once the stub serves
// the right bytes a second request fetches again and is served. Integration, shard c; two files of a few hundred bytes, each twice.
func TestR_HF_007_AFileWithOneWrongByteIsNeverStored(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	c := e.commit(hfstub.ModelTiny, "main")
	for _, tc := range []struct{ file, kind string }{{"model.safetensors", hfstub.KindCDN}, {"config.json", hfstub.KindResolveCache}} {
		t.Run(tc.file, func(t *testing.T) {
			e := e.at(t)
			repo := e.fresh()
			f := file(c, tc.file)
			e.stub.SetMode(hfstub.Mode{Corrupt: []string{hfstub.ModelTiny + "/" + tc.file}})
			got := e.stream(r, repo, hfstub.ModelTiny+"/resolve/main/"+tc.file)
			if got.status == http.StatusOK && got.err == nil && len(got.body) == len(f.Body) {
				t.Fatalf("the altered file was served whole: %d bytes", len(got.body))
			}
			if n := e.stored(repo, hfstub.ModelTiny, c.SHA); n != 0 {
				t.Errorf("%d files stored after the altered body", n)
			}
			fetched := e.stub.Counts().OfKind(tc.kind, http.MethodGet)
			e.stub.SetMode(hfstub.Mode{})
			if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/main/"+tc.file); a.Status != http.StatusOK || string(a.Body) != string(f.Body) {
				t.Fatalf("after the stub serves the right bytes: %d, %d bytes %s", a.Status, len(a.Body), a.Body)
			}
			if n := e.stub.Counts().OfKind(tc.kind, http.MethodGet); n != fetched+1 {
				t.Errorf("the second request fetched %d times, want once", n-fetched)
			}
			if n := e.stored(repo, hfstub.ModelTiny, c.SHA); n != 1 {
				t.Errorf("%d files stored after the right body, want 1", n)
			}
		})
	}
}

// TestR_HF_008_NoXetSignalReachesAClient: the stub sends every Xet signal of the live capture (X-Xet-Hash, X-Xet-Refresh-Route, Link
// rel="xet-auth" and "xet-reconstruction-info" on an LFS file's redirect, xetHash in the tree and in the siblings with blobs=true);
// no answer of Quader on the routes a client with hf_xet reads carries one for a file at or below the Xet threshold, and Quader asks the
// upstream for no Xet token (Quader's own Xet read of a larger file is TestR_HF_034_ARemotesFileIsReadByXet). Integration, shard c;
// documents and one file of a few hundred bytes.
func TestR_HF_008_NoXetSignalReachesAClient(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	repo := e.fresh()
	c := e.commit(hfstub.ModelTiny, "main")
	for _, a := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "api/models/" + hfstub.ModelTiny + "?blobs=true", http.StatusOK},
		{http.MethodGet, "api/models/" + hfstub.ModelTiny + "/revision/main?blobs=true", http.StatusOK},
		{http.MethodGet, "api/models/" + hfstub.ModelTiny + "/tree/main?recursive=true&expand=true", http.StatusOK},
		{http.MethodHead, hfstub.ModelTiny + "/resolve/main/model.safetensors", http.StatusOK},
		{http.MethodGet, hfstub.ModelTiny + "/resolve/main/model.safetensors", http.StatusOK},
		{http.MethodGet, hfstub.ModelTiny + "/resolve/" + c.SHA + "/model.safetensors", http.StatusOK},
	} {
		got := e.do(r, a.method, repo, a.path)
		if got.Status != a.status {
			t.Errorf("%s %s: %d, want %d: %s", a.method, a.path, got.Status, a.status, got.Body)
		}
		if s := xetSignals(got.Header, got.Body); len(s) > 0 {
			t.Errorf("%s %s carries Xet signals: %s", a.method, a.path, strings.Join(s, "; "))
		}
	}
	form := url.Values{"paths": {"model.safetensors", "config.json"}}.Encode()
	got := e.st.Do(r, http.MethodPost, base(repo)+"api/models/"+hfstub.ModelTiny+"/paths-info/main", e.admin, form,
		"Content-Type", "application/x-www-form-urlencoded")
	if got.Status != http.StatusOK || !strings.Contains(string(got.Body), "model.safetensors") {
		t.Errorf("paths-info: %d %s", got.Status, got.Body)
	}
	if s := xetSignals(got.Header, got.Body); len(s) > 0 {
		t.Errorf("paths-info carries Xet signals: %s", strings.Join(s, "; "))
	}
	if n := e.stub.Counts().OfKind(hfstub.KindXetToken, ""); n != 0 {
		t.Errorf("the upstream was asked %d times for a Xet token", n)
	}
}

// TestR_HF_009_TheRemotesTokenReadsAModelOnlyItsAccountMayRead: a model the stub serves only to its account is read through the remote
// with the account's token by a Quader token; the CDN receives no Authorization; an anonymous whoami-v2 answers 401 with a challenge. Integration, shard c; a file of a few hundred bytes.
func TestR_HF_009_TheRemotesTokenReadsAModelOnlyItsAccountMayRead(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	c := e.commit(hfstub.ModelPrivate, "main")
	f := file(c, "model.safetensors")
	if a := e.get(r, rToken, hfstub.ModelPrivate+"/resolve/main/model.safetensors"); a.Status != http.StatusOK || string(a.Body) != string(f.Body) {
		t.Fatalf("the private model through the remote's token: %d %s", a.Status, a.Body)
	}
	counts := e.stub.Counts()
	if n := counts.WithAuth(hfstub.DefaultCDNHost, "Bearer"); n != 0 || counts.OnHost(hfstub.DefaultCDNHost) != 1 {
		t.Errorf("the CDN: %d requests, %d with the token", counts.OnHost(hfstub.DefaultCDNHost), n)
	}
	a := e.st.Do(r, http.MethodGet, base(rToken)+"api/whoami-v2", "", nil)
	if a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("an anonymous whoami-v2: %d %v", a.Status, a.Header)
	}
}
