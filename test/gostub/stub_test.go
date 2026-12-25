package gostub

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/note"
	modzip "golang.org/x/mod/zip"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheStubSpeaksTheModuleProxyProtocol: the corpus's list names the releases and no pseudo-version, @latest the newest release, a query
// the version it names; a zip is the go command's zip of the module (x/mod's CheckZip takes it), a redirected zip comes from the storage
// host after a 302, and the zip of Vendored holds a folder entry and a vendored package; absent, gone and broken modules answer 404, 410 and 500; every request is
// counted by kind and host. Milliseconds; zips of about 200 bytes.
func TestTheStubSpeaksTheModuleProxyProtocol(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("gostub", LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	s.Set(Corpus()...)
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
	get := func(p string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, run.URL()+p, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	for p, want := range map[string]string{
		Hello + "/@v/list":                "v1.0.0\nv1.1.0\n",
		Hello + "/@latest":                `{"Version":"v1.1.0","Time":"2026-12-01T10:00:00Z"}`,
		Hello + "/@v/master.info":         `{"Version":"v1.0.0","Time":"2026-12-01T10:00:00Z"}`,
		Hello + "/@v/" + Pseudo + ".info": `{"Version":"` + Pseudo + `","Time":"2026-12-01T10:00:00Z"}`,
		Hello + "/@v/v1.0.0.mod":          "module " + Hello + "\n\ngo 1.24\n",
	} {
		if code, b := get(p); code != http.StatusOK || string(b) != want {
			t.Errorf("%s: %d %q, want %q", p, code, b, want)
		}
	}
	for _, m := range []string{Hello, Big} {
		code, b := get(m + "/@v/v1.0.0.zip")
		if code != http.StatusOK || !bytes.Equal(b, Zip(m, "v1.0.0")) {
			t.Fatalf("%s's zip: %d, %d bytes", m, code, len(b))
		}
		f := filepath.Join(t.TempDir(), "m.zip")
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := modzip.CheckZip(module.Version{Path: m, Version: "v1.0.0"}, f); err != nil {
			t.Errorf("%s's zip is not the go command's: %v", m, err)
		}
	}
	_, b := get(Vendored + "/@v/v1.0.0.zip")
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) != 3 || zr.File[0].Name != Vendored+"@v1.0.0/" || zr.File[2].Name != Vendored+"@v1.0.0/src/vendor/example.org/dep/dep.go" {
		t.Errorf("the zip of Vendored: %v, want a folder entry, its go.mod and a vendored package", err)
	}
	for p, want := range map[string]int{
		"gostub.example/pub/absent/@v/list": http.StatusNotFound, Gone + "/@v/list": http.StatusGone, Broken + "/@latest": http.StatusInternalServerError,
		Hello + "/@v/v9.9.9.zip": http.StatusNotFound,
	} {
		if code, _ := get(p); code != want {
			t.Errorf("%s: %d, want %d", p, code, want)
		}
	}
	n := s.Counts()
	if n.OnHost(StorageHost) != 1 || n.OfKind(KindZip, "") != 5 || n.OfKind(KindList, "") != 3 {
		t.Errorf("counts %+v, want the storage host once and five zips of which one redirected, three lists", n)
	}
}

// TestStubOfTheE2ESet: a stub of cmd/gostub's configuration answers the protocol on its own proxy host only, redirects a zip to its
// storage host without the port 443, serves its checksum database on its sum host signed with the key it made, whose verifier the control
// API answers, and keeps that API behind the token and out of the counters. Milliseconds; bytes.
func TestStubOfTheE2ESet(t *testing.T) {
	const proxy, storage, sum = "gostub.e2e.svc", "gostub-storage.e2e.svc", "gostub-sum.e2e.svc"
	ss, err := stubkit.NewSelfSigned("gostub", proxy, storage, sum, ProxyHost, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s := NewWith(Config{ProxyHost: proxy, StorageHost: storage, SumHost: sum, Port: "443", ControlToken: "control"})
	s.Set(Corpus()...)
	verifier, err := s.GenerateSumDB("sum.gostub.invalid")
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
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

	if code, _, b := do(http.MethodGet, "https://"+proxy+"/"+Hello+"/@v/list", ""); code != http.StatusOK || string(b) != "v1.0.0\nv1.1.0\n" {
		t.Errorf("the list on the proxy host: %d %q", code, b)
	}
	if code, _, _ := do(http.MethodGet, "https://"+ProxyHost+"/"+Hello+"/@v/list", ""); code != http.StatusNotFound {
		t.Errorf("the default proxy host answered: %d", code)
	}
	if code, h, _ := do(http.MethodGet, "https://"+proxy+"/"+Big+"/@v/v1.0.0.zip", ""); code != http.StatusFound ||
		h.Get("Location") != "https://"+storage+"/"+Big+"/@v/v1.0.0.zip" {
		t.Errorf("the redirect: %d to %q, want the storage host without a port", code, h.Get("Location"))
	}
	code, _, latest := do(http.MethodGet, "https://"+sum+"/latest", "")
	if _, err := note.Open(latest, note.VerifierList(mustVerifier(t, verifier))); code != http.StatusOK || err != nil {
		t.Errorf("the database's tree on the sum host: %d %v", code, err)
	}
	if code, _, _ := do(http.MethodGet, "https://"+proxy+"/-/stub/sumdb-key", ""); code != http.StatusUnauthorized {
		t.Errorf("the control API without the token: %d", code)
	}
	if code, _, b := do(http.MethodGet, "https://"+sum+"/-/stub/sumdb-key", "Bearer control"); code != http.StatusOK || string(b) != verifier+"\n" {
		t.Errorf("the key's verifier: %d %q, want %q", code, b, verifier)
	}
	code, _, body := do(http.MethodGet, "https://"+proxy+"/-/stub/counts", "Bearer control")
	var n stubkit.Counts
	if code != http.StatusOK || json.Unmarshal(body, &n) != nil || n.Total() != 4 || n.OnHost(sum) != 1 || n.OfKind(KindSumLatest, "") != 1 {
		t.Errorf("the counters: %d %s, want two lists, the zip and the tree, the control calls not counted", code, body)
	}
	if code, _, _ := do(http.MethodPost, "https://"+proxy+"/-/stub/reset", "Bearer control"); code != http.StatusNoContent || s.Counts().Total() != 0 {
		t.Errorf("the reset: %d, %d left", code, s.Counts().Total())
	}
}

func mustVerifier(t *testing.T, vkey string) note.Verifier {
	t.Helper()
	v, err := note.NewVerifier(vkey)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
