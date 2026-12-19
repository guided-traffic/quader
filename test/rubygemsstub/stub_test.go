package rubygemsstub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // the compact index names an info file by its MD5
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheE2EStubServesItsGemOnOneHost: the stub of the e2e set, configured with one host for the compact index and the files as a gem
// server other than rubygems.org, lists its gem in versions with the MD5 of its info, whose line names the SHA-256 of the .gem it serves
// on the same host, and the .gem holds lib/e2e-hello.rb in data.tar.gz, so that Bundler can install it. Milliseconds; a gem of about 4 KB.
func TestTheE2EStubServesItsGemOnOneHost(t *testing.T) {
	const host = "rubygemsstub.ns.svc"
	ss, err := stubkit.NewSelfSigned("rubygemsstub", host)
	if err != nil {
		t.Fatal(err)
	}
	run, err := NewE2E(Config{IndexHost: host, FilesHost: host}).Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr}
	get := func(p string) []byte {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://"+host+"/"+p, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d %s, want 200", p, resp.StatusCode, b)
		}
		return b
	}

	info := get("info/" + E2EGem)
	m := md5.Sum(info) //nolint:gosec // the compact index's own digest
	if line := E2EGem + " " + E2EVersion + " " + hex.EncodeToString(m[:]) + "\n"; !strings.HasSuffix(string(get("versions")), line) {
		t.Errorf("versions does not end in %q", line)
	}
	gem := get("gems/" + E2EGem + "-" + E2EVersion + ".gem")
	sum := sha256.Sum256(gem)
	if !bytes.Equal(gem, E2EBody()) || !strings.Contains(string(info), E2EVersion+" |checksum:"+hex.EncodeToString(sum[:])+",") {
		t.Errorf("the .gem (%d bytes) is not E2EBody, or info names another checksum:\n%s", len(gem), info)
	}
	if got := dataFiles(t, gem); len(got) != 1 || got[0] != "lib/"+E2EGem+".rb" {
		t.Errorf("data.tar.gz holds %v, want lib/%s.rb", got, E2EGem)
	}
}

// dataFiles are the names of the files of a .gem's data.tar.gz.
func dataFiles(t *testing.T, gem []byte) []string {
	t.Helper()
	outer := tar.NewReader(bytes.NewReader(gem))
	for {
		h, err := outer.Next()
		if err != nil {
			t.Fatalf("the .gem has no data.tar.gz: %v", err)
		}
		if h.Name != "data.tar.gz" {
			continue
		}
		zr, err := gzip.NewReader(outer)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		inner := tar.NewReader(zr)
		for {
			f, err := inner.Next()
			if err == io.EOF {
				return names
			}
			if err != nil {
				t.Fatalf("data.tar.gz is not a tar: %v", err)
			}
			names = append(names, f.Name)
		}
	}
}
