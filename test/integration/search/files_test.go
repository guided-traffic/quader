//go:build integration

package search

import (
	"crypto/md5"  //nolint:gosec // the digest a client asks by, not a protection
	"crypto/sha1" //nolint:gosec // the digest a client asks by, not a protection
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// fileFixture is the installation of the file search's tests (R-API-028):
//
//	web              public
//	  generic-local  generic, artifacts internal: bin/setup, setup-guide.pdf, docs/readme-setup.txt, installers/QuaderSetup.msi,
//	                 tools/settup.exe, app/1.0/app.tgz, Ölmann-Werkzeug.zip
//	  generic-other  generic, private: app/1.0/app.tgz (the same bytes), secret/setup.msi
//	  hidden         generic, unlisted, artifacts internal: setup-hidden.msi
//	  npm-local      npm, artifacts internal: @web/button/-/button-1.0.0.tgz of the version 1.0.0 of @web/button
//	  generic-off    generic, disabled, artifacts internal: retired/retired-tool.bin
//	  generic-all    virtual, internal, over generic-local and generic-other
//
// frank is internal without a grant; carol is internal with read on generic-other for the paths app/** only (a repository read in
// part); ada holds the system role admin.
type fileFixture struct {
	t  *testing.T
	st *testenv.Stack
	r  *testenv.Replica

	tokFrank, tokCarol, tokAda string
	appSHA256, appSHA512       []byte
	appMD5                     []byte
}

// at is the fileFixture as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (f *fileFixture) at(t *testing.T) *fileFixture {
	if f == nil {
		return nil
	}
	c := *f
	c.t = t
	c.st = f.st.For(t)
	return &c
}

func newFileFixture(t *testing.T) *fileFixture {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "searchfiles"})
	f := &fileFixture{t: t, st: st}
	st.Project("web")
	st.Exec(`UPDATE project SET visibility = 'public' WHERE key = 'web'`)
	st.RepositoryIn("web", "generic-local", "local", "generic", `{}`)
	st.RepositoryIn("web", "generic-other", "local", "generic", `{}`)
	st.RepositoryIn("web", "hidden", "local", "generic", `{"unlisted":true}`)
	st.RepositoryIn("web", "npm-local", "local", "npm", `{}`)
	st.RepositoryIn("web", "generic-off", "local", "generic", `{"disabled":true}`)
	st.RepositoryIn("web", "generic-all", "virtual", "generic", `{}`)
	for i, m := range []string{"generic-local", "generic-other"} {
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, $2, m.id FROM repositories v, repositories m, project p
			 WHERE v.key = 'generic-all' AND m.key = $1 AND v.project_id = p.id AND m.project_id = p.id AND p.key = 'web'`, m, i)
	}
	for _, k := range []string{"generic-local", "hidden", "npm-local", "generic-off", "generic-all"} {
		st.Exec(`UPDATE repositories r SET visibility_artifacts = 'internal' FROM project p
		          WHERE p.id = r.project_id AND p.key = 'web' AND r.key = $1`, k)
	}
	for _, p := range []string{
		"bin/setup", "setup-guide.pdf", "docs/readme-setup.txt", "installers/QuaderSetup.msi", "tools/settup.exe",
		"Ölmann-Werkzeug.zip",
	} {
		f.file("generic-local", p, "content of "+p, 0)
	}
	f.file("generic-local", "app/1.0/app.tgz", "the app", 0)
	f.file("generic-other", "app/1.0/app.tgz", "the app", 0)
	f.file("generic-other", "secret/setup.msi", "secret", 0)
	f.file("hidden", "setup-hidden.msi", "hidden", 0)
	f.file("generic-off", "retired/retired-tool.bin", "retired", 0)
	nameFold, displayFold, words := packages.Folds("@web/button", "@web/button")
	pkg := st.Number(`INSERT INTO packages (repo_id, name, display_name, name_fold, display_fold, search_words)
		SELECT r.id, '@web/button', '@web/button', $1, $2, $3 FROM repositories r WHERE r.key = 'npm-local' RETURNING id`, nameFold, displayFold, words)
	vkey, pre := st.VersionKey("npm", "1.0.0")
	version := st.Number(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		VALUES ($1, '1.0.0', '1.0.0', $2, $3) RETURNING id`, pkg, vkey, pre)
	f.file("npm-local", "@web/button/-/button-1.0.0.tgz", "the button", version)
	sum := sha256.Sum256([]byte("the app"))
	s512 := sha512.Sum512([]byte("the app"))
	m5 := md5.Sum([]byte("the app")) //nolint:gosec // see the import
	f.appSHA256, f.appSHA512, f.appMD5 = sum[:], s512[:], m5[:]
	st.FoldText() // the rows went in by SQL without their folded names: the fill of `quader migrate` writes them (Q-HA-511)

	frank, carol, ada := st.User("frank"), st.User("carol"), st.User("ada", "web-leads")
	st.Bind("admin", ada)
	id := st.Text("INSERT INTO authz_policy (id, name) VALUES (gen_random_uuid(), 'carol-app') RETURNING id::text")
	st.Exec(`INSERT INTO authz_policy_selector (policy_id, ordinal, kind, repository_id)
		SELECT $1::uuid, 0, 'key', r.id FROM repositories r WHERE r.key = 'generic-other'`, id)
	st.Exec("INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) VALUES ($1::uuid, 'path', 'include', 'app/**')", id)
	st.Exec("INSERT INTO authz_policy_entry (policy_id, principal_id, actions) VALUES ($1::uuid, $2::uuid, ARRAY['read'])", id, carol.ID)
	f.tokFrank, f.tokCarol = st.Token(frank, scope.Default()), st.Token(carol, scope.Default())
	f.tokAda = st.Token(ada, scope.Scope{Inherit: true, Admin: true})
	f.r = st.Start(t, testenv.ReplicaOptions{Name: "web-files"})
	return f
}

