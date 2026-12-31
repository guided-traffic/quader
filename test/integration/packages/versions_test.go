//go:build integration

package packages

import (
	"crypto/sha1" //nolint:gosec // G505: the SHA-1 a version's file announces is compared, it protects nothing
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

func versionsOf(items []map[string]any) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i], _ = it["version"].(string)
	}
	return out
}

// TestR_API_029_VersionList: the versions of a package for the caller, in each of the
// documented sorts, filtered by pre-release and by repository.
func TestR_API_029_VersionList(t *testing.T) {
	e := newEnv(t)
	e.seed()
	id := e.idOf(e.tokE, "@team-a/ui")
	base := "/api/v1/packages/" + id + "/versions"

	for sort, want := range map[string][]string{
		"-publishedAt": {"1.5.0", "2.0.0-beta.1", "1.4.0", "1.3.0"},
		"publishedAt":  {"1.3.0", "1.4.0", "2.0.0-beta.1", "1.5.0"},
		// 2.0.0-beta.1 is above 1.5.0 by SemVer precedence.
		"-version": {"2.0.0-beta.1", "1.5.0", "1.4.0", "1.3.0"},
		"version":  {"1.3.0", "1.4.0", "1.5.0", "2.0.0-beta.1"},
	} {
		t.Run("sort="+sort+" and a cursor of one item", func(t *testing.T) {
			e := e.at(t)
			if got := versionsOf(e.all(e.tokE, base+"?sort="+sort)); !slices.Equal(got, want) {
				t.Errorf("whole: %v, want %v", got, want)
			}
			if got := versionsOf(e.all(e.tokE, base+"?limit=1&sort="+sort)); !slices.Equal(got, want) {
				t.Errorf("one at a time: %v, want %v", got, want)
			}
		})
	}
	t.Run("the default sort is -version, the format's order newest first (R-API-029)", func(t *testing.T) {
		e := e.at(t)
		if got := versionsOf(e.all(e.tokE, base)); !slices.Equal(got, []string{"2.0.0-beta.1", "1.5.0", "1.4.0", "1.3.0"}) {
			t.Fatal(got)
		}
	})
	t.Run("the list by content of a format whose versions name no content is the list in the order of the versions (R-API-029)", func(t *testing.T) {
		e := e.at(t)
		items := e.all(e.tokE, base+"?group=content&limit=1")
		if got := versionsOf(items); !slices.Equal(got, []string{"2.0.0-beta.1", "1.5.0", "1.4.0", "1.3.0"}) {
			t.Fatalf("got %v", got)
		}
		for _, it := range items {
			if a, ok := it["aliases"].([]any); !ok || len(a) != 0 {
				t.Errorf("%v: aliases %v, want an empty list", it["version"], it["aliases"])
			}
		}
		for _, q := range []string{
			"group=content&sort=publishedAt", "group=content&sort=version", "group=content&prerelease=true", "group=tags",
			"q=1.4", "group=content&q=1.4", "tags=named", "group=content&tags=named", "group=content&tags=release",
		} {
			if a := e.get(e.tokE, base+"?"+q); a.Status != 422 {
				t.Errorf("%s: %d, want 422", q, a.Status)
			}
		}
	})
	t.Run("an entry holds the members of the contract", func(t *testing.T) {
		e := e.at(t)
		items := e.all(e.tokE, base+"?sort=version")
		v := items[1] // 1.4.0, stored in both repositories
		if v["version"] != "1.4.0" || v["prerelease"] != false || num(v["sizeBytes"]) <= 0 || !slices.Equal(toStrings(v["repositories"]), []string{"it/npm-local", "it/npm-team"}) {
			t.Fatalf("%v", v)
		}
		if items[3]["prerelease"] != true {
			t.Fatalf("%v", items[3])
		}
	})
	t.Run("prerelease and repository filters", func(t *testing.T) {
		e := e.at(t)
		if got := versionsOf(e.all(e.tokE, base+"?prerelease=true")); !slices.Equal(got, []string{"2.0.0-beta.1"}) {
			t.Errorf("prerelease=true: %v", got)
		}
		if got := versionsOf(e.all(e.tokE, base+"?prerelease=false&sort=version")); !slices.Equal(got, []string{"1.3.0", "1.4.0", "1.5.0"}) {
			t.Errorf("prerelease=false: %v", got)
		}
		if got := versionsOf(e.all(e.tokE, base+"?repository=it/npm-team&sort=version")); !slices.Equal(got, []string{"1.4.0", "1.5.0"}) {
			t.Errorf("repository=it/npm-team: %v", got)
		}
		if got := versionsOf(e.all(e.tokB, base+"?repository=it/npm-team")); len(got) != 0 {
			t.Errorf("a repository the caller may not read lists %v", got)
		}
	})
	t.Run("a reader of npm-local sees the versions of npm-local only", func(t *testing.T) {
		e := e.at(t)
		if got := versionsOf(e.all(e.tokB, base+"?sort=version")); !slices.Equal(got, []string{"1.3.0", "1.4.0", "2.0.0-beta.1"}) {
			t.Fatal(got)
		}
		for _, v := range e.all(e.tokB, base) {
			if !slices.Equal(toStrings(v["repositories"]), []string{"it/npm-local"}) {
				t.Errorf("%v", v)
			}
		}
	})
	t.Run("a filter the document does not list answers 400, a sort it does not list 422", func(t *testing.T) {
		e := e.at(t)
		for q, want := range map[string]int{"sort=name": 422, "prerelease=maybe": 400, "stable=true": 400, "cursor=@@": 400} {
			if a := e.get(e.tokE, base+"?"+q); a.Status != want {
				t.Errorf("%s: %d %s", q, a.Status, a.Body)
			}
		}
	})
}

