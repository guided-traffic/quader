package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// appendUpstream is a stub upstream of one append-only document of a few KB: it answers Range, If-None-Match and 416 as an HTTP server
// does (http.ServeContent), with the document's SHA-256 in Repr-Digest as rubygems.org sends it, a wrong one, none, or the whole
// document with Range ignored.
type appendUpstream struct {
	mu     sync.Mutex
	doc    []byte
	digest string // "right", "wrong", "none"
	whole  bool   // Range is ignored: every answer is a 200 of the whole document
	sent   int64  // the body bytes of the last answer
}

func (u *appendUpstream) set(doc []byte, digest string, whole bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.doc, u.digest, u.whole = doc, digest, whole
}

func (u *appendUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	doc, digest, whole := u.doc, u.digest, u.whole
	u.mu.Unlock()
	sum := sha256.Sum256(doc)
	switch digest {
	case "right":
		w.Header().Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	case "wrong":
		other := sha256.Sum256(append([]byte("x"), doc...))
		w.Header().Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(other[:])+":")
	}
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sum[:8]))
	w.Header().Set("Content-Type", "text/plain")
	cw := &countingWriter{ResponseWriter: w}
	if whole {
		_, _ = cw.Write(doc)
	} else {
		http.ServeContent(cw, r, "versions", time.Time{}, bytes.NewReader(doc))
	}
	u.mu.Lock()
	u.sent = cw.n
	u.mu.Unlock()
}

type countingWriter struct {
	http.ResponseWriter
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	return n, err
}

// versionsOf is a compact index `versions` of n lines, about 30 bytes each.
func versionsOf(from, n int) []byte {
	var b bytes.Buffer
	if from == 0 {
		b.WriteString("created_at: 2026-12-01T00:00:04Z\n---\n")
	}
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&b, "gem-%03d 1.0.%d %08x\n", i, i%7, i*2654435761)
	}
	return b.Bytes()
}

// refreshByTail is the engine's tail refresh of a stored copy against the stub, its steps the functions appendTail runs: the request
// (tailRange, the stored ETag, the identity encoding), the decision on the answer (tailDecision), the stored bytes with the tail
// appended (appendTo) and the SHA-256 the answer announced. It returns what the engine does and the document it would store.
func refreshByTail(t *testing.T, srv *httptest.Server, stored []byte, etag string) (outcome string, doc []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/versions", nil)
	if err != nil {
		t.Fatal(err)
	}
	size := int64(len(stored))
	req.Header.Set("Range", tailRange(size))
	req.Header.Set("Accept-Encoding", "identity")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	step, want, why := tailDecision(resp.StatusCode, resp.Header, size)
	switch step {
	case tailRead:
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("read %d", resp.StatusCode), body
	case tailWhole:
		return "whole: " + why, nil
	}
	h := sha256.New()
	var out bytes.Buffer
	_, err = io.Copy(io.MultiWriter(&out, h), appendTo(bytes.NewReader(stored), size, resp.Body))
	switch {
	case errors.Is(err, errOverlap):
		return "whole: overlap", nil
	case err != nil:
		t.Fatal(err)
	case !bytes.Equal(h.Sum(nil), want):
		return "whole: mismatch", nil
	}
	return "appended", out.Bytes()
}

// R-GEMS-016, R-REPO-027: a stored append-only document is refreshed by its tail against an upstream that answers Range as rubygems.org's
// index does. An unchanged document is renewed by a 304; appended lines cost the tail and the overlapping byte, and the result is the
// upstream's document; a 200 (Range ignored) is the whole document; a 416, a digest that differs, no digest and a tail that does not
// start with the stored last byte (the upstream rewrote its file) fetch it whole.
func TestR_GEMS_016_AnAppendOnlyDocumentIsRefreshedByItsTail(t *testing.T) {
	up := &appendUpstream{}
	srv := httptest.NewServer(up)
	defer srv.Close()
	base := versionsOf(0, 100) // about 3 KB
	grown := append(append([]byte(nil), base...), versionsOf(100, 3)...)
	etagOf := func(doc []byte) string { s := sha256.Sum256(doc); return fmt.Sprintf(`"%x"`, s[:8]) }

	t.Run("an unchanged document is renewed by a 304", func(t *testing.T) {
		up.set(base, "right", false)
		if got, _ := refreshByTail(t, srv, base, etagOf(base)); got != "read 304" {
			t.Fatal(got)
		}
	})

	t.Run("appended lines cost the tail, and the result is the upstream's document", func(t *testing.T) {
		up.set(grown, "right", false)
		got, doc := refreshByTail(t, srv, base, etagOf(base))
		if got != "appended" || !bytes.Equal(doc, grown) {
			t.Fatalf("%s, %d bytes", got, len(doc))
		}
		if want := int64(len(grown)-len(base)) + 1; up.sent != want {
			t.Fatalf("the upstream sent %d bytes, want the %d of the tail and the overlapping byte", up.sent, want)
		}
	})

	t.Run("a stored copy cut inside a line is completed byte for byte", func(t *testing.T) {
		up.set(grown, "right", false)
		cut := grown[:len(base)+7]
		if got, doc := refreshByTail(t, srv, cut, ""); got != "appended" || !bytes.Equal(doc, grown) {
			t.Fatalf("%s, %d bytes", got, len(doc))
		}
	})

	t.Run("a digest that differs fetches the document whole", func(t *testing.T) {
		up.set(grown, "wrong", false)
		if got, _ := refreshByTail(t, srv, base, etagOf(base)); got != "whole: mismatch" {
			t.Fatal(got)
		}
	})

	t.Run("an answer without a digest fetches the document whole", func(t *testing.T) {
		up.set(grown, "none", false)
		if got, _ := refreshByTail(t, srv, base, etagOf(base)); !strings.HasPrefix(got, "whole: ") || !strings.Contains(got, "SHA-256") {
			t.Fatal(got)
		}
	})

	t.Run("a 200 that ignores Range is the whole document", func(t *testing.T) {
		up.set(grown, "right", true)
		if got, doc := refreshByTail(t, srv, base, etagOf(base)); got != "read 200" || !bytes.Equal(doc, grown) {
			t.Fatalf("%s, %d bytes", got, len(doc))
		}
	})

	t.Run("a 416 of a document rewritten shorter fetches it whole", func(t *testing.T) {
		up.set(versionsOf(0, 50), "right", false)
		if got, _ := refreshByTail(t, srv, base, etagOf(base)); got != "whole: the upstream's document is shorter than the stored one" {
			t.Fatal(got)
		}
	})

	t.Run("a document rewritten as long or longer does not start with the stored last byte and is fetched whole", func(t *testing.T) {
		rewritten := bytes.ReplaceAll(grown, []byte("\n"), []byte("\r"))
		up.set(rewritten, "right", false)
		if got, _ := refreshByTail(t, srv, base, etagOf(base)); got != "whole: overlap" {
			t.Fatal(got)
		}
	})
}

