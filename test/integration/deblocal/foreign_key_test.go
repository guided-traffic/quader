//go:build integration

package deblocal

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestR_DEB_017_ASigningKeyIsNotFoundUnderAnotherRepository: a signing key of a Debian repository is bound to it by its fingerprint and
// the repository (R-DEB-016, R-DEB-017). The administrator, who manages both repositories, retires and reinstates the next key of the
// first through the second: each answer is 404, and the key is still the first's, unchanged. One replica, two keys generated; about 3 s.
func TestR_DEB_017_ASigningKeyIsNotFoundUnderAnotherRepository(t *testing.T) {
	const other = "deb-other"
	e := newEnvOpts(t, envOpts{seed: func(e *env) { e.st.Repository(other, "local", "deb", "{}") }})
	keys := "/api/v1/projects/" + project + "/repositories/" + repo + "/deb/signing-keys"
	foreign := "/api/v1/projects/" + project + "/repositories/" + other + "/deb/signing-keys"
	r := e.st.Do(e.r, "POST", keys, e.tokAdmin, map[string]any{"generate": true})
	if r.Status/100 != 2 {
		t.Fatalf("the next key: %d %s", r.Status, r.Body)
	}
	var key struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(r.Body, &key); err != nil || key.Fingerprint == "" {
		t.Fatalf("%v %s", err, r.Body)
	}
	if a := e.st.Do(e.r, "GET", foreign, e.tokAdmin, nil); a.Status != 200 {
		t.Fatalf("the administrator does not read %s: %d %s", other, a.Status, a.Body)
	}
	before := e.st.Do(e.r, "GET", keys, e.tokAdmin, nil)
	for _, c := range []struct{ method, path string }{
		{"DELETE", foreign + "/" + key.Fingerprint},
		{"POST", foreign + "/" + key.Fingerprint + "/reinstate"},
	} {
		if a := e.st.Do(e.r, c.method, c.path, e.tokAdmin, nil); a.Status != 404 {
			t.Errorf("%s %s: %d %s, want 404", c.method, c.path, a.Status, a.Body)
		}
	}
	after := e.st.Do(e.r, "GET", keys, e.tokAdmin, nil)
	if after.Status != 200 || string(after.Body) != string(before.Body) || !strings.Contains(string(after.Body), key.Fingerprint) {
		t.Fatalf("the keys of %s changed:\n%s\nwant\n%s", repo, after.Body, before.Body)
	}
}