// TestR_API_065_LastDownloadedAt: the version list and the details say when a version was last fetched, the latest of the
// repositories that hold it, read from the download statistics in the list's one statement; a version never fetched says null.
func TestR_API_065_LastDownloadedAt(t *testing.T) {
	e := newEnv(t)
	e.seed()
	id := e.idOf(e.tokE, "@team-a/ui")
	early, late := "2026-11-01T08:00:00Z", "2026-11-17T16:40:02Z"
	for repo, at := range map[string]string{"npm-local": early, "npm-team": late} {
		e.st.Exec(`INSERT INTO item_download_stats (item_id, downloads, last_download_at)
		           SELECT pv.lead_item_id, 1, $1::timestamptz
		             FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		            WHERE p.name = '@team-a/ui' AND pv.version = '1.4.0' AND r.key = $2`, at, repo)
	}
	byVersion := map[string]map[string]any{}
	for _, v := range e.all(e.tokE, "/api/v1/packages/"+id+"/versions") {
		byVersion[v["version"].(string)] = v
	}
	if got := byVersion["1.4.0"]["lastDownloadedAt"]; got == nil || !sameInstant(t, got, late) {
		t.Errorf("1.4.0, fetched through both repositories: %v, want %s", got, late)
	}
	if v, ok := byVersion["1.3.0"]["lastDownloadedAt"]; !ok || v != nil {
		t.Errorf("1.3.0, never fetched: %v (present %v), want null", v, ok)
	}
	// A reader of npm-local alone sees npm-local's time.
	for _, v := range e.all(e.tokB, "/api/v1/packages/"+id+"/versions") {
		if v["version"] == "1.4.0" && !sameInstant(t, v["lastDownloadedAt"], early) {
			t.Errorf("1.4.0 for a reader of npm-local: %v, want %s", v["lastDownloadedAt"], early)
		}
	}
	d := e.get(e.tokE, "/api/v1/packages/"+id+"/versions/1.4.0")
	if d.Status != 200 || !sameInstant(t, d.JSON(t)["lastDownloadedAt"], late) {
		t.Errorf("details: %d %s", d.Status, d.Body)
	}
}

// sameInstant compares a time of an answer with an RFC 3339 instant.
func sameInstant(t *testing.T, got any, want string) bool {
	t.Helper()
	s, ok := got.(string)
	if !ok {
		return false
	}
	a, err := time.Parse(time.RFC3339Nano, s)
	b, _ := time.Parse(time.RFC3339, want)
	return err == nil && a.Equal(b)
}

