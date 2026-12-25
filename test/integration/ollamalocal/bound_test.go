//go:build integration

package ollamalocal

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

// TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost runs Ollama's sequences against the two bound hosts, on the area's shared
// installation, in the order a team meets them: alice's server pushes a model with the key she registered, Ollama pulls it, a stranger's
// server is refused, a public model needs no key, a model of more than one part is taken, and a revoked key ends the parts' grant.
func TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost(t *testing.T) {
	e := newEnv(t)
	alice := e.ollama(e.key)
	bound, models := on(boundHost), on(publicHost)
	m := ollamaclient.NewModel("llama", 3<<10, []byte("{{ .System }} {{ .Prompt }}"))
	weights := m.Blobs[1].Data

	t.Run("R-OLL-006 R-OLL-008 R-OLL-009 a push through the bound host signs its token requests with the registered key", func(t *testing.T) {
		alice := alice.For(t)
		e := e.at(t)
		if a := alice.Push(bound, "team/llama", "3b", m); a.Status != http.StatusCreated {
			t.Fatalf("push: %d %s", a.Status, a.Body)
		}
		if alice.Tokens == 0 {
			t.Fatal("the push asked for no token: the bound host did not challenge it")
		}
		if a := alice.Push(models, "library/tiny", "1", ollamaclient.NewModel("tiny", 512, []byte("{{ .Prompt }}"))); a.Status != http.StatusCreated {
			t.Fatalf("push to the public repository: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM ollama_manifests om JOIN repositories r ON r.id = om.repo_id WHERE r.key = $1 AND om.name = 'team/llama'`, private); n != 1 {
			t.Fatalf("%d manifest rows of team/llama", n)
		}
	})

	t.Run("R-OLL-001 the format is listed and the bound host's /v2/ is its repository's", func(t *testing.T) {
		e := e.at(t)
		alice := alice.For(t)
		a := e.st.Do(e.rep, http.MethodGet, "/api/v1/formats", e.alice, nil)
		var list struct {
			Formats []struct {
				Name    string   `json:"name"`
				Classes []string `json:"classes"`
			} `json:"formats"`
		}
		if err := json.Unmarshal(a.Body, &list); err != nil || a.Status != http.StatusOK {
			t.Fatalf("formats: %d %v", a.Status, err)
		}
		found := false
		for _, f := range list.Formats {
			found = found || (f.Name == "ollama" && len(f.Classes) > 0 && f.Classes[0] == "local")
		}
		if !found {
			t.Fatalf("ollama with the class local is not listed: %s", a.Body)
		}
		got := alice.Manifest(bound, "team/llama", "3b")
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, m.Manifest) || got.Header.Get("Content-Type") != ollamaclient.MediaManifest {
			t.Fatalf("the manifest on the bound host: %d %s %s", got.Status, got.Header.Get("Content-Type"), got.Body)
		}
		// The same path on the default host is the registry root's by path: no project "team" holds a repository "llama".
		if a := e.st.Do(e.rep, http.MethodGet, "/v2/team/llama/manifests/3b", e.alice, nil); a.Status != http.StatusNotFound || !strings.Contains(string(a.Body), `"NAME_UNKNOWN"`) {
			t.Fatalf("the path on the default host: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-OLL-018 a model's page reads its config and template from its files, and a model's and a list's size are the model's", func(t *testing.T) {
		alice := alice.For(t)
		e := e.at(t)
		e.modelPage(t, alice, bound, "team/llama", "3b", "multi", m)
	})

	t.Run("R-OLL-006 a private model challenges, an unknown key is refused with its fingerprint, a public model needs no key", func(t *testing.T) {
		e := e.at(t)
		stranger := ollamaclient.ServerKey(t, "a server nobody registered")
		o := e.ollama(stranger)
		first := o.Send(http.MethodGet, bound+"/v2/team/llama/manifests/3b", nil, 0, nil, false)
		want := `Bearer realm="` + bound + `/v2/_token",service="` + boundHost + `",scope="repository:team/llama:pull"`
		if first.Status != http.StatusUnauthorized || first.Header.Get("WWW-Authenticate") != want {
			t.Fatalf("the challenge: %d %q, want %q", first.Status, first.Header.Get("WWW-Authenticate"), want)
		}
		a := o.Manifest(bound, "team/llama", "3b")
		fp := ssh.FingerprintSHA256(stranger.PublicKey())
		if a.Status != http.StatusUnauthorized || !strings.Contains(string(a.Body), fp) || !strings.Contains(string(a.Body), "/user-settings/ollama-keys") {
			t.Fatalf("an unknown key: %d %s, want 401 naming %s and where a user adds it", a.Status, a.Body, fp)
		}
		if a := o.Manifest(models, "library/tiny", "1"); a.Status != http.StatusOK || o.Tokens != 1 {
			t.Fatalf("the public model: %d after %d token requests in all", a.Status, o.Tokens)
		}
	})

	var location string
	t.Run("R-OLL-007 Ollama reads a private GGUF in parts from the Location of its discovery, which lives a day", func(t *testing.T) {
		alice := alice.For(t)
		d := ollamaclient.Sha(weights)
		size, loc := alice.Discover(bound, "team/llama", d)
		location = loc
		u, err := url.Parse(loc)
		if err != nil || size != int64(len(weights)) || u.Host != boundHost || u.Path != "/v2/team/llama/blobs/"+d {
			t.Fatalf("size %d, Location %q", size, loc)
		}
		exp, err := strconv.ParseInt(u.Query().Get("qdr_exp"), 10, 64)
		if err != nil || u.Query().Get("qdr_tid") != e.keyID || time.Until(time.Unix(exp, 0)) < 23*time.Hour {
			t.Fatalf("the grant of %q: it names the key %s and should live about a day (the key's PAT ends in one)", loc, e.keyID)
		}
		if file, codes := alice.Parts(loc, size, 3); !bytes.Equal(file, weights) {
			t.Fatalf("the parts answered %v", codes)
		}
		// The grant covers the blob it was minted for.
		other := strings.Replace(loc, d, ollamaclient.Sha(m.Blobs[0].Data), 1)
		if a := alice.Send(http.MethodGet, other, nil, 0, http.Header{"Range": {"bytes=0-9"}}, false); a.Status != http.StatusUnauthorized {
			t.Fatalf("the grant on another blob: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-OLL-007 a tensor's blob is read through transfer's resolve: a drained GET, then a Range with Bearer", func(t *testing.T) {
		alice := alice.For(t)
		u := bound + "/v2/team/llama/blobs/" + ollamaclient.Sha(weights)
		if a := alice.Call(http.MethodGet, u, nil, nil); a.Status != http.StatusOK {
			t.Fatalf("the resolve: %d", a.Status)
		}
		a := alice.Call(http.MethodGet, u, nil, http.Header{"Range": {"bytes=1024-"}})
		if a.Status != http.StatusPartialContent || !bytes.Equal(a.Body, weights[1024:]) {
			t.Fatalf("the resumed read: %d %d bytes", a.Status, len(a.Body))
		}
	})

	t.Run("R-OLL-007 a public model's Location carries no grant and its parts need none", func(t *testing.T) {
		e := e.at(t)
		o := e.ollama(ollamaclient.ServerKey(t, "a server nobody registered"))
		tiny := ollamaclient.NewModel("tiny", 512, []byte("{{ .Prompt }}")).Blobs[1].Data
		_, loc := o.Discover(models, "library/tiny", ollamaclient.Sha(tiny))
		if strings.Contains(loc, "qdr_") || o.Tokens != 0 {
			t.Fatalf("Location %q after %d token requests", loc, o.Tokens)
		}
		if file := o.PullBlob(models, "library/tiny", ollamaclient.Sha(tiny)); !bytes.Equal(file, tiny) {
			t.Fatal("the public GGUF differs")
		}
	})

	t.Run("R-OLL-010 a blob of more than one part is taken through a session, a declared length above its bound is refused", func(t *testing.T) {
		alice := alice.For(t)
		big := ollamaclient.GGUF("big", partSize+8<<10)
		// Each PATCH is twice what one request may hold, and the session spans two parts of the store.
		if a := alice.PushBlob(bound, "team/llama", big, 2<<20); a.Status != http.StatusCreated {
			t.Fatalf("the push of %d bytes: %d %s", len(big), a.Status, a.Body)
		}
		if a := alice.Call(http.MethodHead, bound+"/v2/team/llama/blobs/"+ollamaclient.Sha(big), nil, nil); a.Status != http.StatusOK ||
			a.Header.Get("Content-Length") != strconv.Itoa(len(big)) {
			t.Fatalf("HEAD of the stored blob: %d %s", a.Status, a.Header.Get("Content-Length"))
		}
		start := alice.Call(http.MethodPost, bound+"/v2/team/llama/blobs/uploads/", nil, nil)
		if start.Status != http.StatusAccepted {
			t.Fatalf("a session: %d %s", start.Status, start.Body)
		}
		// Ollama's part declares its length; the bound refuses it before its body is read (R-STOR-117).
		declared := int64(sessionBound + 1<<20)
		a := alice.Send(http.MethodPatch, ollamaclient.UploadLocation(start), io.LimitReader(zeros{}, declared), declared, http.Header{
			"Content-Type": {"application/octet-stream"}, "Content-Range": {"0-" + strconv.FormatInt(declared-1, 10)},
		}, true)
		if a.Status != http.StatusRequestEntityTooLarge || !strings.Contains(string(a.Body), `"SIZE_INVALID"`) ||
			!strings.Contains(string(a.Body), strconv.Itoa(sessionBound)) || !strings.Contains(string(a.Body), "storage.uploads.max_size") {
			t.Fatalf("a part declaring %d bytes: %d %s", declared, a.Status, a.Body)
		}
	})

	t.Run("R-OLL-008 a registry token mounts a blob only from a name its grant pulls", func(t *testing.T) {
		alice := alice.For(t)
		shared := ollamaclient.GGUF("shared", 256)
		d := ollamaclient.Sha(shared)
		if a := alice.PushBlob(bound, "team/llama", shared, len(shared)); a.Status != http.StatusCreated {
			t.Fatalf("the source's blob: %d %s", a.Status, a.Body)
		}
		token := func(scope string) {
			t.Helper()
			if a, ok := alice.Authorize(`Bearer realm="`+bound+`/v2/_token",service="`+boundHost+`",scope="`+scope+`"`, boundHost); !ok {
				t.Fatalf("a token for %s: %d %s", scope, a.Status, a.Body)
			}
		}
		mount := bound + "/v2/team/derived/blobs/uploads/?mount=" + d + "&from=Team%2FLlama"
		held := func() int {
			return alice.Call(http.MethodHead, bound+"/v2/team/derived/blobs/"+d, nil, nil).Status
		}
		// alice may read the source herself: what is asked is the token's grant, which names the target alone.
		token("repository:team/derived:push")
		if a := alice.Send(http.MethodPost, mount, nil, 0, nil, true); a.Status != http.StatusAccepted || ollamaclient.UploadLocation(a) == "" {
			t.Fatalf("a mount from a name the token does not pull: %d %s, want a session", a.Status, a.Body)
		}
		if got := held(); got != http.StatusNotFound {
			t.Fatalf("the blob under the target's name after the refused mount: %d", got)
		}
		// Ollama's own way: its HEAD left it a token that pulls the target; the challenge of the mount names the source as well.
		a := alice.Send(http.MethodPost, mount, nil, 0, nil, true)
		if c := a.Header.Get("WWW-Authenticate"); a.Status != http.StatusUnauthorized || !strings.Contains(c, `scope="repository:team/derived:push repository:team/llama:pull"`) {
			t.Fatalf("the challenge of a mount: %d %q", a.Status, c)
		}
		if a := alice.Call(http.MethodPost, mount, nil, nil); a.Status != http.StatusCreated {
			t.Fatalf("a mount with pull on its source: %d %s", a.Status, a.Body)
		}
		if got := held(); got != http.StatusOK {
			t.Fatalf("the mounted blob: %d", got)
		}
	})

	t.Run("R-OLL-007 a revoked key ends the grant of the Location it was minted with", func(t *testing.T) {
		e := e.at(t)
		alice := alice.For(t)
		if location == "" {
			t.Skip("no Location: the read above failed")
		}
		if a := e.st.Do(e.rep, http.MethodDelete, "/api/v1/ollama-keys/"+e.keyID, e.alice, nil); a.Status != http.StatusNoContent && a.Status != http.StatusOK {
			t.Fatalf("revoke the key: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the part refused after the key's revocation", 5*time.Second, func() bool {
			a := alice.Send(http.MethodGet, location, nil, 0, http.Header{"Range": {"bytes=0-9"}}, false)
			return a.Status == http.StatusUnauthorized
		})
	})
}

// zeros is an endless body of zero bytes, for a request that declares a length its server refuses before reading it.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
