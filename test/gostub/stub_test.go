package gostub

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/mod/module"
	modzip "golang.org/x/mod/zip"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheStubSpeaksTheModuleProxyProtocol: the corpus's list names the releases and no pseudo-version, @latest the newest release, a query
// the version it names; a zip is the go command's zip of the module (x/mod's CheckZip takes it), a redirected zip comes from the storage
// host after a 302, and the zip with a folder entry holds one; absent, gone and broken modules answer 404, 410 and 500; every request is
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
		if code != http.StatusOK || !bytes.Equal(b, Zip(m, "v1.0.0", false)) {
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
	_, b := get(Folders + "/@v/v1.0.0.zip")
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) != 2 || zr.File[0].Name != Folders+"@v1.0.0/" {
		t.Errorf("the zip of Folders: %v, want a folder entry before its go.mod", err)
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
