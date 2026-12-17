package upstream

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_024_AnUpstreamsErrorAnswerIsShownWithoutTheCredential: a failed stage of the upstream test carries the upstream's own
// answer (api-and-ui.md R-UI-288): the address asked without the values of its query, the status, the answer's head and the first KiB
// of its body, every value of the credential replaced, also when the upstream echoes the request's Authorization header or a sensitive
// header, in each encoded form, and a credential that straddles the cut leaves no first part. In-process, at most 6 KB per answer.
func TestR_REPO_024_AnUpstreamsErrorAnswerIsShownWithoutTheCredential(t *testing.T) {
	const token = "a+b/c=d e"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/echo/"):
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("upstream failed; you sent Authorization: " + r.Header.Get("Authorization") + " and X-Api-Key: " + r.Header.Get("X-Api-Key")))
		case strings.HasPrefix(r.URL.Path, "/encoded/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("echo a%2Bb%2Fc%3Dd+e a+b%2Fc=d%20e YStiL2M9ZCBl"))
		case strings.HasPrefix(r.URL.Path, "/straddle/"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(strings.Repeat("x", outbound.ExchangeBodyLimit-4) + token + " tail"))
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
	res := f.clients.TestSaved(t.Context(), repo(181, "echo", 1), settings(srv.URL+"/echo/?sig=abc", repository.AuthBearer), "", nil)
	h := wantFailure(t, res, "http", ReasonUpstreamServerError)
	if h.Exchange == nil || h.Exchange.Status != http.StatusInternalServerError || !strings.Contains(h.Exchange.Body, "upstream failed") ||
		!strings.Contains(h.Exchange.Body, outbound.Redacted) {
		t.Fatalf("http %+v, exchange %+v", h, h.Exchange)
	}
	if factOf(h, "request") != "GET "+srv.URL+"/echo/-/ping" {
		t.Fatalf("probe address %q: the query is not named", factOf(h, "request"))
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
	res = f.clients.TestSaved(t.Context(), repo(184, "echo-header", 1), s, "", nil)
	if ex := failedAt(res).Exchange; ex == nil || strings.Contains(ex.Body, "k3y-v4lue") || !strings.Contains(ex.Body, "X-Api-Key: "+outbound.Redacted) {
		t.Fatalf("a sensitive header's value in the answer: %+v", ex)
	}

	f.seal(185, token)
	res = f.clients.TestSaved(t.Context(), repo(185, "encoded", 1), settings(srv.URL+"/encoded/", repository.AuthBearer), "", nil)
	ex := wantFailure(t, res, "format", ReasonProbeNotFound).Exchange
	for _, echoed := range []string{"a%2Bb%2Fc%3Dd+e", "a+b%2Fc=d%20e", "YStiL2M9ZCBl"} {
		if ex == nil || strings.Contains(ex.Body, echoed) {
			t.Fatalf("the exchange keeps %q: %+v", echoed, ex)
		}
	}
	f.seal(186, token)
	res = f.clients.TestSaved(t.Context(), repo(186, "straddle", 1), settings(srv.URL+"/straddle/", repository.AuthBearer), "", nil)
	if ex := failedAt(res).Exchange; ex == nil || !ex.BodyCut || strings.Contains(ex.Body, "a+b/") || !strings.HasSuffix(ex.Body, "x") {
		t.Fatalf("a straddling credential: %+v", ex)
	}

	res = f.clients.TestSaved(t.Context(), repo(182, "long", 1), settings(srv.URL+"/long/", repository.AuthNone), "", nil)
	if ex := wantFailure(t, res, "format", ReasonProbeNotFound).Exchange; ex == nil || !ex.BodyCut || len(ex.Body) > outbound.ExchangeBodyLimit {
		t.Fatalf("a long answer: %+v", ex)
	}

	res = f.clients.TestSaved(t.Context(), repo(183, "bin", 1), settings(srv.URL+"/bin/", repository.AuthNone), "", nil)
	if ex := wantFailure(t, res, "http", ReasonUpstreamServerError).Exchange; ex == nil || ex.Status != http.StatusBadGateway {
		t.Fatalf("a binary answer: %+v", ex)
	}
}
