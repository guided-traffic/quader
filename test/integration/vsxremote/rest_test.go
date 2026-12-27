//go:build integration

package vsxremote

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// restObject is the part of Open VSX's ExtensionJson that Theia's VSXExtensionRaw and ovsx's Extension read.
type restObject struct {
	Namespace      string            `json:"namespace"`
	Name           string            `json:"name"`
	Version        string            `json:"version"`
	TargetPlatform string            `json:"targetPlatform"`
	Verified       *bool             `json:"verified"`
	VersionAlias   []string          `json:"versionAlias"`
	AllVersions    map[string]string `json:"allVersions"`
	Files          map[string]string `json:"files"`
	Engines        map[string]string `json:"engines"`
	URL            string            `json:"url"`
}

// restPage is a query's answer, or a search's with its entries.
type restPage[T any] struct {
	Offset     int `json:"offset"`
	TotalSize  int `json:"totalSize"`
	Extensions []T `json:"extensions"`
}

// restEntry is the part of Open VSX's SearchEntryJson Theia reads.
type restEntry struct {
	Namespace   string            `json:"namespace"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Files       map[string]string `json:"files"`
	AllVersions []struct {
		Version string            `json:"version"`
		Engines map[string]string `json:"engines"`
	} `json:"allVersions"`
}

// rest is a client's GET of an Open VSX path below a repository, as Theia's client sends it: Accept application/json.
func (e *env) rest(repo, p string, out any) testenv.Answer {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/vsx/"+project+"/"+repo+"/"+p, e.alice, nil, "Accept", "application/json")
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, out) != nil {
		e.t.Fatalf("GET %s: %d %.400s", p, a.Status, a.Body)
	}
	if strings.Contains(string(a.Body), vsxstub.Host) {
		e.t.Errorf("GET %s names the upstream: %.400s", p, a.Body)
	}
	return a
}

// below is the path of a URL of the answer below the repository's URL.
func (e *env) below(repo, link string) string {
	e.t.Helper()
	u, err := url.Parse(link)
	prefix := "/api/vsx/" + project + "/" + repo + "/"
	if err != nil || u.Host != testenv.DefaultHost || !strings.HasPrefix(u.Path, prefix) {
		e.t.Fatalf("%q is no URL below %s", link, prefix)
	}
	return strings.TrimPrefix(u.EscapedPath(), prefix)
}

// keyed are the objects of a page as <version>@<platform>.
func keyed(p restPage[restObject]) []string {
	var out []string
	for _, o := range p.Extensions {
		out = append(out, o.Version+"@"+o.TargetPlatform)
	}
	return out
}

// Integration, area vsxremote: Open VSX's REST API of a remote (R-VSX-010) as Theia 1.78 and ovsx 1.5 ask it [V-doc: Theia's
// ovsx-client, ovsx's registry.ts], answered from the rows its reads wrote, every URL the remote's; and a remote whose upstream is a
// repository of this installation, which reads it as it reads open-vsx.org.
func TestR_VSX_010_TheRESTAPIAnswersAsTheiaAndOvsxAsk(t *testing.T) {
	e := newEnv(t)
	first := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.0.0"}
	newest := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.1.0"}
	linux := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.1.0", Platform: "linux-x64"}
	e.stub.Add("hub",
		vsxstub.Version{Spec: first, Key: &e.key, Published: "2026-12-01T10:00:00Z", Readme: "# Hello\n"},
		vsxstub.Version{Spec: linux, Published: "2026-12-02T10:00:00Z"},
		vsxstub.Version{Spec: newest, Key: &e.key, Published: "2026-12-02T10:00:00Z"},
	)

	t.Run("Theia's resolve of an install: the platform's versions, then the universal ones, then the .vsix", func(t *testing.T) {
		e := e.at(t)
		var p restPage[restObject]
		e.rest(remote, "api/v2/-/query?extensionId=acme.hello&includeAllVersions=true&targetPlatform=linux-x64&offset=0&size=5", &p)
		if got := keyed(p); p.TotalSize != 1 || !slices.Equal(got, []string{"1.1.0@linux-x64"}) {
			t.Errorf("linux-x64: totalSize %d, %v", p.TotalSize, got)
		}
		p = restPage[restObject]{}
		e.rest(remote, "api/v2/-/query?extensionId=acme.hello&includeAllVersions=true&targetPlatform=universal&offset=0&size=5", &p)
		if got := keyed(p); p.TotalSize != 2 || !slices.Equal(got, []string{"1.1.0@universal", "1.0.0@universal"}) {
			t.Fatalf("universal: totalSize %d, %v", p.TotalSize, got)
		}
		o := p.Extensions[0]
		if o.Namespace != "Acme" || o.Name != "Hello" || o.Engines["vscode"] == "" || o.URL == "" {
			t.Errorf("the object %+v lacks what Theia reads", o)
		}
		if a := e.get(remote, e.below(remote, o.Files["download"]), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(newest)) {
			t.Errorf("the .vsix: %d %.200s", a.Status, a.Body)
		}
		var v restPage[restObject]
		e.rest(remote, "api/v2/-/query?extensionId=acme.hello&extensionVersion=1.1.0&includeAllVersions=true", &v)
		if len(v.Extensions) == 0 || v.Extensions[0].Verified == nil || v.Extensions[0].AllVersions == nil {
			t.Errorf("Theia's check of the verified mark: %+v", v)
		}
	})

	t.Run("Theia's search passes to the upstream each time and lists every version with its engine", func(t *testing.T) {
		e := e.at(t)
		before := e.asked("api/-/search")
		for range 2 {
			var p restPage[restEntry]
			e.rest(remote, "api/-/search?query=hello&includeAllVersions=true", &p)
			if len(p.Extensions) != 1 || p.TotalSize != 1 || p.Extensions[0].Version != "1.1.0" || len(p.Extensions[0].AllVersions) != 3 ||
				p.Extensions[0].AllVersions[2].Engines["vscode"] == "" || p.Extensions[0].Files["download"] == "" {
				t.Errorf("the search answered %+v", p)
			}
		}
		if n := e.asked("api/-/search") - before; n != 2 {
			t.Errorf("the search was asked %d times, want 2: it is kept nowhere", n)
		}
	})

	t.Run("ovsx get: the document, a version's, its .vsix, its .sha256 and its README", func(t *testing.T) {
		e := e.at(t)
		var o restObject
		e.rest(remote, "api/Acme/Hello", &o)
		keys := make([]string, 0, len(o.AllVersions))
		for k := range o.AllVersions {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if o.Version != "1.1.0" || !slices.Equal(keys, []string{"1.0.0", "1.1.0", "latest"}) || !slices.Equal(o.VersionAlias, []string{"latest"}) {
			t.Errorf("the document: version %s, allVersions %v, versionAlias %v", o.Version, keys, o.VersionAlias)
		}
		var old restObject
		e.rest(remote, e.below(remote, o.AllVersions["1.0.0"]), &old)
		if old.Version != "1.0.0" || old.Files["signature"] == "" || old.Files["publicKey"] == "" || old.Files["readme"] == "" {
			t.Fatalf("the version's document %+v", old)
		}
		for kind, want := range map[string][]byte{
			"download": vsxtest.VSIX(first), "sha256": vsxtest.SHA256(vsxtest.VSIX(first)), "readme": []byte("# Hello\n"),
		} {
			if a := e.get(remote, e.below(remote, old.Files[kind]), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
				t.Errorf("files.%s: %d %.200q", kind, a.Status, a.Body)
			}
		}
		var version struct{ Version string }
		e.rest(remote, "api/version", &version)
		if version.Version != "1.5.0" {
			t.Errorf("api/version %+v", version)
		}
	})

	t.Run("the list of the versions: each once, of a platform, a page, and its links open", func(t *testing.T) {
		e := e.at(t)
		type list struct {
			Offset    int               `json:"offset"`
			TotalSize int               `json:"totalSize"`
			Versions  map[string]string `json:"versions"`
		}
		before := e.stub.Counts().Total()
		for p, want := range map[string]struct {
			total    int
			versions []string
		}{
			"api/acme/hello/versions":                 {2, []string{"1.0.0", "1.1.0"}},
			"api/acme/hello/linux-x64/versions":       {1, []string{"1.1.0"}},
			"api/acme/hello/versions?size=1&offset=1": {2, []string{"1.0.0"}},
		} {
			var l list
			e.rest(remote, p, &l)
			if got := slices.Sorted(maps.Keys(l.Versions)); l.TotalSize != want.total || !slices.Equal(got, want.versions) {
				t.Errorf("%s: %+v, want %+v", p, l, want)
			}
			for v, link := range l.Versions {
				var o restObject
				if e.rest(remote, e.below(remote, link), &o); o.Version != v {
					t.Errorf("%s: the link of %s opens %s", p, v, o.Version)
				}
			}
		}
		if n := e.stub.Counts().Total() - before; n != 0 {
			t.Errorf("the lists asked the upstream %d times, want none: the rows answer them", n)
		}
	})

	t.Run("a remote of a repository of this installation reads it as it reads open-vsx.org", func(t *testing.T) {
		e := e.at(t)
		var o restObject
		e.rest(chain, "api/acme/hello", &o)
		if o.Version != "1.1.0" || o.Files["signature"] == "" {
			t.Fatalf("the chain's document %+v", o)
		}
		for range 2 {
			if a := e.get(chain, e.below(chain, o.Files["download"]), e.alice); a.Status != http.StatusOK || !bytes.Equal(a.Body, vsxtest.VSIX(newest)) {
				t.Fatalf("the chain's .vsix: %d %.200s", a.Status, a.Body)
			}
		}
		stored := strings.ToLower(newest.VSIXPath())
		if n, m := e.items(chain, stored), e.items(public, stored); n != 1 || m != 1 {
			t.Errorf("the .vsix is stored %d times in the chain and %d times in its upstream, want once each", n, m)
		}
		if got := e.st.Text(`SELECT signature FROM vsx_files WHERE repo_id = $1`, e.repoID(chain)); got != "verified" {
			t.Errorf("the chain's file is %q, want verified with the key its upstream serves", got)
		}
		var p restPage[restObject]
		e.rest(chain, "api/v2/-/query?extensionId=acme.hello&includeAllVersions=true", &p)
		if got := keyed(p); !slices.Equal(got, []string{"1.1.0@universal", "1.1.0@linux-x64", "1.0.0@universal"}) {
			t.Errorf("the chain's query %v", got)
		}
	})

	t.Run("R-VSX-017 R-UI-288 the connection test of a repository of this installation judges the credential at its stage", func(t *testing.T) {
		e := e.at(t)
		// api/version is the same constant for every name and every caller (Q-VSX-110); the probe is the repository's search (Q-VSX-109).
		at := func(key string) string {
			return "http://" + testenv.DefaultHost + "/api/vsx/" + project + "/" + key + "/"
		}
		token := func(key, value string) map[string]any {
			return map[string]any{"url": at(key), "authMode": "bearer", "password": map[string]any{"value": value}}
		}
		for _, c := range []struct {
			name, stage, reason string
			remote              map[string]any
		}{
			{"a public repository", "", "", map[string]any{"url": at(public)}},
			{"a repository read with alice's token", "", "", token(remote, e.alice)},
			{"a refused token", "credential", "credential_refused", token(remote, "qdr_pat_"+"notatoken")},
			// Without a credential the installation answers a missing name as a private one, 401: it names no repository's existence.
			{"a private repository without a token", "credential", "login_required", map[string]any{"url": at(remote)}},
			{"a repository that does not exist, without a token", "credential", "login_required", map[string]any{"url": at("vsx-none")}},
			{"a repository that does not exist", "format", "vsx_registry_absent", token("vsx-none", e.alice)},
			// lead may read vsx-remote alone: the installation answers a repository lead may not read as one that is not there.
			{"a repository the token may not read", "format", "vsx_registry_absent", token(fresh, e.lead)},
		} {
			got := e.connectionTestOf(c.remote)
			failed := got[c.stage]
			switch {
			case c.stage == "" && (got["registry"].State != "passed" || got["registry"].fact("extensionsListed") == "" ||
				got["registry"].fact("registryVersion") != "1.5.0" || got["extension"].State != "passed"):
				t.Errorf("%s: the stages %+v, want passed with the extensions listed and the version", c.name, got)
			case c.stage != "" && (failed.State != "failed" || failed.Reason != c.reason || got["registry"].State != "not_reached" ||
				!strings.HasSuffix(got["http"].fact("request"), "/api/-/search")):
				t.Errorf("%s: the stages %+v, want %s failed with %s on the search, the registry not reached", c.name, got, c.stage, c.reason)
			}
		}
	})
}
