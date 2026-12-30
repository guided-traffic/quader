//go:build integration

package terraformremote

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// The remote modules (R-TF-017, Q-TF-12, Q-TF-100): the stub answers as registry.terraform.io on port 443, so its download answers carry
// the production form git::https://github.com/<owner>/<repo>?ref=<commit>, and its codeload route answers as codeload.github.com; its
// module acme/vault/aws lies at an HTTPS archive on the registry's host and acme/dns/aws in a Git repository of the stub's Git host at a
// tag. The replicas dial every name to the stub. The module acme/network/aws has 1.0.0 and 1.1.0, each archive a few hundred bytes.
const (
	modProject  = testenv.DefaultProject
	modUpstream = "registry.terraform.io"
	modName     = "acme/network/aws"
)

// modEnv is one installation with remote Terraform repositories of the stub, and a replica.
type modEnv struct {
	t     *testing.T
	st    *testenv.Stack
	stub  *terraformstub.Server
	r     *testenv.Replica
	admin string
}

// at is the modEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (e *modEnv) at(t *testing.T) *modEnv {
	if e == nil {
		return nil
	}
	c := *e
	c.t = t
	c.st = e.st.For(t)
	return &c
}

// newModEnv starts the stub and an installation with the remote repositories keys, each a remote of the stub with codeload.github.com
// and the stub's Git host as its extra hosts.
func newModEnv(t *testing.T, keys ...string) *modEnv {
	t.Helper()
	hosts := []string{modUpstream, "github.com", "codeload.github.com", terraformstub.DefaultGitHost, "releases.localhost", "127.0.0.1"}
	ss, err := stubkit.NewSelfSigned("terraformstub", hosts...)
	if err != nil {
		t.Fatal(err)
	}
	e := &modEnv{t: t}
	if e.stub, err = terraformstub.New(terraformstub.Config{GitHubHost: "github.com", CodeloadHost: "codeload.github.com"}); err != nil {
		t.Fatal(err)
	}
	run, err := e.stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	dial := map[string]string{}
	for _, h := range []string{modUpstream, "github.com", "codeload.github.com", terraformstub.DefaultGitHost} {
		dial[h+":443"] = run.Addr
	}
	ca := testenv.WriteFile(t, t.TempDir(), "stub-ca.pem", string(ss.CAPEM))
	e.st = testenv.NewStack(t, testenv.StackOptions{Name: "terraformremote", Env: []string{
		"QUADER_PROXY_OUTBOUND_TLS_CA_FILES=[" + strconv.Quote(filepath.ToSlash(ca)) + "]",
		`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`,
		"QUADER_API_RATE_LIMITS_ENABLED=false",
	}})
	for _, k := range keys {
		e.repo(k)
	}
	rita := e.st.User("rita")
	e.st.Bind("admin", rita)
	e.admin = e.st.Token(rita, scope.Scope{Inherit: true, Admin: true})
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-1", DialOverride: dial})
	return e
}

// repo creates a remote Terraform repository of the stub.
func (e *modEnv) repo(key string) {
	e.t.Helper()
	remote := map[string]any{
		"url": "https://" + modUpstream + "/", "extraHosts": []any{
			map[string]any{"pattern": "codeload.github.com", "sendCredentials": false},
			map[string]any{"pattern": terraformstub.DefaultGitHost, "sendCredentials": false},
		},
		"authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{}, "forwardAuthOnRedirect": false,
		"outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000, "sourceNetwork": nil,
		"cacheFillAction": "read",
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	doc, err := json.Marshal(map[string]any{"remote": remote})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "terraform", string(doc))
}

// get is a client's GET of a path below the repository's address, with the administrator's token.
func (e *modEnv) get(repo, path string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, http.MethodGet, "/api/terraform/"+modProject+"/"+repo+"/"+path, e.admin, nil)
}

// archiveOf reads Quader's archive address from a download answer: the URL go-getter fetches, with the grant.
func (e *modEnv) archiveOf(repo string, a testenv.Answer) string {
	e.t.Helper()
	loc := a.Header.Get("X-Terraform-Get")
	u, err := url.Parse(loc)
	prefix := "/api/terraform/" + modProject + "/" + repo + "/"
	if a.Status != http.StatusNoContent || err != nil || !strings.HasSuffix(u.Path, "/archive.tar.gz") || !strings.HasPrefix(u.Path, prefix) ||
		!strings.Contains(u.RawQuery, "qdr_sig=") {
		e.t.Fatalf("download answer: %d %q, want Quader's archive with the grant", a.Status, loc)
	}
	return strings.TrimPrefix(u.Path, prefix) + "?" + u.RawQuery
}

