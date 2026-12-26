//go:build integration

package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy/proxytest"
)

// fillDecider is a [hostDecider] under which a fill is committed; its audit is the mirror host's tests' (mirror_host_test.go).
type fillDecider struct{ *hostDecider }

func (fillDecider) RecordAllowed(context.Context, meta.Tx, authz.Subject, authz.Coordinate, authz.Decision) error {
	return nil
}

// TestR_REPO_026_AFileIsReadThroughTheHostWhileItArrives: over HTTP, the format host, the real store and an upstream that holds the
// second half of 300 KiB, a request for a part leads the fetch and is answered, a request for the whole file joins and has its first
// bytes, both while the upstream still sends; the second ends with the file once it is stored. What each reader gets when, and what
// becomes of it when the file is refused, is the unit tests' (internal/proxy/arriving_test.go).
func TestR_REPO_026_AFileIsReadThroughTheHostWhileItArrives(t *testing.T) {
	const size, half = 300 << 10, 150 << 10
	e := newEnv(t)
	up := e.upstream()
	body, rest := proxytest.Body("arriving", size), make(chan struct{})
	up.Set("/pkg/big/-/big-1.tgz", proxytest.Route{Handler: func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(size))
		_, _ = w.Write(body[:half])
		w.(http.Flusher).Flush()
		select {
		case <-rest:
			_, _ = w.Write(body[half:])
		case <-r.Context().Done():
		}
	}})
	rem := e.remote("arriving", up)
	r := e.newReplica("a", replicaOpts{})
	pk, err := packages.NewStore(r.db)
	if err != nil {
		t.Fatal(err)
	}
	dec := fillDecider{&hostDecider{}}
	dec.allow.Store(true)
	host, err := formathost.New(formathost.Options{
		Runner: r.db, Decider: dec, Items: r.items, Packages: pk, Engine: r.engine,
		Deps: formathost.Deps{Formats: func(id string) (formats.Format, bool) { return hostFormat{}, id == "proxytest" }},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rq := &formats.Request{
			Request: req, Repo: &rem.Repo, Route: &formats.Route{Name: "proxytest.file", Kind: formats.Download},
			Subject: authz.Subject{Name: "alice", Endpoint: "customers", CacheFill: true},
		}
		if err := host.Remote().Artifact(req.Context(), rq, formats.Path{Path: "pkg/big/-/big-1.tgz"}, formats.Digests{}, w); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	}))
	t.Cleanup(srv.Close)
	client := &http.Client{Timeout: 20 * time.Second}
	get := func(hdr ...string) *http.Response {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}
	read := func(what string, resp *http.Response, status, from, to int) {
		t.Helper()
		got := make([]byte, to-from)
		if _, err := io.ReadFull(resp.Body, got); err != nil || resp.StatusCode != status || !bytes.Equal(got, body[from:to]) {
			t.Fatalf("%s: %d, %v; want %d and the bytes %d to %d", what, resp.StatusCode, err, status, from, to)
		}
	}

	part := get("Range", "bytes=1000-1999") //nolint:bodyclose // the cleanup of get closes it
	read("the part", part, http.StatusPartialContent, 1000, 2000)
	if got := part.Header.Get("Content-Range"); got != "bytes 1000-1999/"+strconv.Itoa(size) || part.Header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("the part's headers: %v", part.Header)
	}
	whole := get() //nolint:bodyclose // the cleanup of get closes it
	read("the whole file's first bytes", whole, http.StatusOK, 0, half)
	if n := e.number("SELECT count(*) FROM items WHERE path = 'pkg/big/-/big-1.tgz'"); n != 0 {
		t.Fatalf("%d items are stored while the upstream still sends", n)
	}
	close(rest)
	read("the rest of the whole file", whole, http.StatusOK, half, size)
	if n := e.number("SELECT count(*) FROM items WHERE path = 'pkg/big/-/big-1.tgz'"); n != 1 {
		t.Fatalf("%d items are stored once a reader has the whole file, want 1", n)
	}
	if n := up.Count(http.MethodGet, "/pkg/big/-/big-1.tgz"); n != 1 {
		t.Fatalf("the upstream was asked %d times, want once", n)
	}
}
