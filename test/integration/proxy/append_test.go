//go:build integration

package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/proxy/proxytest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_027_AnAppendOnlyDocumentIsRefreshedByItsTail: the engine's tail refresh of a document the adapter names append-only, with
// its storage, against an upstream that answers Range as an HTTP server does (http.ServeContent) and announces the document's SHA-256 in
// Repr-Digest. With a period of 0 every read refreshes: the first fills the document whole; an unchanged one is renewed by a 304 to the
// Range request; appended lines are fetched as the tail and stored as the new version, whose ETag the next 304 shows was recorded; a
// digest that differs costs the Range request and a whole GET without validators. The decisions on every other answer are the unit
// tests' (internal/proxy append_test.go). A document of about 3 KB.
func TestR_REPO_027_AnAppendOnlyDocumentIsRefreshedByItsTail(t *testing.T) {
	e := newEnv(t)
	up := e.upstream()
	r := e.newReplica("a", replicaOpts{})

	var mu sync.Mutex
	var doc []byte
	wrong := false
	up.Set("/pkg/versions", proxytest.Route{Handler: func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		body, lie := doc, wrong
		mu.Unlock()
		sum := sha256.Sum256(body)
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sum[:8]))
		if lie {
			sum = sha256.Sum256(append([]byte("x"), body...))
		}
		w.Header().Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
		w.Header().Set("Content-Type", "text/plain")
		http.ServeContent(w, req, "versions", time.Time{}, bytes.NewReader(body))
	}})
	set := func(b []byte, lie bool) { mu.Lock(); doc, wrong = b, lie; mu.Unlock() }
	lines := func(from, n int) []byte {
		var b bytes.Buffer
		for i := from; i < from+n; i++ {
			fmt.Fprintf(&b, "gem-%03d 1.0.%d %08x\n", i, i%7, i*2654435761)
		}
		return b.Bytes()
	}
	everyRead := func(st *repository.RemoteSettings) { st.Cache.MetadataTTLSeconds = 0 }
	rem := e.remote("append-only", up, everyRead)
	a := &proxytest.Adapter{AppendOnly: true}
	read := func() served { return r.metadata(rem, "pkg/versions", withAdapter(a)) }
	last := func() proxytest.Seen { s := up.Seen(); return s[len(s)-1] }

	base := lines(0, 100)
	set(base, false)
	if s := read(); s.status != 200 || !bytes.Equal(s.body, base) || last().Header.Get("Range") != "" {
		t.Fatalf("the first read: %d, %d bytes, Range %q", s.status, len(s.body), last().Header.Get("Range"))
	}

	t.Run("an unchanged document is renewed by a 304 to the Range request", func(t *testing.T) {
		before := up.Total()
		s := read()
		if s.status != 200 || !bytes.Equal(s.body, base) || s.cacheStatus() != "quader; fwd=stale; fwd-status=304" {
			t.Fatalf("%d %q", s.status, s.cacheStatus())
		}
		if up.Total() != before+1 || last().Header.Get("Range") != fmt.Sprintf("bytes=%d-", len(base)-1) || last().IfNoneMatch == "" {
			t.Fatalf("%d requests, Range %q, If-None-Match %q", up.Total()-before, last().Header.Get("Range"), last().IfNoneMatch)
		}
	})

	grown := append(append([]byte(nil), base...), lines(100, 3)...)
	t.Run("appended lines are fetched as the tail and stored as the new version", func(t *testing.T) {
		e := e.at(t)
		set(grown, false)
		before := up.Total()
		s := read()
		if s.status != 200 || !bytes.Equal(s.body, grown) || s.cacheStatus() != "quader; fwd=stale; fwd-status=206; stored" {
			t.Fatalf("%d, %d bytes, %q", s.status, len(s.body), s.cacheStatus())
		}
		if up.Total() != before+1 {
			t.Fatalf("%d requests, want the one Range request", up.Total()-before)
		}
		if got := e.number("SELECT b.size FROM remote_cache_entries c JOIN blobs b ON b.sha256 = c.blob_sha256 WHERE c.path = 'pkg/versions'"); got != int64(len(grown)) {
			t.Fatalf("the stored document has %d bytes, want %d", got, len(grown))
		}
		if s := read(); s.cacheStatus() != "quader; fwd=stale; fwd-status=304" || !bytes.Equal(s.body, grown) {
			t.Fatalf("the ETag of the 206 was not recorded: %q", s.cacheStatus())
		}
	})

	t.Run("a digest that differs costs the Range request and a whole GET without validators", func(t *testing.T) {
		more := append(append([]byte(nil), grown...), lines(103, 2)...)
		set(more, true)
		before := up.Total()
		s := read()
		if s.status != 200 || !bytes.Equal(s.body, more) || s.cacheStatus() != "quader; fwd=stale; fwd-status=200; stored" {
			t.Fatalf("%d, %d bytes, %q", s.status, len(s.body), s.cacheStatus())
		}
		seen := up.Seen()[before:]
		if len(seen) != 2 || seen[0].Header.Get("Range") == "" || seen[1].Header.Get("Range") != "" || seen[1].Conditional {
			t.Fatalf("the requests: %+v", seen)
		}
	})
}
