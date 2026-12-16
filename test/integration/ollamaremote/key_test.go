//go:build integration

package ollamaremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/ollamastub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// remoteKey is the public half of a remote's key as the API answers it.
func (e *tenv) remoteKey(t *testing.T, proj, repo string) (publicKey, fingerprint string) {
	t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+proj+"/repositories/"+repo+"/ollama/remote-key", e.admin, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("the key of %s/%s: %d %s", proj, repo, a.Status, a.Body)
	}
	m := a.JSON(t)
	publicKey, _ = m["publicKey"].(string)
	fingerprint, _ = m["fingerprint"].(string)
	return publicKey, fingerprint
}

// TestR_OLL_011_TheRemotesOwnKey: a remote created as a user creates one holds an ed25519 key whose public half the API answers and
// whose private half is stored sealed; a remote written without one, as quader migrate writes a preset of the project upstream without
// a key ring, gets its key at its first use (Q-OLL-29); a stub that challenges every request gets the signed token request, verifies it with that public key,
// and the manifest and its blob are fetched with the token, which the object store the blob is redirected to never receives; a
// challenge whose realm is on another host is not followed; and a remote takes no push.
func TestR_OLL_011_TheRemotesOwnKey(t *testing.T) {
	e := newEnv(t, "written")
	e.remote("reg", e.registry(), nil)
	e.remote("realm", e.registry(), nil)
	smol := e.manifest(ollamastub.ModelSmol, ollamastub.TagSmol)

	var pub, fp string
	t.Run("R-OLL-011 the API answers the public half and the private half is sealed", func(t *testing.T) {
		e := e.at(t)
		pub, fp = e.remoteKey(t, project, "reg")
		if !strings.HasPrefix(pub, "ssh-ed25519 AAAA") || !strings.HasPrefix(fp, "SHA256:") {
			t.Fatalf("publicKey %q, fingerprint %q", pub, fp)
		}
		id := e.repoID(t, project, "reg")
		if e.st.Number(`SELECT count(*) FROM ollama_remote_keys WHERE repo_id = $1`, id) != 1 {
			t.Fatal("the remote holds no row in ollama_remote_keys")
		}
		sealed := e.st.Text(`SELECT private_key FROM ollama_remote_keys WHERE repo_id = $1`, id)
		if !strings.HasPrefix(sealed, "v1:") || strings.Contains(sealed, strings.TrimPrefix(pub, "ssh-ed25519 ")) {
			t.Fatalf("the private half is not a sealed value: %.12q…", sealed)
		}
		if again, _ := e.remoteKey(t, project, "reg"); again != pub {
			t.Fatal("a second read answers another key")
		}
	})

	t.Run("R-OLL-011 a remote written without its key, as quader migrate writes a preset, gets it at its first use", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID(t, project, "written")
		if n := e.st.Number(`SELECT count(*) FROM ollama_remote_keys WHERE repo_id = $1`, id); n != 0 {
			t.Fatalf("the remote holds %d keys before its first use", n)
		}
		first, _ := e.remoteKey(t, project, "written")
		if again, _ := e.remoteKey(t, project, "written"); again != first || first == pub {
			t.Fatalf("the written remote's key %q, then %q; the created one's %q", first, again, pub)
		}
	})

	t.Run("R-OLL-011 a challenge on the upstream's host gets the signed token request, and the manifest is fetched", func(t *testing.T) {
		e := e.at(t)
		if err := e.stub.AddKey(pub); err != nil {
			t.Fatal(err)
		}
		e.stub.SetMode(ollamastub.Mode{Challenge: true})
		t.Cleanup(func() { e.stub.SetMode(ollamastub.Mode{}) })
		a := e.get("reg", manifestPath(ollamastub.ModelSmol, ollamastub.TagSmol))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, smol.Body) {
			t.Fatalf("manifest: %d %s", a.Status, a.Body)
		}
		reqs := e.stub.TokenRequests()
		if len(reqs) == 0 || reqs[0].Fingerprint != fp || reqs[0].Host != e.run.Host || reqs[0].Service != "ollama" {
			t.Fatalf("token requests %+v, want one signed by %s on %s", reqs, fp, e.run.Host)
		}
	})

	t.Run("R-OLL-013 the blob is fetched with the token, and the object store it is redirected to never receives it", func(t *testing.T) {
		e := e.at(t)
		e.stub.SetMode(ollamastub.Mode{Challenge: true})
		t.Cleanup(func() { e.stub.SetMode(ollamastub.Mode{}) })
		gguf := layer(smol, ollamastub.MediaModel)
		a := e.get("reg", blobPath(ollamastub.ModelSmol, gguf.Digest))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, e.blob(gguf.Digest)) {
			t.Fatalf("blob: %d, %d bytes", a.Status, len(a.Body))
		}
		if e.stub.Counts().WithAuth(ollamastub.RegistryLoopbackHost, "Bearer") == 0 {
			t.Fatal("no request of the registry carried the token")
		}
		if n := len(e.stub.TokenRequests()); n != 1 {
			t.Fatalf("%d token requests for the manifest and its blob, want the one whose token both used", n)
		}
		if n, auth := e.onHost(ollamastub.DefaultR2Host), e.withAuth(ollamastub.DefaultR2Host); n == 0 || auth != 0 {
			t.Fatalf("the object store had %d requests, %d of them with an Authorization", n, auth)
		}
	})

	t.Run("R-OLL-011 a challenge whose realm is on another host is not followed: 502", func(t *testing.T) {
		e := e.at(t)
		e.stub.SetMode(ollamastub.Mode{Challenge: true, RealmElsewhere: true})
		t.Cleanup(func() { e.stub.SetMode(ollamastub.Mode{}) })
		a := e.get("realm", manifestPath(ollamastub.ModelSmol, ollamastub.TagSmol))
		if a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "not on the upstream's own host") {
			t.Fatalf("manifest: %d %s", a.Status, a.Body)
		}
		// The token requests of the remote reg's background work may still arrive on the upstream's own host; none goes elsewhere.
		if n := e.onHost(ollamastub.DefaultAuthHost); n != 0 {
			t.Fatalf("the realm on another host was asked %d times", n)
		}
		for _, r := range e.stub.TokenRequests() {
			if stubkit.HostName(r.Host) != ollamastub.RegistryLoopbackHost {
				t.Fatalf("a token was granted on %s", r.Host)
			}
		}
	})

	t.Run("R-OLL-011 a remote takes no push: 405", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPost, "/api/ollama/"+project+"/reg/v2/"+ollamastub.ModelSmol+"/blobs/uploads/", e.admin, nil)
		if a.Status != http.StatusMethodNotAllowed {
			t.Fatalf("a push to a remote: %d %s", a.Status, a.Body)
		}
	})
}