// file stores a file of a few bytes in a repository of web by SQL, with its blob row, and without its folded name.
func (f *fileFixture) file(repo, p, content string, version int64) {
	f.t.Helper()
	b := []byte(content)
	s256, s512, s1, m5 := sha256.Sum256(b), sha512.Sum512(b), sha1.Sum(b), md5.Sum(b) //nolint:gosec // see the imports
	f.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
		s256[:], s1[:], m5[:], s512[:], len(b))
	parent := path.Dir(p)
	if parent == "." {
		parent = ""
	}
	f.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, version_id)
		SELECT r.id, $2, $3, 'file', $4, $5, NULLIF($6::bigint, 0) FROM repositories r JOIN project p ON p.id = r.project_id
		 WHERE p.key = 'web' AND r.key = $1`, repo, p, parent, s256[:], len(b), version)
}

// fileHit is a row of GET /api/v1/search/items.
type fileHit struct {
	Project, Repository, Format, Path, Name, Sha256, Match string
	Disabled                                               bool
	Package                                                *struct{ ID, Name, Key, Version string }
}

func (h fileHit) where() string { return h.Repository + ":" + h.Path }

// search reads a page of the file search; status is what the test expects.
func (f *fileFixture) search(token, query string, status int) ([]fileHit, string) {
	f.t.Helper()
	a := f.st.Do(f.r, "GET", "/api/v1/search/items?"+query, token, nil)
	if a.Status != status {
		f.t.Fatalf("%s: %d %s", query, a.Status, a.Body)
	}
	var page struct {
		Items      []fileHit `json:"items"`
		NextCursor *string   `json:"nextCursor"`
	}
	if status != 200 {
		return nil, string(a.Body)
	}
	if err := json.Unmarshal(a.Body, &page); err != nil {
		f.t.Fatal(err)
	}
	next := ""
	if page.NextCursor != nil {
		next = *page.NextCursor
	}
	return page.Items, next
}

func wheres(hits []fileHit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.where()
	}
	return out
}

// TestR_API_028_TheFileSearch (one stack for the file search and its suggestions): the file search finds every readable file of every format by name on the ladder, by checksum in
// each form and by path glob; it lists nothing the caller may not list, also not an unlisted repository's files to a reader of its
// level; a virtual repository stands for its members; a page continues by its cursor; an unreadable file changes nothing.
func TestR_API_028_TheFileSearch(t *testing.T) {
	f := newFileFixture(t)
	ladder := []string{
		"generic-local:bin/setup", "generic-local:setup-guide.pdf", "generic-local:docs/readme-setup.txt",
		"generic-local:installers/QuaderSetup.msi", "generic-local:tools/settup.exe",
	}

	t.Run("R-API-028 a name is ranked equal, prefix, word start, part, similar, and every row says its rung", func(t *testing.T) {
		f := f.at(t)
		hits, next := f.search(f.tokFrank, "name=SETUP", 200)
		if got := wheres(hits); !slices.Equal(got, ladder) || next != "" {
			t.Fatalf("%v, cursor %q", got, next)
		}
		var rungs []string
		for _, h := range hits {
			rungs = append(rungs, h.Match)
		}
		if !slices.Equal(rungs, []string{"exact", "prefix", "word", "part", "similar"}) {
			t.Fatalf("%v", rungs)
		}
	})
	t.Run("R-API-028 a word one edit away is found where trigrams miss it: swapped, or changed in either half", func(t *testing.T) {
		f := f.at(t)
		for _, q := range []string{"setpu", "estup", "stup", "xetup", "setxp"} {
			hits, _ := f.search(f.tokFrank, "name="+q, 200)
			if got := wheres(hits); !slices.Equal(got, []string{"generic-local:docs/readme-setup.txt", "generic-local:bin/setup", "generic-local:setup-guide.pdf"}) ||
				hits[0].Match != "similar" {
				t.Errorf("%s: %v", q, hits)
			}
		}
		if hits, _ := f.search(f.tokFrank, "name=setutp", 200); len(hits) != 4 || wheres(hits)[0] != "generic-local:tools/settup.exe" {
			t.Errorf("setutp: a swap stands before a letter too many: %v", hits)
		}
	})
	t.Run("R-API-028 an unlisted repository's file is not listed to a reader of its level, nor a private one's", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokFrank, "name=setup&sort=name", 200)
		for _, h := range hits {
			if h.Repository != "generic-local" {
				t.Fatalf("frank finds %s", h.where())
			}
		}
		hits, _ = f.search(f.tokAda, "name=setup-hidden", 200)
		if got := wheres(hits); len(got) == 0 || got[0] != "hidden:setup-hidden.msi" || hits[0].Match != "prefix" {
			t.Fatalf("the administrator finds %v", got)
		}
	})
	t.Run("R-API-028 a page continues by its cursor, and the pages hold the ladder in order", func(t *testing.T) {
		f := f.at(t)
		var got []string
		query := "name=setup&limit=2"
		for range 4 {
			hits, next := f.search(f.tokFrank, query, 200)
			got = append(got, wheres(hits)...)
			if next == "" {
				break
			}
			query = "name=setup&limit=2&cursor=" + url.QueryEscape(next)
		}
		if !slices.Equal(got, ladder) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-028 every readable copy by SHA-256, by sha256:, by an npm sha512- integrity and by MD5", func(t *testing.T) {
		f := f.at(t)
		for _, cs := range []string{
			hex.EncodeToString(f.appSHA256), "sha256:" + strings.ToUpper(hex.EncodeToString(f.appSHA256)),
			"sha512-" + base64.StdEncoding.EncodeToString(f.appSHA512), hex.EncodeToString(f.appMD5),
		} {
			hits, _ := f.search(f.tokCarol, "checksum="+url.QueryEscape(cs), 200)
			if got := wheres(hits); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz", "generic-other:app/1.0/app.tgz"}) {
				t.Fatalf("%s: %v", cs, got)
			}
			hits, _ = f.search(f.tokFrank, "checksum="+url.QueryEscape(cs), 200)
			if got := wheres(hits); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz"}) {
				t.Fatalf("frank, %s: %v", cs, got)
			}
		}
	})
	t.Run("R-API-028 a reader of a repository in part finds the paths it may list there and no other", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokCarol, "name=setup&sort=name&repository=web/generic-other", 200)
		if len(hits) != 0 {
			t.Fatalf("carol finds %v", wheres(hits))
		}
		hits, _ = f.search(f.tokAda, "name=setup&sort=name&repository=web/generic-other", 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-other:secret/setup.msi"}) {
			t.Fatalf("the administrator finds %v", got)
		}
	})
	t.Run("R-API-028 the glob app/**/app.tgz with the repository finds app/1.0/app.tgz", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokFrank, "pathGlob="+url.QueryEscape("app/**/app.tgz")+"&repository=web/generic-local", 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz"}) {
			t.Fatalf("%v", got)
		}
		hits, _ = f.search(f.tokFrank, "pathGlob="+url.QueryEscape("**/*.MSI"), 200)
		if len(hits) != 0 {
			t.Fatalf("a glob is case-sensitive: %v", wheres(hits))
		}
		hits, _ = f.search(f.tokFrank, "pathGlob="+url.QueryEscape("**/*.msi"), 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-local:installers/QuaderSetup.msi"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-028 a virtual repository stands for its members, each row under the member that holds it", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokCarol, "name=app.tgz&repository=web/generic-all", 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz", "generic-other:app/1.0/app.tgz"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-028 a file of a package names its package and version", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokFrank, "name=button", 200)
		if len(hits) != 1 || hits[0].Package == nil || hits[0].Package.Name != "@web/button" || hits[0].Package.Version != "1.0.0" ||
			hits[0].Format != "npm" {
			t.Fatalf("%+v", hits)
		}
	})
	t.Run("R-STOR-016 the description of a file of a package names its package and version as the search does", func(t *testing.T) {
		f := f.at(t)
		a := f.st.Do(f.r, "GET", "/api/v1/projects/web/repositories/npm-local/items?path="+url.QueryEscape("@web/button/-/button-1.0.0.tgz"), f.tokFrank, nil)
		var item struct {
			Package *struct{ ID, Name, Key, Version string }
		}
		if a.Status != 200 || json.Unmarshal(a.Body, &item) != nil {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
		hits, _ := f.search(f.tokFrank, "name=button", 200)
		if item.Package == nil || len(hits) != 1 || hits[0].Package == nil || *item.Package != *hits[0].Package || item.Package.Version != "1.0.0" {
			t.Fatalf("the description names %+v, the search %+v", item.Package, hits)
		}
		a = f.st.Do(f.r, "GET", "/api/v1/projects/web/repositories/generic-local/items?path=bin/setup", f.tokFrank, nil)
		if a.Status != 200 || !strings.Contains(string(a.Body), `"package":null`) {
			t.Fatalf("a generic file: %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-API-028 a hit of a disabled repository says so", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokFrank, "name=retired-tool", 200)
		if len(hits) != 1 || hits[0].where() != "generic-off:retired/retired-tool.bin" || !hits[0].Disabled {
			t.Fatalf("%+v", hits)
		}
		hits, _ = f.search(f.tokFrank, "name=button", 200)
		if len(hits) != 1 || hits[0].Disabled {
			t.Fatalf("%+v", hits)
		}
	})
	t.Run("R-HA-013 a name outside ASCII is found in either case", func(t *testing.T) {
		f := f.at(t)
		hits, _ := f.search(f.tokFrank, "name="+url.QueryEscape("ÖLMANN"), 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-local:Ölmann-Werkzeug.zip"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-028 the order of the last change, newest first", func(t *testing.T) {
		f := f.at(t)
		f.st.Exec(`UPDATE items SET modified_at = now() + interval '1 hour' WHERE path = 'tools/settup.exe'`)
		hits, _ := f.search(f.tokFrank, "name=setup&sort=-modifiedAt&limit=1", 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-local:tools/settup.exe"}) {
			t.Fatalf("%v", got)
		}
	})
	t.Run("R-API-028 a search without a selective filter answers 422 at_least_one at name", func(t *testing.T) {
		f := f.at(t)
		for _, q := range []string{"", "repository=web/generic-local", "pathGlob=" + url.QueryEscape("**/*.x"), "name=a"} {
			_, body := f.search(f.tokFrank, q, 422)
			if q != "name=a" && !strings.Contains(body, `"reason":"at_least_one"`) {
				t.Fatalf("%s: %s", q, body)
			}
		}
		_, _ = f.search(f.tokFrank, "checksum=abc", 422)
		_, _ = f.search(f.tokFrank, "name=setup&sort=-name", 422)
	})
	t.Run("R-API-028 a property selects by itself: every pair must hold, only live files, only what the caller may list", func(t *testing.T) {
		f := f.at(t)
		f.file("generic-local", "app/0.9/app.tgz", "the old app", 0)
		f.st.Exec(`UPDATE items SET trashed_at = now() WHERE path = 'app/0.9/app.tgz'`)
		f.st.Exec(`INSERT INTO item_properties (item_id, key, value)
			SELECT i.id, 'qa.status', 'passed' FROM items i JOIN repositories r ON r.id = i.repo_id
			 WHERE (r.key, i.path) IN (('generic-local', 'app/1.0/app.tgz'), ('generic-local', 'bin/setup'),
			                           ('generic-other', 'app/1.0/app.tgz'), ('generic-local', 'app/0.9/app.tgz'))`)
		f.st.Exec(`INSERT INTO item_properties (item_id, key, value)
			SELECT i.id, 'build', '7' FROM items i WHERE i.path = 'app/1.0/app.tgz'`)
		find := func(token, query string) []string {
			hits, _ := f.search(token, query, 200)
			got := wheres(hits)
			slices.Sort(got)
			return got
		}
		passed := "property=" + url.QueryEscape("qa.status=passed")
		if got := find(f.tokFrank, passed); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz", "generic-local:bin/setup"}) {
			t.Fatalf("frank finds %v", got)
		}
		if got := find(f.tokFrank, passed+"&property="+url.QueryEscape("build=7")); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz"}) {
			t.Fatalf("both pairs: %v", got)
		}
		if got := find(f.tokAda, passed+"&property="+url.QueryEscape("build=7")); !slices.Equal(got, []string{"generic-local:app/1.0/app.tgz", "generic-other:app/1.0/app.tgz"}) {
			t.Fatalf("the administrator finds %v", got)
		}
		if got := find(f.tokFrank, "property="+url.QueryEscape("qa.status=pass")); len(got) != 0 {
			t.Fatalf("a part of the value finds %v", got)
		}
		_, _ = f.search(f.tokFrank, "property=qa.status", 422)
	})
	t.Run("R-API-060 files among the suggestions, and packages by a part and by a similar name", func(t *testing.T) {
		f := f.at(t)
		fileSuggestions(t, f)
	})
	t.Run("R-API-028 a page that read its bound of rows the caller may not list ends short, with a sealed cursor that names none", func(t *testing.T) {
		f := f.at(t)
		f.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, name_fold)
			SELECT r.id, 'secret/hid-' || n || '.bin', 'secret', 'file', i.blob_sha256, 1, 'hid-' || n || '.bin'
			  FROM repositories r, generate_series(1, 20000) n, (SELECT blob_sha256 FROM items WHERE path = 'secret/setup.msi') i
			 WHERE r.key = 'generic-other'`)
		f.file("generic-other", "app/hid-zzz.bin", "zzz", 0)
		f.st.FoldText()
		hits, next := f.search(f.tokCarol, "name=hid-&repository=web/generic-other", 200)
		if len(hits) != 0 || next == "" {
			t.Fatalf("the first page: %v, cursor %q", wheres(hits), next)
		}
		raw, err := base64.RawURLEncoding.DecodeString(next)
		if err != nil || strings.Contains(string(raw), "hid-") || strings.Contains(string(raw), "secret") {
			t.Fatalf("the cursor %s names a row: %v", raw, err)
		}
		hits, next = f.search(f.tokCarol, "name=hid-&repository=web/generic-other&cursor="+url.QueryEscape(next), 200)
		if got := wheres(hits); !slices.Equal(got, []string{"generic-other:app/hid-zzz.bin"}) || next != "" {
			t.Fatalf("the second page: %v, cursor %q", got, next)
		}
	})
	t.Run("R-API-028 a file the caller may not read changes nothing in the answer", func(t *testing.T) {
		f := f.at(t)
		before := f.st.Do(f.r, "GET", "/api/v1/search/items?name=setup", f.tokFrank, nil).Body
		f.file("generic-other", "setup-zzz.bin", "more", 0)
		f.st.FoldText()
		if after := f.st.Do(f.r, "GET", "/api/v1/search/items?name=setup", f.tokFrank, nil).Body; string(after) != string(before) {
			t.Fatalf("before %s\nafter %s", before, after)
		}
	})
}

