package generic

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_GENERIC_013_TheNameKeepsTheDigestTheUpstreamStated: the question of a name keeps the SHA-256 a 2xx answer states, from
// Repr-Digest before X-Checksum-Sha256, as Repr-Digest on the name's second line, and the stored name reads it back; a coded answer, a
// digest of another algorithm and a value that is no SHA-256 give none, and a stored name with a broken second line is refused. Unit
// tier, under a millisecond, no I/O.
func TestR_GENERIC_013_TheNameKeepsTheDigestTheUpstreamStated(t *testing.T) {
	sum := sha256.Sum256([]byte("tool"))
	b64, hx := base64.StdEncoding.EncodeToString(sum[:]), hex.EncodeToString(sum[:])
	want := "sha-256=:" + b64 + ":"
	other := sha256.Sum256([]byte("other"))
	for _, c := range []struct {
		what   string
		status int
		header http.Header
		want   string
	}{
		{"Repr-Digest", 200, http.Header{"Repr-Digest": {"sha-512=:AAAA:, sha-256=:" + b64 + ":"}}, want},
		{"X-Checksum-Sha256", 200, http.Header{"X-Checksum-Sha256": {hx}}, want},
		{"Repr-Digest first", 200, http.Header{"Repr-Digest": {"sha-256=:" + b64 + ":"}, "X-Checksum-Sha256": {hex.EncodeToString(other[:])}}, want},
		{"a content coding", 200, http.Header{"Repr-Digest": {"sha-256=:" + b64 + ":"}, "Content-Encoding": {"gzip"}}, ""},
		{"another algorithm", 200, http.Header{"Repr-Digest": {"sha-512=:" + b64 + b64 + ":"}}, ""},
		{"no SHA-256", 200, http.Header{"X-Checksum-Sha256": {hx[:40]}}, ""},
		{"no 2xx", http.StatusFound, http.Header{"Repr-Digest": {"sha-256=:" + b64 + ":"}}, ""},
		{"none", 200, http.Header{}, ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			resp := answer(chain(t, http.MethodHead, releases+"download/v1/tool"), "")
			defer func() { _ = resp.Body.Close() }()
			resp.StatusCode = c.status
			for k, v := range c.header {
				resp.Header[k] = v
			}
			if err := (remoteAdapter{}).AcceptResponse(formats.Path{Path: "download/v1/tool"}, resp); err != nil {
				t.Fatalf("AcceptResponse = %v", err)
			}
			doc, _ := io.ReadAll(resp.Body)
			n, err := parseName(doc)
			if err != nil || n.Target != "download/v1/tool" || n.Digest != c.want {
				t.Fatalf("the name %q reads %+v, %v; want the target and the digest %q", doc, n, err, c.want)
			}
		})
	}
	if _, err := parseName([]byte("download/v1/tool\nsha-256=:broken:")); err == nil {
		t.Fatal("a stored name with a broken digest is read")
	}
}

// TestR_GENERIC_013_TheDigestPastARedirectToAnotherOrigin: an answer to the question of a name that the engine followed past the redirect
// to another origin names the last path within the upstream's origin and keeps the digest the other origin states; the redirect itself,
// the answer where that hop was refused, states none (Q-GENERIC-51). Unit tier, under a millisecond, no I/O.
func TestR_GENERIC_013_TheDigestPastARedirectToAnotherOrigin(t *testing.T) {
	sum := sha256.Sum256([]byte("tool"))
	want := "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
	urls := []string{releases + "latest/download/tool", releases + "download/v1/tool", "https://objects.example/blob?sig=1"}
	for _, c := range []struct {
		what   string
		status int
		urls   []string
		want   string
	}{
		{"followed to the other origin's 2xx", http.StatusOK, urls, want},
		{"the redirect, its hop refused", http.StatusFound, urls[:2], ""},
	} {
		t.Run(c.what, func(t *testing.T) {
			resp := answer(chain(t, http.MethodHead, c.urls...), "")
			defer func() { _ = resp.Body.Close() }()
			resp.StatusCode = c.status
			resp.Header.Set("Repr-Digest", want)
			if err := (remoteAdapter{}).AcceptResponse(formats.Path{Path: "latest/download/tool"}, resp); err != nil {
				t.Fatalf("AcceptResponse = %v", err)
			}
			doc, _ := io.ReadAll(resp.Body)
			if n, err := parseName(doc); err != nil || n.Target != "download/v1/tool" || n.Digest != c.want {
				t.Fatalf("the name %q reads %+v, %v; want download/v1/tool and the digest %q", doc, n, err, c.want)
			}
		})
	}
}
