package outbound

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestR_REPO_051_ADiscoveryRequestFollowsARedirectOnlyToItsOwnHost: a request marked by WithSameHostRedirects follows a redirect to
// a path of its own host and refuses one to another host before it is sent; an unmarked request follows both (R-REPO-039). Data: a
// few bytes per answer.
func TestR_REPO_051_ADiscoveryRequestFollowsARedirectOnlyToItsOwnHost(t *testing.T) {
	var reached int
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached++; _, _ = w.Write([]byte("other")) }))
	defer other.Close()
	foreign := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	discovery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/own":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/foreign":
			http.Redirect(w, r, foreign+"/x", http.StatusFound)
		default:
			_, _ = w.Write([]byte("final"))
		}
	}))
	defer discovery.Close()
	c := New(allowLoopback()).Client(PurposeRemote)
	do := func(ctx context.Context, path string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, discovery.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		return err
	}
	marked := WithSameHostRedirects(context.Background())
	if err := do(marked, "/own"); err != nil {
		t.Fatalf("a redirect to its own host: %v", err)
	}
	if err := do(marked, "/foreign"); !errors.Is(err, ErrForeignRedirect) || reached != 0 {
		t.Fatalf("a redirect to another host: %v, the other host reached %d times", err, reached)
	}
	if err := do(context.Background(), "/foreign"); err != nil || reached != 1 {
		t.Fatalf("an unmarked request: %v, reached %d", err, reached)
	}
}
