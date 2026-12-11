//go:build integration

package huggingfaceremote

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/test/hfstub"
)

// TestR_HF_009_APrivateRemoteReadsATokenInTheHubsSpelling: llama.cpp's sequence (the refs, the first page of the tree, a HEAD and a GET
// of the GGUF file) with a Quader token in the Hub's spelling, the one form llama.cpp sends (R-AUTH-022, ADR-368), is answered by a
// private remote as with the token itself; without a token the remote answers 401 with a challenge, and the same spelling on the
// management API is no credential. Integration, shard c; one GGUF of 112 bytes, seven requests.
func TestR_HF_009_APrivateRemoteReadsATokenInTheHubsSpelling(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start()
	repo := e.fresh()
	c := e.commit(hfstub.ModelGGUF, "main")
	f := file(c, hfstub.GGUFFile)
	hub := "Bearer " + token.HubSpelling(e.admin)
	if hub == "Bearer " {
		t.Fatal("the administrator's token has no Hub spelling")
	}
	for _, s := range []struct {
		method, path string
	}{
		{http.MethodGet, "api/models/" + hfstub.ModelGGUF + "/refs"},
		{http.MethodGet, "api/models/" + hfstub.ModelGGUF + "/tree/" + c.SHA + "?recursive=true"},
		{http.MethodHead, hfstub.ModelGGUF + "/resolve/" + c.SHA + "/" + hfstub.GGUFFile},
	} {
		if a := e.st.Do(r, s.method, base(repo)+s.path, "", nil, "Authorization", hub); a.Status != http.StatusOK {
			t.Fatalf("%s %s with the Hub spelling: %d %s", s.method, s.path, a.Status, a.Body)
		}
	}
	gguf := hfstub.ModelGGUF + "/resolve/" + c.SHA + "/" + hfstub.GGUFFile
	if a := e.st.Do(r, http.MethodGet, base(repo)+gguf, "", nil, "Authorization", hub); a.Status != http.StatusOK || string(a.Body) != string(f.Body) {
		t.Fatalf("the GGUF with the Hub spelling: %d, %d bytes, want %d", a.Status, len(a.Body), len(f.Body))
	}
	if a := e.st.Do(r, http.MethodGet, base(repo)+gguf, "", nil); a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("the GGUF without a token: %d %v", a.Status, a.Header)
	}
	if a := e.st.Do(r, http.MethodGet, "/api/v1/auth/whoami", "", nil, "Authorization", hub); a.Status != http.StatusUnauthorized {
		t.Errorf("the Hub spelling on the management API: %d %s", a.Status, a.Body)
	}
}
