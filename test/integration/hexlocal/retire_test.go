//go:build integration

package hexlocal

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// release reads a release of a repository's Package, nil for one it does not list.
func (e *env) release(key, name, version string) *registry.Release {
	e.t.Helper()
	a := e.get(key, e.alice, "packages/"+name)
	if a.Status == http.StatusNotFound {
		return nil
	}
	pkg, err := registry.DecodePackage(open(e.t, a, e.publicKey(key)), registry.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	for i, r := range pkg.Releases {
		if r.Version == version {
			return &pkg.Releases[i]
		}
	}
	return nil
}

// retirement is the body mix hex.retire sends.
func retirement(t *testing.T, reason, message string) []byte {
	t.Helper()
	b, err := etf.Encode(etf.Map{{Key: "reason", Value: reason}, {Key: "message", Value: message}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_HEX_014_R_HEX_015_RetirementRevertInformationAndCopy: a retirement with security and a message is in the next Package, on the
// version's page as the platform's yank and in the audit log, and gone after the unretirement; the platform's yank is a retirement, 512
// characters of three bytes each included; mix hex.info's map of the package and of a release, and the caller, whose anonymous read is
// 401; a revert takes the release and its documentation to the trash and the restore brings both back; a copy brings the release, its
// documentation and its retirement into the other repository, signed there, a second copy changes nothing, other bytes are refused, and
// a move leaves the source without them. One installation, about fifty requests of files under 6 KB.
func TestR_HEX_014_R_HEX_015_RetirementRevertInformationAndCopy(t *testing.T) {
	e := newEnv(t)
	tb := e.put("acme_life", "0.1.0")
	e.put("acme_life", "0.2.0")
	const release = "packages/acme_life/releases/0.1.0"
	page := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme_life"
	docs := hextest.Docs([2]string{"index.html", "<h1>life</h1>"})
	if a := e.api(http.MethodPost, e.alice, release+"/docs", docs); a.Status != http.StatusCreated {
		t.Fatalf("the documentation: %d %s", a.Status, a.Body)
	}

	t.Run("retired, yanked and unretired", func(t *testing.T) {
		e := e.at(t)
		body := retirement(t, "security", "CVE-2026-1, use 0.2.0")
		if a := e.api(http.MethodPost, e.carol, release+"/retire", body); a.Status != http.StatusForbidden {
			t.Fatalf("a reader's retirement: %d", a.Status)
		}
		for range 2 {
			if a := e.api(http.MethodPost, e.alice, release+"/retire", body); a.Status != http.StatusNoContent {
				t.Fatalf("the retirement: %d %s", a.Status, a.Body)
			}
		}
		if r := e.release(repo, "acme_life", "0.1.0"); r == nil || r.Retired == nil || r.Retired.Reason != registry.RetiredSecurity ||
			r.Retired.Message != "CVE-2026-1, use 0.2.0" {
			t.Fatalf("the Package's release %+v", r)
		}
		if a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("hex", "acme_life")+"/versions/0.1.0", e.alice, nil); !bytes.Contains(a.Body, []byte("security: CVE-2026-1, use 0.2.0")) {
			t.Fatalf("the version's page: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.metadata_changed' AND repository = $1 AND details->>'change' = 'yank'
			AND details->>'reason' = 'security: CVE-2026-1, use 0.2.0'`, project+"/"+repo); n != 1 {
			t.Fatalf("%d events of one retirement", n)
		}
		// The platform's yank of the longest reason, in a script of three bytes a character: Package carries 140 characters of it.
		long := strings.Repeat("版", 512)
		if a := e.st.Do(e.r, http.MethodPut, page+"/yank", e.alice, map[string]any{"version": "0.1.0", "reason": long}); a.Status != http.StatusOK ||
			!bytes.Contains(a.Body, []byte(long)) {
			t.Fatalf("the platform's yank: %d, %d bytes", a.Status, len(a.Body))
		}
		if r := e.release(repo, "acme_life", "0.1.0"); r.Retired == nil || r.Retired.Reason != registry.RetiredOther ||
			r.Retired.Message != strings.Repeat("版", 140) {
			t.Fatalf("the Package's release after the yank %+v", r)
		}
		if a := e.api(http.MethodDelete, e.alice, release+"/retire", nil); a.Status != http.StatusNoContent {
			t.Fatalf("the unretirement: %d", a.Status)
		}
		if r := e.release(repo, "acme_life", "0.1.0"); r == nil || r.Retired != nil {
			t.Fatalf("the Package's release after the unretirement %+v", r)
		}
	})

	t.Run("the package's information and the caller", func(t *testing.T) {
		e := e.at(t)
		m := term(t, e.api(http.MethodGet, e.carol, "packages/acme_life", nil))
		releases, _ := m.Get("releases")
		list, _ := releases.(etf.List)
		configs, _ := m.Get("configs")
		mix, _ := configs.(etf.Map).Binary("mix.exs")
		if len(list) != 2 || mix != `{:acme_life, "~> 0.2.0"}` {
			t.Fatalf("the package's information %v", m)
		}
		if u, _ := m.Binary("html_url"); !strings.HasSuffix(u, "/packages/hex/acme_life") {
			t.Fatalf("html_url %q", u)
		}
		// mix hex.publish reads the package without a credential before a publish: an anonymous caller is challenged.
		if a := e.api(http.MethodGet, "", "repos/hexpm/packages/acme_life", nil); a.Status != http.StatusUnauthorized {
			t.Fatalf("an anonymous read of the information: %d", a.Status)
		}
		if a := e.api(http.MethodGet, e.dave, "packages/acme_life", nil); a.Status != http.StatusNotFound {
			t.Fatalf("a caller who reads acme_tiny alone: %d", a.Status)
		}
		e.st.Exec(`UPDATE app_user SET email = 'alice@example.com' WHERE principal_id = (SELECT id FROM principal WHERE name = 'alice')`)
		me := term(t, e.api(http.MethodGet, e.alice, "users/me", nil))
		name, _ := me.Binary("username")
		if mail, _ := me.Binary("email"); name != "alice" || mail != "alice@example.com" {
			t.Fatalf("the caller %v", me)
		}
		if a := e.api(http.MethodGet, "", "users/me", nil); a.Status != http.StatusUnauthorized {
			t.Fatalf("an anonymous users/me: %d", a.Status)
		}
	})

	t.Run("reverted and restored", func(t *testing.T) {
		e := e.at(t)
		if a := e.api(http.MethodDelete, e.carol, release, nil); a.Status != http.StatusForbidden {
			t.Fatalf("a reader's revert: %d", a.Status)
		}
		if a := e.api(http.MethodDelete, e.alice, release, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the revert: %d %s", a.Status, a.Body)
		}
		if e.release(repo, "acme_life", "0.1.0") != nil || e.get(repo, e.carol, "tarballs/acme_life-0.1.0.tar").Status != http.StatusNotFound ||
			e.get(repo, e.carol, "docs/acme_life-0.1.0.tar.gz").Status != http.StatusNotFound {
			t.Fatal("after the revert the release or its documentation is served")
		}
		if a := e.api(http.MethodDelete, e.alice, release, nil); a.Status != http.StatusNotFound {
			t.Fatalf("the revert again: %d", a.Status)
		}
		if a := e.restoreLast(); a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if a := e.get(repo, e.carol, "docs/acme_life-0.1.0.tar.gz"); e.release(repo, "acme_life", "0.1.0") == nil || !bytes.Equal(a.Body, docs) ||
			!e.hasDocs("acme_life", "0.1.0") {
			t.Fatalf("after the restore: the documentation %d", a.Status)
		}
	})

	t.Run("copied and moved", func(t *testing.T) {
		e := e.at(t)
		if a := e.api(http.MethodPost, e.alice, release+"/retire", retirement(t, "renamed", "use acme_next")); a.Status != http.StatusNoContent {
			t.Fatalf("the retirement: %d", a.Status)
		}
		copyTo := map[string]any{"target": project + "/" + other}
		// A requirement as a remote's row holds it, with a field of the upstream's file Quader does not know, which no copy takes along.
		e.st.Exec(`UPDATE hex_releases SET requirements = '[{"name":"acme_core","requirement":"~> 1.0","unknown":"+gECaGk="}]'
			WHERE name = 'acme_life' AND version = '0.1.0'`)
		for i := range 2 {
			if a := e.st.Do(e.r, http.MethodPost, page+"/versions/0.1.0/copy", e.alice, copyTo); a.Status != http.StatusOK ||
				bytes.Contains(a.Body, []byte(`"outcome":"refused"`)) {
				t.Fatalf("copy %d: %d %s", i, a.Status, a.Body)
			}
		}
		r := e.release(other, "acme_life", "0.1.0")
		if r == nil || r.Retired == nil || r.Retired.Reason != registry.RetiredRenamed || !bytes.Equal(r.OuterChecksum, e.release(repo, "acme_life", "0.1.0").OuterChecksum) {
			t.Fatalf("the target's release %+v", r)
		}
		if len(r.Dependencies) != 1 || r.Dependencies[0].Package != "acme_core" || len(r.Dependencies[0].Unknown) != 0 {
			t.Fatalf("the target's dependencies %+v", r.Dependencies)
		}
		if a := e.get(other, e.alice, "tarballs/acme_life-0.1.0.tar"); !bytes.Equal(a.Body, tb) {
			t.Fatalf("the target's tarball: %d", a.Status)
		}
		if a := e.get(other, e.alice, "docs/acme_life-0.1.0.tar.gz"); !bytes.Equal(a.Body, docs) {
			t.Fatalf("the target's documentation: %d", a.Status)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'copiedFrom' = $2`,
			project+"/"+other, project+"/"+repo); n != 1 {
			t.Fatalf("%d package.published events of the copies", n)
		}
		// The target holds acme_clash 1.0.0 with other bytes: the copy is refused as a publish is.
		e.put("acme_clash", "1.0.0")
		theirs := hextest.Build(hextest.Spec{Name: "acme_clash", Version: "1.0.0", Note: "theirs"})
		if a := e.send(http.MethodPost, "/api/hex/"+project+"/"+other+"/api/packages/acme_clash/releases", e.alice, theirs); a.Status != http.StatusCreated {
			t.Fatalf("the target's own release: %d %s", a.Status, a.Body)
		}
		clash := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme_clash/versions/1.0.0/copy"
		if a := e.st.Do(e.r, http.MethodPost, clash, e.alice, copyTo); !bytes.Contains(a.Body, []byte(`"outcome":"refused"`)) {
			t.Fatalf("a copy onto other bytes: %d %s", a.Status, a.Body)
		}
		if a := e.get(other, e.alice, "tarballs/acme_clash-1.0.0.tar"); !bytes.Equal(a.Body, theirs) {
			t.Fatal("the refused copy changed the target's tarball")
		}
		// A move of the tarball takes the whole release: its documentation is in the target and not lost with the source's.
		if a := e.api(http.MethodPost, e.alice, "packages/acme_life/releases/0.2.0/docs", docs); a.Status != http.StatusCreated {
			t.Fatalf("the documentation: %d %s", a.Status, a.Body)
		}
		mv := e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.alice, map[string]any{
			"source": map[string]string{"repository": project + "/" + repo, "path": "tarballs/acme_life-0.2.0.tar"},
			"target": map[string]string{"repository": project + "/" + other, "path": "tarballs/acme_life-0.2.0.tar"},
		})
		if a := e.get(other, e.alice, "docs/acme_life-0.2.0.tar.gz"); !bytes.Equal(a.Body, docs) {
			t.Fatalf("the moved documentation: %d", a.Status)
		}
		if mv.Status != http.StatusOK || e.release(repo, "acme_life", "0.2.0") != nil || e.release(other, "acme_life", "0.2.0") == nil ||
			e.releases("name = 'acme_life' AND version = '0.2.0'") != 0 {
			t.Fatalf("the move: %d %s", mv.Status, mv.Body)
		}
	})
}
