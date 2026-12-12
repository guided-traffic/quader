package pypistub

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/stubkit"
)

// TestStubServesPagesAndFilesAndCountsThem: a page in JSON when asked and in HTML otherwise, a 304 on its ETag, a file at the address
// the page names, a tampered file's other bytes, and the counts by kind. Milliseconds; bytes.
func TestStubServesPagesAndFilesAndCountsThem(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("pypistub", LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	wheel := File{Name: "six-1.0-py3-none-any.whl", Body: []byte("wheel bytes"), CoreMetadata: []byte("Metadata-Version: 2.1\n")}
	bad := File{Name: "six-1.0.tar.gz", Body: []byte("sdist bytes"), Tampered: true}
	s.SetProject("six", wheel, bad)
	run, err := s.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	dial := run.DialOverride()
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if to, ok := dial[addr]; ok {
			addr = to
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr}
	// answer is what get read of a response, whose body it closed.
	type answer struct {
		StatusCode int
		Header     http.Header
	}
	get := func(url, accept, etag string) (answer, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return answer{StatusCode: resp.StatusCode, Header: resp.Header}, b
	}

	resp, body := get(run.IndexURL+"six/", MediaJSON, "")
	var doc struct {
		Files []struct{ URL string } `json:"files"`
	}
	if resp.Header.Get("Content-Type") != MediaJSON || json.Unmarshal(body, &doc) != nil || len(doc.Files) != 2 {
		t.Fatalf("JSON page: %s %s", resp.Header.Get("Content-Type"), body)
	}
	if resp, _ := get(run.IndexURL+"six/", MediaJSON, resp.Header.Get("ETag")); resp.StatusCode != http.StatusNotModified {
		t.Errorf("revalidation: %d", resp.StatusCode)
	}
	if resp, body := get(run.IndexURL+"six/", "text/html", ""); resp.Header.Get("Content-Type") != MediaHTML || !strings.Contains(string(body), "#sha256=") {
		t.Errorf("HTML page: %s %s", resp.Header.Get("Content-Type"), body)
	}
	if _, b := get(doc.Files[0].URL, "", ""); string(b) != "wheel bytes" {
		t.Errorf("the wheel: %q", b)
	}
	if _, b := get(doc.Files[0].URL+".metadata", "", ""); string(b) != "Metadata-Version: 2.1\n" {
		t.Errorf("the core metadata: %q", b)
	}
	if _, b := get(doc.Files[1].URL, "", ""); string(b) == "sdist bytes" {
		t.Error("the tampered file was served as announced")
	}
	if resp, _ := get(run.IndexURL+"seven/", "", ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("an unknown project: %d", resp.StatusCode)
	}
	n := s.Counts()
	if n.OfKind(KindPage, "") != 4 || n.OfKind(KindFile, "") != 2 || n.OfKind(KindMetadata, "") != 1 || n.OnHost(FilesHost) != 3 {
		t.Errorf("counts %+v", n)
	}
}
