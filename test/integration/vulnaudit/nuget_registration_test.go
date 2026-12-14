//go:build integration

package vulnaudit

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/textproto"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// nupkgOf builds the smallest package archive a push accepts: the .nuspec and nothing else.
func nupkgOf(t *testing.T, id, version string) []byte {
	t.Helper()
	nuspec := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata><id>%s</id><version>%s</version><authors>Acme</authors><description>d</description></metadata></package>`,
		id, version)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(id + ".nuspec")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(nuspec))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pushNuGet sends the package as NuGet clients do, PUT v3/package with a multipart body.
func (e *env) pushNuGet(r *testenv.Replica, repo string, pkg []byte) {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="package"; filename="package"`)
	h.Set("Content-Type", "application/octet-stream")
	part, err := mw.CreatePart(h)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = part.Write(pkg)
	if err := mw.Close(); err != nil {
		e.t.Fatal(err)
	}
	if ans := e.st.Do(r, "PUT", "/api/nuget/it/"+repo+"/v3/package", e.tokAdmin, body.Bytes(), "Content-Type", mw.FormDataContentType()); ans.Status != 201 {
		e.t.Fatalf("push: %d %s", ans.Status, ans.Body)
	}
}

// registrationLeaves returns the versions and vulnerabilities of the catalog entries of an ID's registration index.
func (e *env) registrationLeaves(r *testenv.Replica, repo, lowerID string) map[string][]regVuln {
	e.t.Helper()
	x := e.get(r, repo, "v3/registration/"+lowerID+"/index.json", e.tokAdmin)
	if x.Status != 200 {
		e.t.Fatalf("%s: %d %s", repo, x.Status, x.Body)
	}
	var doc struct {
		Items []struct {
			Items []struct {
				CatalogEntry struct {
					Version         string    `json:"version"`
					Vulnerabilities []regVuln `json:"vulnerabilities"`
				} `json:"catalogEntry"`
			} `json:"items"`
		} `json:"items"`
	}
	if err := json.Unmarshal(x.Body, &doc); err != nil {
		e.t.Fatalf("%s: %v %s", repo, err, x.Body)
	}
	out := map[string][]regVuln{}
	for _, p := range doc.Items {
		for _, l := range p.Items {
			out[l.CatalogEntry.Version] = l.CatalogEntry.Vulnerabilities
		}
	}
	return out
}

type regVuln struct {
	AdvisoryURL string `json:"advisoryUrl"`
	Severity    string `json:"severity"`
}

// TestR_VULN_032_ALocalRegistrationLeafListsTheAdvisory: in a local repository that declares to hold public packages
// (matchPublicAdvisories: always), the catalog entry of a pushed version inside an advisory's range lists it with its address and
// severity "2" for high, and the version past the fix lists none. In nuget-local the push claims the name, which makes it internal
// there (R-VULN-010): its entry lists none.
func TestR_VULN_032_ALocalRegistrationLeafListsTheAdvisory(t *testing.T) {
	e := newEnv(t)
	const vendored = "nuget-vendored"
	e.st.Repository(vendored, "local", "nuget", `{"vulnerabilities":{"matchPublicAdvisories":"always"}}`)
	e.seedNuGet()
	a := e.replica("web-a")
	e.pushNuGet(a, vendored, nupkgOf(t, "Newtonsoft.Json", "13.0.2"))
	e.pushNuGet(a, vendored, nupkgOf(t, "Newtonsoft.Json", "13.0.3"))
	e.pushNuGet(a, nugetLocal, nupkgOf(t, "Newtonsoft.Json", "13.0.2"))

	want := regVuln{AdvisoryURL: "https://github.com/advisories/GHSA-aaaa-aaaa-0101", Severity: "2"}
	got := e.registrationLeaves(a, vendored, "newtonsoft.json")
	if v := got["13.0.2"]; len(v) != 1 || v[0] != want {
		t.Errorf("%s: 13.0.2 lists %+v, want %+v", vendored, v, want)
	}
	if v, ok := got["13.0.3"]; !ok || len(v) != 0 {
		t.Errorf("%s: 13.0.3 (listed %v) lists %+v, want none", vendored, ok, v)
	}
	if v, ok := e.registrationLeaves(a, nugetLocal, "newtonsoft.json")["13.0.2"]; !ok || len(v) != 0 {
		t.Errorf("%s: the claimed name's 13.0.2 (listed %v) lists %+v, want none", nugetLocal, ok, v)
	}
}
