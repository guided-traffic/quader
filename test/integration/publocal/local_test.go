//go:build integration

package publocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/oidcstub"
)

// The packages of the test: two versions of acme_core, a package named versions, and one version per credential.
var (
	core10   = pubtest.Spec{Name: "acme_core", Version: "1.0.0"}
	core11   = pubtest.Spec{Name: "acme_core", Version: "1.1.0"}
	versions = pubtest.Spec{Name: "versions", Version: "0.1.0"}
)

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// pathOf is the path of an absolute URL the server named.
func pathOf(t *testing.T, abs string) string {
	t.Helper()
	u, err := url.Parse(abs)
	if err != nil || !u.IsAbs() {
		t.Fatalf("%q is no absolute URL", abs)
	}
	return u.EscapedPath()
}

// published is a version's publish time as the listing writes it, read from its row.
func (e *env) published(s pubtest.Spec) string {
	e.t.Helper()
	text := e.st.Text(`SELECT to_char(v.published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US') FROM pub_versions v
		JOIN repositories r ON r.id = v.repo_id WHERE r.key = $1 AND v.name_fold = $2 AND v.version = $3`, repo, s.Name, s.Version)
	at, err := time.Parse("2006-01-02T15:04:05.000000", text)
	if err != nil {
		e.t.Fatal(err)
	}
	return at.UTC().Format(time.RFC3339Nano)
}

// entry is a version's object of the listing as R-PUB-007 writes it, of an archive built from s.
func (e *env) entry(origin string, s pubtest.Spec, retracted bool) string {
	return fmt.Sprintf(`{"version":%q,"retracted":%t,"archive_url":%q,"archive_sha256":%q,"pubspec":%s,"published":%q}`, s.Version, retracted,
		origin+pubtest.Path(s), pubtest.SHA256(pubtest.Archive(s)), pubtest.JSON(s), e.published(s))
}

