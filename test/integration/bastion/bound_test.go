//go:build integration

package bastion

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

// The repositories of a bound host's format other than the registry root's (R-BAS-057, Q-BAS-563).
const (
	tfLocal     = testenv.DefaultProject + "/tf-local"
	ollamaLocal = testenv.DefaultProject + "/ollama-local"
)

// TestR_BAS_057_TerraformsDiscoveryThroughABoundBastion: a Bastion whose host the main installation binds to a Terraform registry
// serves the discovery document the format declares at the root of that host, as the main installation does, so terraform init
// finds the registry through the Bastion; the handshake names the binding and its format. About 1 s, one document of 100 bytes.
func TestR_BAS_057_TerraformsDiscoveryThroughABoundBastion(t *testing.T) {
	w := newWorld(t, worldOptions{
		Endpoints: `{"default":{"host_roots":{"` + baseHost + `":"` + tfLocal + `"}}}`,
		Seed: func(w *world) {
			w.st.Repository(tfLocal, "local", "terraform", "")
			w.st.Policy("tf-read", []string{"read"}, []string{tfLocal}, testenv.Person{ID: w.full.pid, Name: "acme-full", Kind: "service_account"})
		},
	})
	b := w.newBastion(t, bastionOptions{Configure: relaxed}).wait()
	r := b.reps[0]
	base := "/api/terraform/" + tfLocal + "/"
	want := `{"modules.v1":"` + base + `v1/modules/","providers.v1":"` + base + `v1/providers/"}`
	for range 2 {
		if got := r.get(t, "/.well-known/terraform.json", w.full.token); got.Status != http.StatusOK || string(got.Body) != want {
			t.Fatalf("the discovery document through the Bastion: %d %s, want %s", got.Status, got.Body, want)
		}
	}
	if got := r.get(t, "/.well-known/terraform.json", ""); got.Status != http.StatusUnauthorized {
		t.Fatalf("an anonymous discovery of the private registry: %d %s", got.Status, got.Body)
	}
}

// TestR_BAS_057_OllamaPullsThroughABoundBastion: a Bastion whose host the main installation binds to an Ollama repository serves
// Ollama's sequence for a private model as the main installation does: the Bastion's own challenge names the scope Ollama asks for,
// the token request Ollama signs for the Bastion's host is passed to the main installation and verified there (R-AUTH-050), and the
// registry token it answers reads the manifest, a blob and the GGUF in parts from its discovery's Location through the Bastion
// (formats/ollama.md R-OLL-006, R-OLL-007). About 2 s, a model of a 256-byte GGUF.
func TestR_BAS_057_OllamaPullsThroughABoundBastion(t *testing.T) {
	var alice string
	w := newWorld(t, worldOptions{
		Endpoints: `{"default":{"host_roots":{"` + baseHost + `":"` + ollamaLocal + `"}}}`,
		Seed: func(w *world) {
			w.st.Repository(ollamaLocal, "local", "ollama", "")
			p := w.st.User("alice")
			w.st.Policy("ollama-writers", []string{"read", "deploy"}, []string{ollamaLocal}, p)
			alice = w.st.Token(p, scope.Default())
		},
	})
	key := ollamaclient.ServerKey(t, "alice's gpu server")
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey()))) + " ollama@server"
	if a := w.api("POST", "/api/v1/ollama-keys", alice, map[string]any{"publicKey": line, "description": "the gpu server"}); a.Status != http.StatusCreated {
		t.Fatalf("register the Ollama key: %d %s", a.Status, a.Body)
	}

	// The model is pushed at the main installation's own door with alice's token, which the bound host accepts as it is.
	m := ollamaclient.NewModel("llama", 256, []byte("{{ .Prompt }}"))
	pusher := ollamaclient.New(t, w.main.Addr("default"), key)
	pusher.Token = alice
	if a := pusher.Push(baseURL, "team/llama", "1", m); a.Status != http.StatusCreated {
		t.Fatalf("the push at the main installation: %d %s", a.Status, a.Body)
	}
	w.setUpOlderThanTheFeed()

	b := w.newBastion(t, bastionOptions{Configure: relaxed}).wait()
	o := ollamaclient.New(t, b.reps[0].srv.ClientAddr().String(), key)
	first := o.Send(http.MethodGet, baseURL+"/v2/team/llama/manifests/1", nil, 0, nil, false)
	challenge := `Bearer realm="` + baseURL + `/v2/_token",service="` + baseHost + `",scope="repository:team/llama:pull"`
	if first.Status != http.StatusUnauthorized || first.Header.Get("WWW-Authenticate") != challenge {
		t.Fatalf("the challenge through the Bastion: %d %q, want %q", first.Status, first.Header.Get("WWW-Authenticate"), challenge)
	}
	got := o.Manifest(baseURL, "team/llama", "1")
	if got.Status != http.StatusOK || !bytes.Equal(got.Body, m.Manifest) || o.Tokens != 1 {
		t.Fatalf("the manifest through the Bastion: %d %s after %d token requests", got.Status, got.Body, o.Tokens)
	}
	template := m.Blobs[len(m.Blobs)-1].Data
	if a := o.Call(http.MethodGet, baseURL+"/v2/team/llama/blobs/"+ollamaclient.Sha(template), nil, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, template) {
		t.Fatalf("a blob through the Bastion: %d %s", a.Status, a.Body)
	}
	// The GGUF as server/download.go reads it: the discovery, then three parts from its Location without a credential.
	gguf := m.Blobs[1].Data
	if file := o.PullBlob(baseURL, "team/llama", ollamaclient.Sha(gguf)); !bytes.Equal(file, gguf) {
		t.Fatal("the GGUF read through the Bastion differs")
	}
}
