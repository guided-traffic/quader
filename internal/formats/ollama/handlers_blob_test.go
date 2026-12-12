package ollama

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// stampGrants stands in for the host's grants: it appends a grant of its own to every URL it is asked for, so a test sees which URL the
// format asked a grant for.
type stampGrants struct{ asked []string }

func (g *stampGrants) URL(_ *formats.Request, rawURL string) (string, error) {
	g.asked = append(g.asked, rawURL)
	return rawURL + "?qdr_exp=1&qdr_tid=t&qdr_sig=s", nil
}

// TestR_OLL_007_ABlobsGetNamesTheURLItsPartsRead: on the bound host a GET without Range answers 200 with the body and a Location, the
// request's own URL with the grant of its credential (the host decides which, R-EP-021, R-EP-023), in the case the client wrote the
// name; a request a grant authenticated keeps its URL with that grant; a HEAD, a part and a request by path carry none, and the blob's
// route gives its grants a day. A remote's blob, which the remote fetches from its upstream, answers its discovery the same way
// (R-OLL-013).
func TestR_OLL_007_ABlobsGetNamesTheURLItsPartsRead(t *testing.T) {
	g := &stampGrants{}
	o := hostOptions()
	o.Grants = g
	h := formattest.NewHost(New(), o)
	bind(h)
	data := []byte("GGUF\x03\x00\x00\x00 a model of a few bytes")
	putBlobs(h, "team/llama", blob{"application/vnd.ollama.image.model", data})
	d := digest(data)
	serve := func(bound bool, method, path string, hdr ...string) *formattest.Response {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), method, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			rq.Header.Set(hdr[i], hdr[i+1])
		}
		rq.Endpoint.Bound = bound
		return h.ServeRequest(rq, false)
	}
	get := func(method, path string, hdr ...string) *formattest.Response {
		t.Helper()
		return serve(true, method, path, hdr...)
	}
	base := formattest.DefaultBaseURL + "/api/ollama/" + h.Ref().Name.Project + "/" + h.Ref().Name.Key + "/v2/"

	r := get(http.MethodGet, "v2/Team/Llama/blobs/"+d, "Authorization", "Bearer x")
	body, _ := io.ReadAll(r.Body)
	if r.Code != http.StatusOK || string(body) != string(data) {
		t.Fatalf("GET: %d %q", r.Code, body)
	}
	if want := base + "Team/Llama/blobs/" + d + "?qdr_exp=1&qdr_tid=t&qdr_sig=s"; r.Header().Get("Location") != want {
		t.Fatalf("Location %q, want %q", r.Header().Get("Location"), want)
	}

	granted := "v2/team/llama/blobs/" + d + "?qdr_exp=9&qdr_tid=u&qdr_sig=v"
	if r := get(http.MethodGet, granted); r.Code != http.StatusOK || r.Header().Get("Location") != base+granted[len("v2/"):] {
		t.Fatalf("GET with a grant: %d Location %q", r.Code, r.Header().Get("Location"))
	}
	if len(g.asked) != 1 {
		t.Fatalf("grants asked for %v, want the bearer's request alone", g.asked)
	}
	for name, r := range map[string]*formattest.Response{
		"HEAD":    get(http.MethodHead, "v2/team/llama/blobs/"+d),
		"a part":  get(http.MethodGet, "v2/team/llama/blobs/"+d, "Range", "bytes=0-3"),
		"by path": serve(false, http.MethodGet, "v2/team/llama/blobs/"+d, "Authorization", "Bearer x"),
	} {
		if r.Code/100 != 2 || r.Header().Get("Location") != "" {
			t.Errorf("%s: %d Location %q", name, r.Code, r.Header().Get("Location"))
		}
	}
	if r := get(http.MethodGet, "v2/team/llama/blobs/"+digest([]byte("none"))); r.Code != http.StatusNotFound || r.Header().Get("Location") != "" {
		t.Errorf("a missing blob: %d Location %q", r.Code, r.Header().Get("Location"))
	}

	t.Run("R-OLL-013 a remote's blob answers its discovery with the Location", func(t *testing.T) {
		rg := &stampGrants{}
		up := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{BlobPath("team/llama", d): data}}
		rh := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: newTwin(), Remote: up, Grants: rg})
		for _, c := range []struct {
			method, rng string
			location    bool
		}{{http.MethodGet, "", true}, {http.MethodHead, "", false}, {http.MethodGet, "bytes=0-3", false}} {
			rq, err := rh.NewRequest(context.Background(), c.method, "v2/team/llama/blobs/"+d, nil)
			if err != nil {
				t.Fatal(err)
			}
			rq.Header.Set("Authorization", "Bearer x")
			if c.rng != "" {
				rq.Header.Set("Range", c.rng)
			}
			rq.Endpoint.Bound = true
			r := rh.ServeRequest(rq, false)
			if got := r.Header().Get("Location"); r.Code/100 != 2 || (got != "") != c.location {
				t.Errorf("%s %q: %d Location %q", c.method, c.rng, r.Code, got)
			}
		}
		if len(rg.asked) != 1 {
			t.Errorf("grants asked for %v, want the discovery's alone", rg.asked)
		}
	})

	rt, _, err := New().Match(http.MethodGet, "v2/team/llama/blobs/"+d)
	if err != nil || !rt.DownloadGrant || !rt.RegistryTokenGrant || rt.DownloadGrantTTL != formats.MaxDownloadGrantTTL {
		t.Fatalf("the blob's route: %+v %v", rt, err)
	}
}
