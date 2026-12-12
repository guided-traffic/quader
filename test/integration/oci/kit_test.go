//go:build integration

package oci

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_OCI_051_KitsChunkedPushIsAnswered replays kit's push of a layer of 100 MiB or more with three chunks of 1 KiB: a POST, then
// PATCH requests with kit's headers (Content-Type application/octet-stream and Content-Range <start>-<end>), each answer's Range read as
// exactly 0-<end>, since kit takes the end from it and sends the next chunk from there. Its registry token expires between the second and
// the third chunk: the third answers 401, and the same chunk with a new token is accepted. The closing PUT stores the blob. One replica;
// the token's expiry is its Quader token's, set two seconds ahead, since a registry token lives at least 60 s by itself.
func TestR_OCI_051_KitsChunkedPushIsAnswered(t *testing.T) {
	var short, long string
	p := newProto(t, protoOptions{replicas: 1, setup: func(p *proto) {
		u := p.st.User("kit")
		p.st.Policy("p-kit", []string{"read", "deploy"}, []string{repoLocal}, u)
		short, long = p.st.Token(u, scope.Default()), p.st.Token(u, scope.Default())
	}})
	data := make([]byte, 3<<10)
	_, _ = rand.Read(data)
	sc := scopeOf(repoLocal, "kit/model", "pull,push")

	h := token.Hash(short)
	set := time.Now()
	p.st.Exec("UPDATE api_token SET expires_at = now() + interval '2 seconds' WHERE secret_sha256 = $1", h[:])
	p.quaderToken["kit"] = short
	old := p.registryToken(0, "kit", sc)
	loc := p.startUpload(0, bearer(old), repoLocal, "kit/model")

	patch := func(tok string, i int) testenv.Answer {
		start, end := i<<10, (i+1)<<10-1
		return p.do(call{method: http.MethodPatch, path: loc, cred: bearer(tok), body: data[start : end+1], hdr: []string{
			"Content-Type", octet, "Content-Range", fmt.Sprintf("%d-%d", start, end),
		}})
	}
	accepted := func(a testenv.Answer, i int) {
		t.Helper()
		want(t, a, http.StatusAccepted, "")
		if got, exp := hdr(a, "Range"), fmt.Sprintf("0-%d", (i+1)<<10-1); got != exp {
			t.Fatalf("chunk %d: Range %q, want %q", i, got, exp)
		}
		loc = strings.TrimPrefix(hdr(a, "Location"), "http://"+testenv.DefaultHost)
	}
	accepted(patch(old, 0), 0)
	accepted(patch(old, 1), 1)

	time.Sleep(time.Until(set.Add(2500 * time.Millisecond))) // the registry token expired with its Quader token
	want(t, patch(old, 2), http.StatusUnauthorized, "UNAUTHORIZED")
	p.quaderToken["kit"] = long
	accepted(patch(p.registryToken(0, "kit", sc), 2), 2)

	sep := "?"
	if strings.Contains(loc, "?") {
		sep = "&"
	}
	fresh := p.registryToken(0, "kit", sc)
	want(t, p.do(call{method: http.MethodPut, path: loc + sep + "digest=" + digestOf(data), cred: bearer(fresh)}), http.StatusCreated, "")
	got := p.do(call{method: http.MethodGet, path: repo(repoLocal, "kit/model") + "/blobs/" + digestOf(data), cred: bearer(fresh)})
	if got.Status != http.StatusOK || !bytes.Equal(got.Body, data) {
		t.Fatalf("the blob: %d, %d bytes", got.Status, len(got.Body))
	}
}