// TestR_API_029_VersionDetails: the details of a version carry the members of the
// contract, the files with their digests and a working download address.
func TestR_API_029_VersionDetails(t *testing.T) {
	e := newEnv(t)
	e.seed()
	e.publish("npm-local", spec{
		Name: "rich", Version: "3.2.1", Description: "A package with every member", License: "Apache-2.0",
		Extra: map[string]any{
			"dependencies": map[string]string{"lit": "^3.1.0"}, "devDependencies": map[string]string{"vitest": "^2"},
			"peerDependencies": map[string]string{"react": ">=18"}, "optionalDependencies": map[string]string{"fsevents": "^2"},
			"engines": map[string]string{"node": ">=20"}, "homepage": "https://example.com/rich", "keywords": []string{"ui", "rich"},
			"author":     map[string]string{"name": "Ada", "email": "ada@example.com", "url": "https://example.com/ada"},
			"repository": map[string]string{"type": "git", "url": "git+https://example.com/rich.git"},
			"bugs":       map[string]string{"url": "https://example.com/rich/issues"},
		},
	})
	e.publish("npm-local", spec{Name: "rich", Version: "3.3.0-rc.1", Tag: "next"})
	id := e.idOf(e.tokE, "rich")
	d := e.get(e.tokE, "/api/v1/packages/"+id+"/versions/3.2.1")
	if d.Status != 200 {
		t.Fatalf("%d %s", d.Status, d.Body)
	}
	v := d.JSON(t)
	for k, want := range map[string]any{"packageId": id, "format": "npm", "name": "rich", "version": "3.2.1", "prerelease": false, "hasReadme": true} {
		if v[k] != want {
			t.Errorf("%s = %v, want %v", k, v[k], want)
		}
	}
	if !slices.Equal(toStrings(v["licenses"]), []string{"Apache-2.0"}) || num(v["sizeBytes"]) <= 0 || num(v["downloadCount"]) != 0 {
		t.Errorf("licenses %v size %v downloads %v", v["licenses"], v["sizeBytes"], v["downloadCount"])
	}
	// The keywords of the version (R-UI-221), and the facts of its section Package details: what Quader read of the tarball and the
	// publisher.
	if !slices.Equal(toStrings(v["keywords"]), []string{"ui", "rich"}) {
		t.Errorf("keywords %v", v["keywords"])
	}
	md := v["metadata"].(map[string]any)
	if num(md["fileCount"]) < 1 || num(md["unpackedSize"]) <= 0 || md["publisher"] == nil || md["publisher"] == "" {
		t.Errorf("the tarball's facts %v %v, publisher %v", md["fileCount"], md["unpackedSize"], md["publisher"])
	}
	if got := md["dependencies"].(map[string]any)["lit"]; got != "^3.1.0" {
		t.Errorf("dependencies %v", md["dependencies"])
	}
	for k, want := range map[string]any{"homepage": "https://example.com/rich", "repositoryUrl": "git+https://example.com/rich.git", "bugsUrl": "https://example.com/rich/issues"} {
		if md[k] != want {
			t.Errorf("%s = %v, want %v", k, md[k], want)
		}
	}
	if !slices.Equal(toStrings(md["authors"]), []string{"Ada <ada@example.com> (https://example.com/ada)"}) {
		t.Errorf("authors %v", md["authors"])
	}
	for _, k := range []string{"devDependencies", "peerDependencies", "optionalDependencies", "engines", "distTags"} {
		if _, ok := md[k]; !ok {
			t.Errorf("metadata.%s is missing: %v", k, md)
		}
	}
	if _, ok := md["deprecated"]; ok {
		t.Errorf("a member that does not apply is present: %v", md)
	}
	tags := md["distTags"].(map[string]any)
	if tags["latest"] != "3.2.1" || tags["next"] != "3.3.0-rc.1" {
		t.Errorf("distTags %v", tags)
	}
	repos := v["repositories"].([]any)
	// An enabled local repository serves the version: the page offers its command and its download (Q-UI-965).
	if len(repos) != 1 || repos[0].(map[string]any)["key"] != "it/npm-local" || repos[0].(map[string]any)["class"] != "local" ||
		repos[0].(map[string]any)["available"] != true {
		t.Errorf("repositories %v", repos)
	}
	files := v["files"].([]any)
	if len(files) != 1 {
		t.Fatalf("files %v", files)
	}
	f := files[0].(map[string]any)
	if f["path"] != "rich/-/rich-3.2.1.tgz" || f["downloadUrl"] != "http://quader.test/api/npm/it/npm-local/rich/-/rich-3.2.1.tgz" {
		t.Fatalf("file %v", f)
	}
	// The address works, and what it serves is what the digests say: the blob's SHA-256 and SHA-1 (storage.md R-STOR-002).
	dl := e.get(e.tokE, strings.TrimPrefix(f["downloadUrl"].(string), "http://quader.test"))
	sum, sum1 := sha256.Sum256(dl.Body), sha1.Sum(dl.Body) //nolint:gosec // see the import
	if dl.Status != 200 || hex.EncodeToString(sum[:]) != f["sha256"] || hex.EncodeToString(sum1[:]) != f["sha1"] || int64(len(dl.Body)) != num(f["sizeBytes"]) {
		t.Fatalf("download %d, sha256 %s, sha1 %s, size %d; the file says %v", dl.Status, hex.EncodeToString(sum[:]), hex.EncodeToString(sum1[:]), len(dl.Body), f)
	}

	t.Run("a scoped name, escaped once in the address", func(t *testing.T) {
		e := e.at(t)
		ui := e.get(e.tokE, "/api/v1/packages/"+e.idOf(e.tokE, "@team-a/ui")+"/versions/1.5.0").JSON(t)
		f := ui["files"].([]any)[0].(map[string]any)
		if f["downloadUrl"] != "http://quader.test/api/npm/it/npm-team/@team-a/ui/-/ui-1.5.0.tgz" {
			t.Fatalf("%v", f["downloadUrl"])
		}
	})
	t.Run("a version string is percent-encoded in the path", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(e.tokE, "/api/v1/packages/"+e.idOf(e.tokE, "@team-a/ui")+"/versions/2.0.0-beta.1"); a.Status != 200 {
			t.Fatalf("%d", a.Status)
		}
		if a := e.get(e.tokE, "/api/v1/packages/"+e.idOf(e.tokE, "@team-a/ui")+"/versions/2.0.0%2Dbeta.1"); a.Status != 200 {
			t.Fatalf("encoded: %d", a.Status)
		}
	})
	t.Run("the package summary of the id has the same id", func(t *testing.T) {
		e := e.at(t)
		s := e.get(e.tokE, "/api/v1/packages/"+id).JSON(t)
		if s["id"] != id || s["name"] != "rich" || s["latestVersion"] != "3.2.1" || num(s["versionCount"]) != 2 {
			t.Fatalf("%v", s)
		}
	})
}