// repoID is the database id of a repository of the default project.
func (e *modEnv) repoID(key string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1 AND r.key = $2`, modProject, key)
}

// TestR_TF_017_ARemotesModules runs the cases on one installation: a GitHub archive fetched once, a refused archive, a module of a
// subdirectory, and the modules of an HTTPS archive and of a Git tag served from the store after the upstream forgot them.
func TestR_TF_017_ARemotesModules(t *testing.T) {
	e := newModEnv(t, "tf-remote", "tf-refuse", "tf-sources")
	t.Run("fetched once", func(t *testing.T) { fetchedOnce(t, e, "tf-remote") })
	t.Run("a refused archive stores nothing", func(t *testing.T) { refusedArchive(t, e, "tf-refuse") })
	t.Run("a module of a subdirectory", func(t *testing.T) { subdirectory(t, e, "tf-remote") })
	t.Run("an HTTPS archive and a Git tag are Quader's", func(t *testing.T) { archiveAndGit(t, e, "tf-sources") })
}

// archiveAndGit: the download answer of a module at an HTTPS archive and of one in a Git repository at a tag names Quader's archive; the
// archive is fetched once (the HTTPS archive by one GET, the Git tag by ls-refs and one fetch of its commit), holds the module's tree at
// its root, the Git repository's link as the file it names (Q-TF-121), and after the upstream forgot the version it is still served from the store, with the same bytes, as is the download answer
// (R-TF-017, the owner's rule of 2026-12-15, Q-TF-100, Q-TF-102).
func archiveAndGit(t *testing.T, e *modEnv, repo string) {
	e = e.at(t)
	e.stub.Reset()
	for _, tc := range []struct{ module, version, kind, method string }{
		{terraformstub.ArchiveModule, "3.0.0", terraformstub.KindArchive, http.MethodGet},
		{terraformstub.GitModule, "4.0.0", terraformstub.KindGit, http.MethodPost},
	} {
		download := "v1/modules/" + tc.module + "/" + tc.version + "/download"
		archive := e.archiveOf(repo, e.get(repo, download))
		first := e.get(repo, archive)
		if names := gzipTarNames(first.Body); first.Status != http.StatusOK || !slices.Contains(names, "main.tf") || !slices.Contains(names, "README.md") {
			t.Fatalf("%s: archive %d %v %.200s", tc.module, first.Status, names, first.Body)
		}
		if got, want := gzipTarFile(first.Body, "docs/README.md"), gzipTarFile(first.Body, "README.md"); tc.module == terraformstub.GitModule && (want == "" || got != want) {
			t.Errorf("%s: the linked file of the commit: %q, want its target's %q", tc.module, got, want)
		}
		if err := e.stub.DropModuleVersion(tc.module, tc.version); err != nil {
			t.Fatal(err)
		}
		again := e.get(repo, archive)
		if again.Status != http.StatusOK || !bytes.Equal(again.Body, first.Body) {
			t.Errorf("%s: the archive after the upstream forgot it: %d, %d bytes of %d", tc.module, again.Status, len(again.Body), len(first.Body))
		}
		e.archiveOf(repo, e.get(repo, download))
	}
	counts := e.stub.Counts()
	if n := counts.OfKind(terraformstub.KindArchive, http.MethodGet); n != 1 {
		t.Errorf("the HTTPS archive was asked %d times, want once", n)
	}
	if n := counts.OfKind(terraformstub.KindGit, http.MethodPost); n != 2 {
		t.Errorf("the Git repository was asked %d times, want twice (ls-refs and the fetch)", n)
	}
}

// fetchedOnce: the version list is the upstream's; the download answer of a GitHub location is Quader's archive with the grant; the
// archive is fetched once from the codeload host, stored without its top directory (main.tf at its root, Q-TF-61) with the version's
// rows, and served from the store afterwards, also to the download answer, which then names it without asking the upstream (R-TF-017,
// Q-TF-12); the README at the archive's root is the version's (R-TF-022).
func fetchedOnce(t *testing.T, e *modEnv, repo string) {
	e = e.at(t)
	if a := e.get(repo, "v1/modules/"+modName+"/versions"); a.Status != http.StatusOK ||
		string(a.Body) != `{"modules":[{"versions":[{"version":"1.1.0"},{"version":"1.0.0"}]}]}` {
		t.Fatalf("versions: %d %s", a.Status, a.Body)
	}
	archive := e.archiveOf(repo, e.get(repo, "v1/modules/"+modName+"/1.0.0/download"))
	var first []byte
	for i := range 2 {
		a := e.get(repo, archive)
		if a.Status != http.StatusOK || !gzipTarFirst(a.Body, "main.tf") {
			t.Fatalf("archive, request %d: %d %.200s", i+1, a.Status, a.Body)
		}
		if i == 0 {
			first = a.Body
		} else if !bytes.Equal(first, a.Body) {
			t.Error("the second answer differs from the first")
		}
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet); n != 1 {
		t.Errorf("the codeload route was asked %d times, want once", n)
	}
	id := e.repoID(repo)
	if n := e.st.Number(`SELECT count(*) FROM tf_versions v JOIN tf_files f USING (repo_id, name, version)
	                      WHERE v.repo_id = $1 AND v.name = $2 AND v.version = '1.0.0' AND v.kind = 'module' AND f.file = 'archive.tar.gz'`, id, modName); n != 1 {
		t.Errorf("the version's rows: %d, want 1", n)
	}
	// The README directly below GitHub's top directory is the module's, read once at the fill (R-TF-022).
	readme := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("terraform", modName))+"/versions/1.0.0/readme", e.admin, nil)
	if html, _ := readme.JSON(t)["html"].(string); readme.Status != http.StatusOK || !strings.Contains(html, "Release 1.0.0 of a fixture") {
		t.Errorf("the README of the filled module: %d %s", readme.Status, readme.Body)
	}
	before := e.stub.Counts().OfKind(terraformstub.KindModuleDownload, "")
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour' WHERE repo_id = $1 AND kind = 'metadata'`, id)
	e.archiveOf(repo, e.get(repo, "v1/modules/"+modName+"/1.0.0/download"))
	if n := e.stub.Counts().OfKind(terraformstub.KindModuleDownload, ""); n != before {
		t.Errorf("the download answer of a held version asked the upstream (%d requests, %d before)", n, before)
	}
	e.st.CopiedOut(e.r, e.admin, "terraform", repo, modName, "1.0.0")
}