// TestR_PUB_002_To_R_PUB_008_ARepositoryOfDartPackages: the routes and the paths that are none, a package named versions beside the
// publish routes; dart pub publish's three requests; the listing byte for byte after two publishes, a retraction and a discontinuation,
// 304 on the second read; a version's document; the archive with a range and its digest; the errors with the challenge and the 406; the three credentials and an anonymous read of a public repository; the archive
// through a signed link (R-PUB-002, R-PUB-005 to R-PUB-008). One installation, about sixty requests with archives of about a kilobyte.
func TestR_PUB_002_To_R_PUB_008_ARepositoryOfDartPackages(t *testing.T) {
	e := newEnv(t)
	origin := ""

	t.Run("dart pub publish's three requests and the routes beside them", func(t *testing.T) {
		e := e.at(t)
		n := e.get(e.tokA, "api/packages/versions/new")
		var doc struct {
			URL string `json:"url"`
		}
		if n.Status != http.StatusOK || n.Header.Get("Content-Type") != media || jsonUnmarshal(n.Body, &doc) != nil {
			t.Fatalf("versions/new: %d %s", n.Status, n.Body)
		}
		origin = strings.TrimSuffix(doc.URL, "api/packages/versions/upload")
		u, f := e.publish(repo, e.tokA, core10)
		if u.Status != http.StatusNoContent || !strings.HasSuffix(u.Header.Get("Location"), base+"api/packages/versions/finalize/acme_core/1.0.0") {
			t.Fatalf("the upload: %d %v %s", u.Status, u.Header, u.Body)
		}
		if want := `{"success":{"message":"acme_core 1.0.0 is published in ` + project + `/` + repo + `."}}`; f.Status != http.StatusOK || string(f.Body) != want {
			t.Fatalf("the finalize: %d %s", f.Status, f.Body)
		}
		e.mustPublish(repo, e.tokA, core11)
		e.mustPublish(repo, e.tokA, versions)
		// The package versions' documents and the publish routes are told apart (R-PUB-002).
		if a := e.get(e.tokC, "api/packages/versions"); a.Status != http.StatusOK || !bytes.HasPrefix(a.Body, []byte(`{"name":"versions",`)) {
			t.Fatalf("the listing of the package versions: %d %s", a.Status, a.Body)
		}
		if a := e.get(e.tokC, "api/packages/versions/versions/0.1.0"); a.Status != http.StatusOK {
			t.Fatalf("a version's document of the package versions: %d %s", a.Status, a.Body)
		}
		refused(t, e.get(e.tokC, "api/packages/versions/advisories"), http.StatusNotFound, "not_found")
		for _, p := range []string{"api/packages/Bad-Name", "packages/http/versions/1.x.tar.gz", "api/search?q=acme", "api/package-names", "api/packages/acme_core/score"} {
			refused(t, e.get(e.tokC, p), http.StatusNotFound, "not_found")
		}
		refused(t, e.get(e.tokC, "api/packages/acme_none"), http.StatusNotFound, "not_found")
		a := e.send(http.MethodPut, base+"api/packages/acme_core", e.tokA, []byte("x"))
		refused(t, a, http.StatusMethodNotAllowed, "method_not_allowed")
		if a.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("Allow of a listing: %q", a.Header.Get("Allow"))
		}
	})

	t.Run("the listing byte for byte, 304 and a version's document", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE pub_versions SET retracted = true WHERE name_fold = 'acme_core' AND version = '1.1.0'`)
		e.st.Exec(`UPDATE pub_packages SET discontinued = true, replaced_by = 'acme_next', discontinued_at = now() WHERE name_fold = 'acme_core'`)
		a := e.get(e.tokC, "api/packages/acme_core")
		want := `{"name":"acme_core","isDiscontinued":true,"replacedBy":"acme_next","latest":` + e.entry(origin, core10, false) +
			`,"versions":[` + e.entry(origin, core10, false) + `,` + e.entry(origin, core11, true) + `]}`
		if a.Status != http.StatusOK || string(a.Body) != want {
			t.Fatalf("the listing:\n%d %s\nwant\n%s", a.Status, a.Body, want)
		}
		if a.Header.Get("Content-Type") != media || a.Header.Get("Cache-Control") != "no-cache" || a.Header.Get("ETag") == "" {
			t.Fatalf("the listing's headers: %v", a.Header)
		}
		if b := e.get(e.tokC, "api/packages/acme_core", "If-None-Match", a.Header.Get("ETag")); b.Status != http.StatusNotModified || len(b.Body) != 0 {
			t.Fatalf("the second read: %d %s", b.Status, b.Body)
		}
		v := e.get(e.tokC, "api/packages/acme_core/versions/1.1.0")
		if v.Status != http.StatusOK || string(v.Body) != e.entry(origin, core11, true) {
			t.Fatalf("a version's document: %d %s", v.Status, v.Body)
		}
	})

	t.Run("the archive with a range and its digest", func(t *testing.T) {
		e := e.at(t)
		archive := pubtest.Archive(core10)
		a := e.get(e.tokC, pubtest.Path(core10))
		sum := sha256.Sum256(archive)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, archive) || a.Header.Get("Content-Type") != "application/octet-stream" ||
			a.Header.Get("Repr-Digest") != "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":" {
			t.Fatalf("the archive: %d %v", a.Status, a.Header)
		}
		r := e.get(e.tokC, pubtest.Path(core10), "Range", "bytes=0-9")
		if r.Status != http.StatusPartialContent || !bytes.Equal(r.Body, archive[:10]) {
			t.Fatalf("a range of the archive: %d %v", r.Status, r.Header)
		}
	})

	t.Run("the errors with the challenge and the 406", func(t *testing.T) {
		e := e.at(t)
		challenge := func(a testenv.Answer, want ...string) {
			t.Helper()
			c := a.Header.Get("WWW-Authenticate")
			if !strings.HasPrefix(c, `Bearer realm="pub", message="`) {
				t.Fatalf("%d: the challenge %q", a.Status, c)
			}
			for _, w := range want {
				if !strings.Contains(c, w) {
					t.Fatalf("%d: the challenge %q lacks %q", a.Status, c, w)
				}
			}
		}
		a := e.get("", "api/packages/acme_core")
		refused(t, a, http.StatusUnauthorized, "unauthenticated")
		challenge(a, "user-settings/tokens", "dart pub token add "+origin)
		a = e.get(e.tokE, "api/packages/acme_core")
		refused(t, a, http.StatusForbidden, "forbidden")
		challenge(a, "may not read "+project+"/"+repo+": it lacks the permission read")
		a = e.get(e.tokC, "api/packages/versions/new")
		refused(t, a, http.StatusForbidden, "forbidden")
		challenge(a, "may not publish to "+project+"/"+repo+": it lacks the permission deploy")
		body, ct := pubtest.Form(pubtest.Archive(pubtest.Spec{Name: "acme_core", Version: "2.0.0"}))
		a = e.send(http.MethodPost, base+"api/packages/versions/upload", e.tokC, body, "Content-Type", ct)
		refused(t, a, http.StatusForbidden, "forbidden")
		challenge(a, "it lacks the permission deploy")
		refused(t, e.get(e.tokC, "api/packages/acme_core", "Accept", "application/vnd.pub.v3+json"), http.StatusNotAcceptable, "not_acceptable")
	})

	t.Run("the three credentials and an anonymous read of a public repository", func(t *testing.T) {
		e := e.at(t)
		cit := e.ciToken()
		if !strings.HasPrefix(cit, "qdr_cit_") {
			t.Fatal("the exchange answered a token of another type")
		}
		// Each credential publishes a package of its own: the first publisher owns a name (R-REPO-023), which is not this case.
		for kind, tok := range map[string]string{"pat": e.tokA, "sat": e.sat, "cit": cit} {
			s := pubtest.Spec{Name: "acme_" + kind, Version: "1.0.0"}
			e.mustPublish(public, tok, s)
			if a := e.send(http.MethodGet, "/api/pub/"+project+"/"+public+"/api/packages/"+s.Name, tok, nil); a.Status != http.StatusOK ||
				!strings.Contains(string(a.Body), `"version":"1.0.0"`) {
				t.Fatalf("the listing with the %s: %d %s", kind, a.Status, a.Body)
			}
			if a := e.send(http.MethodGet, "/api/pub/"+project+"/"+public+"/"+pubtest.Path(s), tok, nil); a.Status != http.StatusOK ||
				!bytes.Equal(a.Body, pubtest.Archive(s)) {
				t.Fatalf("the archive with the %s: %d", kind, a.Status)
			}
		}
		a := e.send(http.MethodGet, "/api/pub/"+project+"/"+public+"/api/packages/acme_cit", "", nil)
		if a.Status != http.StatusOK || a.Header.Get("Cache-Control") != "public, max-age=60" || !strings.HasPrefix(string(a.Body), `{"name":"acme_cit",`) {
			t.Fatalf("an anonymous read of the public repository: %d %v %s", a.Status, a.Header, a.Body)
		}
	})

	t.Run("the archive through a signed link", func(t *testing.T) {
		e := e.at(t)
		read := e.st.Do(e.r, http.MethodGet, "/api/v1/download-links/settings", e.admin, nil)
		endpoint, _ := url.Parse(testenv.S3Config(t).Endpoint)
		on := `{"enabled": true, "minSize": 0, "publicAddresses": {"` + config.DefaultConnectionID + `": "https://localhost:` + endpoint.Port() + `"}}`
		if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/download-links/settings", e.admin, on, "Content-Type", "application/merge-patch+json",
			"If-Match", read.Header.Get("ETag")); a.Status != http.StatusOK {
			t.Fatalf("switch the links on: %d %s", a.Status, a.Body)
		}
		var a testenv.Answer
		testenv.WaitFor(t, "the archive's redirect to a link", 5*time.Second, func() bool {
			a = e.get(e.tokC, pubtest.Path(core11))
			return a.Status == http.StatusTemporaryRedirect
		})
		loc := a.Header.Get("Location")
		if !strings.Contains(loc, "X-Amz-Signature=") {
			t.Fatalf("the link: %q", loc)
		}
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, loc, nil)
		res, err := (&http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: testenv.TLSConfig(t)}}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(res.Body)
		if res.StatusCode != http.StatusOK || !bytes.Equal(b.Bytes(), pubtest.Archive(core11)) {
			t.Fatalf("the archive through the link: %d, %d bytes", res.StatusCode, b.Len())
		}
	})
}

