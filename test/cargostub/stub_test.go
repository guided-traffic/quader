package cargostub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheE2EStubNamesItsConfiguredHosts: the stub of the e2e set, behind Services on 443, names its configured files' and web API's
// hosts without a port in config.json, serves its crate's line with the .crate's SHA-256 as cksum on the index host, and the .crate on
// the files' host. Milliseconds; a crate of about 300 bytes.
func TestTheE2EStubNamesItsConfiguredHosts(t *testing.T) {
	const index, dl, api = "cargostub.ns.svc", "cargostub-static.ns.svc", "cargostub-api.ns.svc"
	ss, err := stubkit.NewSelfSigned("cargostub", index, dl, api)
	if err != nil {
		t.Fatal(err)
	}
	run, err := NewE2E(Config{IndexHost: index, DLHost: dl, APIHost: api, Port: "443"}).Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr}
	get := func(url string) []byte {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d %s", url, resp.StatusCode, b)
		}
		return b
	}

	var cfg struct{ DL, API string }
	if err := json.Unmarshal(get("https://"+index+"/"+E2ERegistry+"/config.json"), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.DL != "https://"+dl+"/"+E2ERegistry+"/crates" || cfg.API != "https://"+api+"/"+E2ERegistry {
		t.Errorf("config.json names dl %q and api %q, want the configured hosts without a port", cfg.DL, cfg.API)
	}
	var line struct{ Name, Vers, Cksum string }
	if err := json.Unmarshal(get("https://"+index+"/"+E2ERegistry+"/"+Dir(E2ECrate)+"/"+E2ECrate), &line); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(E2EBody())
	if line.Name != E2ECrate || line.Vers != E2EVersion || line.Cksum != hex.EncodeToString(sum[:]) {
		t.Errorf("the line is %+v, want %s %s with the .crate's SHA-256", line, E2ECrate, E2EVersion)
	}
	body := get(cfg.DL + "/" + E2ECrate + "/" + E2EVersion + "/download")
	if got := sha256.Sum256(body); got != sum {
		t.Errorf("the .crate on %s is not E2EBody", dl)
	}
}
