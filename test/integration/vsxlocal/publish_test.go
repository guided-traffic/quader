//go:build integration

package vsxlocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// TestR_VSX_027_R_VSX_028_ALocalRepositoryTakesOvsxPublish: ovsx's three requests of a publish, the last one chunked, the 201 with the
// version's address and document, the rows, the event and the auto claim of the name's first publish; the same bytes again; the refusals
// ovsx prints: other bytes in the sentence --skip-duplicate takes as done, no .vsix, a caller without deploy, a token in the query
// refused with or without the header (Q-VSX-112); api/version as one constant answer of every name (Q-VSX-110); the
// page's upload with its short-lived token; a PUT below /files/ (R-VSX-029); create-namespace (Q-VSX-27). One installation, about twenty requests.
func TestR_VSX_027_R_VSX_028_ALocalRepositoryTakesOvsxPublish(t *testing.T) {
	e := newEnv(t)
	first := hello("1.0.0", "")
	file := vsxtest.VSIX(first)
	path := at(repo, "api/-/publish")

	t.Run("the requests of ovsx publish", func(t *testing.T) {
		e := e.at(t)
		// ovsx reads api/version without a credential and adds ?token= to every request that carries its token unless the answer names
		// 1.3.0 or later (Q-VSX-110): the repository is internal, so before the constant answer an anonymous caller got 401.
		query := e.ovsxTokenQuery(repo)
		if query != "" {
			t.Fatalf("ovsx would add %q to its requests", query)
		}
		limit := "api/-/size-limit?namespace=acme&extension=hello"
		if a := e.get(repo, limit+query, e.alice); a.Status != http.StatusOK || string(a.Body) != `{"maxSize":268435456}` {
			t.Fatalf("the size limit: %d %s", a.Status, a.Body)
		}
		e.refused(e.get(repo, limit, e.carol), "the size limit for a reader", http.StatusForbidden, "forbidden", "")
		e.refused(e.get(repo, limit, ""), "the size limit without a token", http.StatusUnauthorized, "unauthenticated", "")
		a := e.chunked(path+query, e.alice, file)
		var doc struct {
			Namespace, Name, Version, TargetPlatform string
			Files                                    map[string]string
		}
		if a.Status != http.StatusCreated || json.Unmarshal(a.Body, &doc) != nil || doc.Namespace != "acme" || doc.Name != "hello" ||
			doc.Version != "1.0.0" || doc.TargetPlatform != "universal" {
			t.Fatalf("the publish: %d %s", a.Status, a.Body)
		}
		if l := a.Header.Get("Location"); !strings.HasSuffix(l, at(repo, "api/acme/hello/1.0.0")) {
			t.Errorf("Location %q", l)
		}
		if doc.Files["signature"] != "" || doc.Files["publicKey"] != "" || doc.Files["download"] == "" || doc.Files["readme"] == "" {
			t.Errorf("files %v, want the .vsix and the readme and no signature", doc.Files)
		}
		if got := e.get(repo, first.VSIXPath(), e.carol); got.Status != http.StatusOK || !bytes.Equal(got.Body, file) {
			t.Errorf("the published .vsix: %d, %d bytes", got.Status, len(got.Body))
		}
	})

	t.Run("R-VSX-027 api/version is one answer for every repository name and every caller", func(t *testing.T) {
		e := e.at(t)
		want := e.get(repo, "api/version", "")
		if want.Status != http.StatusOK || string(want.Body) != `{"version":"1.5.0"}` || want.Header.Get("ETag") == "" {
			t.Fatalf("api/version of an internal repository without a credential: %d %s", want.Status, want.Body)
		}
		for _, c := range []struct{ key, token string }{
			{closedWiki, ""}, {"vsx-none", ""}, {repo, e.alice}, {repo, e.carol}, {"vsx-none", "qdr_pat_" + "notatoken"},
		} {
			a := e.get(c.key, "api/version", c.token)
			if a.Status != want.Status || !bytes.Equal(a.Body, want.Body) || a.Header.Get("ETag") != want.Header.Get("ETag") ||
				a.Header.Get("Content-Type") != want.Header.Get("Content-Type") {
				t.Errorf("%s with %q: %d %s %v, want the constant", c.key, c.token, a.Status, a.Body, a.Header)
			}
		}
	})

	t.Run("the rows, the event and the claim of a first publish", func(t *testing.T) {
		e := e.at(t)
		row := e.st.Text(`SELECT concat_ws(' ', f.version, f.platform, f.signature, f.contents->>'displayName', array_to_string(f.assets, ','))
			FROM vsx_files f JOIN repositories r ON r.id = f.repo_id WHERE r.key = $1`, repo)
		if row != "1.0.0 universal not_signed Acme Hello vsixmanifest,readme" {
			t.Errorf("the file's row is %q", row)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'package' = 'acme.hello'`,
			project+"/"+repo); n != 1 {
			t.Errorf("%d events of the publish", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.pattern = 'acme.hello'`, repo); n != 1 {
			t.Errorf("%d claims of acme.hello", n)
		}
	})

	t.Run("a repeat and the refusals ovsx prints", func(t *testing.T) {
		e := e.at(t)
		if a := e.chunked(path, e.alice, file); a.Status != http.StatusCreated {
			t.Errorf("the same bytes again: %d %s", a.Status, a.Body)
		}
		e.refused(e.chunked(path, e.alice, vsxtest.VSIXWith(first, []byte("other"))), "other bytes", http.StatusConflict,
			"vsx_version_exists", "Extension acme.hello 1.0.0 is already published.")
		e.refused(e.chunked(path, e.alice, []byte("no zip")), "no .vsix", http.StatusBadRequest, "vsx_invalid_package", "")
		e.refused(e.chunked(path, e.carol, vsxtest.VSIX(hello("2.0.0", ""))), "a caller without deploy", http.StatusForbidden, "forbidden", "")
		// A token in the query is the 401 of a missing credential, with a valid token in the header too (Q-VSX-112).
		for _, header := range []string{"", e.alice} {
			e.refused(e.chunked(path+"?token="+e.alice, header, vsxtest.VSIX(hello("2.0.0", ""))), "a token in the query", http.StatusUnauthorized,
				"credentials_required", "A credential in the query of the address is not accepted")
		}
		if n := e.st.Number(`SELECT count(*) FROM vsx_files`); n != 1 {
			t.Errorf("%d files after the refusals, want the first alone", n)
		}
	})

	t.Run("the page's upload", func(t *testing.T) {
		e := e.at(t)
		m := e.st.Do(e.r, http.MethodPost, items+repo+"/upload-tokens", "", nil, e.st.BrowserSession(e.alicePerson).Headers()...)
		to, _ := m.JSON(t)["publishPath"].(string)
		tok, _ := m.JSON(t)["token"].(string)
		if m.Status != http.StatusCreated || !strings.HasSuffix(to, path) {
			t.Fatalf("the upload token: %d %s", m.Status, m.Body)
		}
		a := e.st.Do(e.r, http.MethodPost, to, tok, vsxtest.VSIX(hello("1.0.0", "linux-x64")), "Content-Type", "application/octet-stream")
		if a.Status != http.StatusCreated || !strings.HasSuffix(a.Header.Get("Location"), at(repo, "api/acme/hello/linux-x64/1.0.0")) {
			t.Fatalf("the page's upload: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a PUT below /files/ names the protocol", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPut, "/files/"+project+"/"+repo+"/"+first.VSIXPath(), e.alice, file)
		if a.Status != http.StatusConflict || !strings.Contains(string(a.Body), at(repo, "")+"; /files/ does not deploy into it") {
			t.Errorf("a PUT below /files/: %d %s", a.Status, a.Body)
		}
	})

	t.Run("create-namespace", func(t *testing.T) {
		e := e.at(t)
		p, body := at(repo, "api/-/namespace/create"), []byte(`{"name":"acme"}`)
		a := e.st.Do(e.r, http.MethodPost, p, e.alice, body)
		if a.Status != http.StatusCreated || string(a.Body) != `{"success":"`+project+`/`+repo+` keeps no namespaces; acme needs none."}` {
			t.Errorf("create-namespace: %d %s", a.Status, a.Body)
		}
		e.refused(e.st.Do(e.r, http.MethodPost, p, e.carol, body), "create-namespace of a reader", http.StatusForbidden, "forbidden", "")
	})
}
