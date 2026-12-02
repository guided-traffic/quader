//go:build integration

package bastion

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// newNobody creates a service account without any grant and a token for it (through the API): a credential the main
// installation narrows to none on every repository, new to every Bastion.
func (w *world) newNobody(probe string) who {
	w.t.Helper()
	w.seq++
	name := fmt.Sprintf("nobody-%d-%s", w.seq, testenv.RandHex(2))
	w.mustAPI("POST", "/api/v1/service-accounts", 201, map[string]any{"name": name})
	a := w.mustAPI("POST", "/api/v1/service-accounts/"+name+"/technical-tokens", 201, map[string]any{"name": "it", "ttlSeconds": 3600})
	tok, _ := a.JSON(w.t)["token"].(string)
	testenv.WaitFor(w.t, "the token of "+name, 20*time.Second, func() bool {
		return w.api("GET", probe, tok, nil).Status != http.StatusUnauthorized
	})
	return who{name: name, token: tok}
}

// firstReadCostsWhatAMissCosts is the case of R-BAS-022 that TestR_BAS_022_R_BAS_024_NegativeCacheOnlyForFullReaders runs in its
// world: a credential the main installation narrows to none, new to the Bastion r, reads a tarball the Bastion holds and one it does
// not. Each first read costs one request to the main installation (the conditional request for the cached tarball, the forward for
// the other) and no check before it; each answer is the main installation's refusal, and no byte of the cached tarball reaches the
// caller. The check in the background then learns none, and the next read of either path is refused without a request (Q-BAS-544,
// H-1384 closed). Two tarballs of the standard content; 0.13 s in that world, 16 s as a test of its own (the world's set-up), which
// is why it runs in an existing world.
func firstReadCostsWhatAMissCosts(t *testing.T, w *world, r *replica) {
	t.Helper()
	cached, uncached := tarballPath(npmLocal, "@acme/sdk", "1.0.0"), tarballPath(npmLocal, "plain-lib", "1.0.0")
	fill := r.do(t, "GET", cached, callOpts{token: w.full.token, addr: "203.0.113.31"})
	if fill.Status != http.StatusOK || len(fill.Body) == 0 {
		t.Fatalf("the fill of the cached tarball: %d", fill.Status)
	}

	for _, c := range []struct {
		name, path  string
		conditional bool
	}{{"the cached tarball", cached, true}, {"the uncached tarball", uncached, false}} {
		nobody := w.newNobody(c.path)
		caller := callOpts{token: nobody.token, addr: "203.0.113.32"}
		want := w.atBastionHost(c.path, nobody.token)
		if want.Status == http.StatusOK {
			t.Fatalf("%s: the main installation serves a caller without a grant", c.name)
		}
		t.Logf("%s: the main installation refuses the caller without a grant with %d, %d bytes", c.name, want.Status, len(want.Body))

		m := w.front.Mark()
		got := r.do(t, "GET", c.path, caller)
		if got.Status != want.Status || bytes.Contains(got.Body, fill.Body) {
			t.Fatalf("%s: the Bastion answers %d (%d bytes), the main installation %d", c.name, got.Status, len(got.Body), want.Status)
		}
		fw := w.front.Forwards(m, "/api/")
		if len(fw) != 1 || (fw[0].Header.Get("If-None-Match") != "") != c.conditional {
			t.Fatalf("%s: %d forwarded reads, want one (conditional: %v): %+v", c.name, len(fw), c.conditional, fw)
		}
		for _, rc := range w.front.Since(m) {
			if rc.Kind == "check" && rc.At.Before(fw[0].At) {
				t.Fatalf("%s: a check was sent before the read", c.name)
			}
		}
		testenv.WaitFor(t, "the check that learns the shape of "+c.name, 10*time.Second, func() bool { return len(w.front.Kind(m, "check")) == 1 })

		m = w.front.Mark()
		for _, p := range []string{cached, uncached} {
			again := r.do(t, "GET", p, caller)
			if again.Status != want.Status || bytes.Contains(again.Body, fill.Body) {
				t.Fatalf("%s, then %s: %d (%d bytes), want %d", c.name, p, again.Status, len(again.Body), want.Status)
			}
		}
		if n := w.front.Cost(m); n != 0 {
			t.Fatalf("%s: the reads after the check cost the main installation %d requests: %+v", c.name, n, w.front.Since(m))
		}
	}
}
