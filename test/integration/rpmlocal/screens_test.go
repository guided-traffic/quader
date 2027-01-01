//go:build integration

package rpmlocal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts: the client setup offers the roots the repository's index holds, names the
// one asked for and refuses a folder outside the grammar (Q-RPM-72); a version's details carry the facts its upload stored, read by
// the query of the version screens: the licence, the requirements and the architectures of its two files (Q-RPM-74). What the unit
// tests show with a stub of the index state and of the store, here through PostgreSQL; and the scripts of its files (R-RPM-8530), which the
// source package beside them, that carries none, does not hold back, and which a caller who does not read the version is refused as the
// version is. One installation, three packages of a few hundred bytes, fifteen requests.
func TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts(t *testing.T) {
	e := newEnv(t)
	spec := func(arch string) rpmtest.Spec {
		s := rpmtest.Spec{
			Name: "facts", Version: "2.0", Release: "1.el10", Arch: arch, Summary: "facts of a version", License: "MIT",
			Requires:   []rpmtest.Dependency{{Name: "libc.so.6"}},
			Scriptlets: []rpmtest.Scriptlet{{Name: "%post", Program: []string{"/sbin/ldconfig"}}},
			Triggers: []rpmtest.Trigger{{
				Name: "%triggerin", Program: "/bin/sh", Body: "echo\u202e zlib\n", Watches: []rpmtest.Dependency{{Name: "zlib", Flags: 0x02, Version: "1.3"}},
				Flags: 1, // rpm expands the macros in it
			}},
		}
		if arch == "src" {
			s.Source, s.Scriptlets, s.Triggers = true, nil, nil
		}
		return s
	}
	status(t, e.put(e.tokA, "el10/x86_64/facts-2.0-1.el10.x86_64.rpm", rpmtest.Build(spec("x86_64"))), http.StatusCreated, "")
	status(t, e.put(e.tokA, "el10/aarch64/facts-2.0-1.el10.aarch64.rpm", rpmtest.Build(spec("aarch64"))), http.StatusCreated, "")
	status(t, e.put(e.tokA, "el10/src/facts-2.0-1.el10.src.rpm", rpmtest.Build(spec("src"))), http.StatusCreated, "")

	setup := "/api/v1/projects/" + project + "/repositories/" + repo + "/client-setup?client=dnf"
	t.Run("the setup offers the index's roots and names the one asked for", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodGet, setup+"&root="+url.QueryEscape("el10/aarch64"), e.tokC, nil)
		var ans struct {
			Root  string
			Roots []string
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &ans) != nil {
			t.Fatalf("the setup: %d %s", a.Status, a.Body)
		}
		if ans.Root != "el10/aarch64" || !slices.Contains(ans.Roots, "el10/x86_64") || !slices.Contains(ans.Roots, "el10/aarch64") {
			t.Fatalf("root %q, roots %v", ans.Root, ans.Roots)
		}
		if a := e.st.Do(e.r, http.MethodGet, setup+"&root="+url.QueryEscape("el10/../x"), e.tokC, nil); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("a folder outside the grammar: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a version's details carry its stored facts", func(t *testing.T) {
		e := e.at(t)
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/lookup?format=rpm&name=facts", e.tokC, nil)
		id, _ := l.JSON(t)["id"].(string)
		if l.Status != http.StatusOK || id == "" {
			t.Fatalf("the lookup: %d %s", l.Status, l.Body)
		}
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+id+"/versions/2.0-1.el10", e.tokC, nil)
		var v struct {
			Licenses []string
			Runs     json.RawMessage
			Metadata struct {
				Architectures []string
				Requires      []struct{ Name string }
			}
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &v) != nil {
			t.Fatalf("the version: %d %s", a.Status, a.Body)
		}
		if !slices.Equal(v.Licenses, []string{"MIT"}) || len(v.Metadata.Architectures) != 3 ||
			!slices.ContainsFunc(v.Metadata.Requires, func(r struct{ Name string }) bool { return r.Name == "libc.so.6" }) {
			t.Fatalf("the version's facts: %s", a.Body)
		}
		if got := string(v.Runs); got != `[{"kind":"scriptlets","names":["%post","%triggerin -- zlib"]}]` {
			t.Errorf("the version runs %s", got)
		}
		s := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+id+"/versions/2.0-1.el10/scripts", e.tokC, nil).JSON(t)
		b, err := json.Marshal(map[string]any{"files": s["files"], "file": s["file"], "state": s["state"], "items": s["items"]})
		if err != nil {
			t.Fatal(err)
		}
		if got := string(b); got != `{"file":"el10/aarch64/facts-2.0-1.el10.aarch64.rpm","files":[`+
			`{"label":"aarch64","path":"el10/aarch64/facts-2.0-1.el10.aarch64.rpm"},{"label":"x86_64","path":"el10/x86_64/facts-2.0-1.el10.x86_64.rpm"}],"items":[`+
			`{"bidi":0,"controls":0,"interpreter":"/sbin/ldconfig","kind":"text","lines":0,"name":"%post","size":0,"text":""},`+
			`{"bidi":1,"controls":0,"interpreter":"/bin/sh","kind":"text","lines":1,"name":"%triggerin -- zlib \u003c 1.3","rewritten":true,"size":13,"text":"echo zlib\n"}],"state":"read"}` {
			t.Errorf("the scripts are %s", got)
		}
	})

	t.Run("who does not read the version does not read its scripts", func(t *testing.T) {
		e := e.at(t)
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/lookup?format=rpm&name=facts", e.tokC, nil)
		id, _ := l.JSON(t)["id"].(string)
		page := "/api/v1/packages/" + id + "/versions/2.0-1.el10"
		// Nina reads the package hello of the repository alone; a caller without credentials is asked for them, whatever the address names.
		for who, c := range map[string]struct{ token, status string }{"another package's reader": {e.tokN, "404"}, "nobody": {"", "401"}} {
			told := func(path string) string {
				a := e.st.Do(e.r, http.MethodGet, path, c.token, nil)
				p := a.JSON(t)
				return fmt.Sprint(a.Status, p["type"], p["title"], p["status"], p["code"], p["detail"], p["errors"])
			}
			want := told(page)
			if got := told(page + "/scripts"); got != want || !strings.HasPrefix(want, c.status) {
				t.Errorf("%s is told %s of the scripts, %s of the version", who, got, want)
			}
			file := page + "/scripts?file=" + url.QueryEscape("el10/x86_64/facts-2.0-1.el10.x86_64.rpm")
			if got := told(file); got != want {
				t.Errorf("%s is told %s of a file's scripts, %s of the version", who, got, want)
			}
		}
	})
}
