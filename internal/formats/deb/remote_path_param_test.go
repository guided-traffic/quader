package deb

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_019_AClientPathCannotClimbAboveTheUpstreamBaseThroughAPathParameter: a reader of a Debian remote asks for a pool or flat path
// whose segments are "..;". The path is canonical for Quader (no segment is "." or ".."), matches the remote's routes and is a
// content path, so the engine fetches it. Sent as it is, "/repo/debian/pool/..;/..;/private/secret.deb" would be resolved by a server
// that drops a segment's path parameters before it resolves dot segments (common Java servlet containers) to "/repo/private/secret.deb":
// a file outside the configured base, fetched with the remote's credential and stored under the client's path. The adapter builds the
// request through upstreamurl.Path, as every format does (R-REPO-025), which sends "..%3B": a name, no dot segment.
func TestR_DEB_019_AClientPathCannotClimbAboveTheUpstreamBaseThroughAPathParameter(t *testing.T) {
	var (
		mu       sync.Mutex
		resolved []string
	)
	// stripping resolves a request the way a server does that treats ";" as the start of a segment's path parameters.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		segs := strings.Split(r.RequestURI, "/")
		for i, s := range segs {
			if j := strings.IndexByte(s, ';'); j >= 0 {
				s = s[:j]
			}
			if d, err := url.PathUnescape(s); err == nil {
				s = d
			}
			segs[i] = s
		}
		mu.Lock()
		resolved = append(resolved, path.Clean(strings.Join(segs, "/")))
		mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(upstream.Close)

	f := New()
	a := f.Remote()
	base := upstream.URL + "/repo/debian/"
	for _, client := range []string{
		"/pool/..;/..;/private/secret.deb", // the pool route
		"/..;/..;/private/secret.deb",      // the file route of a flat repository
	} {
		// What the dispatcher does with the client's path before the remote engine sees it.
		clean, err := repository.CleanPath(client)
		if err != nil {
			t.Fatalf("%s: CleanPath refused it (%v): the path never reaches the engine", client, err)
		}
		if _, _, err := f.Match(http.MethodGet, client); err != nil {
			t.Fatalf("%s: no route matched (%v)", client, err)
		}
		if k := analyzeRemote(clean.Path).kind; k != rkContent {
			t.Fatalf("%s: analyzeRemote = %d, want rkContent: the engine would not fetch it", client, k)
		}
		req, err := a.UpstreamRequest(context.Background(), remoteContext(t, base, ""), formats.Path{Path: clean.Path}, "")
		if err != nil {
			continue // refused before anything is sent: the property holds for this path
		}
		resp, err := upstream.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		mu.Lock()
		got := resolved[len(resolved)-1]
		mu.Unlock()
		if !strings.HasPrefix(got, "/repo/debian/") {
			t.Errorf("%s: the upstream was sent %q and resolves it to %q, outside the base /repo/debian/", client, req.URL.RequestURI(), got)
		}
	}
}
