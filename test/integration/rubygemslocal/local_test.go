//go:build integration

package rubygemslocal

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/md5" //nolint:gosec // the compact index names its info files by MD5
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The gems of the test: three names of two versions each, one with a platform gem beside its pure gem and one with a pre-release.
var (
	core   = gemtest.Spec{Name: "acme-core", Version: "1.0.0", RequiredRuby: []string{">= 3.2"}, Deps: []gemtest.Dep{{Name: "rack", Req: []string{"~> 3.0"}}}}
	coreRC = gemtest.Spec{Name: "acme-core", Version: "1.1.0.rc1"}
	native = gemtest.Spec{Name: "acme-native", Version: "2.0.0"}
	linux  = gemtest.Spec{Name: "acme-native", Version: "2.0.0", Platform: "x86_64-linux"}
	zeta1  = gemtest.Spec{Name: "zeta", Version: "0.1.0"}
	zeta2  = gemtest.Spec{Name: "zeta", Version: "0.2.0"}
)

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func md5sum(b []byte) string {
	s := md5.Sum(b) //nolint:gosec // see the import
	return hex.EncodeToString(s[:])
}

// created is a file's publish time as its info line writes it, read from its row.
func (e *env) created(s gemtest.Spec) string {
	e.t.Helper()
	platform := s.Platform
	if platform == "" {
		platform = "ruby"
	}
	return e.st.Text(`SELECT to_char(published_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM rubygems_files
		WHERE name_fold = $1 AND version = $2 AND platform = $3`, strings.ToLower(s.Name), s.Version, platform)
}

// inflate reads a specs file (gzip) or a .rz (zlib).
func inflate(t *testing.T, a testenv.Answer, gz bool) []byte {
	t.Helper()
	var r io.Reader
	var err error
	if gz {
		r, err = gzip.NewReader(bytes.NewReader(a.Body))
	} else {
		r, err = zlib.NewReader(bytes.NewReader(a.Body))
	}
	if err != nil {
		t.Fatalf("%d %q: %v", a.Status, a.Body, err)
	}
	b, err := io.ReadAll(r)
	if err != nil || !bytes.HasPrefix(b, []byte{4, 8}) {
		t.Fatalf("no Marshal 4.8: %v %q", err, b)
	}
	return b
}

// lists checks that a Marshal document names each string of want and none of not: the names, versions and platforms of the tuples.
func lists(t *testing.T, what string, doc []byte, want, not []string) {
	t.Helper()
	for _, s := range want {
		if !bytes.Contains(doc, []byte(s)) {
			t.Errorf("%s lacks %q: %q", what, s, doc)
		}
	}
	for _, s := range not {
		if bytes.Contains(doc, []byte(s)) {
			t.Errorf("%s holds %q: %q", what, s, doc)
		}
	}
}