// R-GEMS-016: the answer's headers decide the step: a 206 of another range than the tail, or of none, is fetched whole; the digest is the
// sha-256 member of Repr-Digest (as a byte sequence or a string, as a RubyGems client reads it) or else of Digest; a stored read that
// fails is no overlap.
func TestR_GEMS_016_TheAnswerOfATailRefreshIsReadAsAClientReadsIt(t *testing.T) {
	sum := sha256.Sum256([]byte("versions"))
	b64 := base64.StdEncoding.EncodeToString(sum[:])
	for name, tc := range map[string]struct {
		header map[string]string
		ok     bool
	}{
		"Repr-Digest byte sequence":      {map[string]string{"Repr-Digest": "sha-512=:AAAA:, sha-256=:" + b64 + ":"}, true},
		"Repr-Digest string":             {map[string]string{"Repr-Digest": `sha-256="` + b64 + `"`}, true},
		"Digest of RFC 3230":             {map[string]string{"Digest": "SHA-256=" + b64}, true},
		"Digest without padding":         {map[string]string{"Digest": "sha-256=" + strings.TrimRight(b64, "=")}, true},
		"Repr-Digest without sha-256":    {map[string]string{"Repr-Digest": "sha-512=:AAAA:", "Digest": "sha-256=" + b64}, true},
		"an unclosed byte sequence":      {map[string]string{"Repr-Digest": "sha-256=:" + b64}, false},
		"a digest of another length":     {map[string]string{"Repr-Digest": "sha-256=:AAAA:"}, false},
		"only an algorithm not accepted": {map[string]string{"Digest": "md5=" + b64}, false},
	} {
		t.Run(name, func(t *testing.T) {
			h := http.Header{}
			for k, v := range tc.header {
				h.Set(k, v)
			}
			got, ok := announcedSHA256(h)
			if ok != tc.ok || (ok && !bytes.Equal(got, sum[:])) {
				t.Fatalf("%x %v", got, ok)
			}
		})
	}

	digest := http.Header{"Repr-Digest": {"sha-256=:" + b64 + ":"}}
	for name, tc := range map[string]struct {
		status int
		cr     string
		step   tailStep
	}{
		"the tail":                  {206, "bytes 99-140/141", tailAppend},
		"the tail, length unknown":  {206, "bytes 99-140/*", tailAppend},
		"another first byte":        {206, "bytes 0-140/141", tailWhole},
		"short of the document end": {206, "bytes 99-120/141", tailWhole},
		"no Content-Range":          {206, "", tailWhole},
		"a 416":                     {416, "bytes */50", tailWhole},
		"a 304":                     {304, "", tailRead},
		"a 404":                     {404, "", tailRead},
		"a 503":                     {503, "", tailRead},
	} {
		t.Run(name, func(t *testing.T) {
			h := digest.Clone()
			if tc.cr != "" {
				h.Set("Content-Range", tc.cr)
			}
			if step, _, _ := tailDecision(tc.status, h, 100); step != tc.step {
				t.Fatalf("step %d, want %d", step, tc.step)
			}
		})
	}

	t.Run("a stored document shorter than its entry says is a stored read error, not an overlap", func(t *testing.T) {
		_, err := io.ReadAll(appendTo(strings.NewReader("abc"), 10, strings.NewReader("x-tail")))
		var sre *storedReadError
		if !errors.As(err, &sre) || errors.Is(err, errOverlap) {
			t.Fatal(err)
		}
	})
	t.Run("a tail without its overlapping byte is an overlap", func(t *testing.T) {
		if _, err := io.ReadAll(appendTo(strings.NewReader("abc"), 3, strings.NewReader(""))); !errors.Is(err, errOverlap) {
			t.Fatal(err)
		}
	})
}
