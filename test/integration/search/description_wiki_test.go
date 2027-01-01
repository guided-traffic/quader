//go:build integration

package search

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // the blobs table keeps an MD5 beside the SHA-256
	"crypto/sha1" //nolint:gosec // the blobs table keeps a SHA-1 beside the SHA-256
	"crypto/sha256"
	"crypto/sha512"
	"encoding/json"
	"io"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible"
	ansiblerows "github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/npm"
	npmrows "github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	nugetrows "github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// wikiWord is a word only the wiki of the versions below holds, describedWord one their descriptions hold.
const (
	wikiWord      = "zebrafinch"
	describedWord = "forms"
)

// dataPorts hands the view adapters the production data ports, as the composition root does.
type dataPorts map[formats.ID]any

func (p dataPorts) FormatData(id formats.ID) any { return p[id] }

// nupkgBlobs serves the bytes of stored blobs by digest, as the blob store does for a ranged read.
type nupkgBlobs map[string][]byte

func (b nupkgBlobs) ReaderAt(_ context.Context, sha []byte, size int64) io.ReaderAt {
	if data := b[string(sha)]; int64(len(data)) == size {
		return bytes.NewReader(data)
	}
	return bytes.NewReader(nil)
}

// TestR_API_029_TheDescriptionSearchStatementsFindNoWikiText: the description search of every format whose Find reads a table that
// holds, or whose version holds, wiki text (R-AUTHZ-034's table: npm, NuGet, Ansible Galaxy; Hugging Face's and Terraform's Find match
// nothing) runs its production statement through the format's view adapter over a version whose README holds a word its description
// does not, written by the data port's own write; the search finds the version by its description and nothing by the README's word
// (R-API-029, Q-API-570). Kit check 15 holds the in-memory ports; this holds the statements of internal/formatdata. Integration
// tier, PostgreSQL alone (no replica), a stack of its own: 0.2 s in the area's run, 1.5 s alone with the stack's start; a version of
// a few hundred bytes per format.
func TestR_API_029_TheDescriptionSearchStatementsFindNoWikiText(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "searchwiki"})
	ctx := context.Background()
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "search-wiki", "web", testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	inTx := func(fn func(tx meta.Tx) error) {
		t.Helper()
		if err := db.InTx(ctx, fn); err != nil {
			t.Fatal(err)
		}
	}
	// version stores a package with one live version in a repository of the default project and returns the ids of the package and
	// the version.
	version := func(repo, format, name, ver string) (pkg, id int64) {
		t.Helper()
		pkg = st.Number(`INSERT INTO packages (repo_id, name, display_name) SELECT id, $2, $2 FROM repositories WHERE key = $1 RETURNING id`, repo, name)
		key, pre := st.VersionKey(format, ver)
		id = st.Number(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) VALUES ($1, $2, $2, $3, $4) RETURNING id`,
			pkg, ver, key, pre)
		return pkg, id
	}
	repoID := func(key string) int64 { return st.Number(`SELECT id FROM repositories WHERE key = $1`, key) }
	// file stores the bytes as a blob and an item of the repository at the path, and returns the item's id.
	file := func(repo int64, p string, data []byte) int64 {
		t.Helper()
		sum := sha256.Sum256(data)
		st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, $5)`, sum[:], sha1Of(data), md5Of(data), sha512Of(data), int64(len(data)))
		return st.Number(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) VALUES ($1, $2, $3, 'file', $4, $5) RETURNING id`,
			repo, p, path.Dir(p), sum[:], int64(len(data)))
	}
	// find runs the format's description search over the repositories by a text.
	find := func(t *testing.T, f formats.Format, ports dataPorts, repos []string, text string) []formats.VersionID {
		t.Helper()
		ids, err := f.View().Find(ctx, ports, formats.ViewFind{Repos: repos, Text: text}, 10)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(ids)
		return ids
	}
	// holds asserts the search: the versions want by the described word, none by the wiki's word.
	holds := func(t *testing.T, f formats.Format, ports dataPorts, repos []string, want ...int64) {
		t.Helper()
		var w []formats.VersionID
		for _, id := range want {
			w = append(w, formats.VersionID(id))
		}
		slices.Sort(w)
		if got := find(t, f, ports, repos, describedWord); !slices.Equal(got, w) {
			t.Fatalf("the description search finds %v by %q, want %v: the case searches nothing", got, describedWord, w)
		}
		if got := find(t, f, ports, repos, wikiWord); len(got) != 0 {
			t.Errorf("the description search finds the versions %v by %q, a word only their wiki holds", got, wikiWord)
		}
	}

	t.Run("R-API-029 npm: the README column and a manifest's readme member are not searched", func(t *testing.T) {
		st := st.For(t)
		st.Repository("npm-local", "local", "npm", `{}`)
		port, err := npmdata.New(npmdata.Options{DB: db, Recorder: audit.Nop{}})
		if err != nil {
			t.Fatal(err)
		}
		pkg, id := version("npm-local", "npm", "@web/widget", "1.0.0")
		readme := "# widget\n\nThe " + wikiWord + " guide.\n"
		manifest, err := json.Marshal(map[string]string{"name": "@web/widget", "version": "1.0.0", "description": "Widgets for " + describedWord, "readme": readme})
		if err != nil {
			t.Fatal(err)
		}
		inTx(func(tx meta.Tx) error {
			return port.Publish(ctx, tx, npmrows.PublishInput{
				RepoID: repoID("npm-local"), PackageID: pkg, VersionID: id, Name: "@web/widget", NameFold: "@web/widget", Version: "1.0.0",
				Manifest: manifest, Integrity: "sha512-AAAA", Shasum: strings.Repeat("a", 40), Readme: readme, ReadmeFilename: "README.md",
				Tag: "latest", Tags: map[string]string{"latest": "1.0.0"}, At: time.Now(),
			})
		})
		if got := st.Number(`SELECT count(*) FROM npm_versions WHERE version_id = $1 AND readme LIKE '%' || $2 || '%' AND manifest ->> 'readme' LIKE '%' || $2 || '%'`, id, wikiWord); got != 1 {
			t.Fatalf("the row holds no README with %q", wikiWord)
		}
		holds(t, npm.New(), dataPorts{npm.ID: port}, []string{"it/npm-local"}, id)
	})

	t.Run("R-API-029 NuGet: the README file of the stored package is not searched", func(t *testing.T) {
		st := st.For(t)
		st.Repository("nuget-local", "local", "nuget", `{}`)
		nupkg := zipOf(t, map[string]string{
			"Acme.Widgets.nuspec": `<?xml version="1.0"?><package><metadata><id>Acme.Widgets</id><version>1.0.0</version></metadata></package>`,
			"docs/README.md":      "# Widgets\n\nThe " + wikiWord + " guide.\n",
		})
		sum := sha256.Sum256(nupkg)
		port, err := nugetdata.New(nugetdata.Options{DB: db, Recorder: audit.Nop{}, Blobs: nupkgBlobs{string(sum[:]): nupkg}, Jobs: jobs.NewQueue(jobs.QueueOptions{})})
		if err != nil {
			t.Fatal(err)
		}
		repo := repoID("nuget-local")
		item := file(repo, "acme.widgets/1.0.0/acme.widgets.1.0.0.nupkg", nupkg)
		_, id := version("nuget-local", "nuget", "acme.widgets", "1.0.0")
		st.Exec(`UPDATE package_versions SET lead_item_id = $2 WHERE id = $1`, id, item)
		inTx(func(tx meta.Tx) error {
			return port.InsertVersion(ctx, tx, nugetrows.VersionInput{
				RepoID: repo, VersionID: id, LowerID: "acme.widgets", DeclaredID: "Acme.Widgets", OriginalVersion: "1.0.0", LowerVersion: "1.0.0",
				SortKey: []byte{1}, PublishedAt: time.Now(), Metadata: []byte(`{"description":"Widgets for ` + describedWord + `","readme":"docs/README.md"}`),
				Description: "Widgets for " + describedWord, Origin: nugetrows.OriginPush,
			})
		})
		if d, err := port.ViewDetails(ctx, []int64{id}, true); err != nil || len(d) != 1 || !strings.Contains(d[0].Readme, wikiWord) {
			t.Fatalf("the version's README does not hold %q: %+v %v", wikiWord, d, err)
		}
		holds(t, nuget.New(), dataPorts{nuget.ID: port}, []string{"it/nuget-local"}, id)
	})

	t.Run("R-API-029 Ansible Galaxy: a collection's README, documentation and entries and a role's README are not searched", func(t *testing.T) {
		st := st.For(t)
		st.Repository("ansible-local", "local", "ansible", `{}`)
		st.Repository("ansible-remote", "remote", "ansible", `{"remote":{"url":"https://galaxy.example.test/api/"}}`)
		port, err := ansibledata.New(ansibledata.Options{DB: db, Recorder: audit.Nop{}})
		if err != nil {
			t.Fatal(err)
		}
		local, remote := repoID("ansible-local"), repoID("ansible-remote")
		item := file(local, "collections/acme/widgets/acme-widgets-1.0.0.tar.gz", []byte("archive"))
		_, collection := version("ansible-local", "ansible", "acme.widgets", "1.0.0")
		_, role := version("ansible-remote", "ansible", "role/16", "1.0.0")
		key, _ := st.VersionKey("ansible", "1.0.0")
		wiki := "# acme.widgets\n\nThe " + wikiWord + " guide.\n"
		inTx(func(tx meta.Tx) error {
			if err := port.PutVersion(ctx, tx, ansiblerows.VersionRow{
				RepoID: local, Name: "acme.widgets", Version: "1.0.0", SortKey: key, ItemID: item, Size: 1, PublishedBy: "it",
				CollectionInfo: []byte(`{"description":"Widgets for ` + describedWord + `","tags":["tools"]}`), PublishedAt: time.Now(),
			}, ansiblerows.Audit{}, ansiblerows.PublishInfo{}); err != nil {
				return err
			}
			if err := port.PutDocs(ctx, tx, local, "acme.widgets", "1.0.0", ansiblerows.DocSet{
				Source: ansiblerows.DocSourceGenerated, Generator: 1,
				Readme:  &ansiblerows.DocFile{Name: "README.md", Format: ansiblerows.DocFormatMarkdown, Body: wiki},
				Files:   []ansiblerows.DocFile{{Name: "docs/guide.md", Format: ansiblerows.DocFormatMarkdown, Body: wiki}},
				Entries: []ansiblerows.DocEntry{{Type: "module", Name: "widget", ShortDescription: "The " + wikiWord + " module", SearchText: "widget " + wikiWord}},
			}); err != nil {
				return err
			}
			if err := port.PutRoles(ctx, tx, remote, "", []ansiblerows.Role{{ID: "16", Owner: "acme", Name: "widget", Description: "Widgets for " + describedWord, Tags: []string{"tools"}}}); err != nil {
				return err
			}
			return port.SetRoleReadme(ctx, tx, remote, "16", ansiblerows.RoleReadme{State: ansiblerows.RoleReadmeAvailable, File: "README.md", HTML: "<p>The " + wikiWord + " guide.</p>"})
		})
		if got := st.Number(`SELECT (SELECT count(*) FROM ansible_doc_files WHERE body LIKE '%' || $1 || '%') + (SELECT count(*) FROM ansible_doc_entries WHERE search_text LIKE '%' || $1 || '%')
		                       + (SELECT count(*) FROM ansible_roles WHERE readme_html LIKE '%' || $1 || '%')`, wikiWord); got != 4 {
			t.Fatalf("the documentation rows hold %q %d times, want the README, a file, an entry and the role's README", wikiWord, got)
		}
		holds(t, ansible.New(), dataPorts{ansible.ID: port}, []string{"it/ansible-local", "it/ansible-remote"}, collection, role)
	})
}

// zipOf builds a zip archive of the files, in name order.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		w, err := zw.Create(n)
		if err == nil {
			_, err = w.Write([]byte(files[n]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha1Of(b []byte) []byte   { s := sha1.Sum(b); return s[:] } //nolint:gosec // the digest the table keeps
func md5Of(b []byte) []byte    { s := md5.Sum(b); return s[:] }  //nolint:gosec // the digest the table keeps
func sha512Of(b []byte) []byte { s := sha512.Sum512(b); return s[:] }