// refusedArchive: an archive with a file at its root beside the top directory is refused with 502 upstream_failed naming the rule; no
// item and no row of the version is stored, and the next request gets the same answer without a new transfer (R-TF-017, Q-TF-61,
// R-REPO-040).
func refusedArchive(t *testing.T, e *modEnv, repo string) {
	e = e.at(t)
	e.stub.SetMode(terraformstub.Mode{LooseArchive: []string{modName}})
	e.stub.Reset()
	t.Cleanup(func() { e.stub.SetMode(terraformstub.Mode{}) })
	archive := e.archiveOf(repo, e.get(repo, "v1/modules/"+modName+"/1.1.0/download"))
	for i := range 2 {
		a := e.get(repo, archive)
		if a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "upstream_failed") || !strings.Contains(string(a.Body), "one top directory") {
			t.Fatalf("archive, request %d: %d %s", i+1, a.Status, a.Body)
		}
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet); n != 1 {
		t.Errorf("the codeload route was asked %d times, want once: the refusal is remembered", n)
	}
	id := e.repoID(repo)
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path LIKE 'modules/%/archive.tar.gz'`, id); n != 0 {
		t.Errorf("%d items stored", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM tf_versions WHERE repo_id = $1`, id); n != 0 {
		t.Errorf("%d version rows stored", n)
	}
}

