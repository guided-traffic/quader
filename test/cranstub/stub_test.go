package cranstub

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/test/stubkit"
)

// TestR_CRAN_015_TheCountingStubServesARepository: a root's index names its packages with their MD5 sums, or their SHA256 for
// R-universe's shape; the recommended package is served below its Path and the archived one below Archive/; a document answers 304 to
// its ETag; a root without PACKAGES.gz answers it 404 and serves PACKAGES; a tampered file differs from the bytes its entry names; every
// request is counted by kind. Milliseconds; packages of a few hundred bytes.
func TestR_CRAN_015_TheCountingStubServesARepository(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("cranstub", LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	hello, old, boot := crantest.Source("acmehello", "1.1.0"), crantest.Source("acmehello", "1.0.0"), crantest.Source("acmeboot", "1.3-32")
	s.SetRoot("cran", Options{Tampered: []string{crantest.SourceFile(hello)}},
		Root{Current: []crantest.Spec{hello}, Recommended: []crantest.Spec{boot}, Archived: []crantest.Spec{old}})
	s.SetRoot("universe", Options{NoGz: true, SHA256: true, NoArchive: true}, Root{Current: []crantest.Spec{hello}})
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
	get := func(url, etag string) (int, http.Header, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}

	code, h, index := get(run.URL("cran")+Sources+"/PACKAGES", "")
	if code != http.StatusOK || !strings.Contains(string(index), "MD5sum: "+MD5(crantest.Build(hello))) ||
		!strings.Contains(string(index), "Path: "+Recommend) {
		t.Fatalf("the index: %d\n%s", code, index)
	}
	if code, _, _ := get(run.URL("cran")+Sources+"/PACKAGES", h.Get("ETag")); code != http.StatusNotModified {
		t.Errorf("a revalidation: %d, want 304", code)
	}
	if code, _, _ := get(run.URL("cran")+Sources+"/"+Recommend+"/"+crantest.SourceFile(boot), ""); code != http.StatusOK {
		t.Errorf("the recommended package below its Path: %d", code)
	}
	if code, _, _ := get(run.URL("cran")+Sources+"/Archive/acmehello/"+crantest.SourceFile(old), ""); code != http.StatusOK {
		t.Errorf("the archived package: %d", code)
	}
	if code, _, b := get(run.URL("cran")+Sources+"/Meta/archive.rds", ""); code != http.StatusOK || len(b) == 0 {
		t.Errorf("archive.rds: %d", code)
	}
	code, _, got := get(run.URL("cran")+Sources+"/"+crantest.SourceFile(hello), "")
	if want := crantest.Build(hello); code != http.StatusOK || len(got) != len(want) || bytes.Equal(got, want) {
		t.Errorf("the tampered file: %d, %d bytes, equal to its entry's bytes: %v", code, len(got), bytes.Equal(got, want))
	}
	if code, _, _ := get(run.URL("universe")+Sources+"/PACKAGES.gz", ""); code != http.StatusNotFound {
		t.Errorf("PACKAGES.gz of a root without it: %d, want 404", code)
	}
	if code, _, b := get(run.URL("universe")+Sources+"/PACKAGES", ""); code != http.StatusOK || !strings.Contains(string(b), "SHA256: ") ||
		strings.Contains(string(b), "MD5sum") {
		t.Errorf("R-universe's index: %d\n%s", code, b)
	}
	if code, _, _ := get(run.URL("universe")+Sources+"/Meta/archive.rds", ""); code != http.StatusNotFound {
		t.Errorf("archive.rds of a root without it: %d, want 404", code)
	}
	if n := s.Counts().OfKind(KindIndex, http.MethodGet); n != 4 {
		t.Errorf("%d requests of an index counted, want 4", n)
	}
}

// TestR_CRAN_028_TheE2EStubServesItsPackageOnAnyHost: NewE2E answers on the Service's name, and its index names the package with the MD5
// sum of the bytes it serves. Milliseconds; one package of a few hundred bytes.
func TestR_CRAN_028_TheE2EStubServesItsPackageOnAnyHost(t *testing.T) {
	const host = "cranstub.ns.svc"
	ss, err := stubkit.NewSelfSigned("cranstub", host)
	if err != nil {
		t.Fatal(err)
	}
	run, err := NewE2E().Start("127.0.0.1:0", ss.ServerConfig())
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
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://"+host+"/"+E2ERoot+"/"+p, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d, want 200", p, resp.StatusCode)
		}
		return b
	}
	file := get(Sources + "/" + crantest.SourceFile(E2ESpec()))
	if want := crantest.Build(E2ESpec()); !bytes.Equal(file, want) {
		t.Errorf("the package file: %d bytes, not the %d of its spec", len(file), len(want))
	}
	if index := string(get(Sources + "/PACKAGES")); !strings.Contains(index, "Package: "+E2EPackage+"\nVersion: "+E2EVersion+"\n") ||
		!strings.Contains(index, "MD5sum: "+MD5(file)) {
		t.Errorf("the index does not name %s %s with the file's MD5 sum:\n%s", E2EPackage, E2EVersion, index)
	}
}