// TestR_GEMS_002_To_R_GEMS_012_R_GEMS_014_AGemSourceOfOneRepository: the routes of an empty repository and the paths that are none; the
// three credentials and a revoked token; a raw push and a push of gem push --attestation's form, a platform gem beside its pure gem,
// each refusal of a push as one line, the same .gem again 200 and other bytes, another spelling and an equal version 409; versions, info
// and names byte for byte with each MD5 the info's, 304 and a Range read whole; the documents for a caller who reads acme-* alone; the
// version's facts and its page (R-GEMS-024, R-GEMS-025); an endpoint with a range (R-GEMS-026); the three specs files and the .rz; the
// deploy through /files/; yank and unyank with the .gem still served; signin and owners (R-GEMS-002 to R-GEMS-012, R-GEMS-014). One
// installation, about a hundred requests with gems of 4 KB.
func TestR_GEMS_002_To_R_GEMS_012_R_GEMS_014_AGemSourceOfOneRepository(t *testing.T) {
	e := newEnv(t)

	t.Run("an empty repository and the paths that are no route", func(t *testing.T) {
		e := e.at(t)
		created := e.st.Text(`SELECT to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM repositories WHERE key = $1`, repo)
		if a := e.get(e.tokC, "versions"); a.Status != http.StatusOK || string(a.Body) != "created_at: "+created+"\n---\n" {
			t.Fatalf("versions of an empty repository: %d %q", a.Status, a.Body)
		}
		if a := e.get(e.tokC, "names"); a.Status != http.StatusOK || string(a.Body) != "---\n" {
			t.Fatalf("names of an empty repository: %d %q", a.Status, a.Body)
		}
		status(t, e.get(e.tokC, "info/acme-core"), http.StatusNotFound, "not_found")
		for _, p := range []string{
			"info/.bad", "gems/rack.gem", "quick/Marshal.4.8/x.rz", "api/v1/dependencies?gems=rack", "api/v1/gems/rack.json",
			"api/v1/search.json?query=rack", "api/v1/versions/rack.json",
		} {
			if a := e.get(e.tokC, p); a.Status != http.StatusNotFound {
				t.Errorf("%s: %d %s", p, a.Status, a.Body)
			}
		}
		a := e.send(http.MethodPut, base+"versions", e.tokA, basic, []byte("x"))
		status(t, a, http.StatusMethodNotAllowed, "method_not_allowed")
		if a.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("Allow of versions: %q", a.Header.Get("Allow"))
		}
	})

	t.Run("the three credentials and a revoked token", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []cred{basic, bearer} {
			if a := e.send(http.MethodGet, base+"versions", e.tokC, c, nil); a.Status != http.StatusOK {
				t.Fatalf("versions with credential %d: %d %s", c, a.Status, a.Body)
			}
		}
		a := e.get("", "versions")
		status(t, a, http.StatusUnauthorized, "unauthenticated")
		if a.Header.Get("WWW-Authenticate") != `Basic realm="Quader"` || !strings.Contains(string(a.Body), "user-settings/tokens") {
			t.Fatalf("the 401 of an anonymous read: %v %q", a.Header.Values("WWW-Authenticate"), a.Body)
		}
		status(t, e.push(e.tokA, gemtest.Gem(core)), http.StatusOK, "")
		a = e.send(http.MethodPost, base+"api/v1/gems", e.tokA, bearer, gemtest.Gem(zeta1), "Content-Type", "application/octet-stream")
		if a.Status != http.StatusOK || string(a.Body) != "Successfully registered gem: zeta (0.1.0)" {
			t.Fatalf("a push with Bearer: %d %q", a.Status, a.Body)
		}
		revoked := e.st.Token(e.st.User("erin"), scope.Default())
		h := token.Hash(revoked)
		e.st.Exec(`UPDATE api_token SET revoked_at = now() WHERE secret_sha256 = $1`, h[:])
		status(t, e.push(revoked, gemtest.Gem(zeta2)), http.StatusUnauthorized, "invalid_token")
	})

	t.Run("a push raw and as a form, and every refusal", func(t *testing.T) {
		e := e.at(t)
		body, contentType := gemtest.Multipart(gemtest.Gem(coreRC), "["+gemtest.Bundle("acme-core-1.1.0.rc1.gem")+"]")
		a := e.send(http.MethodPost, base+"api/v1/gems", e.tokA, bare, body, "Content-Type", contentType)
		if a.Status != http.StatusOK || string(a.Body) != "Successfully registered gem: acme-core (1.1.0.rc1)" {
			t.Fatalf("a push of gem push --attestation: %d %q", a.Status, a.Body)
		}
		if kept := e.st.Text(`SELECT attestations::text FROM rubygems_files WHERE name_fold = 'acme-core' AND version = '1.1.0.rc1'`); kept != "true" {
			t.Fatalf("the attestations of the form were not kept: %s", kept)
		}
		for _, s := range []gemtest.Spec{native, linux, zeta2} {
			status(t, e.push(e.tokA, gemtest.Gem(s)), http.StatusOK, "")
		}
		if a := e.push(e.tokA, gemtest.Gem(linux)); a.Status != http.StatusOK || string(a.Body) != "Successfully registered gem: acme-native (2.0.0-x86_64-linux)" {
			t.Fatalf("the same platform gem again: %d %q", a.Status, a.Body)
		}
		a = e.send(http.MethodPost, base+"api/v1/gems", e.tokA, bare, gemtest.Gem(zeta2), "Content-Type", "text/plain")
		status(t, a, http.StatusUnsupportedMediaType, "unsupported_media_type")
		status(t, e.push(e.tokC, gemtest.Gem(gemtest.Spec{Name: "zeta", Version: "9.0.0"})), http.StatusForbidden, "forbidden")
		status(t, e.push("", gemtest.Gem(gemtest.Spec{Name: "zeta", Version: "9.0.0"})), http.StatusUnauthorized, "unauthenticated")
		status(t, e.push(e.tokA, []byte("no gem")), http.StatusUnprocessableEntity, "rubygems_invalid_gem")
		status(t, e.push(e.tokA, gemtest.Gem(gemtest.Spec{Name: "zeta", Version: "0.2.0", Summary: "Other bytes."})), http.StatusConflict,
			"rubygems_version_exists")
		status(t, e.push(e.tokA, gemtest.Gem(gemtest.Spec{Name: "acme-core", Version: "1.0"})), http.StatusConflict, "rubygems_version_exists")
		status(t, e.push(e.tokA, gemtest.Gem(gemtest.Spec{Name: "Zeta", Version: "9.0.0"})), http.StatusConflict, "rubygems_name_taken")
		body, contentType = gemtest.Multipart(gemtest.Gem(gemtest.Spec{Name: "zeta", Version: "9.0.0"}), `[{"mediaType":"text/plain"}]`)
		a = e.send(http.MethodPost, base+"api/v1/gems", e.tokA, bare, body, "Content-Type", contentType)
		status(t, a, http.StatusUnprocessableEntity, "rubygems_invalid_push")
		if n := e.st.Text(`SELECT count(*) FROM rubygems_files WHERE version = '9.0.0' OR version = '1.0'`); n != "0" {
			t.Fatalf("a refused push stored %s files", n)
		}
	})

	var infoCore, versions []byte
	t.Run("versions, info and names byte for byte", func(t *testing.T) {
		e := e.at(t)
		info := map[string]string{
			"acme-core": "---\n1.0.0 rack:~> 3.0|checksum:" + sum(gemtest.Gem(core)) + ",ruby:>= 3.2,created_at:" + e.created(core) + "\n" +
				"1.1.0.rc1 |checksum:" + sum(gemtest.Gem(coreRC)) + ",created_at:" + e.created(coreRC) + "\n",
			"acme-native": "---\n2.0.0 |checksum:" + sum(gemtest.Gem(native)) + ",created_at:" + e.created(native) + "\n" +
				"2.0.0-x86_64-linux |checksum:" + sum(gemtest.Gem(linux)) + ",created_at:" + e.created(linux) + "\n",
			"zeta": "---\n0.1.0 |checksum:" + sum(gemtest.Gem(zeta1)) + ",created_at:" + e.created(zeta1) + "\n" +
				"0.2.0 |checksum:" + sum(gemtest.Gem(zeta2)) + ",created_at:" + e.created(zeta2) + "\n",
		}
		for name, want := range info {
			a := e.get(e.tokC, "info/"+name)
			if a.Status != http.StatusOK || string(a.Body) != want || a.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
				a.Header.Get("ETag") != `"`+md5sum(a.Body)+`"` || a.Header.Get("Cache-Control") != "no-cache" ||
				!strings.HasPrefix(a.Header.Get("Repr-Digest"), "sha-256=:") {
				t.Fatalf("info/%s: %d %v\n got %q\nwant %q", name, a.Status, a.Header, a.Body, want)
			}
		}
		infoCore = []byte(info["acme-core"])
		created := e.st.Text(`SELECT to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM repositories WHERE key = $1`, repo)
		want := "created_at: " + created + "\n---\n" +
			"acme-core 1.0.0,1.1.0.rc1 " + md5sum(infoCore) + "\n" +
			"acme-native 2.0.0,2.0.0-x86_64-linux " + md5sum([]byte(info["acme-native"])) + "\n" +
			"zeta 0.1.0,0.2.0 " + md5sum([]byte(info["zeta"])) + "\n"
		a := e.get(e.tokC, "versions")
		if a.Status != http.StatusOK || string(a.Body) != want {
			t.Fatalf("versions: %d\n got %q\nwant %q", a.Status, a.Body, want)
		}
		versions = a.Body
		if a := e.get(e.tokC, "names"); string(a.Body) != "---\nacme-core\nacme-native\nzeta\n" {
			t.Fatalf("names: %q", a.Body)
		}
		if a := e.get(e.tokC, "versions", "If-None-Match", a.Header.Get("ETag")); a.Status != http.StatusNotModified || len(a.Body) != 0 {
			t.Fatalf("versions revalidated: %d %q", a.Status, a.Body)
		}
		if a := e.get(e.tokC, "versions", "Range", "bytes=0-9"); a.Status != http.StatusOK || !bytes.Equal(a.Body, versions) {
			t.Fatalf("versions under a Range: %d %q", a.Status, a.Body)
		}
		if a := e.send(http.MethodHead, base+"info/zeta", e.tokC, basic, nil); a.Status != http.StatusOK || len(a.Body) != 0 ||
			a.Header.Get("ETag") != `"`+md5sum([]byte(info["zeta"]))+`"` {
			t.Fatalf("HEAD of info/zeta: %d %v", a.Status, a.Header)
		}
		status(t, e.get(e.tokC, "info/Zeta"), http.StatusNotFound, "not_found")
		if a := e.get(e.tokC, "gems/acme-native-2.0.0-x86_64-linux.gem"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gemtest.Gem(linux)) {
			t.Fatalf("the platform gem: %d", a.Status)
		}
	})

	t.Run("the documents of a caller who reads acme-* alone", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(e.tokD, "names"); string(a.Body) != "---\nacme-core\nacme-native\n" {
			t.Fatalf("names for dave: %q", a.Body)
		}
		a := e.get(e.tokD, "versions")
		if !bytes.Contains(a.Body, []byte("acme-core 1.0.0,1.1.0.rc1 "+md5sum(infoCore)+"\n")) || bytes.Contains(a.Body, []byte("zeta")) {
			t.Fatalf("versions for dave: %q", a.Body)
		}
		status(t, e.get(e.tokD, "info/zeta"), http.StatusNotFound, "not_found")
		lists(t, "specs.4.8.gz for dave", inflate(t, e.get(e.tokD, "specs.4.8.gz"), true), []string{"acme-core"}, []string{"zeta"})
	})

	t.Run("the version's facts, its page and the search", func(t *testing.T) {
		e := e.at(t)
		e.versionFacts(t)
	})

	t.Run("an endpoint with a range", func(t *testing.T) {
		e := e.at(t)
		e.exposure(t)
	})

	t.Run("the specs files and the .rz", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.tokC, "specs.4.8.gz")
		if a.Header.Get("Content-Type") != "application/octet-stream" || a.Header.Get("ETag") == "" {
			t.Fatalf("specs.4.8.gz: %d %v", a.Status, a.Header)
		}
		if b := e.get(e.tokC, "specs.4.8.gz", "If-None-Match", a.Header.Get("ETag")); b.Status != http.StatusNotModified {
			t.Fatalf("specs.4.8.gz revalidated: %d", b.Status)
		}
		lists(t, "specs.4.8.gz", inflate(t, a, true), []string{"acme-core", "1.0.0", "acme-native", "x86_64-linux", "zeta", "0.1.0", "0.2.0"},
			[]string{"rc1"})
		lists(t, "latest_specs.4.8.gz", inflate(t, e.get(e.tokC, "latest_specs.4.8.gz"), true),
			[]string{"acme-core", "1.0.0", "x86_64-linux", "0.2.0"}, []string{"rc1", "0.1.0"})
		lists(t, "prerelease_specs.4.8.gz", inflate(t, e.get(e.tokC, "prerelease_specs.4.8.gz"), true), []string{"acme-core", "1.1.0.rc1"},
			[]string{"zeta", "acme-native"})
		for _, s := range []gemtest.Spec{core, coreRC, native, linux} {
			a := e.get(e.tokC, "quick/Marshal.4.8/"+gemtest.Full(s)+".gemspec.rz")
			if a.Status != http.StatusOK {
				t.Fatalf("%s.gemspec.rz: %d %s", gemtest.Full(s), a.Status, a.Body)
			}
			lists(t, gemtest.Full(s)+".gemspec.rz", inflate(t, a, false), []string{"Gem::Specification", s.Name, s.Version, s.Platform}, nil)
		}
		lists(t, "acme-core-1.0.0.gemspec.rz", inflate(t, e.get(e.tokC, "quick/Marshal.4.8/acme-core-1.0.0.gemspec.rz"), false),
			[]string{"rack", "Gem::Dependency", "3.2"}, nil)
		status(t, e.get(e.tokC, "quick/Marshal.4.8/acme-core-9.0.0.gemspec.rz"), http.StatusNotFound, "not_found")
	})

	t.Run("a deploy through /files/", func(t *testing.T) {
		e := e.at(t)
		zeta3 := gemtest.Spec{Name: "zeta", Version: "0.3.0"}
		a := e.send(http.MethodPut, files+"other/x.gem", e.tokA, basic, gemtest.Gem(zeta3))
		var p struct {
			Code          string `json:"code"`
			CanonicalPath string `json:"canonicalPath"`
		}
		if err := json.Unmarshal(a.Body, &p); err != nil || a.Status != http.StatusUnprocessableEntity || p.Code != "rubygems_deploy_path" ||
			p.CanonicalPath != "gems/zeta-0.3.0.gem" {
			t.Fatalf("a deploy at another path: %d %s", a.Status, a.Body)
		}
		if a := e.send(http.MethodPut, files+"gems/zeta-0.3.0.gem", e.tokA, basic, gemtest.Gem(zeta3)); a.Status != http.StatusCreated {
			t.Fatalf("a deploy at the gem's path: %d %s", a.Status, a.Body)
		}
		if a := e.get(e.tokC, "versions"); !bytes.Contains(a.Body, []byte("\nzeta 0.1.0,0.2.0,0.3.0 ")) {
			t.Fatalf("versions after the deploy: %q", a.Body)
		}
	})

	t.Run("yank and unyank", func(t *testing.T) {
		e := e.at(t)
		status(t, e.yank(e.tokC, "gem_name=zeta&version=0.2.0"), http.StatusForbidden, "forbidden")
		status(t, e.yank(e.tokA, "gem_name=zeta&version=7.0.0"), http.StatusNotFound, "not_found")
		before := string(e.get(e.tokC, "info/zeta").Body)
		if a := e.yank(e.tokA, "gem_name=zeta&version=0.2.0"); a.Status != http.StatusOK || string(a.Body) != "Successfully deleted gem: zeta (0.2.0)" {
			t.Fatalf("the yank: %d %q", a.Status, a.Body)
		}
		info := e.get(e.tokC, "info/zeta").Body
		if a := e.get(e.tokC, "versions"); !bytes.Contains(a.Body, []byte("\nzeta 0.1.0,0.3.0 "+md5sum(info)+"\n")) ||
			bytes.Contains(info, []byte("\n0.2.0 ")) {
			t.Fatalf("after the yank: versions %q, info %q", a.Body, info)
		}
		lists(t, "latest_specs.4.8.gz after the yank", inflate(t, e.get(e.tokC, "latest_specs.4.8.gz"), true), []string{"0.3.0"}, []string{"0.2.0"})
		status(t, e.get(e.tokC, "quick/Marshal.4.8/zeta-0.2.0.gemspec.rz"), http.StatusNotFound, "not_found")
		if a := e.get(e.tokC, "gems/zeta-0.2.0.gem"); a.Status != http.StatusOK {
			t.Fatalf("the .gem of a yanked version: %d", a.Status)
		}
		// --platform of a version of one platform yanks it.
		status(t, e.yank(e.tokA, "gem_name=zeta&version=0.1.0&platform=ruby"), http.StatusOK, "")
		yank := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/zeta/yank"
		for _, v := range []string{"0.1.0", "0.2.0"} {
			if a := e.st.Do(e.r, http.MethodDelete, yank+"?version="+v, e.tokA, nil); a.Status != http.StatusNoContent {
				t.Fatalf("the unyank of %s: %d %s", v, a.Status, a.Body)
			}
		}
		// The info of before the yank, the deployed 0.3.0 in it, with each line's created_at.
		if after := e.get(e.tokC, "info/zeta").Body; string(after) != before {
			t.Fatalf("info after the unyank:\n got %q\nwant %q", after, before)
		}
		if a := e.get(e.tokC, "versions"); !bytes.Contains(a.Body, []byte("\nzeta 0.1.0,0.2.0,0.3.0 "+md5sum([]byte(before))+"\n")) {
			t.Fatalf("versions after the unyank: %q", a.Body)
		}
	})

	// Q-GEMS-12791: --platform yanks that platform's file alone; the version's unyank through the platform lists it again.
	t.Run("yank of one platform", func(t *testing.T) {
		e := e.at(t)
		before := string(e.get(e.tokC, "info/acme-native").Body)
		if a := e.yank(e.tokA, "gem_name=acme-native&version=2.0.0&platform=x86_64-linux"); a.Status != http.StatusOK ||
			string(a.Body) != "Successfully deleted gem: acme-native (2.0.0-x86_64-linux)" {
			t.Fatalf("the yank of a platform: %d %q", a.Status, a.Body)
		}
		info := e.get(e.tokC, "info/acme-native").Body
		if a := e.get(e.tokC, "versions"); !bytes.Contains(a.Body, []byte("\nacme-native 2.0.0 "+md5sum(info)+"\n")) ||
			!bytes.Contains(info, []byte("\n2.0.0 ")) || bytes.Contains(info, []byte("x86_64-linux")) {
			t.Fatalf("after the yank of a platform: versions %q, info %q", a.Body, info)
		}
		lists(t, "specs.4.8.gz after the yank of a platform", inflate(t, e.get(e.tokC, "specs.4.8.gz"), true), []string{"acme-native"}, []string{"x86_64-linux"})
		status(t, e.get(e.tokC, "quick/Marshal.4.8/acme-native-2.0.0-x86_64-linux.gemspec.rz"), http.StatusNotFound, "not_found")
		for _, p := range []string{"quick/Marshal.4.8/acme-native-2.0.0.gemspec.rz", "gems/acme-native-2.0.0-x86_64-linux.gem"} {
			if a := e.get(e.tokC, p); a.Status != http.StatusOK {
				t.Errorf("%s after the yank of a platform: %d", p, a.Status)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.metadata_changed' AND repository = $1
			AND details->>'change' = 'yank' AND details->>'platform' = 'x86_64-linux'`, project+"/"+repo); n != 1 {
			t.Errorf("%d audit events name the yanked platform, want 1", n)
		}
		yank := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme-native/yank?version=2.0.0"
		if a := e.st.Do(e.r, http.MethodDelete, yank, e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the unyank: %d %s", a.Status, a.Body)
		}
		if after := string(e.get(e.tokC, "info/acme-native").Body); after != before {
			t.Fatalf("info after the unyank:\n got %q\nwant %q", after, before)
		}
	})

	t.Run("a reserved name in another spelling", func(t *testing.T) {
		e := e.at(t)
		e.st.Reserve(e.r, e.admin, release, "KitCore", "user:bob")
		kit := gemtest.Gem(gemtest.Spec{Name: "kitcore", Version: "1.0.0"})
		status(t, e.pushTo(release, e.tokA, kit), http.StatusForbidden, "name_reserved")
		status(t, e.pushTo(release, e.tokB, kit), http.StatusOK, "")
	})

	t.Run("a name assigned in another spelling", func(t *testing.T) {
		e := e.at(t)
		owners := "/api/v1/projects/" + project + "/repositories/" + release + "/packages/kitpre/owners"
		if a := e.st.Do(e.r, http.MethodPost, owners, e.admin, map[string]any{"owner": "user:bob"}); a.Status != http.StatusCreated {
			t.Fatalf("the assignment: %d %s", a.Status, a.Body)
		}
		// The effective read of the name as it is not claimed yet shows the other spelling's owners to who may read that one (R-AUTHZ-024).
		for _, c := range []struct{ who, token, want string }{
			{"rita, who holds policies:read", e.admin, "claimed [user:bob] alice:not-owner bob:owner"},
			{"carol, who reads kitpre", e.tokC, "claimed [user:bob] alice:not-owner bob:owner"},
			{"kim, who reads Kit* alone", e.tokK, "claimed [] alice:null bob:null"},
		} {
			if got := e.effective(release, "KitPre", c.token, "alice", "bob"); got != c.want {
				t.Errorf("%s is shown %q, want %q", c.who, got, c.want)
			}
		}
		status(t, e.pushTo(release, e.tokA, gemtest.Gem(gemtest.Spec{Name: "KitPre", Version: "1.0.0"})), http.StatusForbidden, "package_owned_by_other_owner")
		for _, v := range []string{"1.0.0", "1.1.0"} {
			status(t, e.pushTo(release, e.tokB, gemtest.Gem(gemtest.Spec{Name: "KitPre", Version: v})), http.StatusOK, "")
		}
	})

	t.Run("R-AUTHZ-018 a restore asks for the owners of the name in another spelling", func(t *testing.T) {
		e := e.at(t)
		kit := gemtest.Spec{Name: "KitPre", Version: "1.0.0"}
		item := "/api/v1/projects/" + project + "/repositories/" + release + "/items?path=" + gemtest.Path(kit)
		status(t, e.st.Do(e.r, http.MethodDelete, item, e.tokA, nil), http.StatusForbidden, "")
		status(t, e.st.Do(e.r, http.MethodDelete, item, e.admin, nil), http.StatusNoContent, "")
		op := e.st.Text(`SELECT i.trash_operation::text FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, release, gemtest.Path(kit))
		for _, c := range []struct{ who, token, says, state string }{
			{"alice, who is no owner of kitpre", e.tokA, "package_owned_by_other_owner", "trashed"},
			{"who manages the repository", e.admin, `"restored":1`, "live"},
		} {
			a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", c.token, map[string]any{"operationId": op})
			if s := e.fileState(release, kit); a.Status != http.StatusOK || !strings.Contains(string(a.Body), c.says) || s != c.state {
				t.Errorf("%s: %d %s, the file is %q, want it %q", c.who, a.Status, a.Body, s, c.state)
			}
		}
	})

	t.Run("a reservation of a name that is owned in another spelling", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			pattern, owner string
			warned         bool
		}{{"KITPRE", "user:alice", true}, {"KITP*", "user:alice", true}, {"KITPRE", "user:bob", false}} {
			if got := e.st.Reserve(e.r, e.admin, release, c.pattern, c.owner); strings.Contains(got, "reservation_names_owned") != c.warned {
				t.Errorf("%s reserved for %s: %s, want the warning: %t", c.pattern, c.owner, got, c.warned)
			}
		}
	})

	t.Run("signin and owners", func(t *testing.T) {
		e := e.at(t)
		for _, tok := range []string{e.tokA, e.tokC} {
			a := e.send(http.MethodPost, base+"api/v1/api_key", tok, bare, nil)
			status(t, a, http.StatusForbidden, "forbidden")
			if !strings.Contains(string(a.Body), "user-settings/tokens and set it as GEM_HOST_API_KEY, or write it to ~/.gem/credentials for ") {
				t.Fatalf("signin: %q", a.Body)
			}
		}
		pub := "/api/rubygems/" + project + "/" + public + "/"
		status(t, e.send(http.MethodPost, pub+"api/v1/api_key", "", bare, nil), http.StatusForbidden, "forbidden")
		for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
			for _, p := range []string{"api/v1/gems/zeta/owners", "api/v1/gems/nothing-here/owners.json"} {
				a := e.send(m, base+p, e.tokA, bare, nil)
				status(t, a, http.StatusForbidden, "forbidden")
				if !strings.Contains(string(a.Body), "Owners are the repository's members: ") ||
					!strings.Contains(string(a.Body), "/repositories/"+repo+"/details") {
					t.Fatalf("%s %s: %q", m, p, a.Body)
				}
			}
		}
		status(t, e.send(http.MethodGet, pub+"api/v1/gems/zeta/owners.yaml", "", bare, nil), http.StatusForbidden, "forbidden")
	})
}
