package pubstub

import (
	"bytes"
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

// TestTheStubServesListingsAndTheArchivesTheyName: a listing names each archive on the archive host with its SHA-256 or without one,
// latest the newest version not retracted, and the advisories' time; it answers its ETag with 304 and keeps the Accept; an unknown
// package is the store's XML 404; a tampered archive differs from its SHA-256. Milliseconds; archives of a few bytes.
func TestTheStubServesListingsAndTheArchivesTheyName(t *testing.T) {
	ss, err := stubkit.NewSelfSigned("pubstub", LoopbackHosts()...)
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	s.SetPackage("hosted", Package{Name: "acme_core", Versions: []Version{
		{Version: "1.0.0", Body: []byte("one")},
		{Version: "1.1.0", Body: []byte("two"), NoSHA: true, Tampered: true},
		{Version: "1.2.0", Body: []byte("three"), Retracted: true},
	}})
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
	// answer is a response with its body read and closed.
	type answer struct {
		status int
		header http.Header
	}
	get := func(url string, hdr ...string) (answer, []byte) {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return answer{resp.StatusCode, resp.Header}, b
	}

	resp, b := get(run.URL("hosted")+"api/packages/acme_core", "Accept", MediaAPI)
	var doc struct {
		Name              string `json:"name"`
		AdvisoriesUpdated string `json:"advisoriesUpdated"`
		Latest            struct {
			Version string `json:"version"`
		} `json:"latest"`
		Versions []struct {
			Version       string `json:"version"`
			ArchiveURL    string `json:"archive_url"`
			ArchiveSHA256 string `json:"archive_sha256"`
			Retracted     bool   `json:"retracted"`
		} `json:"versions"`
	}
	if resp.status != http.StatusOK || resp.header.Get("Content-Type") != MediaAPI || json.Unmarshal(b, &doc) != nil {
		t.Fatalf("the listing: %d %q %s", resp.status, resp.header.Get("Content-Type"), b)
	}
	if doc.Name != "acme_core" || doc.Latest.Version != "1.1.0" || doc.AdvisoriesUpdated != AdvisoriesUpdated || len(doc.Versions) != 3 ||
		!doc.Versions[2].Retracted || doc.Versions[1].ArchiveSHA256 != "" {
		t.Fatalf("the listing reads %+v", doc)
	}
	one := doc.Versions[0]
	if sum := sha256.Sum256([]byte("one")); one.ArchiveSHA256 != hex.EncodeToString(sum[:]) ||
		one.ArchiveURL != "https://"+run.HostPort(ArchiveHost)+ArchivePath("hosted", "acme_core", "1.0.0") {
		t.Errorf("1.0.0 reads %+v", one)
	}
	if again, _ := get(run.URL("hosted")+"api/packages/acme_core", "If-None-Match", resp.header.Get("ETag")); again.status != http.StatusNotModified {
		t.Errorf("the conditional request: %d, want 304", again.status)
	}
	if got := s.Accepts(); len(got) != 2 || got[0] != MediaAPI || got[1] != "" {
		t.Errorf("the kept Accept headers %q", got)
	}
	if r, b := get(run.URL("hosted") + "api/packages/nothing"); r.status != http.StatusNotFound || r.header.Get("Content-Type") != "application/xml" {
		t.Errorf("an unknown package: %d %q %s", r.status, r.header.Get("Content-Type"), b)
	}
	if _, body := get(one.ArchiveURL); !bytes.Equal(body, []byte("one")) {
		t.Errorf("1.0.0's archive is %q", body)
	}
	if _, body := get(doc.Versions[1].ArchiveURL); bytes.Equal(body, []byte("two")) {
		t.Error("the tampered archive is served as it is")
	}
	if c := s.Counts(); c.OfKind(KindListing, http.MethodGet) != 3 || c.OnHost(ArchiveHost) != 2 {
		t.Errorf("the counts %+v", c.Entries)
	}
}

// TestTheE2EStubServesItsPackageOnOneHost: the stub of the e2e set, behind a Service on 443 and with one host for its listings and archives
// as pub.dev has, names its package's archive on that host without a port and with its SHA-256, and serves the archive there. Milliseconds;
// an archive under a kilobyte.
func TestTheE2EStubServesItsPackageOnOneHost(t *testing.T) {
	const host = "pubstub.ns.svc"
	ss, err := stubkit.NewSelfSigned("pubstub", host)
	if err != nil {
		t.Fatal(err)
	}
	run, err := NewE2E(Config{RepoHost: host, ArchiveHost: host, Port: "443"}).Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	get := func(url string) []byte {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		resp, err := (&http.Client{Transport: tr}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %v, %d %s", url, err, resp.StatusCode, b)
		}
		return b
	}
	var doc struct {
		Versions []struct {
			Version       string `json:"version"`
			ArchiveURL    string `json:"archive_url"`
			ArchiveSHA256 string `json:"archive_sha256"`
		} `json:"versions"`
	}
	if b := get("https://" + host + "/" + E2ERegistry + "/api/packages/" + E2EPackage); json.Unmarshal(b, &doc) != nil || len(doc.Versions) != 1 {
		t.Fatalf("the listing reads %s", b)
	}
	sum := sha256.Sum256(E2EBody())
	v := doc.Versions[0]
	if v.Version != E2EVersion || v.ArchiveSHA256 != hex.EncodeToString(sum[:]) || v.ArchiveURL != "https://"+host+ArchivePath(E2ERegistry, E2EPackage, E2EVersion) {
		t.Errorf("the listing names %+v, want %s on %s without a port with the archive's SHA-256", v, E2EVersion, host)
	}
	if !bytes.Equal(get(v.ArchiveURL), E2EBody()) {
		t.Errorf("the archive on %s is not E2EBody", host)
	}
}
