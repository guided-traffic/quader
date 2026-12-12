package pypistub

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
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

// TestStubOfTheE2ESet: a stub of cmd/pypistub's configuration names its own files host without the port 443 on its pages, answers its own
// index host only, and keeps its control API behind the token and out of the counters; the corpus is the same bytes in every process and
// each wheel is an archive a client installs (RECORD names every entry with its digest). Milliseconds; bytes.
func TestStubOfTheE2ESet(t *testing.T) {
	const index, files = "pypistub.e2e.svc", "pypistub-files.e2e.svc"
	ss, err := stubkit.NewSelfSigned("pypistub", index, files, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s := NewWith(Config{IndexHost: index, FilesHost: files, Port: "443", ControlToken: "control"})
	for p, fs := range Corpus() {
		s.SetProject(p, fs...)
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
	c := &http.Client{Transport: tr}
	do := func(method, url, auth string) (int, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), method, url, nil)
		req.Header.Set("Accept", MediaJSON)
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
	wheel := Corpus()[ProjectUV][0]
	code, body := do(http.MethodGet, "https://"+index+"/simple/"+ProjectUV+"/", "")
	want := "https://" + files + FilePath(wheel)
	if code != http.StatusOK || !strings.Contains(string(body), `"url":"`+want+`"`) {
		t.Fatalf("the page names the wheel at %s: %d %s", want, code, body)
	}
	if code, b := do(http.MethodGet, want, ""); code != http.StatusOK || string(b) != string(wheel.Body) {
		t.Errorf("the wheel: %d, %d bytes", code, len(b))
	}
	if code, _ := do(http.MethodGet, "https://"+files+"/simple/"+ProjectUV+"/", ""); code != http.StatusNotFound {
		t.Errorf("the files host answered a page: %d", code)
	}
	if code, _ := do(http.MethodGet, "https://"+index+"/-/stub/counts", ""); code != http.StatusUnauthorized {
		t.Errorf("the control API without the token: %d", code)
	}
	code, body = do(http.MethodGet, "https://"+index+"/-/stub/counts", "Bearer control")
	var n stubkit.Counts
	if code != http.StatusOK || json.Unmarshal(body, &n) != nil || n.Total() != 3 || n.OnHost(files) != 2 {
		t.Errorf("the counters: %d %s, want the page, the wheel and the files host's page, the control calls not counted", code, body)
	}
	if code, _ := do(http.MethodPost, "https://"+index+"/-/stub/reset", "Bearer control"); code != http.StatusNoContent || s.Counts().Total() != 0 {
		t.Errorf("the reset: %d, %d left", code, s.Counts().Total())
	}

	again := Corpus()[ProjectUV][0]
	first, second := Sdist(ProjectPip, "1", "x"), Sdist(ProjectPip, "1", "x")
	if !bytes.Equal(again.Body, wheel.Body) || !bytes.Equal(first.Body, second.Body) {
		t.Error("the corpus differs between two calls")
	}
	zr, err := zip.NewReader(bytes.NewReader(wheel.Body), int64(len(wheel.Body)))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		entries[f.Name], _ = io.ReadAll(rc)
		_ = rc.Close()
	}
	info := Module(ProjectUV) + "-" + CorpusVersion + ".dist-info/"
	if string(entries[info+"METADATA"]) != string(wheel.CoreMetadata) || !strings.Contains(string(wheel.CoreMetadata), "Name: "+ProjectUV+"\n") {
		t.Errorf("METADATA %q, core metadata %q", entries[info+"METADATA"], wheel.CoreMetadata)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(entries[info+"RECORD"])), "\n") {
		name, rest, _ := strings.Cut(line, ",")
		if name == info+"RECORD" {
			continue
		}
		sum := sha256.Sum256(entries[name])
		if want := "sha256=" + base64.RawURLEncoding.EncodeToString(sum[:]) + "," + strconv.Itoa(len(entries[name])); rest != want {
			t.Errorf("RECORD says %s for %s, want %s", rest, name, want)
		}
	}
	if len(entries) != 4 {
		t.Errorf("the wheel holds %d entries, want __init__.py, METADATA, WHEEL and RECORD", len(entries))
	}
}