// ciToken is the token of a CI job: an issuer of the double of test/oidcstub, a mapping of the project that grants read and deploy on the
// public repository, and the exchange of a subject token of the double (ci-federation.md R-CI-007).
func (e *env) ciToken() string {
	t := e.t
	t.Helper()
	stub, err := oidcstub.New(oidcstub.Config{Audience: "http://quader.test"})
	if err != nil {
		t.Fatal(err)
	}
	run, ca, err := stub.StartSelfSigned()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	bundle := filepath.Join(t.TempDir(), "gitlab-ca.crt")
	if err := os.WriteFile(bundle, ca.CAPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/ci/issuers", e.admin, map[string]any{
		"name": "gitlab-main", "kind": "gitlab", "issuer": stub.Issuer(), "publicIssuer": false, "caBundleRef": "file:" + bundle,
		"availableToProjects": true,
	}); a.Status != http.StatusCreated {
		t.Fatalf("issuer: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/ci/mappings", e.admin, map[string]any{
		"name": "publish", "priority": 100, "issuer": "gitlab-main",
		"match":  map[string]any{"all": []any{map[string]any{"claim": "project_id", "equals": "1234"}}},
		"grants": map[string]any{"inline": []any{map[string]any{"repositories": []string{public}, "packages": map[string]any{"include": []string{"**"}}, "actions": []string{"read", "deploy"}}}},
		// The double's token names no protected ref; a publish of the test's job is no release of a protected branch.
		"options": map[string]any{"allowUnprotectedRefs": true},
	}); a.Status != http.StatusCreated {
		t.Fatalf("mapping: %d %s", a.Status, a.Body)
	}
	want := e.st.Number(`SELECT epoch FROM cluster_epoch WHERE area = $1`, cluster.AreaAuthz)
	eng, _ := e.r.App.Authorizer().(*authz.Engine)
	if eng == nil {
		t.Fatal("the replica has no grant index")
	}
	testenv.WaitFor(t, "the grant index at the epoch of the database", 10*time.Second, func() bool { return eng.Epoch() >= want })
	subject, err := stub.Mint(oidcstub.MintOptions{})
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"grant_type": {ci.GrantTypeTokenExchange}, "subject_token_type": {ci.TokenTypeIDToken}, "subject_token": {subject}}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/auth/oidc/token", "", []byte(form.Encode()), "Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		Token string `json:"access_token"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.Token == "" {
		t.Fatalf("exchange: %d %s", a.Status, a.Body)
	}
	return tok.Token
}
