//go:build integration

package ollamavirtual

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/ollamaclient"
	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_OLL_015_OllamaPushesAndPullsThroughAVirtualRepository runs Ollama's sequences against the host bound to a virtual repository, one
// installation for all of them, in the order a team meets them: a push lands in the deploy target and is pulled back from the local
// member, a model of the remote's upstream is pulled through the same host, a Location names the virtual repository's host, the shadowing
// check refuses a writer's push of a name the remote serves, or of one it only stores a tag of, and admits a manager's, whose blobs the
// remote member holds, and a host without a deploy target refuses a push.
func TestR_OLL_015_OllamaPushesAndPullsThroughAVirtualRepository(t *testing.T) {
	e := newEnv(t)
	alice, maria := e.ollama(e.alice), e.ollama(e.maria)
	base := on(modelsHost)
	m := ollamaclient.NewModel("llama", 1<<10, []byte("{{ .System }} {{ .Prompt }}"))
	weights := m.Blobs[1].Data

	t.Run("R-OLL-015 a push through the virtual repository lands in its deploy target and is pulled from the local member", func(t *testing.T) {
		alice := alice.For(t)
		e := e.at(t)
		if a := alice.Push(base, "team/llama", "3b", m); a.Status != http.StatusCreated {
			t.Fatalf("push: %d %s", a.Status, a.Body)
		}
		for _, b := range m.Blobs {
			if n := e.stored(local, "team/llama", ollamaclient.Sha(b.Data)); n != 1 {
				t.Fatalf("the blob %s is stored %d times in the deploy target", ollamaclient.Sha(b.Data), n)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key IN ($1, $2)`, models, hub); n != 0 {
			t.Fatalf("%d items stored outside the deploy target", n)
		}
		got := alice.Manifest(base, "team/llama", "3b")
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, m.Manifest) || got.Header.Get("Quader-Resolved-From") != local {
			t.Fatalf("the pull: %d from %q %s", got.Status, got.Header.Get("Quader-Resolved-From"), got.Body)
		}
	})

	t.Run("R-OLL-015 R-OLL-007 the blob's Location names the virtual repository's host and its grant reads the parts", func(t *testing.T) {
		alice := alice.For(t)
		d := ollamaclient.Sha(weights)
		size, loc := alice.Discover(base, "team/llama", d)
		u, err := url.Parse(loc)
		if err != nil || size != int64(len(weights)) || u.Host != modelsHost || u.Path != "/v2/team/llama/blobs/"+d || u.Query().Get("qdr_tid") == "" {
			t.Fatalf("size %d, Location %q", size, loc)
		}
		if file, codes := alice.Parts(loc, size, 3); !bytes.Equal(file, weights) {
			t.Fatalf("the parts answered %v", codes)
		}
	})

	smol, err := e.stub.Manifest(ollamastub.ModelSmol, ollamastub.TagSmol)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("R-OLL-015 a model of the remote's upstream is pulled through the virtual repository", func(t *testing.T) {
		alice := alice.For(t)
		got := alice.Manifest(base, ollamastub.ModelSmol, ollamastub.TagSmol)
		if got.Status != http.StatusOK || !bytes.Equal(got.Body, smol.Body) || got.Header.Get("Quader-Resolved-From") != hub {
			t.Fatalf("the pull: %d from %q %s", got.Status, got.Header.Get("Quader-Resolved-From"), got.Body)
		}
		// The GGUF is read as Ollama reads it, in parts from the Location, which names the virtual repository's host; the other blobs
		// with one GET each, which fills the remote's cache for the push below.
		for _, l := range append([]ollamastub.Descriptor{smol.Config}, smol.Layers...) {
			want, err := e.stub.Blob(l.Digest)
			if err != nil {
				t.Fatal(err)
			}
			if l.MediaType == ollamastub.MediaModel {
				size, loc := alice.Discover(base, ollamastub.ModelSmol, l.Digest)
				if u, err := url.Parse(loc); err != nil || u.Host != modelsHost {
					t.Fatalf("the GGUF's Location %q", loc)
				}
				if file, codes := alice.Parts(loc, size, 3); !bytes.Equal(file, want) {
					t.Fatalf("the GGUF's parts answered %v", codes)
				}
				continue
			}
			if a := alice.Call(http.MethodGet, base+"/v2/"+ollamastub.ModelSmol+"/blobs/"+l.Digest, nil, nil); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
				t.Fatalf("the blob %s: %d", l.Digest, a.Status)
			}
		}
	})

	t.Run("R-REPO-048 a tag the remote stores keeps a writer's first push of the name out while the upstream answers none", func(t *testing.T) {
		alice := alice.For(t)
		// The upstream answers no tag of the model, `latest` neither; the remote stores the tag pulled above, which the check reads
		// from the cache's rows (Q-OLL-63). Before, the push passed as not served and claimed the name.
		e.stub.SetMode(ollamastub.Mode{Gone: []string{ollamastub.ModelSmol}})
		defer e.stub.SetMode(ollamastub.Mode{})
		mine := ollamaclient.NewModel("mine", 256, []byte("{{ .Prompt }}"))
		a := alice.Push(base, ollamastub.ModelSmol, "mine", mine)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), `"DENIED"`) {
			t.Fatalf("a writer's push of a name the remote stores a tag of: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-REPO-048 a push of a name the remote serves is refused to a writer and taken from a manager, its blobs linked", func(t *testing.T) {
		alice := alice.For(t)
		maria := maria.For(t)
		e := e.at(t)
		// Ollama asks HEAD of every blob first; the virtual repository answers it from the remote's cache, so the push sends only the
		// manifest, and the deploy target links what the remote member holds.
		for _, l := range append([]ollamastub.Descriptor{smol.Config}, smol.Layers...) {
			if a := alice.Call(http.MethodHead, base+"/v2/"+ollamastub.ModelSmol+"/blobs/"+l.Digest, nil, nil); a.Status != http.StatusOK {
				t.Fatalf("HEAD of %s: %d", l.Digest, a.Status)
			}
		}
		copied := ollamaclient.Model{Manifest: smol.Body}
		a := alice.Push(base, ollamastub.ModelSmol, "mine", copied)
		if a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), `"DENIED"`) || !strings.Contains(string(a.Body), "manage") {
			t.Fatalf("a writer's push of a served name: %d %s", a.Status, a.Body)
		}
		if a := maria.Push(base, ollamastub.ModelSmol, "mine", copied); a.Status != http.StatusCreated {
			t.Fatalf("a manager's push: %d %s", a.Status, a.Body)
		}
		for _, l := range append([]ollamastub.Descriptor{smol.Config}, smol.Layers...) {
			if n := e.stored(local, ollamastub.ModelSmol, l.Digest); n != 1 {
				t.Fatalf("the blob %s is stored %d times in the deploy target", l.Digest, n)
			}
		}
	})

	t.Run("R-OLL-015 a virtual repository without a deploy target refuses a push and serves a pull", func(t *testing.T) {
		alice := alice.For(t)
		e := e.at(t)
		ro := on(readOnlyHost)
		other := ollamaclient.NewModel("other", 256, []byte("{{ .Prompt }}"))
		// On the bound host the token service grants push with pull, so the push reaches the 405 no_deploy_target in the registry's
		// shape (R-REPO-021), as a session by path with the person's token does.
		a := alice.Push(ro, "team/other", "1", other)
		if a.Status != http.StatusMethodNotAllowed || !strings.Contains(string(a.Body), `"UNSUPPORTED"`) || !strings.Contains(string(a.Body), "no default deployment target") {
			t.Fatalf("a push without a deploy target: %d %s", a.Status, a.Body)
		}
		byPath := e.st.Do(e.rep, http.MethodPost, "/api/ollama/"+project+"/"+readOnly+"/v2/team/other/blobs/uploads/", e.aliceToken, nil)
		if byPath.Status != http.StatusMethodNotAllowed || !strings.Contains(string(byPath.Body), `"UNSUPPORTED"`) || byPath.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("a session by path without a deploy target: %d %v %s", byPath.Status, byPath.Header, byPath.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE 'team/other/%'`); n != 0 {
			t.Fatalf("%d items of the refused push", n)
		}
		if got := alice.Manifest(ro, "team/llama", "3b"); got.Status != http.StatusOK || !bytes.Equal(got.Body, m.Manifest) {
			t.Fatalf("the pull through the host: %d %s", got.Status, got.Body)
		}
	})
}
