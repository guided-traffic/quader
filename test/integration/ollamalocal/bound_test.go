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
)

// TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost runs Ollama's sequences against the two bound hosts, one installation for all
// of them, in the order a team meets them: alice's server pushes a model with the key she registered, Ollama pulls it, a stranger's
// server is refused, a public model needs no key, a model of more than one part is taken, and a revoked key ends the parts' grant.
func TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost(t *testing.T) {
	// A session takes more than one request may (storage.upload.max_size), in parts of the least part size, up to its own bound
	// (R-STOR-117), each at the least the configuration admits; every other upload of the test is far below all three. npm's tarball
	// bound may not exceed the request's.
	const partSize, sessionBound = 5 << 20, 6 << 20
	e := newEnv(t, "QUADER_STORAGE_UPLOAD_MAX_SIZE=1MiB", "QUADER_NPM_PUBLISH_MAX_TARBALL_SIZE=1MiB",
		"QUADER_STORAGE_UPLOADS_PART_SIZE="+strconv.Itoa(partSize), "QUADER_STORAGE_UPLOADS_MAX_SIZE="+strconv.Itoa(sessionBound))
	alice := e.ollama(e.key)
	bound, models := on(boundHost), on(publicHost)
	m := newModel("llama", 3<<10, []byte("{{ .System }} {{ .Prompt }}"))
	weights := m.blobs[1].data

	t.Run("R-OLL-006 R-OLL-008 R-OLL-009 a push through the bound host signs its token requests with the registered key", func(t *testing.T) {
		if a := alice.push(bound, "team/llama", "3b", m); a.status != http.StatusCreated {
			t.Fatalf("push: %d %s", a.status, a.body)
		}
		if alice.tokens == 0 {
			t.Fatal("the push asked for no token: the bound host did not challenge it")
		}
		if a := alice.push(models, "library/tiny", "1", newModel("tiny", 512, []byte("{{ .Prompt }}"))); a.status != http.StatusCreated {
			t.Fatalf("push to the public repository: %d %s", a.status, a.body)
		}
		if n := e.st.Number(`SELECT count(*) FROM ollama_manifests om JOIN repositories r ON r.id = om.repo_id WHERE r.key = $1 AND om.name = 'team/llama'`, private); n != 1 {
			t.Fatalf("%d manifest rows of team/llama", n)
		}
	})

	t.Run("R-OLL-001 the format is listed and the bound host's /v2/ is its repository's", func(t *testing.T) {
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
		got := alice.manifest(bound, "team/llama", "3b")
		if got.status != http.StatusOK || !bytes.Equal(got.body, m.manifest) || got.header.Get("Content-Type") != mediaManifest {
			t.Fatalf("the manifest on the bound host: %d %s %s", got.status, got.header.Get("Content-Type"), got.body)
		}
		// The same path on the default host is the registry root's by path: no project "team" holds a repository "llama".
		if a := e.st.Do(e.rep, http.MethodGet, "/v2/team/llama/manifests/3b", e.alice, nil); a.Status != http.StatusNotFound || !strings.Contains(string(a.Body), `"NAME_UNKNOWN"`) {
			t.Fatalf("the path on the default host: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-OLL-006 a private model challenges, an unknown key is refused with its fingerprint, a public model needs no key", func(t *testing.T) {
		stranger := serverKey(t, "a server nobody registered")
		o := e.ollama(stranger)
		first := o.send(http.MethodGet, bound+"/v2/team/llama/manifests/3b", nil, 0, nil, false)
		want := `Bearer realm="` + bound + `/v2/_token",service="` + boundHost + `",scope="repository:team/llama:pull"`
		if first.status != http.StatusUnauthorized || first.header.Get("WWW-Authenticate") != want {
			t.Fatalf("the challenge: %d %q, want %q", first.status, first.header.Get("WWW-Authenticate"), want)
		}
		a := o.manifest(bound, "team/llama", "3b")
		fp := ssh.FingerprintSHA256(stranger.PublicKey())
		if a.status != http.StatusUnauthorized || !strings.Contains(string(a.body), fp) || !strings.Contains(string(a.body), "/user-settings/ollama-keys") {
			t.Fatalf("an unknown key: %d %s, want 401 naming %s and where a user adds it", a.status, a.body, fp)
		}
		if a := o.manifest(models, "library/tiny", "1"); a.status != http.StatusOK || o.tokens != 1 {
			t.Fatalf("the public model: %d after %d token requests in all", a.status, o.tokens)
		}
	})

	var location string
	t.Run("R-OLL-007 Ollama reads a private GGUF in parts from the Location of its discovery, which lives a day", func(t *testing.T) {
		d := sha(weights)
		size, loc := alice.discover(bound, "team/llama", d)
		location = loc
		u, err := url.Parse(loc)
		if err != nil || size != int64(len(weights)) || u.Host != boundHost || u.Path != "/v2/team/llama/blobs/"+d {
			t.Fatalf("size %d, Location %q", size, loc)
		}
		exp, err := strconv.ParseInt(u.Query().Get("qdr_exp"), 10, 64)
		if err != nil || u.Query().Get("qdr_tid") != e.keyID || time.Until(time.Unix(exp, 0)) < 23*time.Hour {
			t.Fatalf("the grant of %q: it names the key %s and should live about a day (the key's PAT ends in one)", loc, e.keyID)
		}
		if file, codes := alice.parts(loc, size, 3); !bytes.Equal(file, weights) {
			t.Fatalf("the parts answered %v", codes)
		}
		// The grant covers the blob it was minted for.
		other := strings.Replace(loc, d, sha(m.blobs[0].data), 1)
		if a := alice.send(http.MethodGet, other, nil, 0, http.Header{"Range": {"bytes=0-9"}}, false); a.status != http.StatusUnauthorized {
			t.Fatalf("the grant on another blob: %d %s", a.status, a.body)
		}
	})

	t.Run("R-OLL-007 a tensor's blob is read through transfer's resolve: a drained GET, then a Range with Bearer", func(t *testing.T) {
		u := bound + "/v2/team/llama/blobs/" + sha(weights)
		if a := alice.call(http.MethodGet, u, nil, nil); a.status != http.StatusOK {
			t.Fatalf("the resolve: %d", a.status)
		}
		a := alice.call(http.MethodGet, u, nil, http.Header{"Range": {"bytes=1024-"}})
		if a.status != http.StatusPartialContent || !bytes.Equal(a.body, weights[1024:]) {
			t.Fatalf("the resumed read: %d %d bytes", a.status, len(a.body))
		}
	})

	t.Run("R-OLL-007 a public model's Location carries no grant and its parts need none", func(t *testing.T) {
		o := e.ollama(serverKey(t, "a server nobody registered"))
		tiny := newModel("tiny", 512, []byte("{{ .Prompt }}")).blobs[1].data
		_, loc := o.discover(models, "library/tiny", sha(tiny))
		if strings.Contains(loc, "qdr_") || o.tokens != 0 {
			t.Fatalf("Location %q after %d token requests", loc, o.tokens)
		}
		if file := o.pullBlob(models, "library/tiny", sha(tiny)); !bytes.Equal(file, tiny) {
			t.Fatal("the public GGUF differs")
		}
	})

	t.Run("R-OLL-010 a blob of more than one part is taken through a session, a declared length above its bound is refused", func(t *testing.T) {
		big := gguf("big", partSize+8<<10)
		// Each PATCH is twice what one request may hold, and the session spans two parts of the store.
		if a := alice.pushBlob(bound, "team/llama", big, 2<<20); a.status != http.StatusCreated {
			t.Fatalf("the push of %d bytes: %d %s", len(big), a.status, a.body)
		}
		if a := alice.call(http.MethodHead, bound+"/v2/team/llama/blobs/"+sha(big), nil, nil); a.status != http.StatusOK ||
			a.header.Get("Content-Length") != strconv.Itoa(len(big)) {
			t.Fatalf("HEAD of the stored blob: %d %s", a.status, a.header.Get("Content-Length"))
		}
		start := alice.call(http.MethodPost, bound+"/v2/team/llama/blobs/uploads/", nil, nil)
		if start.status != http.StatusAccepted {
			t.Fatalf("a session: %d %s", start.status, start.body)
		}
		// Ollama's part declares its length; the bound refuses it before its body is read (R-STOR-117).
		declared := int64(sessionBound + 1<<20)
		a := alice.send(http.MethodPatch, uploadLocation(start), io.LimitReader(zeros{}, declared), declared, http.Header{
			"Content-Type": {"application/octet-stream"}, "Content-Range": {"0-" + strconv.FormatInt(declared-1, 10)},
		}, true)
		if a.status != http.StatusRequestEntityTooLarge || !strings.Contains(string(a.body), `"SIZE_INVALID"`) ||
			!strings.Contains(string(a.body), strconv.Itoa(sessionBound)) {
			t.Fatalf("a part declaring %d bytes: %d %s", declared, a.status, a.body)
		}
	})

	t.Run("R-OLL-007 a revoked key ends the grant of the Location it was minted with", func(t *testing.T) {
		if location == "" {
			t.Skip("no Location: the read above failed")
		}
		if a := e.st.Do(e.rep, http.MethodDelete, "/api/v1/ollama-keys/"+e.keyID, e.alice, nil); a.Status != http.StatusNoContent && a.Status != http.StatusOK {
			t.Fatalf("revoke the key: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the part refused after the key's revocation", 5*time.Second, func() bool {
			a := alice.send(http.MethodGet, location, nil, 0, http.Header{"Range": {"bytes=0-9"}}, false)
			return a.status == http.StatusUnauthorized
		})
	})
}

// zeros is an endless body of zero bytes, for a request that declares a length its server refuses before reading it.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
