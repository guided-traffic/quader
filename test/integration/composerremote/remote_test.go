//go:build integration

package composerremote

import (
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Composer's shasum
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/composerstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// Integration, area composerremote: one installation, four remotes over the stub (Packagist's shape with the malware list and a
// credential, one without the list, one whose metadata-url names a host outside extraHosts, one whose upstream fails) and a local,
// versions of a few hundred bytes (R-COMPOSER-014 to R-COMPOSER-017, R-COMPOSER-022). The stub's counts show each document asked once per freshness period and an archive
// once; the rows show the fills, the held version, the abandoned mark and the purge leaving nothing.
func TestR_COMPOSER_014_To_R_COMPOSER_017_ARemoteReadsAComposerRepository(t *testing.T) {
	e := newEnv(t)
	h100, h110, h120, hdev := version("acme/hello", "1.0.0"), version("acme/hello", "1.1.0"), version("acme/hello", "1.2.0"), version("acme/hello", "dev-main")
	h100.Body = composertest.Archive(composertest.Spec{Name: h100.Name, Version: h100.Version, Readme: "# Hello\n\nGreets a coyote.\n"})
	e.stub.SetRegistry("packagist", composerstub.Registry{Lists: true})
	e.stub.SetPackage("packagist", "acme/hello", h120, h110, h100, hdev)
	signed := version("acme/signed", "1.0.0")
	signed.Shasum = true
	e.stub.SetPackage("packagist", "acme/signed", signed)
	tampered := version("acme/tampered", "0.1.0")
	tampered.Shasum, tampered.Tampered = true, true
	e.stub.SetPackage("packagist", "acme/tampered", tampered)
	d010, d020 := version("acme/dropped", "0.1.0"), version("acme/dropped", "0.2.0")
	e.stub.SetPackage("packagist", "acme/dropped", d020, d010)
	old := version("acme/old", "1.0.0")
	old.Abandoned = "acme/new"
	e.stub.SetPackage("packagist", "acme/old", old)
	foreign := version("acme/foreign", "1.0.0")
	foreign.DistHost = composerstub.ForeignHost
	e.stub.SetPackage("packagist", "acme/foreign", foreign)
	e.repo("composer-remote", "packagist", withPassword)
	// R-CUR-001: a rule that holds back hello 1.1.0, written in the format's canon (R-CUR-006), as the API folds it.
	e.st.DeliveryRule("composer-remote", testenv.VersionRule("acme/hello", "1.1.0", "block"))
	// The upstream's 500 and 429 on a remote of their own, whose circuit they may open.
	e.stub.SetPackage("failing", "acme/broken", version("acme/broken", "1.0.0"))
	e.stub.Fail("failing", "acme/broken", http.StatusInternalServerError)
	e.stub.SetPackage("failing", "acme/busy", version("acme/busy", "1.0.0"))
	e.stub.Fail("failing", "acme/busy", http.StatusTooManyRequests)
	e.repo("composer-failing", "failing")
	// R-COMPOSER-022: an upstream without filter lists.
	e.stub.SetPackage("plain", "acme/hello", h100)
	c100, c200 := version("acme/cut", "1.0.0"), version("acme/cut", "2.0.0")
	e.stub.SetPackage("plain", "acme/cut", c200, c100)
	k100, kbranch, klater := version("acme/held", "1.0.0"), version("acme/held", "dev-feature/x"), version("acme/held", "dev-feature/y")
	e.stub.SetPackage("plain", "acme/held", k100, kbranch, klater)
	e.repo("composer-plain", "plain")
	// Two remotes whose documents name acme/held at the same addresses, in one virtual repository.
	e.stub.SetPackage("twin", "acme/held", k100, kbranch, klater)
	e.repo("composer-first", "plain")
	e.repo("composer-second", "twin")
	e.virtual("composer-both", "composer-first", "composer-second")
	// R-COMPOSER-014: a metadata-url on a host outside extraHosts.
	e.stub.SetRegistry("foreign", composerstub.Registry{MetadataHost: composerstub.ForeignHost})
	e.stub.SetPackage("foreign", "acme/hello", h100)
	e.repo("composer-foreign", "foreign")
	e.st.Repository("composer-release", "local", "composer", "")
	uploader := catalogueRepos(e)
	e.start()

	t.Run("packages.json and a document twice are asked once, and the document names Quader alone", func(t *testing.T) {
		e := e.at(t)
		var root map[string]any
		for range 2 {
			root = e.get("composer-remote", "packages.json").JSON(t)
		}
		if mu, _ := root["metadata-url"].(string); !strings.Contains(mu, "/api/composer/"+project+"/composer-remote/p2/%package%.json") {
			t.Errorf("the remote's metadata-url %v", root["metadata-url"])
		}
		if f, _ := root["filter"].(map[string]any); f["metadata"] != true || f["lists"] == nil || f["summary-url"] != nil {
			t.Errorf("the remote's filter %v, want the malware list with metadata true and no summary-url", root["filter"])
		}
		var entries map[string]entry
		var top map[string]json.RawMessage
		for range 2 {
			entries, top = document(t, e.get("composer-remote", "p2/acme/hello.json"), "acme/hello")
		}
		if len(entries) != 2 || entries["1.2.0"].members == nil || entries["1.0.0"].members == nil {
			t.Fatalf("the document lists %d versions, want 1.2.0 and 1.0.0 and 1.1.0 held back by the rule", len(entries))
		}
		for v, en := range entries {
			if _, ok := en.members["source"]; ok {
				t.Errorf("%s serves its source", v)
			}
			if _, ok := en.members["notification-url"]; ok {
				t.Errorf("%s serves its notification-url", v)
			}
			if !strings.Contains(en.dist.URL, "/api/composer/"+project+"/composer-remote/dist/acme/hello/") || strings.Contains(en.dist.URL, "composer.localhost") {
				t.Errorf("%s's dist %s is not on Quader", v, en.dist.URL)
			}
		}
		if !bytes.Contains(top["filter"], []byte(`"the stub's mark"`)) {
			t.Errorf("the document's filter %s, want the upstream's", top["filter"])
		}
		if n := e.stub.Counts().OfKind(composerstub.KindRoot, ""); n != 1 {
			t.Errorf("the upstream's packages.json was asked %d times, want once within its 600 s", n)
		}
		if n := e.requests(composerstub.KindDocument, "/p2/acme/hello.json"); n != 1 {
			t.Errorf("the document was asked %d times, want once within its 600 s", n)
		}
		dev, _ := document(t, e.get("composer-remote", "p2/acme/hello~dev.json"), "acme/hello")
		if _, ok := dev["dev-main"]; len(dev) != 1 || !ok {
			t.Errorf("the dev document lists %d versions, want dev-main", len(dev))
		}
		if c := e.stub.Counts(); c.WithAuth(composerstub.RepoHost, "Basic") == 0 || c.WithAuth(composerstub.RepoHost, "") != 0 {
			t.Error("the repository host's requests did not all carry the remote's credential")
		}
	})

	t.Run("an archive is fetched once through the API host's 302 and its SHA-1 is stated once stored", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []composerstub.Version{h100, hdev, signed} {
			for range 2 {
				if a := e.get("composer-remote", dist(v)); a.Status != http.StatusOK || !bytes.Equal(a.Body, v.Body) {
					t.Fatalf("%s: %d %.200s", dist(v), a.Status, a.Body)
				}
			}
			if n := e.requests(composerstub.KindArchive, "/"+v.Reference()+".zip"); n != 1 {
				t.Errorf("the files host was asked for %s %s %d times, want once", v.Name, v.Version, n)
			}
		}
		c := e.stub.Counts()
		if c.OfKind(composerstub.KindZipball, "") != 3 || c.WithAuth(composerstub.APIHost, "Basic") != 3 || c.WithAuth(composerstub.FilesHost, "") != 3 {
			t.Errorf("the API host and the files host: %+v, want three 302s with the credential and three archives without it", c.Entries)
		}
		if n := e.st.Number(`SELECT count(*) FROM composer_versions WHERE repo_id = $1 AND state = 'live'`, e.repoID("composer-remote")); n != 3 {
			t.Errorf("%d version rows, want the three fetched archives'", n)
		}
		entries, _ := document(t, e.get("composer-remote", "p2/acme/hello.json"), "acme/hello")
		if got, want := entries["1.0.0"].dist.Shasum, sha1Hex(h100.Body); got != want {
			t.Errorf("1.0.0's shasum %q, want the stored archive's %s", got, want)
		}
		if got := entries["1.2.0"].dist.Shasum; got != "" {
			t.Errorf("1.2.0's shasum %q, want the upstream's empty one", got)
		}
	})

	t.Run("a held-back version, one no document names, a mismatching archive and a foreign dist store nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.stub.Counts().OfKind(composerstub.KindZipball, "")
		if a := e.get("composer-remote", dist(h110)); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "not_allowed_in_repository") {
			t.Errorf("the held-back version: %d %.200s, want 403 not_allowed_in_repository", a.Status, a.Body)
		}
		if a := e.get("composer-remote", "dist/acme/hello/1.0.0/"+strings.Repeat("0", 40)+".zip"); a.Status != http.StatusNotFound {
			t.Errorf("an archive no document names: %d %.200s, want 404", a.Status, a.Body)
		}
		if n := e.stub.Counts().OfKind(composerstub.KindZipball, ""); n != before {
			t.Errorf("the stub was asked for %d archives, want none", n-before)
		}
		if a := e.get("composer-remote", dist(tampered)); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "upstream_integrity_mismatch") {
			t.Errorf("the tampered archive: %d %.300s, want 502 upstream_integrity_mismatch", a.Status, a.Body)
		}
		if a := e.get("composer-remote", dist(foreign)); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "foreign_host_denied") {
			t.Errorf("a dist outside extraHosts: %d %.300s, want 502 foreign_host_denied", a.Status, a.Body)
		}
		for _, v := range []composerstub.Version{tampered, foreign} {
			if n := e.items("composer-remote", dist(v)); n != 0 {
				t.Errorf("%d items of %s, want none", n, v.Name)
			}
		}
		if n := e.stub.Counts().OnHost(composerstub.ForeignHost); n != 0 {
			t.Errorf("the foreign host was asked %d times", n)
		}
	})

	t.Run("an unknown package's 404 is remembered, a 500 is a 502 and a 429 a 503", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("composer-remote", "p2/acme/nothing.json"); a.Status != http.StatusNotFound {
				t.Errorf("an unknown package: %d %.200s, want 404", a.Status, a.Body)
			}
		}
		if n := e.requests(composerstub.KindDocument, "/p2/acme/nothing.json"); n != 1 {
			t.Errorf("the stub was asked for the unknown package %d times, want once within its 600 s", n)
		}
		if a := e.get("composer-failing", "p2/acme/broken.json"); a.Status != http.StatusBadGateway {
			t.Errorf("the stub's 500: %d %.200s, want 502", a.Status, a.Body)
		}
		if a := e.get("composer-failing", "p2/acme/busy.json"); a.Status != http.StatusServiceUnavailable || a.Header.Get("Retry-After") == "" {
			t.Errorf("the stub's 429: %d %v %.200s, want 503 with Retry-After", a.Status, a.Header, a.Body)
		}
	})

	t.Run("a package the upstream drops stays served with the version the remote stored", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("composer-remote", dist(d010)); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %.200s", dist(d010), a.Status, a.Body)
		}
		e.stub.SetPackage("packagist", "acme/dropped")
		e.expire("composer-remote")
		// The upstream's 404 of a stored document: its stored copy is served (R-REPO-029, Q-REPO-494) and the versions the remote
		// stored carry R-REPO-079's mark.
		a := e.get("composer-remote", "p2/acme/dropped.json")
		if !strings.Contains(a.Header.Get("Cache-Status"), "upstream-gone") {
			t.Errorf("the dropped package's Cache-Status %q, want upstream-gone", a.Header.Get("Cache-Status"))
		}
		if entries, _ := document(t, a, "acme/dropped"); entries["0.1.0"].members == nil {
			t.Errorf("the dropped package lists %d versions, none of them the stored 0.1.0", len(entries))
		}
		if n := e.st.Number(`SELECT count(*) FROM version_upstream_gone g JOIN packages p ON p.id = g.package_id
			WHERE p.repo_id = $1 AND p.name = 'acme/dropped'`, e.repoID("composer-remote")); n != 1 {
			t.Errorf("%d versions of acme/dropped marked as gone from the upstream, want the stored 0.1.0", n)
		}
		if a := e.get("composer-remote", dist(d010)); a.Status != http.StatusOK || !bytes.Equal(a.Body, d010.Body) {
			t.Errorf("the held archive: %d %.200s", a.Status, a.Body)
		}
	})

	t.Run("the upstream's abandoned is the package's mark", func(t *testing.T) {
		e := e.at(t)
		document(t, e.get("composer-remote", "p2/acme/old.json"), "acme/old")
		if got := e.st.Text(`SELECT COALESCE(replacement, '') FROM composer_abandoned WHERE repo_id = $1 AND name = 'acme/old'`, e.repoID("composer-remote")); got != "acme/new" {
			t.Errorf("the mark names %q, want acme/new", got)
		}
	})

	t.Run("an upstream without lists announces none, and a metadata-url outside extraHosts is a 502", func(t *testing.T) {
		e := e.at(t)
		if root := e.get("composer-plain", "packages.json").JSON(t); root["filter"] != nil {
			t.Errorf("the plain remote's filter %v, want none", root["filter"])
		}
		document(t, e.get("composer-plain", "p2/acme/hello.json"), "acme/hello")
		if a := e.get("composer-foreign", "p2/acme/hello.json"); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "foreign_host_denied") {
			t.Errorf("a metadata-url outside extraHosts: %d %.300s, want 502 foreign_host_denied", a.Status, a.Body)
		}
	})

	t.Run("checksumPolicy require is refused", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/composer-remote", e.admin,
			map[string]any{"remote": map[string]any{"integrity": map[string]any{"checksumPolicy": "require"}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), "/remote/integrity/checksumPolicy") ||
			!strings.Contains(string(a.Body), `"reason":"not_for_kind"`) {
			t.Errorf("%d %.300s, want 422 not_for_kind at /remote/integrity/checksumPolicy", a.Status, a.Body)
		}
	})

	t.Run("a removed archive leaves its version's tombstone and the next request stores it again", func(t *testing.T) {
		e := e.at(t)
		row := func() string {
			return e.st.Text(`SELECT state FROM composer_versions WHERE repo_id = $1 AND name = 'acme/signed'`, e.repoID("composer-remote"))
		}
		items := "/api/v1/projects/" + project + "/repositories/composer-remote/items?path=" + url.QueryEscape(dist(signed))
		if a := e.st.Do(e.r, http.MethodDelete, items, e.admin, nil); a.Status != http.StatusNoContent || row() != "deleted" {
			t.Fatalf("the delete: %d %.200s, the row %q", a.Status, a.Body, row())
		}
		before := e.requests(composerstub.KindArchive, "/"+signed.Reference()+".zip")
		if a := e.get("composer-remote", dist(signed)); a.Status != http.StatusOK || !bytes.Equal(a.Body, signed.Body) || row() != "live" {
			t.Fatalf("the archive after its delete: %d %.200s, the row %q", a.Status, a.Body, row())
		}
		if n := e.requests(composerstub.KindArchive, "/"+signed.Reference()+".zip") - before; n != 1 {
			t.Errorf("the archive after its delete was fetched %d times, want once", n)
		}
	})

	t.Run("R_COMPOSER_025 a remote's version shows its archive's README and is promoted into a local with it", func(t *testing.T) {
		e := e.at(t)
		page := "/api/v1/packages/" + view.ID("composer", "acme/hello") + "/versions/1.0.0/readme"
		if a := e.st.Do(e.r, http.MethodGet, page, e.admin, nil); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "Greets a coyote.") {
			t.Errorf("the README of the fetched 1.0.0: %d %s", a.Status, a.Body)
		}
		op := "/api/v1/projects/" + project + "/repositories/composer-remote/packages/acme%2Fhello/versions/1.0.0/copy"
		if a := e.st.Do(e.r, http.MethodPost, op, e.admin, map[string]any{"target": project + "/composer-release"}); a.Status != http.StatusOK {
			t.Fatalf("the copy: %d %s", a.Status, a.Body)
		}
		entries, _ := document(t, e.get("composer-release", "p2/acme/hello.json"), "acme/hello")
		en, ok := entries["1.0.0"]
		var require map[string]string
		if ok {
			_ = json.Unmarshal(en.members["require"], &require)
		}
		if !ok || len(entries) != 1 || !strings.HasSuffix(en.dist.URL, "/composer-release/acme/hello/1.0.0.zip") ||
			en.dist.Shasum != sha1Hex(h100.Body) || require["php"] != ">=8.1" {
			t.Fatalf("the local lists %+v", entries)
		}
		if _, ok := en.members["source"]; ok {
			t.Error("the local serves the upstream's source")
		}
		if n := e.st.Number(`SELECT count(*) FROM composer_versions WHERE repo_id = $1 AND readme_file = 'README.md'
			AND readme = convert_to(E'# Hello\n\nGreets a coyote.\n', 'UTF8')`, e.repoID("composer-release")); n != 1 {
			t.Error("the copy's row does not keep the README")
		}
		if a := e.get("composer-release", "acme/hello/1.0.0.zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, h100.Body) {
			t.Errorf("the local's archive: %d, %d bytes", a.Status, len(a.Body))
		}
	})

	t.Run("the purge of a restore leaves nothing and an archive asked first fills its document", func(t *testing.T) {
		e := e.at(t)
		tables := []string{"remote_cache_entries", "composer_versions", "composer_abandoned"}
		for _, tb := range tables {
			if e.count(tb, "composer-remote") == 0 {
				t.Fatalf("no rows of %s before the purge", tb)
			}
		}
		loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
		if err != nil {
			t.Fatal(err)
		}
		db, err := postgres.Open(context.Background(), loaded.Config.Database, "composer-purge", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		purged := false
		for _, p := range fixup.Purgers() {
			if p.Name == "composer-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				purged = true
			}
		}
		if !purged {
			t.Fatal("no purger composer-remote")
		}
		for _, tb := range tables {
			if n := e.count(tb, "composer-remote"); n != 0 {
				t.Errorf("%d rows of %s left after the purge", n, tb)
			}
		}
		if n := e.items("composer-remote", dist(h100)); n != 0 {
			t.Errorf("%d items of hello 1.0.0 left after the purge", n)
		}
		docs := e.requests(composerstub.KindDocument, "/p2/acme/hello.json")
		if a := e.get("composer-remote", dist(h100)); a.Status != http.StatusOK || !bytes.Equal(a.Body, h100.Body) {
			t.Fatalf("the archive asked first after the purge: %d %.200s", a.Status, a.Body)
		}
		if n := e.requests(composerstub.KindDocument, "/p2/acme/hello.json"); n != docs+1 {
			t.Errorf("the archive asked first read the document %d times, want once", n-docs)
		}
	})

	catalogueCases(t, e, uploader)

	t.Run("R-EP-014 the raw files of an endpoint with rules hold the archives of the exposed versions alone", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []composerstub.Version{c100, c200} {
			if a := e.get("composer-plain", dist(v)); a.Status != http.StatusOK || e.items("composer-plain", dist(v)) != 1 {
				t.Fatalf("the default endpoint stores %s: %d %.200s", v.Version, a.Status, a.Body)
			}
		}
		acme := e.st.ServiceAccount("customer-acme")
		e.st.Policy("composer-customer", []string{"read"}, []string{"composer-plain"}, acme)
		tok := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, `{"name":"cut-2","repository":"`+project+`/composer-plain",`+
			`"packages":{"include":["acme/cut"],"exclude":[]},"versions":{"include":[],"exclude":[],"range":">=2.0"},"prereleases":false}`)
		if rule.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", rule.Status, rule.Body)
		}
		on := func(p string) testenv.Answer {
			return e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, p, tok, nil, "Quader-Authz-Min-Epoch", rule.Header.Get("Quader-Authz-Epoch"))
		}
		files := "/files/" + project + "/composer-plain/"
		if a := on(files + dist(c200)); a.Status != http.StatusOK || !bytes.Equal(a.Body, c200.Body) {
			t.Errorf("the exposed version's archive: %d %.200s", a.Status, a.Body)
		}
		if a := on(files + dist(c100)); a.Status != http.StatusNotFound {
			t.Errorf("the hidden version's archive: %d, want the 404 of a missing file", a.Status)
		}
		list := on("/api/v1/projects/" + project + "/repositories/composer-plain/children?recursive=true&folders=false")
		if list.Status != http.StatusOK || !bytes.Contains(list.Body, []byte(dist(c200))) || bytes.Contains(list.Body, []byte(dist(c100))) {
			t.Errorf("the listing: %d %s, want 2.0.0's archive and not 1.0.0's", list.Status, list.Body)
		}
	})

	t.Run("R-CUR-016 a discard of a version removes its archive", func(t *testing.T) {
		e := e.at(t)
		e.st.MustPutDeliveryRule(e.r, e.admin, "composer-plain", testenv.VersionRule("acme/cut", "1.0.0", "block"))
		e.st.WaitDelivered(t, e.r, e.admin, "composer-plain", "acme/cut", "1.0.0", false)
		a := e.st.Do(e.r, http.MethodPost, testenv.ManagementURL(project, "composer-plain")+"/examinations/discard", e.admin,
			map[string]any{"name": "acme/cut", "version": "1.0.0"})
		if a.Status != http.StatusOK || e.items("composer-plain", dist(c100)) != 0 || e.items("composer-plain", dist(c200)) != 1 {
			t.Errorf("the discard of 1.0.0: %d %s, its archive %d times, 2.0.0's %d times, want none and once", a.Status, a.Body,
				e.items("composer-plain", dist(c100)), e.items("composer-plain", dist(c200)))
		}
	})

	t.Run("R-COMPOSER-027 an archive under a hash is a file of the version its row names", func(t *testing.T) {
		e := e.at(t)
		raw := func(v composerstub.Version) testenv.Answer {
			return e.st.Do(e.r, http.MethodGet, "/files/"+project+"/composer-plain/"+dist(v), e.admin, nil)
		}
		for _, v := range []composerstub.Version{k100, kbranch} {
			if a := e.get("composer-plain", dist(v)); a.Status != http.StatusOK || raw(v).Status != http.StatusOK {
				t.Fatalf("%s before the rule: %d %.200s, the raw file %d", v.Version, a.Status, a.Body, raw(v).Status)
			}
		}
		e.st.MustPutDeliveryRule(e.r, e.admin, "composer-plain", testenv.VersionRule("acme/held", "dev-feature/x", "block"))
		e.st.WaitDelivered(t, e.r, e.admin, "composer-plain", "acme/held", "dev-feature/x", false)
		if a, f := e.get("composer-plain", dist(kbranch)), raw(kbranch); a.Status != http.StatusForbidden || f.Status != http.StatusForbidden {
			t.Errorf("the blocked branch's archive: %d, its raw file %d %.200s, want 403 for both", a.Status, f.Status, f.Body)
		}
		if a := raw(k100); a.Status != http.StatusOK || !bytes.Equal(a.Body, k100.Body) {
			t.Errorf("the raw file of 1.0.0: %d %.200s", a.Status, a.Body)
		}
		a := e.st.Do(e.r, http.MethodPost, testenv.ManagementURL(project, "composer-plain")+"/examinations/discard", e.admin,
			map[string]any{"name": "acme/held", "version": "dev-feature/x"})
		if a.Status != http.StatusOK || e.items("composer-plain", dist(kbranch)) != 0 || e.items("composer-plain", dist(k100)) != 1 {
			t.Errorf("the discard of the branch: %d %s, its archive %d times, 1.0.0's %d times, want none and once", a.Status, a.Body,
				e.items("composer-plain", dist(kbranch)), e.items("composer-plain", dist(k100)))
		}
	})

	t.Run("R-COMPOSER-027 a virtual repository takes an archive under a hash from the member whose rules deliver its version", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("composer-both", dist(kbranch)); a.Status != http.StatusOK || e.items("composer-first", dist(kbranch)) != 1 {
			t.Fatalf("before the rules: %d, stored in the first member %d times, want once", a.Status, e.items("composer-first", dist(kbranch)))
		}
		for _, v := range []composerstub.Version{kbranch, klater} {
			e.st.MustPutDeliveryRule(e.r, e.admin, "composer-first", testenv.VersionRule("acme/held", v.Version, "block"))
			e.st.WaitDelivered(t, e.r, e.admin, "composer-first", "acme/held", v.Version, false)
		}
		for name, v := range map[string]composerstub.Version{"stored in the first member": kbranch, "stored in none": klater} {
			a := e.get("composer-both", dist(v))
			if from := a.Header.Get("Quader-Resolved-From"); a.Status != http.StatusOK || !bytes.Equal(a.Body, v.Body) || from != "composer-second" {
				t.Errorf("the archive %s: %d from %q, want the second member's", name, a.Status, from)
			}
		}
		if n := e.items("composer-first", dist(klater)); n != 0 {
			t.Errorf("the first member stores the archive its rules refuse %d times, want none", n)
		}
	})
}

// sha1Hex is the SHA-1 of b in hexadecimal.
func sha1Hex(b []byte) string {
	s := sha1.Sum(b) //nolint:gosec // Composer's shasum
	return hex.EncodeToString(s[:])
}
