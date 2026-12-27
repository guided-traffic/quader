//go:build integration

package vsxlocal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// The bodies code-server 4.151.0 sent in the run of VSX-1: the install query (flags 950), the query of a pinned version (flags 439) and the
// search of the extensions view.
const (
	installBody = `{"filters":[{"criteria":[{"filterType":7,"value":"%s"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":1,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	pinnedBody = `{"filters":[{"criteria":[{"filterType":7,"value":"%s"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":1,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":439}`
	searchBody = `{"filters":[{"criteria":[{"filterType":8,"value":"Microsoft.VisualStudio.Code"},{"filterType":10,"value":"%s"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":50,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	uuidBody = `{"filters":[{"criteria":[{"filterType":4,"value":"%s"},{"filterType":4,"value":"5f8e1f42-0000-4000-8000-000000000001"},` +
		`{"filterType":8,"value":"Microsoft.VisualStudio.Code"}],"pageNumber":1,"pageSize":2}],"assetTypes":[],"flags":950}`
)

// query posts a body to the gallery's query of a repository and answers the extensions as "<id> <version>@<platform>,…", the total and the
// asset types of the first version.
func (e *env) query(key, token, body string) (named []string, total int, assets []string) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, at(key, "vscode/gallery/extensionquery"), token, []byte(body), "Accept", "application/json;api-version=3.0-preview.1")
	var out struct {
		Results []struct {
			Extensions []struct {
				ExtensionName string
				Publisher     struct{ PublisherName string }
				Versions      []struct {
					Version, TargetPlatform string
					Files                   []struct{ AssetType string }
				}
			}
			ResultMetadata []struct{ MetadataItems []struct{ Count int } }
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || len(out.Results) != 1 {
		e.t.Fatalf("the query answered %d %.400s", a.Status, a.Body)
	}
	for i, x := range out.Results[0].Extensions {
		var vs []string
		for _, v := range x.Versions {
			vs = append(vs, v.Version+"@"+v.TargetPlatform)
		}
		named = append(named, x.Publisher.PublisherName+"."+x.ExtensionName+" "+strings.Join(vs, ","))
		if i == 0 {
			for _, f := range x.Versions[0].Files {
				assets = append(assets, f.AssetType)
			}
		}
	}
	return named, out.Results[0].ResultMetadata[0].MetadataItems[0].Count, assets
}

func body(format, value string) string { return strings.Replace(format, "%s", value, 1) }

// TestR_VSX_030_R_AUTHZ_034_WhatALocalRepositoryServes: the install, the pinned query, an update check by UUID with a foreign one left out and a search
// as code-server sends them; the search by the description, a tag, the category and a platform in the spec's order with the total of its
// pages; Theia's query and ovsx get's document and file; no key; the control manifest once every version of an extension carries a
// malicious finding; and of two repositories of the level internal, one with its wiki private, the readme of the first alone for a caller
// without a role, by every route that hands it out and in every list, and of both for who holds the role (Q-VSX-73). One installation,
// four extensions of one to three .vsix files.
func TestR_VSX_030_R_AUTHZ_034_WhatALocalRepositoryServes(t *testing.T) {
	e := newEnv(t)
	plain := func(id, v string) vsxtest.Spec {
		ns, name, _ := strings.Cut(id, ".")
		return vsxtest.Spec{Namespace: ns, Name: name, Version: v}
	}
	about := plain("zeta.about", "0.1.0")
	about.Description = "Works with acme.hello."
	e.publish(repo, hello("1.0.0", ""), hello("1.1.0", ""), hello("1.1.0", "linux-x64"), plain("acme.hello-extra", "0.1.0"), about, plain("other.tool", "0.1.0"))

	t.Run("the gallery as code-server asks it", func(t *testing.T) {
		e := e.at(t)
		got, _, assets := e.query(repo, e.carol, body(installBody, "acme.hello"))
		if !slices.Equal(got, []string{"acme.hello 1.1.0@universal,1.1.0@linux-x64"}) {
			t.Errorf("the install query names %v", got)
		}
		if !slices.Contains(assets, "Microsoft.VisualStudio.Services.Content.Details") || slices.Contains(assets, "Microsoft.VisualStudio.Services.VsixSignature") {
			t.Errorf("assets %v", assets)
		}
		if got, _, _ := e.query(repo, e.carol, body(pinnedBody, "acme.hello")); !slices.Equal(got, []string{"acme.hello 1.1.0@universal,1.1.0@linux-x64,1.0.0@universal"}) {
			t.Errorf("the pinned query names %v", got)
		}
		own := names.ExtensionUUID(names.ID{Namespace: "acme", Name: "hello"})
		if got, _, _ := e.query(repo, e.carol, body(uuidBody, own)); !slices.Equal(got, []string{"acme.hello 1.1.0@universal,1.1.0@linux-x64"}) {
			t.Errorf("the update check names %v", got)
		}
		asset := e.get(repo, "vscode/asset/acme/hello/1.1.0/Microsoft.VisualStudio.Services.VSIXPackage?targetPlatform=linux-x64", e.carol)
		if asset.Status != http.StatusOK || !bytes.Equal(asset.Body, vsxtest.VSIX(hello("1.1.0", "linux-x64"))) {
			t.Errorf("the .vsix asset: %d, %d bytes", asset.Status, len(asset.Body))
		}
	})

	t.Run("the searches", func(t *testing.T) {
		e := e.at(t)
		got, total, _ := e.query(repo, e.carol, body(searchBody, "Acme.Hello"))
		if want := []string{"acme.hello 1.1.0@universal,1.1.0@linux-x64", "acme.hello-extra 0.1.0@universal", "zeta.about 0.1.0@universal"}; !slices.Equal(got, want) || total != 3 {
			t.Errorf("the search names %v of %d, want %v", got, total, want)
		}
		for q, want := range map[string]string{
			"query=acme.hello&size=1&offset=1":                "3 acme.hello-extra",
			"query=GREET":                                     "1 acme.hello",
			"query=greeting":                                  "1 acme.hello",
			"category=linters":                                "1 acme.hello",
			"category=lint":                                   "0",
			"targetPlatform=linux-x64":                        "1 acme.hello",
			"sortBy=timestamp&size=2":                         "4 other.tool zeta.about",
			"sortBy=timestamp&sortOrder=asc&size=1":           "4 acme.hello",
			"sortBy=downloadCount&query=%25":                  "0",
			"sortBy=rating&size=2":                            "4 acme.hello acme.hello-extra",
			"query=acme.hello&includeAllVersions=true&size=1": "3 acme.hello",
		} {
			a := e.get(repo, "api/-/search?"+q, e.carol)
			var out struct {
				TotalSize  json.Number
				Extensions []struct{ Namespace, Name string }
			}
			if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil {
				t.Fatalf("the search %s: %d %s", q, a.Status, a.Body)
			}
			got := out.TotalSize.String()
			for _, x := range out.Extensions {
				got += " " + x.Namespace + "." + x.Name
			}
			if got != want {
				t.Errorf("the search %s answers %q, want %q", q, got, want)
			}
		}
	})

	t.Run("Theia's query and ovsx get", func(t *testing.T) {
		e := e.at(t)
		a := e.get(repo, "api/v2/-/query?extensionId=acme.hello&includeAllVersions=false", e.carol)
		if a.Status != http.StatusOK || !strings.Contains(string(a.Body), at(repo, hello("1.1.0", "").VSIXPath())) {
			t.Errorf("Theia's query: %d %s", a.Status, a.Body)
		}
		var doc struct {
			Files struct{ Download, Sha256 string }
		}
		if a := e.get(repo, "api/acme/hello", e.carol); a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil || !strings.HasSuffix(doc.Files.Download, "/file/acme.hello-1.1.0.vsix") {
			t.Fatalf("ovsx get's document: %d %s", a.Status, a.Body)
		}
		var list struct {
			TotalSize int
			Versions  map[string]string
		}
		if a := e.get(repo, "api/acme/hello/versions", e.carol); a.Status != http.StatusOK || json.Unmarshal(a.Body, &list) != nil || list.TotalSize != 2 ||
			!strings.HasSuffix(list.Versions["1.0.0"], at(repo, "api/acme/hello/1.0.0")) || !strings.HasSuffix(list.Versions["1.1.0"], at(repo, "api/acme/hello/1.1.0")) {
			t.Errorf("the list of the versions: %d %s", a.Status, a.Body)
		}
		if a := e.get(repo, hello("1.1.0", "").Dir()+"acme.hello-1.1.0.sha256", e.carol); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.SHA256(vsxtest.VSIX(hello("1.1.0", "")))) {
			t.Errorf("the .sha256: %d %s", a.Status, a.Body)
		}
		e.refused(e.get(repo, "api/-/public-key/00000000-0000-4000-8000-000000000001", e.carol), "a key", http.StatusNotFound, "not_found", "")
	})

	t.Run("the control manifest names what is malicious in every version", func(t *testing.T) {
		e := e.at(t)
		find := func(version string) {
			e.st.Exec(`INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, version, advisory_id, package_id, version_id, kind, severity, severity_rank, fix_available, advisory_modified)
				SELECT gen_random_uuid(), p.repo_id, 'VSCode', p.name, v.version, 'MAL-2026-1', p.id, v.id, 'malicious', 'critical', 5, false, now()
				  FROM packages p JOIN package_versions v ON v.package_id = p.id JOIN repositories r ON r.id = p.repo_id
				 WHERE r.key = $1 AND p.name = 'acme.hello' AND v.version = $2`, repo, version)
		}
		find("1.0.0")
		if a := e.get(repo, "vscode/control", e.carol); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"malicious":[]`) {
			t.Fatalf("with one version found: %d %s", a.Status, a.Body)
		}
		find("1.1.0")
		if a := e.get(repo, "vscode/control", e.carol); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"malicious":["acme.hello"]`) ||
			!strings.Contains(string(a.Body), "/projects/"+project+"/packages/vsx/acme.hello") {
			t.Errorf("with every version found: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R_AUTHZ_034 the readme by the wiki level", func(t *testing.T) {
		e := e.at(t)
		s := hello("1.0.0", "")
		e.publish(openWiki, s)
		e.publish(closedWiki, s)
		const details = "Microsoft.VisualStudio.Services.Content.Details"
		for _, c := range []struct {
			key, token string
			reads      bool
		}{{openWiki, e.dave, true}, {closedWiki, e.dave, false}, {closedWiki, e.alice, true}} {
			want := http.StatusNotFound
			if c.reads {
				want = http.StatusOK
			}
			for _, p := range []string{
				"vscode/asset/acme/hello/1.0.0/" + details, "vscode/asset/acme/hello/1.0.0/Microsoft.VisualStudio.Code.WebResources/extension/readme.md",
				"vscode/unpkg/acme/hello/1.0.0/extension/readme.md", s.Dir() + s.FileName(".readme"),
			} {
				if a := e.get(c.key, p, c.token); a.Status != want {
					t.Errorf("%s of %s: %d, want %d", p, c.key, a.Status, want)
				}
			}
			if a := e.get(c.key, s.VSIXPath(), c.token); a.Status != http.StatusOK {
				t.Errorf("the .vsix of %s: %d", c.key, a.Status)
			}
			if a := e.get(c.key, "api/acme/hello", c.token); a.Status != http.StatusOK || strings.Contains(string(a.Body), `"readme"`) != c.reads {
				t.Errorf("the document of %s: %d %s", c.key, a.Status, a.Body)
			}
			if _, _, assets := e.query(c.key, c.token, body(installBody, "acme.hello")); slices.Contains(assets, details) != c.reads {
				t.Errorf("the gallery of %s lists %v", c.key, assets)
			}
		}
	})
}
