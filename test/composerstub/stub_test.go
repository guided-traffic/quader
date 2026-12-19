package composerstub

import (
	"context"
	"crypto/sha1" //nolint:gosec // Composer's shasum is SHA-1
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheE2EStubNamesItsConfiguredHosts: the stub of the e2e set, behind Services on 443, names its configured repository's and archives'
// hosts without a port, states its package's SHA-1 as shasum, answers the archive's address on the API host with a 302 to the files host
// and serves the archive there. Milliseconds; an archive of a few hundred bytes.
func TestTheE2EStubNamesItsConfiguredHosts(t *testing.T) {
	const repo, api, files = "composerstub.ns.svc", "composerstub-api.ns.svc", "composerstub-files.ns.svc"
	ss, err := stubkit.NewSelfSigned("composerstub", repo, api, files)
	if err != nil {
		t.Fatal(err)
	}
	run, err := NewE2E(Config{RepoHost: repo, APIHost: api, FilesHost: files, Port: "443"}).Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(url string, status int) (http.Header, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != status {
			t.Fatalf("GET %s: %d %s, want %d", url, resp.StatusCode, b, status)
		}
		return resp.Header, b
	}

	var root struct {
		MetadataURL string `json:"metadata-url"`
		NotifyBatch string `json:"notify-batch"`
	}
	if _, b := get("https://"+repo+"/"+E2ERegistry+"/packages.json", 200); json.Unmarshal(b, &root) != nil {
		t.Fatalf("packages.json is not JSON: %s", b)
	}
	if root.MetadataURL != "/"+E2ERegistry+"/p2/%package%.json" || root.NotifyBatch != "https://"+repo+"/downloads/" {
		t.Errorf("packages.json names %+v, want the host-relative metadata-url and the repository's host without a port", root)
	}
	var doc struct {
		Packages map[string][]struct {
			Version string
			Dist    struct{ URL, Shasum string }
		}
	}
	if _, b := get("https://"+repo+"/"+E2ERegistry+"/p2/"+E2EPackage+".json", 200); json.Unmarshal(b, &doc) != nil {
		t.Fatalf("the package's document is not JSON: %s", b)
	}
	sum := sha1.Sum(E2EBody()) //nolint:gosec // Composer's shasum
	want := hex.EncodeToString(sum[:])
	entries := doc.Packages[E2EPackage]
	if len(entries) != 1 || entries[0].Version != E2EVersion || entries[0].Dist.Shasum != want ||
		entries[0].Dist.URL != "https://"+api+"/"+E2ERegistry+"/zipball/"+E2EPackage+"/"+want {
		t.Fatalf("the document's entries are %+v, want %s %s on %s with the archive's SHA-1", entries, E2EPackage, E2EVersion, api)
	}
	h, _ := get(entries[0].Dist.URL, http.StatusFound)
	loc := h.Get("Location")
	if loc != "https://"+files+"/"+E2ERegistry+"/archive/"+E2EPackage+"/"+want+".zip" {
		t.Fatalf("the archive's address redirects to %q, want the files host without a port", loc)
	}
	_, body := get(loc, 200)
	if got := sha1.Sum(body); got != sum { //nolint:gosec // Composer's shasum
		t.Errorf("the archive on %s is not E2EBody", files)
	}
}
