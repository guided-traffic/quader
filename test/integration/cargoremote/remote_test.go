//go:build integration

package cargoremote

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup/fixup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/cargostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// version is a version of the stub with its .crate as cargo package writes it, of about 300 bytes.
func version(name, v string) cargostub.Version {
	return cargostub.Version{Name: name, Version: v, Body: cargotest.Crate(cargotest.Spec{Name: name, Version: v})}
}

// Integration, area cargoremote: one installation, two remotes over the stub (crates.io's shape, and a registry with auth-required read
// with the remote's token), nine crate versions of about 300 bytes on the stub's files host (R-CARGO-014 to R-CARGO-017). The stub's
// counts show each document asked once per freshness period and a .crate once; the rows show the fills, the held line, the recorded
// yank and the purge leaving nothing.
func TestR_CARGO_015_To_R_CARGO_017_ARemoteReadsASparseIndex(t *testing.T) {
	e := newEnv(t)
	h100, h110, h120 := version("hello", "1.0.0"), version("hello", "1.1.0"), version("hello", "1.2.0")
	e.stub.SetCrate("crates", "hello", h100, h110, h120)
	tampered := version("tampered", "0.1.0")
	tampered.Tampered = true
	e.stub.SetCrate("crates", "tampered", tampered)
	e.stub.SetCrate("crates", "broken", version("broken", "0.1.0"))
	e.stub.Fail("crates", "broken", http.StatusInternalServerError)
	d010, d020 := version("dropped", "0.1.0"), version("dropped", "0.2.0")
	e.stub.SetCrate("crates", "dropped", d010, d020)
	yankee := version("yankee", "1.0.0")
	e.stub.SetCrate("crates", "yankee", yankee)
	e.stub.SetCrate("crates", "coyote-parts", cargostub.Version{Name: "coyote-parts", Version: "2.0.0", Body: cargotest.Crate(cargotest.Spec{
		Name: "coyote-parts", Version: "2.0.0", Description: "Parts for coyotes", Readme: "# Coyote parts\n\nSprings and rockets.\n",
		Package: []string{`license = "MIT OR Apache-2.0"`, `repository = "https://code.example.test/coyote"`},
	})})
	e.repo("cargo-remote", "crates")
	// R-CUR-001: a rule that holds back hello 1.1.0.
	e.st.DeliveryRule("cargo-remote", testenv.VersionRule("hello", "1.1.0", "block"))
	// R-CARGO-015: a registry with auth-required, read with the remote's token.
	e.stub.RequireToken("private", e.token)
	secret := version("secret", "0.1.0")
	e.stub.SetCrate("private", "secret", secret)
	e.repo("cargo-private", "private", withToken)
	e.repo(liveRemote, "crates", alwaysStale)
	publisher := catalogueRepos(e)
	e.start()

	t.Run("an index file twice is asked once, and the remote's config.json names the remote", func(t *testing.T) {
		e := e.at(t)
		got := lines(t, e.get("cargo-remote", names.IndexPath("hello")))
		lines(t, e.get("cargo-remote", names.IndexPath("hello")))
		if !maps.Equal(got, map[string]bool{"1.0.0": false, "1.2.0": false}) {
			t.Errorf("the index file lists %v, want 1.0.0 and 1.2.0 unyanked and 1.1.0 held back by the rule", got)
		}
		if n := e.requests(cargostub.KindIndex, "/he/ll/hello"); n != 1 {
			t.Errorf("the stub was asked for the index file %d times, want once within its 600 s", n)
		}
		a := e.get("cargo-remote", "config.json")
		var cfg struct{ DL, API string }
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &cfg) != nil ||
			!strings.Contains(cfg.DL, "/api/cargo/"+project+"/cargo-remote/crates/") || !strings.HasSuffix(cfg.API, "/api/cargo/"+project+"/cargo-remote") {
			t.Errorf("the remote's config.json: %d %s", a.Status, a.Body)
		}
	})

	t.Run("a .crate is fetched once from the host the upstream's dl names and becomes a version", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []cargostub.Version{h100, h120} {
			p := names.CratePath(v.Name, v.Version)
			for range 2 {
				if a := e.get("cargo-remote", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, v.Body) {
					t.Fatalf("%s: %d %.200s", p, a.Status, a.Body)
				}
			}
			if n := e.requests(cargostub.KindCrate, "/crates/hello/"+v.Version+"/download"); n != 1 {
				t.Errorf("the stub was asked for %s %d times, want once", p, n)
			}
		}
		if n := e.stub.Counts().OnHost(cargostub.DLHost); n != 2 {
			t.Errorf("the files host was asked %d times, want twice", n)
		}
		if n := e.stub.Counts().OfKind(cargostub.KindConfig, ""); n != 1 {
			t.Errorf("the upstream's config.json was asked %d times, want once within its 600 s", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM cargo_versions WHERE repo_id = $1 AND name = 'hello' AND state = 'live'`, e.repoID("cargo-remote")); n != 2 {
			t.Errorf("%d version rows of hello, want the two fetched .crate files'", n)
		}
		e.st.CopiedOut(e.r, e.admin, "cargo", "cargo-remote", "hello", h100.Version)
	})

	t.Run("R_CARGO_023_AFetchedCrateShowsItsDescriptionItsLicenseAndItsReadme", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("cargo-remote", names.CratePath("coyote-parts", "2.0.0")); a.Status != http.StatusOK {
			t.Fatalf("the .crate: %d %.200s", a.Status, a.Body)
		}
		page := "/api/v1/packages/" + view.ID("cargo", "coyote_parts") + "/versions/2.0.0"
		v := e.st.Do(e.r, http.MethodGet, page, e.admin, nil)
		for _, want := range []string{
			`"MIT OR Apache-2.0"`, `"repository":"https://code.example.test/coyote"`, `"hasReadme":true`,
		} {
			if v.Status != http.StatusOK || !strings.Contains(string(v.Body), want) {
				t.Errorf("the version's page lacks %s: %d %s", want, v.Status, v.Body)
			}
		}
		if r := e.st.Do(e.r, http.MethodGet, page+"/readme", e.admin, nil); r.Status != http.StatusOK || !strings.Contains(string(r.Body), "Springs and rockets.") {
			t.Errorf("the README: %d %s", r.Status, r.Body)
		}
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=cargo&q=parts+for+coyotes", e.admin, nil)
		if l.Status != http.StatusOK || !strings.Contains(string(l.Body), `"description":"Parts for coyotes"`) {
			t.Errorf("the search by description: %d %s", l.Status, l.Body)
		}
	})

	t.Run("a held-back version, one its index file lacks and a mismatching .crate ask no file and store nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.stub.Counts().OfKind(cargostub.KindCrate, "")
		if a := e.get("cargo-remote", names.CratePath("hello", "1.1.0")); a.Status != http.StatusForbidden ||
			!strings.Contains(string(a.Body), "not_allowed_in_repository") {
			t.Errorf("the held-back version: %d %.200s, want 403 not_allowed_in_repository", a.Status, a.Body)
		}
		if a := e.get("cargo-remote", names.CratePath("hello", "9.9.9")); a.Status != http.StatusNotFound {
			t.Errorf("a version the index file lacks: %d %.200s, want 404", a.Status, a.Body)
		}
		if n := e.stub.Counts().OfKind(cargostub.KindCrate, ""); n != before {
			t.Errorf("the stub was asked for %d .crate files, want none", n-before)
		}
		p := names.CratePath("tampered", "0.1.0")
		if a := e.get("cargo-remote", p); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "upstream_integrity_mismatch") {
			t.Errorf("the tampered .crate: %d %.300s, want 502 upstream_integrity_mismatch", a.Status, a.Body)
		}
		if n := e.items("cargo-remote", p); n != 0 {
			t.Errorf("%d items of the tampered .crate, want none", n)
		}
	})

	t.Run("an unknown crate's 404 is remembered and an upstream failure is a 502", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("cargo-remote", names.IndexPath("nothing")); a.Status != http.StatusNotFound {
				t.Errorf("an unknown crate: %d %.200s, want 404", a.Status, a.Body)
			}
		}
		if n := e.requests(cargostub.KindIndex, "/no/th/nothing"); n != 1 {
			t.Errorf("the stub was asked for the unknown crate %d times, want once within its 600 s", n)
		}
		if a := e.get("cargo-remote", names.IndexPath("broken")); a.Status != http.StatusBadGateway {
			t.Errorf("the stub's 500: %d %.200s, want 502", a.Status, a.Body)
		}
	})

	t.Run("a version the upstream drops stays a held line, and a yank upstream is recorded", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []cargostub.Version{d010, yankee} {
			if a := e.get("cargo-remote", names.CratePath(v.Name, v.Version)); a.Status != http.StatusOK {
				t.Fatalf("%s %s: %d %.200s", v.Name, v.Version, a.Status, a.Body)
			}
		}
		e.stub.SetCrate("crates", "dropped", d020)
		yanked := yankee
		yanked.Yanked = true
		e.stub.SetCrate("crates", "yankee", yanked)
		e.expire("cargo-remote")
		if got := lines(t, e.get("cargo-remote", names.IndexPath("dropped"))); !maps.Equal(got, map[string]bool{"0.1.0": false, "0.2.0": false}) {
			t.Errorf("the index file of dropped lists %v, want the held 0.1.0 beside 0.2.0", got)
		}
		if got := lines(t, e.get("cargo-remote", names.IndexPath("yankee"))); !maps.Equal(got, map[string]bool{"1.0.0": true}) {
			t.Errorf("the index file of yankee lists %v, want 1.0.0 yanked", got)
		}
		if n := e.st.Number(`SELECT count(*) FROM cargo_versions WHERE repo_id = $1 AND name = 'yankee' AND yanked`, e.repoID("cargo-remote")); n != 1 {
			t.Errorf("%d yanked rows of yankee, want the upstream's yank recorded on its row", n)
		}
	})

	t.Run("the search is passed through once per period", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			a := e.get("cargo-remote", "api/v1/crates?q=hel&per_page=5")
			var doc struct {
				Crates []struct{ Name string }
				Meta   struct{ Total int }
			}
			if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil || len(doc.Crates) != 1 || doc.Crates[0].Name != "hello" ||
				doc.Meta.Total != 1 {
				t.Fatalf("the search: %d %s", a.Status, a.Body)
			}
		}
		if n := e.stub.Counts().OfKind(cargostub.KindSearch, ""); n != 1 {
			t.Errorf("the stub's search was asked %d times, want once within the metadata period", n)
		}
	})

	t.Run("an upstream with auth-required is read with the remote's token", func(t *testing.T) {
		e := e.at(t)
		lines(t, e.get("cargo-private", names.IndexPath("secret")))
		if a := e.get("cargo-private", names.CratePath("secret", "0.1.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, secret.Body) {
			t.Fatalf("the .crate: %d %.200s", a.Status, a.Body)
		}
		c := e.stub.Counts()
		for _, host := range []string{cargostub.IndexHost, cargostub.DLHost} {
			if c.WithAuth(host, "Bearer") == 0 || c.Sum(func(en stubkit.Entry) bool {
				return stubkit.HostName(en.Host) == host && strings.HasPrefix(en.Path, "/private/") && en.Auth != "Bearer"
			}) != 0 {
				t.Errorf("%s: the registry's requests did not all carry the token", host)
			}
		}
	})

	t.Run("checksumPolicy ignore is refused", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/cargo-remote", e.admin,
			map[string]any{"remote": map[string]any{"integrity": map[string]any{"checksumPolicy": "ignore"}}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), "/remote/integrity/checksumPolicy") ||
			!strings.Contains(string(a.Body), `"reason":"not_for_kind"`) {
			t.Errorf("%d %.300s, want 422 not_for_kind at /remote/integrity/checksumPolicy", a.Status, a.Body)
		}
	})

	replacedCases(t, e)
	catalogueCases(t, e, publisher)

	t.Run("the purge of a restore leaves nothing and the next request reads the upstream again", func(t *testing.T) {
		e := e.at(t)
		for _, tb := range []string{"remote_cache_entries", "cargo_versions"} {
			if e.count(tb, "cargo-remote") == 0 {
				t.Fatalf("no rows of %s before the purge", tb)
			}
		}
		loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
		if err != nil {
			t.Fatal(err)
		}
		db, err := postgres.Open(context.Background(), loaded.Config.Database, "cargo-purge", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		purged := false
		for _, p := range fixup.Purgers() {
			if p.Name == "cargo-remote" {
				if err := p.Purge(context.Background(), db, fixup.Env{ExcludeRemoteCaches: true, Items: e.r.App.Items()}); err != nil {
					t.Fatalf("purge: %v", err)
				}
				purged = true
			}
		}
		if !purged {
			t.Fatal("no purger cargo-remote")
		}
		for _, tb := range []string{"remote_cache_entries", "cargo_versions"} {
			if n := e.count(tb, "cargo-remote"); n != 0 {
				t.Errorf("%d rows of %s left after the purge", n, tb)
			}
		}
		if n := e.items("cargo-remote", names.CratePath("hello", "1.0.0")); n != 0 {
			t.Errorf("%d items of hello 1.0.0 left after the purge", n)
		}
		before := e.requests(cargostub.KindIndex, "/he/ll/hello")
		lines(t, e.get("cargo-remote", names.IndexPath("hello")))
		if n := e.requests(cargostub.KindIndex, "/he/ll/hello"); n != before+1 {
			t.Errorf("the index file after the purge asked the stub %d times, want once", n-before)
		}
	})
}
