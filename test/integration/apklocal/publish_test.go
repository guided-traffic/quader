//go:build integration

package apklocal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// TestR_APK_013_R_APK_014_R_APK_022_AnUploadDeleteRestoreAndTheVersionPage: an anonymous upload is challenged and a reader's refused; Alpine's noarch libjpeg and
// a built package are stored with their rows and properties and read back; the same bytes again answer 200, other bytes 409
// apk_package_exists, a package whose datahash does not match 422 with nothing stored; the deploy through /files/ is the upload; a
// delete trashes the file, its row and its version, the restore brings all three back, and the purge drops the row so the name and
// version take other bytes (R-APK-013, R-APK-014, Q-APK-10); the version page reads the rows and the search finds an origin and a
// description (R-APK-022), and names the scripts apk runs (R-APK-11560). The indexes that drop and list the package are index_test.go's. One
// installation, about twenty requests of packages below 1.3 KB.
func TestR_APK_013_R_APK_014_R_APK_022_AnUploadDeleteRestoreAndTheVersionPage(t *testing.T) {
	e := newEnv(t)
	libjpeg, err := os.ReadFile("../../../internal/formats/apk/apkfile/testdata/libjpeg-9f-r0.apk")
	if err != nil {
		t.Fatal(err)
	}
	const dir = "v3.25/main/x86_64/"
	foo := apktest.Build(apktest.Spec{
		Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Origin: "foo", Info: []string{"triggers = /usr/lib/foo"},
		Scripts: []apktest.Script{{Name: ".trigger", Body: "true\n"}, {Name: ".post-install", Body: "echo ready\n"}},
	})

	t.Run("an anonymous upload is challenged, a reader's refused", func(t *testing.T) {
		e := e.at(t)
		a := e.put("", dir+"libjpeg-9f-r0.apk", libjpeg)
		status(t, a, http.StatusUnauthorized, "")
		status(t, e.put(e.tokC, dir+"libjpeg-9f-r0.apk", libjpeg), http.StatusForbidden, "")
	})

	t.Run("packages are stored with their rows and properties", func(t *testing.T) {
		e := e.at(t)
		a := e.put(e.tokA, dir+"libjpeg-9f-r0.apk", libjpeg)
		status(t, a, http.StatusCreated, "")
		var ans struct{ Path, Name, Version, Arch, Format, Checksum string }
		if err := json.Unmarshal(a.Body, &ans); err != nil || ans.Arch != "noarch" || ans.Format != "v2" || ans.Checksum != "Q13VUldBUyZjwWS1gQKnAhPvkOhZg=" {
			t.Fatalf("the answer is %s", a.Body)
		}
		status(t, e.put(e.tokA, dir+"libfoo-1.0-r0.apk", foo), http.StatusCreated, "")
		if n := e.rows("a.dir = $2 AND a.state = 'live' AND a.format = 'v2' AND octet_length(a.identity) = 20", strings.TrimSuffix(dir, "/")); n != 2 {
			t.Fatalf("%d live rows in %s, want 2", n, dir)
		}
		if n := e.rows("a.name = 'libjpeg' AND a.package_arch = 'noarch' AND a.arch = 'x86_64'"); n != 1 {
			t.Fatalf("the noarch package's row: %d", n)
		}
		props := e.st.Text(`SELECT string_agg(p.key || '=' || p.value, ',' ORDER BY p.key) FROM item_properties p JOIN items i ON i.id = p.item_id
			JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, dir+"libfoo-1.0-r0.apk")
		if props != "apk.arch=x86_64,apk.name=libfoo,apk.origin=foo,apk.path=v3.25/main,apk.version=1.0-r0" {
			t.Fatalf("the properties are %s", props)
		}
		a = e.get(e.tokC, dir+"libfoo-1.0-r0.apk")
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, foo) || a.Header.Get("Content-Type") != "application/vnd.apk" {
			t.Fatalf("the read: %d %s", a.Status, a.Header.Get("Content-Type"))
		}
	})

	t.Run("a maintainer in Latin-1 is stored with U+FFFD", func(t *testing.T) {
		e := e.at(t)
		old := apktest.Build(apktest.Spec{Name: "libold", Version: "1.0-r0", Arch: "x86_64", Info: []string{"maintainer = Ren\xe9\x00 <r@example.com>"}})
		status(t, e.put(e.tokA, dir+"libold-1.0-r0.apk", old), http.StatusCreated, "")
		if n := e.rows("a.name = 'libold' AND a.maintainer = $2", "Ren\uFFFD\uFFFD <r@example.com>"); n != 1 {
			t.Fatalf("%d rows hold the cleaned maintainer, want 1", n)
		}
		if a := e.get(e.tokC, dir+"libold-1.0-r0.apk"); a.Status != http.StatusOK || !bytes.Equal(a.Body, old) {
			t.Fatalf("the read: %d", a.Status)
		}
	})

	t.Run("a package is stored once per directory", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, dir+"libfoo-1.0-r0.apk", foo), http.StatusOK, "")
		other := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Data: "other bytes\n"})
		status(t, e.put(e.tokA, dir+"libfoo-1.0-r0.apk", other), http.StatusConflict, "apk_package_exists")
		bad := apktest.Build(apktest.Spec{Name: "libbad", Version: "1.0-r0", Arch: "x86_64", DataHash: strings.Repeat("ab", 32)})
		status(t, e.put(e.tokA, dir+"libbad-1.0-r0.apk", bad), http.StatusUnprocessableEntity, "apk_package_invalid")
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path LIKE '%libbad%'`, repo); n != 0 {
			t.Fatalf("a refused package left %d items", n)
		}
	})

	t.Run("the deploy through /files/ is the upload", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodPut, files+"v3.25/main/aarch64/libfoo-1.0-r0.apk", e.tokA, apktest.Package("libfoo", "1.0-r0", "aarch64"))
		status(t, a, http.StatusCreated, "")
		if n := e.rows("a.name = 'libfoo' AND a.version = '1.0-r0' AND a.state = 'live'"); n != 2 {
			t.Fatalf("libfoo 1.0-r0 has %d files, want 2", n)
		}
	})

	t.Run("R-APK-021 the setup names the directories of the packages", func(t *testing.T) {
		e := e.at(t)
		setup := func() string {
			t.Helper()
			a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/client-setup?client=apk&credentials=none", e.tokC, nil)
			if a.Status != http.StatusOK {
				t.Fatalf("the client setup: %d %s", a.Status, a.Body)
			}
			return string(a.Body)
		}
		const release, own = `/etc/alpine-release)/main`, `platform/tools`
		if out := setup(); strings.Count(out, "line=") != 1 || !strings.Contains(out, release) {
			t.Errorf("with v3.25/main alone the setup is %s", out)
		}
		status(t, e.put(e.tokA, own+"/x86_64/acme-tool-1.0-r0.apk", apktest.Package("acme-tool", "1.0-r0", "x86_64")), http.StatusCreated, "")
		if out := setup(); strings.Count(out, "line=") != 2 || !strings.Contains(out, release) || !strings.Contains(out, own) {
			t.Errorf("with a package in %s the setup is %s", own, out)
		}
	})

	t.Run("the version page reads its rows, and the search finds an origin and a description", func(t *testing.T) {
		e := e.at(t)
		// The version page of R-APK-022: libfoo 1.0-r0 lies in two architecture directories, libjpeg names what Alpine's .PKGINFO says.
		foo := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("apk", "libfoo"))+"/versions/1.0-r0", e.tokC, nil)
		if foo.Status != http.StatusOK {
			t.Fatalf("the version libfoo 1.0-r0: %d %s", foo.Status, foo.Body)
		}
		md, _ := foo.JSON(t)["metadata"].(map[string]any)
		files, _ := md["files"].([]any)
		var dirs []string
		for _, f := range files {
			dirs = append(dirs, f.(map[string]any)["directory"].(string))
		}
		slices.Sort(dirs)
		if !slices.Equal(dirs, []string{"v3.25/main/aarch64", "v3.25/main/x86_64"}) {
			t.Errorf("libfoo's directories %v", dirs)
		}
		// The build for x86_64 alone names an origin, so its file does and the version does not; the home page is both files' (Q-APK-37451).
		for _, f := range files {
			f := f.(map[string]any)
			if want := map[string]any{"v3.25/main/aarch64": nil, "v3.25/main/x86_64": "foo"}[f["directory"].(string)]; f["origin"] != want || f["homepage"] != nil {
				t.Errorf("%v names the origin %v and the home page %v", f["directory"], f["origin"], f["homepage"])
			}
		}
		if md["origin"] != nil || md["homepage"] != "https://example.com/libfoo" {
			t.Errorf("libfoo's metadata: %v", md)
		}
		// What apk runs of a version (R-APK-11560): the scripts of the build for x86_64, whose file is asked for by its path, since the other
		// architecture's comes first and has none; libjpeg has none in any file.
		if b, err := json.Marshal(foo.JSON(t)["runs"]); err != nil || string(b) != `[{"kind":"install-scripts","names":["post-install","trigger"]}]` {
			t.Errorf("libfoo runs %s, %v", b, err)
		}
		s := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("apk", "libfoo"))+"/versions/1.0-r0/scripts?file="+url.QueryEscape(dir+"libfoo-1.0-r0.apk"), e.tokC, nil).JSON(t)
		if b, err := json.Marshal(map[string]any{"files": s["files"], "state": s["state"], "items": s["items"]}); err != nil || string(b) != `{"files":[`+
			`{"label":"aarch64","path":"v3.25/main/aarch64/libfoo-1.0-r0.apk"},{"label":"x86_64","path":"v3.25/main/x86_64/libfoo-1.0-r0.apk"}],"items":[`+
			`{"bidi":0,"controls":0,"interpreter":"","kind":"text","lines":1,"name":"post-install","size":11,"text":"echo ready\n"},`+
			`{"bidi":0,"controls":0,"interpreter":"","kind":"text","lines":1,"name":"trigger -- /usr/lib/foo","size":5,"text":"true\n"}],"state":"read"}` {
			t.Errorf("libfoo's scripts are %s, %v", b, err)
		}
		jpeg := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("apk", "libjpeg"))+"/versions/9f-r0", e.tokC, nil).JSON(t)
		md, _ = jpeg["metadata"].(map[string]any)
		files, _ = md["files"].([]any)
		if len(files) != 1 || files[0].(map[string]any)["identity"] != "Q13VUldBUyZjwWS1gQKnAhPvkOhZg=" || md["origin"] != "jpeg" || md["homepage"] != "https://www.ijg.org/" ||
			md["maintainer"] != "Natanael Copa <ncopa@alpinelinux.org>" || !strings.Contains(fmt.Sprint(md["depends"]), "libjpeg-turbo") {
			t.Errorf("libjpeg's metadata: %v", md)
		}
		if runs, ok := jpeg["runs"].([]any); !ok || len(runs) != 0 {
			t.Errorf("libjpeg runs %v, want nothing", jpeg["runs"])
		}
		if lic := fmt.Sprint(jpeg["licenses"]); lic != "[Public Domain]" {
			t.Errorf("libjpeg's licences: %s", lic)
		}
		// The search: an origin is a keyword, a word of the description a text (R-APK-022, Q-APK-56).
		for q, want := range map[string]string{"keyword=jpeg": `"name":"libjpeg"`, "q=Wrapper": `"name":"libjpeg"`, "keyword=foo": `"name":"libfoo"`} {
			list := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=apk&"+q, e.tokC, nil)
			if list.Status != http.StatusOK || !strings.Contains(string(list.Body), want) {
				t.Errorf("%s: %d %s", q, list.Status, list.Body)
			}
		}
	})

	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="

	t.Run("a delete trashes the file, its row and its version; the restore brings them back", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(dir+"libjpeg-9f-r0.apk"), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		status(t, e.get(e.tokC, dir+"libjpeg-9f-r0.apk"), http.StatusNotFound, "")
		if e.rows("a.name = 'libjpeg' AND a.state = 'trashed'") != 1 || e.versions() != 0 {
			t.Fatalf("after the delete: %d trashed rows, %d live versions", e.rows("a.name = 'libjpeg' AND a.state = 'trashed'"), e.versions())
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK ||
			!strings.Contains(string(a.Body), `"restored":1`) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		status(t, e.get(e.tokC, dir+"libjpeg-9f-r0.apk"), http.StatusOK, "")
		if e.rows("a.name = 'libjpeg' AND a.state = 'live'") != 1 || e.versions() != 1 {
			t.Fatalf("after the restore: %d live rows, %d live versions", e.rows("a.name = 'libjpeg' AND a.state = 'live'"), e.versions())
		}
	})

	t.Run("a purged package's name and version take other bytes", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(dir+"libjpeg-9f-r0.apk"), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+e.operation(), e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the purge: %d %s", a.Status, a.Body)
		}
		if n := e.rows("a.name = 'libjpeg'"); n != 0 {
			t.Fatalf("%d rows of the purged package", n)
		}
		rebuilt := apktest.Build(apktest.Spec{Name: "libjpeg", Version: "9f-r0", Arch: "noarch", Data: "rebuilt\n"})
		status(t, e.put(e.tokA, dir+"libjpeg-9f-r0.apk", rebuilt), http.StatusCreated, "")
	})
}
