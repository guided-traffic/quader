//go:build integration

package genericremote

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"testing"
)

// statedDigest: a HEAD of a file the remote does not store answers the SHA-256 the upstream states in Repr-Digest or X-Checksum-Sha256,
// as Repr-Digest, without fetching the file, a second HEAD from the stored name; a file whose upstream states none answers none; a file
// the upstream redirects to another host answers the digest that host states (Q-GENERIC-51). A stated digest is not trusted: a file
// whose upstream states the digest of other bytes is fetched by a GET and then answers Quader's own (R-GENERIC-013, Q-GENERIC-50).
// Integration, area genericremote: five files of 4 bytes on a remote that starts no download on a HEAD.
func (e *tenv) statedDigest(t *testing.T) {
	body := []byte("tool")
	sum, lie := sha256.Sum256(body), sha256.Sum256([]byte("other"))
	repr := func(s [32]byte) string { return "sha-256=:" + base64.StdEncoding.EncodeToString(s[:]) + ":" }
	file := func(p string, h http.Header) {
		e.stub.set(filesHost, "/releases/"+p, answer{status: http.StatusOK, ctype: "application/octet-stream", body: body, header: h})
	}
	file("d/repr.bin", http.Header{"Repr-Digest": {repr(sum)}})
	file("d/hex.bin", http.Header{"X-Checksum-Sha256": {hex.EncodeToString(sum[:])}})
	file("d/none.bin", nil)
	file("d/lie.bin", http.Header{"Repr-Digest": {repr(lie)}})
	e.stub.set(filesHost, "/releases/d/far.bin", answer{status: http.StatusFound, location: e.stub.url(assetsHost, "/assets/far")})
	e.stub.set(assetsHost, "/assets/far", answer{
		status: http.StatusOK, ctype: "application/octet-stream", body: body, header: http.Header{"Repr-Digest": {repr(sum)}},
	})
	head := func(p, want string) {
		t.Helper()
		if a := e.do(http.MethodHead, "gd", p, nil); a.Status != http.StatusOK || a.Header.Get("Repr-Digest") != want {
			t.Fatalf("HEAD %s: %d with Repr-Digest %q, want 200 with %q", p, a.Status, a.Header.Get("Repr-Digest"), want)
		}
	}
	for p, want := range map[string]string{"d/repr.bin": repr(sum), "d/hex.bin": repr(sum), "d/none.bin": "", "d/lie.bin": repr(lie), "d/far.bin": repr(sum)} {
		head(p, want)
		if n, stored := e.stub.requests(http.MethodGet, p), e.stored("gd", p); n != 0 || stored != 0 {
			t.Fatalf("HEAD %s fetched the file %d times and stored %d copies, want none", p, n, stored)
		}
	}
	if n := e.stub.counts.Snapshot().Requests(http.MethodGet, "/assets/far"); n != 0 {
		t.Fatalf("HEAD d/far.bin fetched the file from the other host %d times, want none", n)
	}
	head("d/repr.bin", repr(sum)) // again, from the stored name
	if n := e.stub.requests(http.MethodGet, "d/repr.bin"); n != 0 {
		t.Fatalf("the second HEAD fetched the file %d times", n)
	}
	served(t, "GET d/lie.bin", e.get("gd", "d/lie.bin"), body)
	head("d/lie.bin", repr(sum))
}
