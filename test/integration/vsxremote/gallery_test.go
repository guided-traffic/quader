//go:build integration

package vsxremote

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// The bodies code-server 4.151.0 sent to open-vsx.org in the run of VSX-1: the install query (flags 950), the query of a version pinned
// (flags 439), and the search of the extensions view; an update check names its extensions by UUID and by name in one filter.
const (
	installBody = `{"filters":[{"criteria":[{"filterType":7,"value":"%s"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":1,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
	pinnedBody = `{"filters":[{"criteria":[{"filterType":7,"value":"%s"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":1,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":439}`
	searchBody = `{"filters":[{"criteria":[{"filterType":8,"value":"Microsoft.VisualStudio.Code"},{"filterType":10,"value":"%s"},` +
		`{"filterType":12,"value":"4096"}],"pageNumber":1,"pageSize":50,"sortBy":0,"sortOrder":0}],"assetTypes":[],"flags":950}`
)

// answer is the part of the gallery's answer the tests read.
type answer struct {
	Results []struct {
		Extensions []struct {
			ExtensionID   string `json:"extensionId"`
			ExtensionName string `json:"extensionName"`
			Publisher     struct {
				PublisherName string `json:"publisherName"`
			} `json:"publisher"`
			Versions []struct {
				Version        string `json:"version"`
				TargetPlatform string `json:"targetPlatform"`
				AssetURI       string `json:"assetUri"`
				Files          []struct {
					AssetType string `json:"assetType"`
					Source    string `json:"source"`
				} `json:"files"`
			} `json:"versions"`
		} `json:"extensions"`
		ResultMetadata []struct {
			MetadataItems []struct {
				Count int `json:"count"`
			} `json:"metadataItems"`
		} `json:"resultMetadata"`
	} `json:"results"`
}

// query posts a body to the gallery's query of the remote as alice.
func (e *env) query(body string) (answer, testenv.Answer) {
	e.t.Helper()
	return e.queryIn(remote, body)
}

// queryIn posts a body to the gallery's query of a repository as alice.
func (e *env) queryIn(repo, body string) (answer, testenv.Answer) {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodPost, "/api/vsx/"+project+"/"+repo+"/vscode/gallery/extensionquery", e.alice, []byte(body),
		"Accept", "application/json;api-version=3.0-preview.1", "User-Agent", "VSCode 1.151.0 (code-server)")
	var out answer
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &out) != nil || len(out.Results) != 1 {
		e.t.Fatalf("the query answered %d %.400s", a.Status, a.Body)
	}
	if strings.Contains(string(a.Body), vsxstub.Host) {
		e.t.Errorf("the answer names the upstream: %.400s", a.Body)
	}
	return out, a
}

// named are the extensions of an answer as <id> <version>@<platform>,…
func (a answer) named() []string {
	var out []string
	for _, x := range a.Results[0].Extensions {
		var vs []string
		for _, v := range x.Versions {
			vs = append(vs, v.Version+"@"+v.TargetPlatform)
		}
		out = append(out, x.Publisher.PublisherName+"."+x.ExtensionName+" "+strings.Join(vs, ","))
	}
	return out
}

func fmtBody(format, value string) string { return strings.Replace(format, "%s", value, 1) }

// Integration, area vsxremote: the gallery API as code-server asks it (R-VSX-007 to R-VSX-009), answered from the rows the remote's
// fills wrote. The stub's counts show that a fresh extension asks the upstream nothing.
func TestR_VSX_007_And_R_VSX_008_TheGalleryAnswersAsCodeServerAsks(t *testing.T) {
	e := newEnv(t)
	first := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.0.0"}
	newest := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.1.0"}
	linux := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.1.0", Platform: "linux-x64"}
	other := vsxtest.Spec{Namespace: "acme", Name: "other", Version: "0.1.0"}
	icon := []byte("\x89PNG\r\n\x1a\n-an-icon")
	e.stub.Add("hub",
		vsxstub.Version{Spec: first, Key: &e.key, Published: "2026-12-01T10:00:00Z", Readme: "# Hello\n", Icon: icon},
		vsxstub.Version{Spec: linux, Published: "2026-12-02T10:00:00Z"},
		vsxstub.Version{Spec: newest, Key: &e.key, Published: "2026-12-02T10:00:00Z"},
		vsxstub.Version{Spec: other, Published: "2026-12-01T10:00:00Z"},
	)
	own := names.ExtensionUUID(names.ID{Namespace: "acme", Name: "hello"})
	base := "/api/vsx/" + project + "/" + remote + "/vscode/asset/Acme/Hello/"

	t.Run("the install query names the newest version of each platform, with Quader's addresses and IDs", func(t *testing.T) {
		e := e.at(t)
		got, _ := e.query(fmtBody(installBody, "acme.hello"))
		if n := got.named(); !slices.Equal(n, []string{"Acme.Hello 1.1.0@universal,1.1.0@linux-x64"}) {
			t.Fatalf("named %v", n)
		}
		x := got.Results[0].Extensions[0]
		v := x.Versions[0]
		var assets []string
		for _, f := range v.Files {
			assets = append(assets, f.AssetType)
			if !strings.Contains(f.Source, base+"1.1.0/"+f.AssetType) {
				t.Errorf("the source of %s is %s", f.AssetType, f.Source)
			}
		}
		if x.ExtensionID != own || !strings.HasSuffix(v.AssetURI, base+"1.1.0") ||
			!slices.Equal(assets, []string{
				"Microsoft.VisualStudio.Code.Manifest", "Microsoft.VisualStudio.Services.VSIXPackage",
				"Microsoft.VisualStudio.Services.VsixManifest",
			}) {
			t.Errorf("extensionId %s, assetUri %s, assets %v", x.ExtensionID, v.AssetURI, assets)
		}
		if !strings.HasSuffix(x.Versions[1].Files[0].Source, "?targetPlatform=linux-x64") {
			t.Errorf("the file of linux-x64 is %s", x.Versions[1].Files[0].Source)
		}
		if n := e.asked("api/acme/hello") + e.asked("api/v2/-/query"); n != 2 {
			t.Errorf("the upstream was asked %d times for the document and the page, want 2", n)
		}
	})

	t.Run("a pinned query names every version; an update check of fresh rows asks the upstream nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.stub.Counts().Total()
		got, _ := e.query(fmtBody(pinnedBody, "Acme.Hello"))
		if n := got.named(); !slices.Equal(n, []string{"Acme.Hello 1.1.0@universal,1.1.0@linux-x64,1.0.0@universal"}) {
			t.Errorf("pinned %v", n)
		}
		update := `{"filters":[{"criteria":[{"filterType":4,"value":"` + own + `"},{"filterType":7,"value":"acme.other"},` +
			`{"filterType":7,"value":"no id"},{"filterType":7,"value":"acme.absent"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"}],` +
			`"pageNumber":1,"pageSize":4}],"flags":950}`
		for round := range 2 {
			got, _ = e.query(update)
			if n := got.named(); !slices.Equal(n, []string{"Acme.Hello 1.1.0@universal,1.1.0@linux-x64", "acme.other 0.1.0@universal"}) {
				t.Errorf("round %d: the update check named %v", round, n)
			}
		}
		// acme.other's document and page and acme.absent's 404, once: the second round is answered from the rows and the negative entry.
		if n := e.stub.Counts().Total() - before; n != 3 {
			t.Errorf("the queries asked the upstream %d times, want 3", n)
		}
	})

	t.Run("a search passes to the upstream's search every time and renders its hits from the rows", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			got, _ := e.query(fmtBody(searchBody, "hello"))
			if n := got.named(); !slices.Equal(n, []string{"Acme.Hello 1.1.0@universal,1.1.0@linux-x64"}) || got.Results[0].ResultMetadata[0].MetadataItems[0].Count != 1 {
				t.Errorf("the search named %v", n)
			}
		}
		if n := e.asked("api/-/search"); n != 2 {
			t.Errorf("the search was asked %d times, want 2: it is kept nowhere", n)
		}
	})

	t.Run("each asset of a version", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			path, media string
			want        []byte
		}{
			{"1.1.0/Microsoft.VisualStudio.Services.VSIXPackage?redirect=true&targetPlatform=universal&install=true", "", vsxtest.VSIX(newest)},
			{"1.1.0/Microsoft.VisualStudio.Services.VSIXPackage?targetPlatform=linux-x64", "", vsxtest.VSIX(linux)},
			{"1.1.0/Microsoft.VisualStudio.Code.Manifest?targetPlatform=universal", "application/json", vsxtest.PackageJSON(newest)},
			{"1.1.0/Microsoft.VisualStudio.Services.VsixManifest", "application/xml", vsxtest.VSIXManifest(newest)},
			{"1.0.0/Microsoft.VisualStudio.Services.Content.Details", "text/markdown; charset=utf-8", []byte("# Hello\n")},
			{"1.0.0/Microsoft.VisualStudio.Services.Icons.Default", "image/png", icon},
			{"1.1.0/Microsoft.VisualStudio.Code.WebResources/extension/package.json", "application/json", vsxtest.PackageJSON(newest)},
		} {
			a := e.get(remote, strings.TrimPrefix(base, "/api/vsx/"+project+"/"+remote+"/")+c.path, e.alice)
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, c.want) || c.media != "" && a.Header.Get("Content-Type") != c.media {
				t.Errorf("%s: %d %s %.200q", c.path, a.Status, a.Header.Get("Content-Type"), a.Body)
			}
		}
		for _, p := range []string{
			"1.1.0/Microsoft.VisualStudio.Services.Content.Changelog", "1.1.0/Microsoft.VisualStudio.Services.Icons.Default",
			"1.1.0/Microsoft.VisualStudio.Services.VsixSignature", "1.1.0/Microsoft.VisualStudio.Code.WebResources/extension/absent.js",
		} {
			e.refused(e.get(remote, strings.TrimPrefix(base, "/api/vsx/"+project+"/"+remote+"/")+p, e.alice), p, http.StatusNotFound, "not_found")
		}
		if n := e.asked(newest.Dir() + "package.json"); n != 1 {
			t.Errorf("the manifest was asked %d times, want once", n)
		}
	})

	t.Run("R_AUTHZ_034 the readme of a public remote whose wiki is private is its members' alone", func(t *testing.T) {
		e := e.at(t)
		details := "vscode/asset/acme/hello/1.0.0/Microsoft.VisualStudio.Services.Content.Details"
		if a := e.get(public, details, e.admin); a.Status != http.StatusOK {
			t.Errorf("the readme of an administrator: %d %.200s", a.Status, a.Body)
		}
		if a := e.get(public, details, ""); a.Status != http.StatusNotFound {
			t.Errorf("the readme without a credential: %d %.200s", a.Status, a.Body)
		}
		// The remote's copy of the readme, stored by that read, is no file of the repository either.
		raw := "/files/" + project + "/" + public + "/api/acme/hello/1.0.0/file/"
		if a := e.st.Do(e.r, http.MethodGet, raw+"acme.hello-1.0.0.readme", "", nil); a.Status != http.StatusNotFound {
			t.Errorf("the readme below /files/ without a credential: %d %.200s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodGet, raw, "", nil); strings.Contains(strings.ToLower(string(a.Body)), "readme") {
			t.Errorf("the folder below /files/ without a credential: %d %.400s", a.Status, a.Body)
		}
		if a := e.get(public, "api/acme/hello/1.0.0", ""); a.Status != http.StatusOK || strings.Contains(string(a.Body), `"readme"`) {
			t.Errorf("the version's document names the readme: %d %.900s", a.Status, a.Body)
		}
		if a := e.get(remote, "api/acme/hello/1.0.0", e.alice); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"readme"`) {
			t.Errorf("the version's document of a reader: %d %.900s", a.Status, a.Body)
		}
	})

	t.Run("a web resource of a version not yet stored fills its .vsix first; a member outside extension/ is none", func(t *testing.T) {
		e := e.at(t)
		a := e.get(remote, "vscode/unpkg/acme/other/0.1.0/extension/extension.js", e.alice)
		if a.Status != http.StatusOK || string(a.Body) != "exports.activate = () => {};\n" || !strings.HasPrefix(a.Header.Get("Content-Type"), "text/javascript") {
			t.Errorf("the web resource: %d %s %.200q", a.Status, a.Header.Get("Content-Type"), a.Body)
		}
		if n := e.items(remote, strings.ToLower(other.VSIXPath())); n != 1 {
			t.Errorf("the .vsix is stored %d times", n)
		}
		e.refused(e.get(remote, "vscode/unpkg/acme/other/0.1.0/extension.vsixmanifest", e.alice), "a member outside extension/",
			http.StatusNotFound, "not_found")
	})

	t.Run("latest names the newest version as one extension; item leads to the extension's page", func(t *testing.T) {
		e := e.at(t)
		a := e.get(remote, "vscode/gallery/acme/hello/latest", e.alice)
		var x struct {
			ExtensionID string `json:"extensionId"`
			Versions    []struct {
				Version string `json:"version"`
			} `json:"versions"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &x) != nil || x.ExtensionID != own || len(x.Versions) != 2 || x.Versions[0].Version != "1.1.0" {
			t.Errorf("latest: %d %.300s", a.Status, a.Body)
		}
		status, loc := e.st.Redirect(e.r, "/api/vsx/"+project+"/"+remote+"/vscode/item?itemName=Acme.Hello", e.alice)
		if status != http.StatusFound || !strings.HasSuffix(loc, "/ui/projects/"+project+"/packages/vsx/acme.hello") {
			t.Errorf("item: %d %q", status, loc)
		}
	})

	t.Run("R_REPO_025 a stored .vsix whose object is lost is fetched again for a member and for its own download", func(t *testing.T) {
		e := e.at(t)
		file := vsxtest.VSIX(newest)
		sum := sha256.Sum256(file)
		member, whole := "vscode/unpkg/Acme/Hello/1.1.0/extension/package.json", "vscode/asset/Acme/Hello/1.1.0/Microsoft.VisualStudio.Services.VSIXPackage"
		e.st.DeleteObject(t, sum[:])
		if a := e.get(remote, member, e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.PackageJSON(newest)) || !e.st.ObjectExists(t, sum[:]) {
			t.Errorf("a member of the lost .vsix: %d %.300s", a.Status, a.Body)
		}
		e.st.DeleteObject(t, sum[:])
		e.stub.Fail("hub", http.StatusServiceUnavailable)
		e.refused(e.get(remote, member, e.alice), "a member while the upstream fails", http.StatusServiceUnavailable, "content_unavailable")
		e.stub.Fail("hub", 0)
		// The failed read left the object marked lost, so the download meets the mark and not the store's answer.
		if a := e.get(remote, whole, e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, file) {
			t.Errorf("the lost .vsix: %d %.300s", a.Status, a.Body)
		}
	})
}