// fileSuggestions: the kind file suggests files on the ladder; beside packages only files of a format without package names by name
// (an npm tarball is found as its package), and a checksum finds the file of any format. The package suggestions and the package
// list find a part and a similar name (statement C, the trigram prefilter).
func fileSuggestions(t *testing.T, f *fileFixture) {
	get := func(query string) map[string]any {
		t.Helper()
		a := f.st.Do(f.r, "GET", "/api/v1/search/suggestions?"+query, f.tokFrank, nil)
		if a.Status != 200 {
			t.Fatalf("%s: %d %s", query, a.Status, a.Body)
		}
		return a.JSON(t)
	}
	names := func(m map[string]any, member string) []string {
		var out []string
		for _, it := range m[member].(map[string]any)["items"].([]any) {
			e := it.(map[string]any)
			out = append(out, e["repository"].(string)+":"+e["path"].(string))
		}
		return out
	}
	if got := names(get("q=setup&kind=file&limit=3"), "files"); !slices.Equal(got, []string{
		"generic-local:bin/setup", "generic-local:setup-guide.pdf", "generic-local:docs/readme-setup.txt",
	}) {
		t.Fatalf("R-API-062 %v", got)
	}
	if got := names(get("q=button&kind=file"), "files"); !slices.Equal(got, []string{"npm-local:@web/button/-/button-1.0.0.tgz"}) {
		t.Fatalf("R-API-060 the kind file alone: %v", got)
	}
	m := get("q=button&kind=package,file")
	if got := names(m, "files"); len(got) != 0 {
		t.Fatalf("Q-API-501 beside packages an npm tarball is no file suggestion: %v", got)
	}
	sum := sha256.Sum256([]byte("the button"))
	if got := names(get("q="+hex.EncodeToString(sum[:])+"&kind=package,file"), "files"); !slices.Equal(got, []string{
		"npm-local:@web/button/-/button-1.0.0.tgz",
	}) {
		t.Fatalf("Q-API-501 a checksum finds the file of any format: %v", got)
	}
	pkgs := func(q string) []string {
		var out []string
		for _, it := range get("q=" + q + "&kind=package")["packages"].(map[string]any)["items"].([]any) {
			out = append(out, it.(map[string]any)["name"].(string))
		}
		return out
	}
	for _, q := range []string{"buton", "utto"} {
		if got := pkgs(q); !slices.Equal(got, []string{"@web/button"}) {
			t.Fatalf("R-API-062 the package suggestions for %s (statement C): %v", q, got)
		}
	}
	for q, similar := range map[string]any{"buttno": true, "utto": nil} {
		if p := get("q=" + q + "&kind=package")["packages"].(map[string]any)["items"].([]any); len(p) != 1 || p[0].(map[string]any)["similar"] != similar {
			t.Errorf("R-API-062 the suggested package says that its name is only like the text: %s, %v", q, p)
		}
	}
	for _, q := range []string{"buton", "buttno"} {
		a := f.st.Do(f.r, "GET", "/api/v1/packages?sort=relevance&q="+q, f.tokFrank, nil)
		if a.Status != 200 || !strings.Contains(string(a.Body), `"@web/button"`) {
			t.Fatalf("R-API-029 the package list finds a similar name: %d %s", a.Status, a.Body)
		}
	}
}
