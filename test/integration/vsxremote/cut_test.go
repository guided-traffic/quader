//go:build integration

package vsxremote

import (
	"crypto/sha256"
	"encoding/hex"
	"math/rand/v2"
	"net/http"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// withheldTail is the part of a streamed fill the client that leads it does not get before the checks end (R-REPO-041).
const withheldTail = 64 << 10

// TestR_REPO_041_AStreamedFillACheckRefusesReachesItsClientCut: a .vsix streams to the client that leads its fetch while it arrives
// (formats/vsx.md R-VSX-014), so a check that refuses it after its first byte cuts the answer: the client has the status line, the
// announced length and at most all but the last 64 KiB, never the whole file. Two checks, one case each: the fill's own check of the
// .vsix's identity (InspectFill, upstream_package_mismatch), after which nothing is stored; and the malware gate of a digest already known
// infected (R-MAL-013, Q-REPO-726), after which the stored .vsix is refused 403 malware_found to the next request. The gate is not
// strict and nothing scans; the verdict is the row the job would write, and the replica runs no job: the job's sweep removes the verdict
// of bytes no repository holds (R-MAL-004), which these are until the fill. Each .vsix about 96 KiB of incompressible bytes, the least
// that streams past the withheld tail.
func TestR_REPO_041_AStreamedFillACheckRefusesReachesItsClientCut(t *testing.T) {
	spec := func(name string) vsxtest.Spec { return vsxtest.Spec{Namespace: "acme", Name: name, Version: "1.0.0"} }
	mismatched, infected := spec("mismatched"), spec("infected")
	large := func(s vsxtest.Spec, seed uint64) []byte {
		r := rand.New(rand.NewPCG(seed, seed)) //nolint:gosec // G404: filler bytes of a test file
		script := make([]byte, 96<<10)
		for i := range script {
			script[i] = byte(r.Uint32())
		}
		return vsxtest.VSIXWith(s, script)
	}
	other, bad := large(spec("another"), 1), large(infected, 2)
	sum := sha256.Sum256(bad)
	e := newEnvWith(t, options{
		stackEnv: []string{"QUADER_MALWARE_ENABLED=true"},
		role:     "web",
		seed: func(e *env) {
			e.stub.Add("hub",
				vsxstub.Version{Spec: mismatched, Key: &e.key, Published: published, Serve: other},
				vsxstub.Version{Spec: infected, Key: &e.key, Published: published, Serve: bad},
			)
			e.st.Exec(`INSERT INTO malware_scan (sha256, state, signature, db_version, db_built_at, holder_repo_id, size, due, scanned_at,
				first_found_at) VALUES (decode($1, 'hex'), 'infected', 'Eicar-Test-Signature', 'main-62.daily-27841.bytecode-339',
				now() - interval '1 day', 0, $2, false, now(), now())`, hex.EncodeToString(sum[:]), len(bad))
		},
	})

	cut := func(t *testing.T, s vsxtest.Spec, size int) {
		t.Helper()
		a := e.at(t).get(remote, s.VSIXPath(), e.alice)
		if a.Status != http.StatusOK || a.Header.Get("Content-Length") != strconv.Itoa(size) {
			t.Fatalf("the first answer: %d with Content-Length %q, want 200 with the upstream's length %d", a.Status, a.Header.Get("Content-Length"), size)
		}
		n := len(a.Body)
		if n > size-withheldTail {
			t.Fatalf("the client has %d of %d bytes, want at most all but the withheld tail (%d)", n, size, size-withheldTail)
		}
		t.Logf("the client has %d of %d bytes", n, size)
	}
	t.Run("the fill's own check", func(t *testing.T) {
		cut(t, mismatched, len(other))
		e := e.at(t)
		if n := e.items(remote, mismatched.VSIXPath()); n != 0 {
			t.Errorf("the refused .vsix is stored %d times", n)
		}
	})
	t.Run("the malware gate of a known digest", func(t *testing.T) {
		cut(t, infected, len(bad))
		e := e.at(t)
		if n := e.items(remote, infected.VSIXPath()); n != 1 {
			t.Fatalf("the .vsix is stored %d times, want once", n)
		}
		e.refused(e.get(remote, infected.VSIXPath(), e.alice), "the next request", http.StatusForbidden, errs.CodeMalwareFound)
	})
}