// TestR_API_029_ETags: the lookup, the package, the details and the README carry strong
// tags and answer 304 for the tag they sent; the tag follows what the caller sees.
func TestR_API_029_ETags(t *testing.T) {
	e := newEnv(t)
	e.seed()
	id := e.idOf(e.tokB, "@team-a/ui")
	paths := map[string]string{
		"lookup":  "/api/v1/packages/lookup?format=npm&name=%40team-a%2Fui",
		"package": "/api/v1/packages/" + id,
		"details": "/api/v1/packages/" + id + "/versions/1.4.0",
		"readme":  "/api/v1/packages/" + id + "/versions/1.4.0/readme",
	}
	tags := map[string]string{}
	for name, p := range paths {
		t.Run(name+" is tagged and answers 304 for its tag", func(t *testing.T) {
			e := e.at(t)
			a := e.get(e.tokB, p)
			tag := a.Header.Get("ETag")
			if a.Status != 200 || !strings.HasPrefix(tag, `"`) || strings.HasPrefix(tag, "W/") {
				t.Fatalf("%d, ETag %q", a.Status, tag)
			}
			tags[name] = tag
			again := e.get(e.tokB, p, "If-None-Match", tag)
			if again.Status != 304 || len(again.Body) != 0 || again.Header.Get("ETag") != tag {
				t.Fatalf("with the tag: %d %q ETag %q", again.Status, again.Body, again.Header.Get("ETag"))
			}
			if other := e.get(e.tokB, p, "If-None-Match", `"other"`); other.Status != 200 {
				t.Fatalf("with another tag: %d", other.Status)
			}
			if star := e.get(e.tokB, p, "If-None-Match", "*"); star.Status != 304 {
				t.Fatalf("with *: %d", star.Status)
			}
		})
	}
	t.Run("the tag of the package follows the versions the caller sees, not the ones it does not", func(t *testing.T) {
		e := e.at(t)
		// A version in npm-team is invisible to bob: his tag stays. erin sees it.
		erin := e.get(e.tokE, paths["package"]).Header.Get("ETag")
		e.publish("npm-team", spec{Name: "@team-a/ui", Version: "1.6.0"})
		if got := e.get(e.tokB, paths["package"]).Header.Get("ETag"); got != tags["package"] {
			t.Errorf("a hidden publish changed the tag of a reader of npm-local: %s -> %s", tags["package"], got)
		}
		if got := e.get(e.tokE, paths["package"]).Header.Get("ETag"); got == erin {
			t.Errorf("a visible publish kept the tag")
		}
		e.publish("npm-local", spec{Name: "@team-a/ui", Version: "1.7.0"})
		if got := e.get(e.tokB, paths["package"]).Header.Get("ETag"); got == tags["package"] {
			t.Errorf("a visible publish kept the tag")
		}
	})
	t.Run("a download changes the tag of the package", func(t *testing.T) {
		e := e.at(t)
		before := e.get(e.tokE, paths["package"]).Header.Get("ETag")
		e.st.Do(e.r, "GET", "/api/npm/it/npm-local/left-pad/-/left-pad-1.0.0.tgz", e.tokA, nil)
		e.st.Do(e.r, "GET", "/api/npm/it/npm-local/@team-a/ui/-/ui-1.3.0.tgz", e.tokA, nil)
		testenv.WaitFor(t, "the download statistics", 30*time.Second, func() bool {
			return e.get(e.tokE, paths["package"]).Header.Get("ETag") != before
		})
	})
}
