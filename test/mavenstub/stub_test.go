package mavenstub

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheStubServesTheMaven2Layout: a file is served with its `.sha1`, a raw path without one, a document with an ETag that a second
// request's If-None-Match turns into 304; an absent path and another host answer 404; every request is counted by kind. Milliseconds;
// files of under 1 KiB.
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
}
