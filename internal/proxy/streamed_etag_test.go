package proxy

import (
	"crypto/sha1" //nolint:gosec // G505: the test announces a SHA-1 alone, which is what one of its cases is about
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_041_TheStreamedFirstAnswerCarriesTheContentAddressItsVerificationBinds (Q-BAS-588): the answer the leader's own client gets
// while an artifact is fetched carries the strong ETag of a stored answer, "<sha256 hex>", when the upstream announced the SHA-256 and
// the remote's policy binds it, since only a body of that digest reaches its last byte; a Bastion keeps such a first answer. A SHA-1 alone,
// no announced digest and a policy that compares nothing leave it without one. Unit; four fills of 80 KiB from a local upstream, about
// 0.1 s.
func TestR_REPO_041_TheStreamedFirstAnswerCarriesTheContentAddressItsVerificationBinds(t *testing.T) {
	const size = 80 << 10 // past the withheld tail, so the body streams
	body := bodyOf(size)
	sum256, sum1 := sha256.Sum256(body), sha1.Sum(body) //nolint:gosec // G401: see the import
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(size))
		_, _ = rw.Write(body)
	})
	for i, c := range []struct {
		name     string
		expected Digests
		policy   string
		want     string
	}{
		{"a SHA-256 that verify-if-available binds", Digests{SHA256: sum256[:]}, repository.ChecksumVerifyIfAvailable, `"` + hex.EncodeToString(sum256[:]) + `"`},
		{"a SHA-256 that ignore does not compare", Digests{SHA256: sum256[:]}, repository.ChecksumIgnore, ""},
		{"a SHA-1 alone", Digests{SHA1: sum1[:]}, repository.ChecksumVerifyIfAvailable, ""},
		{"no announced digest", Digests{}, repository.ChecksumVerifyIfAvailable, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			rq := w.artifact("etag/" + strconv.Itoa(i))
			rq.Expected = c.expected
			rq.Remote.Settings.Integrity.ChecksumPolicy = c.policy
			cw, results := w.client(rq)
			if res := within(t, "the flight's end", 2*time.Second, results); !res.stored {
				t.Fatalf("the flight: %+v", res)
			}
			if n, _ := cw.got(); n != size {
				t.Fatalf("the client has %d bytes, want the whole body streamed (%d)", n, size)
			}
			if got := cw.header.Get("ETag"); got != c.want {
				t.Fatalf("the streamed answer's ETag is %q, want %q", got, c.want)
			}
		})
	}
}
