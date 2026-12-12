package outbound

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestR_GENERIC_021_ANameQuestionStopsAtTheRedirectThatLeavesTheOrigin: a request marked by WithRedirectsWithinOrigin follows the
// redirects within its origin and answers with the 3xx that leads to another origin, whose request is never sent; the request of that
// answer is the last hop within the origin, which names the file (Q-GENERIC-42). An unmarked request follows every hop (R-REPO-039).
// Unit tier, two loopback servers, a few bytes per answer.
func TestR_GENERIC_021_ANameQuestionStopsAtTheRedirectThatLeavesTheOrigin(t *testing.T) {
	var reached int
	assets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached++; _, _ = w.Write([]byte("bytes")) }))
	defer assets.Close()
	foreign := strings.Replace(assets.URL, "127.0.0.1", "localhost", 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/x":
			http.Redirect(w, r, "/v1/x", http.StatusFound)
		case "/v1/x":
			http.Redirect(w, r, foreign+"/blob", http.StatusFound)
		default:
			_, _ = w.Write([]byte("own"))
		}
	}))
	defer upstream.Close()
	c := New(allowLoopback()).Client(PurposeRemote)
	// do answers the status and the path of the request that answered.
	do := func(ctx context.Context, path string) (int, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, upstream.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode, resp.Request.URL.Path
	}
	status, from := do(WithRedirectsWithinOrigin(context.Background()), "/latest/x")
	if status != http.StatusFound || from != "/v1/x" || reached != 0 {
		t.Fatalf("marked: %d from %s, the other origin reached %d times; want 302 from /v1/x and none", status, from, reached)
	}
	if status, _ := do(WithRedirectsWithinOrigin(context.Background()), "/plain"); status != http.StatusOK {
		t.Fatalf("marked, no redirect: %d", status)
	}
	if status, _ := do(context.Background(), "/latest/x"); status != http.StatusOK || reached != 1 {
		t.Fatalf("unmarked: %d, the other origin reached %d times", status, reached)
	}
}
