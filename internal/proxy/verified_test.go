package proxy

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_041_TheCommitOfAFillLearnsTheDigestsItWasHeldTo: the commit of a fill carries the digests the engine compared its body with
// (items.CommitSpec.Verified, which the format's hook reads as CommitEvent.Verified, formats/rubygems.md Q-GEMS-55): the announced ones
// where they bind, by the format's ChecksumAlwaysVerified or the policy verify-if-available, and none where the policy ignores them or
// nothing was announced. The engine of the large-file tests; bodies of 16 bytes; well under a second.
func TestR_REPO_041_TheCommitOfAFillLearnsTheDigestsItWasHeldTo(t *testing.T) {
	body := []byte("a gem of 16 byte")
	sum := sha256.Sum256(body)
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = rw.Write(body)
	})
	specs := make(chan items.CommitSpec, 1)
	w.items.onCommit = func(spec items.CommitSpec) { specs <- spec }
	for i, c := range []struct {
		name     string
		always   bool
		policy   string
		expected Digests
		held     bool
	}{
		{"the format always verifies", true, repository.ChecksumIgnore, Digests{SHA256: sum[:]}, true},
		{"the policy verifies", false, repository.ChecksumVerifyIfAvailable, Digests{SHA256: sum[:]}, true},
		{"the policy ignores what was announced", false, repository.ChecksumIgnore, Digests{SHA256: sum[:]}, false},
		{"nothing was announced", true, repository.ChecksumVerifyIfAvailable, Digests{}, false},
	} {
		t.Run("R-REPO-041 "+c.name, func(t *testing.T) {
			rq := w.artifact("gems/" + strconv.Itoa(i) + ".gem")
			rq.Expected, rq.AlwaysVerify = c.expected, c.always
			rq.Remote.Settings.Integrity.ChecksumPolicy = c.policy
			_, results := w.client(rq)
			if res := within(t, "the flight's end", 2*time.Second, results); !res.stored {
				t.Fatalf("the flight: %+v", res)
			}
			got := within(t, "the commit", time.Second, specs).Verified
			if held := bytes.Equal(got.SHA256, sum[:]); held != c.held || (!c.held && (got.SHA256 != nil || got.SHA512 != nil || got.SHA1 != nil)) {
				t.Errorf("Verified %+v, want the announced SHA-256 %t", got, c.held)
			}
		})
	}
}
