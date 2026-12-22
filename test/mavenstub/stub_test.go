package mavenstub

import (
	"archive/zip"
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

// TestTheStubServesTheMaven2Layout: a file is served with its `.sha1`, a raw path without one, a document with an ETag that a second
// request's If-None-Match turns into 304; an absent path and another host answer 404; every request is counted by kind; a held file
// sends all but its tail until released. Milliseconds; files of at most 4 KiB.
func TestTheStubServesTheMaven2Layout(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("mavenstub", LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	jar := Path("org.acme", "lib", "1.0", "1.0", "jar")
	doc := DocumentPath("org.acme", "lib", "")
	s.Put(jar, JAR("1.0"))
	s.PutRaw(doc, Document("org.acme", "lib", "1.0"))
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
	get := func(url, etag string) (int, []byte, string) {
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
		return resp.StatusCode, b, resp.Header.Get("ETag")
	}

	if code, b, _ := get(run.URL()+jar, ""); code != http.StatusOK || !bytes.Equal(b, JAR("1.0")) {
		t.Errorf("the JAR: %d %q", code, b)
	}
	if code, b, _ := get(run.URL()+jar+".sha1", ""); code != http.StatusOK || !bytes.Equal(b, SHA1(JAR("1.0"))) {
		t.Errorf("the JAR's .sha1: %d %q", code, b)
	}
	code, b, etag := get(run.URL()+doc, "")
	if code != http.StatusOK || !bytes.Equal(b, Document("org.acme", "lib", "1.0")) || etag == "" {
		t.Fatalf("the document: %d %q, ETag %q", code, b, etag)
	}
	if code, _, _ := get(run.URL()+doc, etag); code != http.StatusNotModified {
		t.Errorf("the document again with its ETag: %d, want 304", code)
	}
	// The transport dials the stub whatever the URL names, so the last request reaches it under another host.
	for _, url := range []string{run.URL() + doc + ".sha1", run.URL() + "org/acme/none/1.0/none-1.0.pom", "https://127.0.0.1:1/" + jar} {
		if code, _, _ := get(url, ""); code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", url, code)
		}
	}
	n := s.Counts()
	if n.OfKind(KindFile, http.MethodGet) != 3 || n.OfKind(KindChecksum, "") != 2 || n.OfKind(KindDocument, "") != 2 {
		t.Errorf("counts %+v, want three files, two checksum files and two documents", n)
	}
	s.Reset()
	if s.Counts().Total() != 0 {
		t.Error("Reset left counts")
	}

	// A held file reaches its client but its tail, and the tail once released.
	held, body := Path("org.acme", "big", "1.0", "1.0", "jar"), bytes.Repeat([]byte("x"), 4096)
	s.PutRaw(held, body)
	release := s.Hold(held, 1024)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, run.URL()+held, nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	head := make([]byte, len(body)-1024)
	if _, err := io.ReadFull(resp.Body, head); err != nil {
		t.Fatalf("the held file's first %d bytes: %v", len(head), err)
	}
	release()
	if rest, err := io.ReadAll(resp.Body); err != nil || !bytes.Equal(append(head, rest...), body) {
		t.Errorf("the held file after its release: %d bytes, %v; want the %d bytes", len(head)+len(rest), err, len(body))
	}
}

// TestR_MVN_026_TheStubServesTheE2ECorpusOnItsOwnHost: a stub of cmd/mavenstub's configuration serves the e2e corpus on its own host only (each file with its `.sha1`,
// E2EDep's POM naming E2EParent's, E2ERange's document its three versions, each JAR a zip a client may open, E2EPlugin by its legacy names
// alone), and keeps the control API behind the token and out of the counters. Milliseconds; files of under 1 KiB.
func TestR_MVN_026_TheStubServesTheE2ECorpusOnItsOwnHost(t *testing.T) {
	const host = "mavenstub.e2e.svc"
	ss, err := stubkit.NewSelfSigned("mavenstub", host, Host, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s := NewWith(Config{Host: host, ControlToken: "control"})
	SetE2ECorpus(s)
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
	do := func(method, url, auth string) (int, []byte) {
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
		return resp.StatusCode, b
	}
	base := "https://" + host + "/"
	if run.URL() != "https://"+host+":"+run.Addr[strings.LastIndexByte(run.Addr, ':')+1:]+"/" {
		t.Errorf("URL %q does not name the configured host", run.URL())
	}

	jar := Path(E2EGroup, E2EDep, "1.0", "1.0", "jar")
	code, b := do(http.MethodGet, base+jar, "")
	if code != http.StatusOK || !bytes.Equal(b, ZipJAR(E2EGroup+":"+E2EDep+":1.0")) || len(b) > 1024 {
		t.Fatalf("the dep's JAR: %d, %d bytes", code, len(b))
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(zr.File) != 2 || zr.File[0].Name != "META-INF/MANIFEST.MF" {
		t.Errorf("the dep's JAR is not a zip of a manifest and a resource: %v", err)
	}
	if code, sum := do(http.MethodGet, base+jar+".sha1", ""); code != http.StatusOK || !bytes.Equal(sum, SHA1(b)) {
		t.Errorf("the JAR's .sha1: %d %q", code, sum)
	}
	if code, pom := do(http.MethodGet, base+Path(E2EGroup, E2EDep, "1.0", "1.0", "pom"), ""); code != http.StatusOK ||
		!strings.Contains(string(pom), "<artifactId>"+E2EParent+"</artifactId>") {
		t.Errorf("the dep's POM: %d %q, want its parent named", code, pom)
	}
	if code, _ := do(http.MethodGet, base+Path(E2EGroup, E2EParent, "1.0", "1.0", "pom"), ""); code != http.StatusOK {
		t.Errorf("the parent's POM: %d", code)
	}
	if code, doc := do(http.MethodGet, base+DocumentPath(E2EGroup, E2ERange, ""), ""); code != http.StatusOK ||
		!bytes.Equal(doc, Document(E2EGroup, E2ERange, "1.0", "1.2", "2.0")) {
		t.Errorf("the range's document: %d %q", code, doc)
	}
	plugin := LegacyPluginPath(E2EGroup, E2EPlugin, "1.0", "jar")
	if code, b := do(http.MethodGet, base+plugin, ""); code != http.StatusOK || !bytes.Equal(b, ZipJAR(E2EGroup+":"+E2EPlugin+":1.0")) {
		t.Errorf("the sbt plugin's JAR by its legacy name: %d, %d bytes", code, len(b))
	}
	if code, _ := do(http.MethodGet, base+Path(E2EGroup, E2EPlugin+"_2.12_1.0", "1.0", "1.0", "pom"), ""); code != http.StatusNotFound {
		t.Errorf("the sbt plugin's POM by its Maven-valid name: %d, want 404 (the stub holds the legacy names alone)", code)
	}
	if code, _ := do(http.MethodGet, "https://"+Host+"/"+jar, ""); code != http.StatusNotFound {
		t.Errorf("the default host answered: %d", code)
	}
	if code, _ := do(http.MethodGet, base+"-/stub/counts", ""); code != http.StatusUnauthorized {
		t.Errorf("the control API without the token: %d", code)
	}
	code, body := do(http.MethodGet, base+"-/stub/counts", "Bearer control")
	var n stubkit.Counts
	if code != http.StatusOK || json.Unmarshal(body, &n) != nil || n.Total() != 8 || n.OfKind(KindFile, "") != 6 ||
		n.OfKind(KindChecksum, "") != 1 || n.OfKind(KindDocument, "") != 1 || n.OnHost(Host) != 1 {
		t.Errorf("the counters: %d %s, want five files and the default host's 404, a checksum file and a document, the control calls not counted", code, body)
	}
	if code, _ := do(http.MethodPost, base+"-/stub/reset", "Bearer control"); code != http.StatusNoContent || s.Counts().Total() != 0 {
		t.Errorf("the reset: %d, %d left", code, s.Counts().Total())
	}
}
