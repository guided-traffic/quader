package outbound

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestR_GENERIC_013_ANameQuestionFollowsTheRedirectToAnotherOriginForTheDigest: FollowPastOrigin sends the redirect a request marked by
// WithRedirectsWithinOrigin stopped at, and answers what the other origin states, with the chain leading back through the last hop within
// the origin; it sends that origin no credential and no custom header, also where forwardAuthOnRedirect would. A hop the client's rules
// refuse (an address the egress policy denies, a chain longer than the hop limit counted from the chain's first request) is its error,
// and an answer that is no redirect names nothing to follow (Q-GENERIC-51). Unit tier, loopback stubs, a few milliseconds, no body.
func TestR_GENERIC_013_ANameQuestionFollowsTheRedirectToAnotherOriginForTheDigest(t *testing.T) {
	const digest = "sha-256=:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=:"
	atAssets := &seen{}
	assets := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atAssets.add(r.Header)
		if r.URL.Path == "/hop" {
			http.Redirect(w, r, "/blob", http.StatusFound)
			return
		}
		w.Header().Set("Repr-Digest", digest)
	}))
	defer assets.Close()
	foreign := strings.Replace(assets.URL, "127.0.0.1", "localhost", 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/x":
			http.Redirect(w, r, "/v1/x", http.StatusFound)
		case "/v1/x":
			http.Redirect(w, r, foreign+"/blob", http.StatusFound)
		case "/v2/x":
			http.Redirect(w, r, foreign+"/hop", http.StatusFound)
		case "/denied":
			http.Redirect(w, r, "http://169.254.169.254/latest/", http.StatusFound)
		}
	}))
	defer upstream.Close()
	// stop asks a path as the question of a name does, which stops at the redirect to another origin.
	stop := func(t *testing.T, c *http.Client, path string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(WithRedirectsWithinOrigin(context.Background()), http.MethodHead, upstream.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp
	}
	// follow continues the stopped chain and answers the status, the headers and the paths of the chain read back from the answer.
	type followed struct {
		status int
		header http.Header
		paths  []string
	}
	follow := func(t *testing.T, c *http.Client, path string) (followed, error) {
		t.Helper()
		resp, err := FollowPastOrigin(context.Background(), c, stop(t, c, path)) //nolint:bodyclose // stop closed the body of the redirect
		if err != nil {
			return followed{}, err
		}
		_ = resp.Body.Close()
		got := followed{status: resp.StatusCode, header: resp.Header}
		for r := resp.Request; r != nil; {
			got.paths = append(got.paths, r.URL.Path)
			if r.Response == nil {
				break
			}
			r = r.Response.Request
		}
		return got, nil
	}

	t.Run("the other origin's answer, its chain and no credential", func(t *testing.T) {
		c := New(allowLoopback()).Client(PurposeRemote, WithHopPolicy(policyFor(t, upstream, true)))
		got, err := follow(t, c, "/latest/x")
		if err != nil || got.status != http.StatusOK || got.header.Get("Repr-Digest") != digest {
			t.Fatalf("followed: %+v, %v; want 200 with the digest", got, err)
		}
		if strings.Join(got.paths, " ") != "/blob /v1/x /latest/x" {
			t.Fatalf("the chain reads back %v, want /blob /v1/x /latest/x", got.paths)
		}
		if h := atAssets.last(t); h.Get("Authorization") != "" || h.Get("X-Api-Key") != "" {
			t.Fatalf("the other origin got the credential: %v", h)
		}
	})

	t.Run("a hop the egress policy denies", func(t *testing.T) {
		c := New(allowLoopback()).Client(PurposeRemote)
		if _, err := follow(t, c, "/denied"); !errors.Is(err, ErrEgressDenied) {
			t.Fatalf("err = %v, want the egress refusal", err)
		}
	})

	t.Run("the hop limit counts the whole chain", func(t *testing.T) {
		// /v2/x ──▶ assets/hop ──▶ assets/blob: two hops, each past the origin. A count of the follow's own hops would allow one more.
		limit := func(n int) *http.Client { return New(allowLoopback()).Client(PurposeRemote, WithMaxRedirects(n)) }
		if _, err := follow(t, limit(1), "/v2/x"); !errors.Is(err, ErrTooManyRedirects) {
			t.Fatalf("1 hop allowed, 2 needed: err = %v, want too many redirects", err)
		}
		if _, err := follow(t, limit(0), "/v1/x"); !errors.Is(err, ErrTooManyRedirects) {
			t.Fatalf("no hop allowed: err = %v, want too many redirects", err)
		}
		if got, err := follow(t, limit(2), "/v2/x"); err != nil || got.status != http.StatusOK {
			t.Fatalf("2 hops allowed, 2 needed: %+v, %v", got, err)
		}
	})

	t.Run("an answer that is no redirect", func(t *testing.T) {
		c := New(allowLoopback()).Client(PurposeRemote)
		resp, err := FollowPastOrigin(context.Background(), c, &http.Response{StatusCode: http.StatusOK, Request: &http.Request{Method: http.MethodHead}})
		if err == nil {
			_ = resp.Body.Close()
		}
		if !errors.Is(err, ErrNoRedirect) {
			t.Fatalf("err = %v", err)
		}
	})
}
