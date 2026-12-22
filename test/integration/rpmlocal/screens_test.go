//go:build integration

package rpmlocal

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts: the client setup offers the roots the repository's index holds, names the
// one asked for and refuses a folder outside the grammar (Q-RPM-72); a version's details carry the facts its upload stored, read by
// the query of the version screens: the licence, the requirements and the architectures of its two files (Q-RPM-74). What the unit
// tests show with a stub of the index state and of the store, here through PostgreSQL. One installation, two packages of a few hundred
// bytes, six requests.
func TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts(t *testing.T) {
	e := newEnv(t)
	spec := func(arch string) rpmtest.Spec {
		return rpmtest.Spec{
			Name: "facts", Version: "2.0", Release: "1.el10", Arch: arch, Summary: "facts of a version", License: "MIT",
			Requires: []rpmtest.Dependency{{Name: "libc.so.6"}},
		}
	}
	status(t, e.put(e.tokA, "el10/x86_64/facts-2.0-1.el10.x86_64.rpm", rpmtest.Build(spec("x86_64"))), http.StatusCreated, "")
	status(t, e.put(e.tokA, "el10/aarch64/facts-2.0-1.el10.aarch64.rpm", rpmtest.Build(spec("aarch64"))), http.StatusCreated, "")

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
			Metadata struct {
				Architectures []string
				Requires      []struct{ Name string }
			}
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &v) != nil {
			t.Fatalf("the version: %d %s", a.Status, a.Body)
		}
		if !slices.Equal(v.Licenses, []string{"MIT"}) || len(v.Metadata.Architectures) != 2 ||
			!slices.ContainsFunc(v.Metadata.Requires, func(r struct{ Name string }) bool { return r.Name == "libc.so.6" }) {
			t.Fatalf("the version's facts: %s", a.Body)
		}
	})
}
