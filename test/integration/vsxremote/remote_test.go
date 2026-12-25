//go:build integration

package vsxremote

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// Integration, area vsxremote: one installation, a remote over the stub, extensions of one script. The stub's counts show what the
// remote asked, the rows what it stored. The checks that refuse a fill are fill_test.go's; the catalogue, the mirror and the connection
// test run in this installation too (catalogue_test.go).
func TestR_VSX_012_To_R_VSX_016_ARemoteReadsAnOpenVSXRegistry(t *testing.T) {
	e := newEnvWith(t, options{seed: catalogueRepos})
	signed := vsxtest.Spec{Namespace: "Acme", Name: "Core", Version: "1.2.0"}
	platform := vsxtest.Spec{Namespace: "Acme", Name: "Core", Version: "1.2.0", Platform: "linux-x64"}
	older := vsxtest.Spec{Namespace: "Acme", Name: "Core", Version: "1.1.0"}
	unsigned := vsxtest.Spec{Namespace: "acme", Name: "plain", Version: "0.1.0"}
	e.stub.Add("hub",
		vsxstub.Version{Spec: older, Key: &e.key, Published: published},
		vsxstub.Version{Spec: platform, Key: &e.key, Published: published},
		vsxstub.Version{Spec: signed, Key: &e.key, Published: published},
		vsxstub.Version{Spec: unsigned, Published: published},
	)
	e.stub.Redirect("hub", true)
	stored := strings.ToLower(signed.VSIXPath())

	t.Run("a .vsix is fetched once through the redirect, after its page, its .sha256, its .sigzip and its key", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get(remote, signed.VSIXPath(), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(signed)) {
				t.Fatalf("the .vsix: %d %.200s", a.Status, a.Body)
			}
		}
		for p, want := range map[string]int{
			"api/v2/-/query":                          1,
			signed.VSIXPath():                         2, // the registry's 302 and the content host's answer
			signed.Dir() + signed.FileName(".sha256"): 2,
			signed.Dir() + signed.FileName(".sigzip"): 2,
			e.key.Path():                              1,
		} {
			if n := e.asked(p); n != want {
				t.Errorf("%s was asked %d times, want %d", p, n, want)
			}
		}
		if n := e.items(remote, stored); n != 1 {
			t.Errorf("the .vsix is stored %d times at %s, want once in the folded layout", n, stored)
		}
		if got := e.st.Text(`SELECT signature || ' ' || key_id || ' ' || platform FROM vsx_files WHERE repo_id = $1`, e.repoID(remote)); got != "verified "+e.key.ID+" universal" {
			t.Errorf("the file's row %q", got)
		}
		if n := e.st.Number(`SELECT count(*) FROM vsx_versions WHERE repo_id = $1 AND folded = 'acme.core' AND page <> ''`, e.repoID(remote)); n != 3 {
			t.Errorf("the page wrote %d versions and platforms, want 3", n)
		}
		e.st.CopiedOut(e.r, e.admin, "vsx", remote, "acme.core", signed.Version)
	})

	t.Run("the store checks the fill's signature with the key the remote stored: valid, untrusted, by Open VSX's key ID", func(t *testing.T) {
		e := e.at(t)
		sum := sha256.Sum256(vsxtest.VSIX(signed))
		verdict := func() string {
			return e.st.Text(`SELECT coalesce(string_agg(o.scheme || ' ' || s.state || ' ' || coalesce(t.state, '-') || ' ' || array_to_string(s.key_ids, ','), ';'), '')
				FROM signatures s JOIN signature_objects o ON o.sha256 = s.object_sha256
				LEFT JOIN signature_trust t ON t.signature_id = s.id AND t.project_id IS NULL WHERE s.subject_sha256 = $1`, sum[:])
		}
		testenv.WaitFor(t, "the signature's verdict", 30*time.Second, func() bool { return strings.Contains(verdict(), "untrusted") })
		if got := verdict(); !strings.HasPrefix(got, "openvsx-ed25519 valid untrusted ") || !strings.Contains(got, e.key.ID) {
			t.Errorf("the .vsix's signature %q, want valid by the stored key %s and untrusted (formats/vsx.md Q-VSX-66)", got, e.key.ID)
		}
	})

	t.Run("another spelling of the ID and the files beside the .vsix are served from what the remote stored", func(t *testing.T) {
		e := e.at(t)
		lower := strings.ToLower(signed.VSIXPath())
		if a := e.get(remote, lower, e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(signed)) {
			t.Errorf("the .vsix in lower case: %d", a.Status)
		}
		sha := e.get(remote, signed.Dir()+signed.FileName(".sha256"), e.alice)
		sig := e.get(remote, signed.Dir()+signed.FileName(".sigzip"), e.alice)
		key := e.get(remote, e.key.Path(), e.alice)
		if sha.Status != http.StatusOK || !bytes.Equal(sha.Body, vsxtest.SHA256(vsxtest.VSIX(signed))) || sig.Status != http.StatusOK ||
			key.Status != http.StatusOK || !bytes.Equal(key.Body, e.key.PEM()) {
			t.Errorf("the .sha256 %d, the .sigzip %d, the key %d", sha.Status, sig.Status, key.Status)
		}
		if n := e.asked(signed.VSIXPath()) + e.asked(e.key.Path()); n != 3 {
			t.Errorf("the upstream was asked again: %d requests for the .vsix and the key, want 3", n)
		}
	})

	t.Run("a file of a target platform and an unsigned extension", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(remote, platform.VSIXPath(), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(platform)) {
			t.Errorf("the linux-x64 .vsix: %d %.200s", a.Status, a.Body)
		}
		if a := e.get(remote, unsigned.VSIXPath(), e.alice); a.Status != http.StatusOK {
			t.Errorf("the unsigned .vsix: %d %.200s", a.Status, a.Body)
		}
		if n := e.asked(unsigned.Dir() + unsigned.FileName(".sigzip")); n != 0 {
			t.Errorf("the .sigzip of a version its page lists unsigned was asked %d times", n)
		}
		const want = "acme.core 1.2.0 linux-x64 verified,acme.core 1.2.0 universal verified,acme.plain 0.1.0 universal not_signed"
		if got := e.st.Text(`SELECT string_agg(folded || ' ' || version || ' ' || platform || ' ' || signature, ',' ORDER BY folded, version, platform)
		                       FROM vsx_files WHERE repo_id = $1`, e.repoID(remote)); got != want {
			t.Errorf("the files' rows %q, want %q", got, want)
		}
	})

	t.Run("an extension the upstream does not hold is remembered", func(t *testing.T) {
		e := e.at(t)
		none := vsxtest.Spec{Namespace: "acme", Name: "none", Version: "1.0.0"}
		for range 2 {
			e.refused(e.get(remote, none.VSIXPath(), e.alice), "an extension the upstream lacks", http.StatusNotFound, "not_found")
		}
		if n := e.stub.Counts().Sum(func(x stubkit.Entry) bool {
			return strings.HasPrefix(x.Path, "/hub/api/acme/none") || strings.Contains(x.Query, "extensionName=none")
		}); n != 1 {
			t.Errorf("the upstream was asked %d times for an extension it lacks, want once within the negative period", n)
		}
	})

	t.Run("a version the upstream dropped stays served and held", func(t *testing.T) {
		e := e.at(t)
		e.stub.Drop("hub", signed)
		e.expire(remote)
		if a := e.get(remote, older.VSIXPath(), e.alice); a.Status != http.StatusOK {
			t.Fatalf("the older .vsix after the page was read again: %d %.200s", a.Status, a.Body)
		}
		if a := e.get(remote, signed.VSIXPath(), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(signed)) {
			t.Errorf("the dropped version's .vsix: %d", a.Status)
		}
		if got := e.st.Text(`SELECT page FROM vsx_versions WHERE repo_id = $1 AND folded = 'acme.core' AND version = '1.2.0' AND platform = 'universal'`, e.repoID(remote)); got != "" {
			t.Errorf("the dropped version's row names the page %q, want '' (held)", got)
		}
	})

	catalogueCases(t, e)

	// Last: the 429 opens the remote's circuit for its Retry-After.
	t.Run("the upstream's 429 is answered with its Retry-After and stores nothing", func(t *testing.T) {
		e := e.at(t)
		limited := vsxtest.Spec{Namespace: "acme", Name: "limited", Version: "1.0.0"}
		e.stub.Add("hub", vsxstub.Version{Spec: limited, Published: published})
		e.stub.Throttle("hub", 1)
		a := e.get(remote, limited.VSIXPath(), e.alice)
		if a.Status < 500 && a.Status != http.StatusTooManyRequests || a.Header.Get("Retry-After") == "" || e.items(remote, limited.VSIXPath()) != 0 {
			t.Errorf("the upstream's 429: %d Retry-After %q %.300s", a.Status, a.Header.Get("Retry-After"), a.Body)
		}
	})
}
