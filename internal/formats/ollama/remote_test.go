package ollama

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_OLL_012_TheTypeOfAFetchedManifest: a manifest is stored with the answer's type where it is one of the two manifest types and the
// document agrees, with the document's mediaType where the upstream labels it JSON (the Hub, Q-OLL-12), and refused otherwise.
// Microseconds.
func TestR_OLL_012_TheTypeOfAFetchedManifest(t *testing.T) {
	cfg, layers := model("x")
	m := manifestOf(cfg, layers)
	list := listOf(m)
	cases := []struct {
		name, ct string
		body     []byte
		want     string // "" refused
	}{
		{"a model served as a model", TypeModel, m, TypeModel},
		{"a list served as a list", TypeList, list, TypeList},
		{"a model the Hub labels JSON", "application/json; charset=utf-8", m, TypeModel},
		{"a list labelled JSON", "application/json", list, TypeList},
		{"a model served as a list", TypeList, m, ""},
		{"JSON without a manifest's type", "application/json", []byte(`{"schemaVersion":2}`), ""},
		{"an OCI index", "application/vnd.oci.image.index.v1+json", m, ""},
		{"HTML", "text/html", []byte("<html>"), ""},
	}
	for _, c := range cases {
		got, err := fetchedType(c.ct, c.body)
		switch {
		case c.want == "" && err == nil:
			t.Errorf("%s: stored as %q, want refused", c.name, got)
		case c.want == "" && errCode(err) != errs.CodeUpstreamFailed:
			t.Errorf("%s: refused with %v, want upstream_failed", c.name, err)
		case c.want == "" && isRefusal(err) != (c.name == "a model served as a list" || c.name == "JSON without a manifest's type"):
			t.Errorf("%s: %v is read as Quader's refusal: %t (R-CUR-034)", c.name, err, isRefusal(err))
		case c.want != "" && (err != nil || got != c.want):
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func isRefusal(err error) bool {
	_, ok := errs.RefusalOf(err)
	return ok
}

// TestR_OLL_011_TheSignedTokenRequest: a Bearer challenge whose realm is on the upstream's host is answered with Ollama's signed token
// request, the signature the test upstream verifies (ollamastub.Sign makes the same bytes); a realm on another host, a realm that is no
// address and a remote without a key answer 502 upstream_auth_failed, and nothing is sent. Milliseconds.
func TestR_OLL_011_TheSignedTokenRequest(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	tw := newTwin()
	tw.remote.key = key
	repo := &repository.Repository{}
	up, _ := url.Parse("https://registry.ollama.ai/")
	rc := formats.RemoteContext{Repo: repo, Upstream: up, Data: tw}
	ra := New().Remote().(formats.Authenticator)
	ctx := context.Background()
	challenge := func(realm string) http.Header {
		return http.Header{"Www-Authenticate": {`Bearer realm="` + realm + `",service="ollama",scope="-"`}}
	}
	p := formats.Path{Path: TagPath("library/llama3.2", "3b")}

	t.Run("a realm on the upstream's host", func(t *testing.T) {
		req, key2, ok, err := ra.TokenRequest(ctx, rc, nil, p, http.StatusUnauthorized, challenge("https://registry.ollama.ai/v2/token"))
		if err != nil || !ok {
			t.Fatalf("%v %v", ok, err)
		}
		q := req.URL.Query()
		if req.URL.Host != "registry.ollama.ai" || req.URL.Path != "/v2/token" || q.Get("scope") != "-" || q.Get("service") != "ollama" ||
			q.Get("nonce") == "" || q.Get("ts") == "" || key2 != "service=ollama&scope=-" {
			t.Fatalf("token request %s (key %q)", req.URL, key2)
		}
		if got, want := req.Header.Get("Authorization"), ollamastub.Sign(key, req.URL.String()); got != want {
			t.Errorf("Authorization %q, want the test upstream's %q", got, want)
		}
	})
	for _, c := range []struct{ name, realm string }{
		{"a realm on another host", "https://auth.example.org/token"},
		{"a realm that is no address (the Hub's unknown model)", "Authentication required"},
	} {
		t.Run(c.name, func(t *testing.T) {
			req, _, _, err := ra.TokenRequest(ctx, rc, nil, p, http.StatusUnauthorized, challenge(c.realm))
			if req != nil || errCode(err) != errs.CodeUpstreamAuthFailed {
				t.Fatalf("%v %v, want upstream_auth_failed", req, err)
			}
		})
	}
	t.Run("a remote without a key", func(t *testing.T) {
		rc := rc
		rc.Data = newTwin()
		_, _, _, err := ra.TokenRequest(ctx, rc, nil, p, http.StatusUnauthorized, challenge("https://registry.ollama.ai/v2/token"))
		if errCode(err) != errs.CodeUpstreamAuthFailed || !strings.Contains(err.Error(), "no key") {
			t.Fatalf("%v, want upstream_auth_failed", err)
		}
	})
}

// TestR_OLL_016_TheLookupOfAName: a name's versions are the tags the remote holds and the tag the filter names where the upstream has it,
// latest without a filter that is a tag; a name of which the remote holds nothing and whose tag the upstream does not have is not found.
// Microseconds.
func TestR_OLL_016_TheLookupOfAName(t *testing.T) {
	const name = "team/llama"
	cfg, layers := model("q8")
	q8 := manifestOf(cfg, layers)
	f := New()
	tw := newTwin()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
	cat := f.Remote().(formats.Catalogue)
	u := catalogueUpstream{docs: map[string][]byte{TagPath(name, "q8_0"): q8}}
	ctx := context.Background()
	versions := func(filter string) []string {
		t.Helper()
		p, err := cat.Package(ctx, u, "Team/Llama", discover.VersionsRequest{Limit: 10, Filter: filter})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, v := range p.Versions {
			out = append(out, v.Version)
		}
		return out
	}
	if got := versions(""); len(got) != 0 {
		t.Fatalf("nothing held, no latest: %v", got)
	}
	if got := versions("Q8_0"); len(got) != 1 || got[0] != "q8_0" {
		t.Fatalf("a filter that is a tag the upstream has: %v", got)
	}
	tw.holdTag(name, heldOf("3b", q8))
	if got := versions(""); len(got) != 1 || got[0] != "3b" {
		t.Fatalf("a held tag: %v", got)
	}
}

// errCode is the code of an error of internal/errs, "" for another.
func errCode(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

// heldOf is a held tag of a manifest's bytes.
func heldOf(tag string, body []byte) rows.HeldTag {
	sum, _ := ParseDigest(digest(body))
	return rows.HeldTag{Tag: tag, Digest: sum}
}

// catalogueUpstream answers a catalogue's documents from a map, as the catalogue's upstream answers a stored or fetched copy.
type catalogueUpstream struct{ docs map[string][]byte }

func (catalogueUpstream) Base() *url.URL {
	return &url.URL{Scheme: "https", Host: "registry.ollama.ai", Path: "/"}
}
func (catalogueUpstream) Settings() json.RawMessage { return nil }
func (catalogueUpstream) RepositoryID() int64       { return 1 }
func (catalogueUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: http.StatusNotFound}, nil
}

func (u catalogueUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	b, ok := u.docs[path]
	return b, ok, nil
}

func (catalogueUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}