// subdirectory: the stub's acme/subnet/aws lies in modules/subnet of its repository, and its location names it after "//". The download
// answer is Quader's archive with "//modules/subnet" before the grant, as go-getter reads it; the client fetches the archive without the
// subdirectory, which holds the whole repository (the module and the sibling it sources) without GitHub's top directory, fetched from the
// codeload host once; a held version is answered with the subdirectory without asking the upstream, also after the upstream removed it
// and its stored download answer was purged (R-TF-017, Q-TF-60, Q-TF-62, Q-TF-99). The version's README is the subdirectory's, not the
// repository's at the archive's root (R-TF-022, Q-TF-89).
func subdirectory(t *testing.T, e *modEnv, repo string) {
	e = e.at(t)
	e.stub.Reset()
	const subnet = "acme/subnet/aws"
	answer := func() (dir, archive string) {
		t.Helper()
		a := e.get(repo, "v1/modules/"+subnet+"/2.0.0/download")
		loc := a.Header.Get("X-Terraform-Get")
		addr, query, _ := strings.Cut(loc, "?")
		addr, dir, _ = strings.Cut(addr, "/archive.tar.gz//")
		u, err := url.Parse(addr)
		prefix := "/api/terraform/" + modProject + "/" + repo + "/"
		if a.Status != http.StatusNoContent || err != nil || !strings.HasPrefix(u.Path, prefix) || !strings.Contains(query, "qdr_sig=") {
			t.Fatalf("download answer of a subdirectory's module: %d %q", a.Status, loc)
		}
		return dir, strings.TrimPrefix(u.Path, prefix) + "/archive.tar.gz?" + query
	}
	dir, archive := answer()
	if dir != terraformstub.SubnetDir {
		t.Fatalf("the subdirectory of the answer: %q, want %q", dir, terraformstub.SubnetDir)
	}
	a := e.get(repo, archive)
	if names := gzipTarNames(a.Body); a.Status != http.StatusOK || !slices.Contains(names, "modules/subnet/main.tf") || !slices.Contains(names, "modules/shared/main.tf") {
		t.Fatalf("archive: %d %v", a.Status, names)
	}
	// modules/subnet/variables.tf is a link into ../shared in the repository; the archive holds the file it names (Q-TF-121).
	if got, want := gzipTarFile(a.Body, "modules/subnet/variables.tf"), gzipTarFile(a.Body, "modules/shared/variables.tf"); want == "" || got != want {
		t.Errorf("the linked file of the archive: %q, want its target's %q", got, want)
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindCodeload, http.MethodGet); n != 1 {
		t.Errorf("the codeload route was asked %d times, want once", n)
	}
	readme := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("terraform", subnet))+"/versions/2.0.0/readme", e.admin, nil)
	if html, _ := readme.JSON(t)["html"].(string); readme.Status != http.StatusOK || !strings.Contains(html, "Release 2.0.0 of a fixture") ||
		strings.Contains(html, "its modules lie below") {
		t.Errorf("the README of a subdirectory's module: %d %s, want the subdirectory's", readme.Status, readme.Body)
	}
	before := e.stub.Counts().OfKind(terraformstub.KindModuleDownload, "")
	e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 hour' WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
	if dir, _ := answer(); dir != terraformstub.SubnetDir {
		t.Errorf("the subdirectory of a held version's answer: %q", dir)
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindModuleDownload, ""); n != before {
		t.Errorf("the download answer of a held version asked the upstream (%d requests, %d before)", n, before)
	}
	// The fill recorded the subdirectory on the archive. The upstream removes the version and the stored download answer is purged: the
	// held version is answered with that subdirectory and its README without the upstream, whose answer is now a 404 (Q-TF-99).
	id := e.repoID(repo)
	if dir := e.st.Text(`SELECT p.value FROM item_properties p JOIN items i ON i.id = p.item_id
	                      WHERE i.repo_id = $1 AND i.path = $2 AND p.key = 'terraform.subdirectory'`,
		id, "modules/"+subnet+"/2.0.0/archive.tar.gz"); dir != terraformstub.SubnetDir {
		t.Errorf("the archive's terraform.subdirectory: %q, want %q", dir, terraformstub.SubnetDir)
	}
	if err := e.stub.DropModuleVersion(subnet, "2.0.0"); err != nil {
		t.Fatal(err)
	}
	e.st.Exec(`DELETE FROM remote_cache_entries WHERE repo_id = $1 AND path = $2`, id, "modules/"+subnet+"/2.0.0/location")
	if dir, _ := answer(); dir != terraformstub.SubnetDir {
		t.Errorf("the subdirectory of a held version the upstream removed: %q", dir)
	}
	if n := e.stub.Counts().OfKind(terraformstub.KindModuleDownload, ""); n != before {
		t.Errorf("the download answer of a held version without its stored answer asked the upstream (%d requests, %d before)", n, before)
	}
	readme = e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("terraform", subnet))+"/versions/2.0.0/readme", e.admin, nil)
	if html, _ := readme.JSON(t)["html"].(string); readme.Status != http.StatusOK || !strings.Contains(html, "Release 2.0.0 of a fixture") {
		t.Errorf("the README of a held version the upstream removed: %d %s", readme.Status, readme.Body)
	}
}

// gzipTarNames are the entry names of a gzip-compressed tar archive; nil when b is none.
func gzipTarNames(b []byte) []string {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	var names []string
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return names
		}
		names = append(names, h.Name)
	}
}

// gzipTarFile is the content of the regular file name of a gzip-compressed tar archive, "" when it holds none.
func gzipTarFile(b []byte, name string) string {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return ""
		}
		if h.Name == name && h.Typeflag == tar.TypeReg {
			body, _ := io.ReadAll(tr)
			return string(body)
		}
	}
}

// gzipTarFirst reports whether b is a gzip-compressed tar archive whose first entry is name: the stub's archive without its top directory.
func gzipTarFirst(b []byte, name string) bool {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return false
	}
	h, err := tar.NewReader(gz).Next()
	return err == nil && h.Name == name
}
