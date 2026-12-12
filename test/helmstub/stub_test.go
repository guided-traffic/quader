package helmstub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestStubOfTheE2ESet: a stub of cmd/helmstub's configuration names its CDN host without the port 443 in its index, answers the index on
// its own index host only, serves the CDN chart there and the throttled chart's archive as 429 with Retry-After, and keeps its control API
// behind the token and out of the counters; the corpus is the same bytes in every process. Milliseconds; bytes.
func TestStubOfTheE2ESet(t *testing.T) {
	const index, cdn = "helmstub.e2e.svc", "helmstub-cdn.e2e.svc"
	ss, err := stubkit.NewSelfSigned("helmstub", index, cdn, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s := NewWith(Config{IndexHost: index, CDNHost: cdn, Port: "443", ControlToken: "control"})
	s.SetCharts(CorpusDir, Corpus(s.CDNHost())...)
	run, err := s.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr}
	do := func(method, url, auth string) (int, http.Header, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), method, url, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}

	base := "https://" + index + "/" + CorpusDir + "/"
	code, _, body := do(http.MethodGet, base+"index.yaml", "")
	cdnURL := "https://" + cdn + "/" + CorpusDir + "/" + ChartCDN + "-" + CorpusVersion + ".tgz"
	if code != http.StatusOK || !strings.Contains(string(body), "- "+cdnURL+"\n") || !strings.Contains(string(body), "- "+ChartRelative+"-"+CorpusVersion+".tgz\n") {
		t.Fatalf("the index names the CDN chart at %s and the other relative: %d %s", cdnURL, code, body)
	}
	cs := Corpus(cdn)
	if code, _, b := do(http.MethodGet, cdnURL, ""); code != http.StatusOK || !bytes.Equal(b, cs[0].Body) {
		t.Errorf("the CDN chart: %d, %d bytes", code, len(b))
	}
	if code, h, _ := do(http.MethodGet, base+ChartThrottled+"-"+CorpusVersion+".tgz", ""); code != http.StatusTooManyRequests || h.Get("Retry-After") == "" {
		t.Errorf("the throttled chart: %d Retry-After %q, want 429 with Retry-After", code, h.Get("Retry-After"))
	}
	if code, _, _ := do(http.MethodGet, "https://"+cdn+"/"+CorpusDir+"/index.yaml", ""); code != http.StatusNotFound {
		t.Errorf("the CDN host answered an index: %d", code)
	}
	if code, _, _ := do(http.MethodGet, "https://"+index+"/-/stub/counts", ""); code != http.StatusUnauthorized {
		t.Errorf("the control API without the token: %d", code)
	}
	code, _, body = do(http.MethodGet, "https://"+index+"/-/stub/counts", "Bearer control")
	var n stubkit.Counts
	if code != http.StatusOK || json.Unmarshal(body, &n) != nil || n.Total() != 4 || n.OnHost(cdn) != 2 || n.OfKind(KindArchive, "") != 2 {
		t.Errorf("the counters: %d %s, want the index, two archives and the CDN host's index, the control calls not counted", code, body)
	}
	if code, _, _ := do(http.MethodPost, "https://"+index+"/-/stub/reset", "Bearer control"); code != http.StatusNoContent || s.Counts().Total() != 0 {
		t.Errorf("the reset: %d, %d left", code, s.Counts().Total())
	}
	if !bytes.Equal(Corpus(cdn)[1].Body, cs[1].Body) || bytes.Equal(cs[0].Body, cs[1].Body) {
		t.Error("the corpus differs between two calls, or two of its charts are the same bytes")
	}
}
