package upstream

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_024_AnUpstreamsErrorAnswerIsShownWithoutTheCredential: the result names the address the probe asked without its query,
// and carries the upstream's own error answer as text, cut at 4,000 bytes, with every value of the credential replaced, also when
// the upstream echoes the request's Authorization header; a binary answer gives its type and size only.
func TestR_REPO_024_AnUpstreamsErrorAnswerIsShownWithoutTheCredential(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/echo/"):
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("upstream failed; you sent Authorization: " + r.Header.Get("Authorization") + " and X-Api-Key: " + r.Header.Get("X-Api-Key")))
		case strings.HasPrefix(r.URL.Path, "/long/"):
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(strings.Repeat("é", 3000)))
		default:
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte{0xff, 0xfe, 0x00, 0x01})
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})

	f.seal(181, "s3cr3t-token")
	res := f.clients.TestSaved(t.Context(), repo(181, "echo", 1), settings(srv.URL+"/echo/?sig=abc", repository.AuthBearer), "")
	if res.Verdict != VerdictUpstreamError || res.Body == nil || res.Body.ContentType != "text/plain; charset=utf-8" ||
		!strings.Contains(res.Body.Text, "upstream failed") || !strings.Contains(res.Body.Text, redacted) {
		t.Fatalf("result %+v, body %+v", res, res.Body)
	}
	if res.ProbeURL == nil || *res.ProbeURL != srv.URL+"/echo/-/ping" {
		t.Fatalf("probe address %v: the query is not named", res.ProbeURL)
	}
	if b, _ := json.Marshal(res); strings.Contains(string(b), "s3cr3t") || strings.Contains(string(b), "sig=abc") {
		t.Fatalf("the result carries the credential or the query: %s", b)
	}

	// R-REPO-036: the value of a sensitive custom header is a credential too.
	field := repository.HeaderField("X-Api-Key")
	sealed, err := repository.SealSecret(f.ring, 184, field, "k3y-v4lue")
	if err != nil {
		t.Fatal(err)
	}
	f.store.set(184, repository.StoredSecret{Field: field, Sealed: sealed})
	s := settings(srv.URL+"/echo/", repository.AuthNone)
	s.Headers = []repository.Header{{Name: "X-Api-Key", Sensitive: true, Secret: &repository.SecretField{Set: true}}}
	res = f.clients.TestSaved(t.Context(), repo(184, "echo-header", 1), s, "")
	if res.Body == nil || strings.Contains(res.Body.Text, "k3y-v4lue") || !strings.Contains(res.Body.Text, "X-Api-Key: "+redacted) {
		t.Fatalf("a sensitive header's value in the answer: %+v", res.Body)
	}

	res = f.clients.TestSaved(t.Context(), repo(182, "long", 1), settings(srv.URL+"/long/", repository.AuthNone), "")
	if res.Body == nil || !res.Body.Cut || len(res.Body.Text) > maxBodyText || res.Body.Bytes != 6000 || !strings.HasSuffix(res.Body.Text, "é") {
		t.Fatalf("a long answer: cut %v, %d bytes of text, %d read", res.Body.Cut, len(res.Body.Text), res.Body.Bytes)
	}

	res = f.clients.TestSaved(t.Context(), repo(183, "bin", 1), settings(srv.URL+"/bin/", repository.AuthNone), "")
	if res.Body == nil || res.Body.Text != "" || res.Body.Bytes != 4 || res.Body.ContentType != "application/octet-stream" {
		t.Fatalf("a binary answer: %+v", res.Body)
	}
}

func TestAnswerBodyReplacesABasicPassword(t *testing.T) {
	b := answerBody("application/json", []byte(`{"error":"bad password hunter2 for ci"}`), 40, []string{"Basic Y2k6aHVudGVyMg==", "Y2k6aHVudGVyMg==", "hunter2"})
	if b.Text != `{"error":"bad password [redacted] for ci"}` {
		t.Fatalf("text %q", b.Text)
	}
}

// TestR_REPO_024_TheExcerptReplacesEncodedCredentialsBeforeTheCut: a credential an upstream echoes query-escaped, path-escaped or in
// Base64-URL is replaced, and one that straddles the 4,000-byte cut leaves no first part, because the replacement comes first.
func TestR_REPO_024_TheExcerptReplacesEncodedCredentialsBeforeTheCut(t *testing.T) {
	cred := []string{"Bearer a+b/c=d e", "a+b/c=d e"}
	for _, echoed := range []string{"a%2Bb%2Fc%3Dd+e", "a+b%2Fc=d%20e", "YStiL2M9ZCBl"} {
		if b := answerBody("text/plain", []byte("echo "+echoed), 20, cred); strings.Contains(b.Text, echoed) {
			t.Errorf("the excerpt keeps %q: %q", echoed, b.Text)
		}
	}
	body := strings.Repeat("x", maxBodyText-4) + "a+b/c=d e tail"
	b := answerBody("text/plain", []byte(body), len(body), cred)
	if strings.Contains(b.Text, "a+b/") || !b.Cut || len(b.Text) > maxBodyText {
		t.Fatalf("a straddling credential: cut %v, text ends %q", b.Cut, b.Text[len(b.Text)-20:])
	}
}
