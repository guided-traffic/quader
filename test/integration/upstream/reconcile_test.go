//go:build integration

package upstream

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_REPO_067_Reconcile runs the reconcile of `quader migrate` against the migration session of a test database (R-REPO-066,
// R-REPO-067, Q-REPO-374 to Q-REPO-377): a fresh database ends with the repositories the catalog declares, a second run writes nothing,
// and a changed, overridden, dropped and redeclared preset each get their step. No upstream is contacted; the data are rows.
func TestR_REPO_067_Reconcile(t *testing.T) {
	f := newFixture(t)

	t.Run("R-REPO-066 a fresh database ends with every preset off and internal and the two system repositories", func(t *testing.T) {
		f := f.at(t)
		presets, all := declared()
		n := f.e.Number(`SELECT count(*) FROM repositories r JOIN project p ON p.id = r.project_id JOIN upstream_repository u ON u.repository_id = r.id
		                 WHERE p.key = 'upstream'`)
		if n != int64(all) {
			t.Fatalf("%d repositories, %d declared", n, all)
		}
		if off := f.e.Number(`SELECT count(*) FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id
		                      WHERE u.kind = 'preset' AND (r.config->>'disabled')::boolean AND u.first_switched_on_at IS NULL AND r.class = 'remote'
		                        AND r.visibility_artifacts = 'internal' AND r.visibility_wiki = 'internal'`); off != int64(presets) {
			t.Fatalf("%d presets off, never switched on and internal", off)
		}
		if got := f.config("docker-hub", "{remote,url}"); got != "https://registry-1.docker.io/" {
			t.Errorf("docker-hub url %s", got)
		}
		if got := f.config("docker-hub", "{description}"); got != "Docker Hub" {
			t.Errorf("docker-hub description %s", got)
		}
		if f.events("repository.created", "npmjs") != 1 || f.detail("repository.created", "npmjs", "project") != "upstream" {
			t.Errorf("repository.created of npmjs: %d", f.events("repository.created", "npmjs"))
		}
		if server := f.detail("repository.created", "npmjs", "upstream"); server != `{"to": "https://registry.npmjs.org"}` {
			t.Errorf("repository.created of npmjs names the server %s", server)
		}
		if actor := f.e.Text("SELECT actor_type || ':' || coalesce(actor_name, '') FROM audit_event WHERE action = 'repository.created' AND repository = 'upstream/npmjs'"); actor != "system:catalog" {
			t.Errorf("actor %s", actor)
		}
	})
	t.Run("R-REPO-070 scanner-trivy holds the image scanning's database and nothing else", func(t *testing.T) {
		f := f.at(t)
		if scope, ok := f.trivyScope("scanner-trivy"); !ok {
			t.Errorf("scanner-trivy delivers %s, want onlyAllowed with the product's rule for aquasec/trivy-db alone", scope)
		}
		if f.config("scanner-trivy", "{disabled}") != "false" ||
			f.config("scanner-trivy", "{remote,url}") != "https://mirror.gcr.io/" || f.config("scanner-trivy", "{remote,cache,unusedRetentionHours}") != "48" ||
			f.config("scanner-trivy", "{vulnerabilities,enabled}") != "false" {
			t.Fatalf("scanner-trivy: %s", f.e.Text("SELECT r.config::text FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id WHERE u.kind = 'system'"))
		}
		if lv := f.e.Text("SELECT visibility_artifacts || '/' || visibility_wiki FROM repositories WHERE id = $1", f.id("scanner-trivy")); lv != "private/private" {
			t.Errorf("levels %s", lv)
		}
	})
	t.Run("R-REPO-075 clamav is a local repository of the format clamav, private, its clients off", func(t *testing.T) {
		f := f.at(t)
		row := f.e.Text(`SELECT r.class || '/' || r.format || '/' || r.visibility_artifacts || '/' || r.visibility_wiki || '/' || u.kind || '/' || u.clients_enabled
		                 FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id WHERE r.id = $1`, f.id("clamav"))
		if row != "local/clamav/private/private/system/false" {
			t.Fatalf("clamav %s", row)
		}
		if f.config("clamav", "{disabled}") != "false" || f.config("clamav", "{remote}") != "<none>" ||
			f.config("clamav", "{malware}") != "<none>" || f.config("clamav", "{description}") != "ClamAV definitions" {
			t.Fatalf("clamav: %s", f.e.Text("SELECT config::text FROM repositories WHERE id = $1", f.id("clamav")))
		}
	})
	t.Run("R-REPO-062 the Debian and Ubuntu presets carry their archive keys", func(t *testing.T) {
		f := f.at(t)
		if fps := f.config("debian", "{deb,upstreamKeyList}"); !strings.Contains(fps, "04B54C3CDCA79751B16BC6B5225629DF75B188BD") {
			t.Errorf("debian keys %s", fps)
		}
		if fps := f.config("ubuntu-ports", "{deb,upstreamKeyList}"); !strings.Contains(fps, "F6ECB3762474EDA9D21B7022871920D1991BC93C") {
			t.Errorf("ubuntu-ports keys %s", fps)
		}
		// Q-REPO-301: a remote Debian repository is a member of a virtual repository only with deb.upstreamKeys, the armored keys
		// the member check reads; every APT preset carries them.
		if n := f.e.Number(`SELECT count(*) FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id
		                     WHERE r.format = 'deb' AND coalesce(r.config #>> '{deb,upstreamKeys}', '') NOT LIKE '-----BEGIN PGP PUBLIC KEY BLOCK-----%'`); n != 0 {
			t.Errorf("Q-REPO-301 %d APT presets without armored deb.upstreamKeys", n)
		}
	})
	t.Run("R-REPO-069 a preset's repository starts with the sections the preset delivers, which the reconcile never writes again", func(t *testing.T) {
		f := f.at(t)
		const preset = "onlyAllowed; section download.flutter.io/** allow, section flutter_infra_release/** allow"
		if got := f.delivery("flutter-sdk"); got != preset {
			t.Fatalf("flutter-sdk delivers %q, want %q", got, preset)
		}
		if actor := f.e.Text("SELECT string_agg(DISTINCT actor_type || ':' || coalesce(actor_name, ''), ',') FROM audit_event WHERE action = 'remote.rule.created' AND repository = 'upstream/flutter-sdk'"); actor != "system:catalog" {
			t.Errorf("the rules were written by %s", actor)
		}
		if got := f.delivery("github"); got != "allExceptBlocked; " {
			t.Errorf("github, whose preset names no section, delivers %q", got)
		}
		f.e.Exec("DELETE FROM remote_delivery_rules WHERE repo_id = $1 AND pattern = 'download.flutter.io/**'", f.id("flutter-sdk"))
		f.e.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,delivery,mode}', '"allExceptBlocked"') WHERE id = $1`, f.id("flutter-sdk"))
		if err := reconcile(t, f.e, nil); err != nil {
			t.Fatal(err)
		}
		if got := f.delivery("flutter-sdk"); got != "allExceptBlocked; section flutter_infra_release/** allow" {
			t.Errorf("after the administrator's change and a reconcile flutter-sdk delivers %q", got)
		}
	})
	t.Run("R-REPO-067 a second run against the same catalog writes nothing and records nothing", func(t *testing.T) {
		f := f.at(t)
		before := f.e.Number("SELECT count(*) FROM audit_event WHERE repository LIKE 'upstream/%'")
		versions := f.e.Number("SELECT sum(config_version) FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id")
		var log bytes.Buffer
		if err := migrateLogged(t, f.e, nil, nil, slog.New(slog.NewTextHandler(&log, nil))); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(log.String(), " created=[] written=[] retired=[] removed=[] ") {
			t.Errorf("the second run has a step for a repository that is as declared:\n%s", log.String())
		}
		if after := f.e.Number("SELECT count(*) FROM audit_event WHERE repository LIKE 'upstream/%'"); after != before {
			t.Fatalf("events %d, then %d", before, after)
		}
		if v := f.e.Number("SELECT sum(config_version) FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id"); v != versions {
			t.Fatalf("versions %d, then %d", versions, v)
		}
	})

	// An account on npmjs (a reference, which needs no key ring) and an administrator's address on quay, as the operations store them.
	f.e.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(jsonb_set(config, '{remote,authMode}', '"basic"'), '{remote,username}', '"pull"'),
	          '{remote,password}', '{"secretRef":{"file":"npmjs.org/npm"}}') WHERE id = $1`, f.id("npmjs"))
	f.e.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) VALUES ($1, '/remote/password', '{"file":"npmjs.org/npm"}')`, f.id("npmjs"))
	f.e.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', '"https://mirror.example.com/"') WHERE id = $1`, f.id("quay"))
	f.e.Exec("UPDATE upstream_repository SET address_overridden = true WHERE repository_id = $1", f.id("quay"))

	t.Run("R-REPO-067 step 2 the product's address follows the catalog; the account stays while its host stays", func(t *testing.T) {
		f := f.at(t)
		cat := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			for i := range ps {
				switch ps[i].ID {
				case "npmjs":
					ps[i].URL = "https://registry.npmjs.org/v2/"
				case "quay":
					ps[i].URL = "https://quay.example.com/"
				}
			}
			return ps
		})
		if err := reconcile(t, f.e, cat); err != nil {
			t.Fatal(err)
		}
		if got := f.config("npmjs", "{remote,url}"); got != "https://registry.npmjs.org/v2/" {
			t.Fatalf("npmjs url %s", got)
		}
		if f.detail("repository.updated", "npmjs", "reason") != "catalog" || f.config("npmjs", "{remote,authMode}") != "basic" ||
			f.detail("repository.updated", "npmjs", "accountRemoved") != "<none>" {
			t.Errorf("reason %s, auth %s", f.detail("repository.updated", "npmjs", "reason"), f.config("npmjs", "{remote,authMode}"))
		}
		if got := f.config("quay", "{remote,url}"); got != "https://mirror.example.com/" {
			t.Errorf("Q-REPO-377 the administrator's address of quay was written over: %s", got)
		}
		if f.e.Number("SELECT count(*) FROM remote_cache_invalidations WHERE repo_id = $1", f.id("npmjs")) == 0 {
			t.Error("R-REPO-011 the move of the upstream invalidated nothing")
		}
		if n := f.e.Number("SELECT count(*) FROM job WHERE kind = 'vuln-rescan' AND target_key = 'upstream/npmjs'"); n != 1 {
			t.Errorf("R-VULN-002 %d jobs scan what npmjs holds against its new address, want 1", n)
		}
	})
	t.Run("step 2 an account goes when the product moves its host", func(t *testing.T) {
		f := f.at(t)
		cat := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			for i := range ps {
				if ps[i].ID == "npmjs" {
					ps[i].URL = "https://npm.example.org/"
				}
			}
			return ps
		})
		if err := reconcile(t, f.e, cat); err != nil {
			t.Fatal(err)
		}
		if f.config("npmjs", "{remote,authMode}") != "none" || f.config("npmjs", "{remote,password}") != "<none>" && f.config("npmjs", "{remote,password}") != "" {
			t.Fatalf("the account stayed: %s %s", f.config("npmjs", "{remote,authMode}"), f.config("npmjs", "{remote,password}"))
		}
		if f.detail("repository.updated", "npmjs", "accountRemoved") != "true" ||
			f.e.Number("SELECT count(*) FROM upstream_repository WHERE repository_id = $1 AND account_removed_at IS NOT NULL", f.id("npmjs")) != 1 ||
			f.e.Number("SELECT count(*) FROM repository_secrets WHERE repo_id = $1", f.id("npmjs")) != 0 {
			t.Fatal("the removal of the account is not recorded")
		}
	})
	t.Run("R-REPO-3270 a release that names a pace for a preset writes it with the address, and one without it takes it away", func(t *testing.T) {
		f := f.at(t)
		const pace = "{remote,limits,maxUpstreamRequestsPerMinute}"
		if got, choco := f.config("galaxy", pace), f.config("chocolatey", pace); got != "<none>" || choco != "15" {
			t.Fatalf("galaxy starts with a pace of %s and chocolatey with %s, want none and 15", got, choco)
		}
		fetches := f.config("galaxy", "{remote,limits,maxConcurrentFetches}")
		paced := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			for i := range ps {
				if ps[i].ID == "galaxy" {
					ps[i].UpstreamRequestsPerMinute = 25
				}
			}
			return ps
		})
		if err := reconcile(t, f.e, paced); err != nil {
			t.Fatal(err)
		}
		if got := f.config("galaxy", pace); got != "25" || f.config("galaxy", "{remote,limits,maxConcurrentFetches}") != fetches {
			t.Errorf("after the release galaxy holds a pace of %s and %s fetches at once, want 25 and %s", got,
				f.config("galaxy", "{remote,limits,maxConcurrentFetches}"), fetches)
		}
		if err := reconcile(t, f.e, nil); err != nil {
			t.Fatal(err)
		}
		if got := f.config("galaxy", pace); got != "<none>" {
			t.Errorf("a release without the pace leaves %s", got)
		}
	})
	t.Run("R-REPO-067 step 3 the override flag goes once the product's address caught up with the administrator's", func(t *testing.T) {
		f := f.at(t)
		cat := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			for i := range ps {
				if ps[i].ID == "quay" {
					ps[i].URL = "https://mirror.example.com/"
				}
			}
			return ps
		})
		if err := reconcile(t, f.e, cat); err != nil {
			t.Fatal(err)
		}
		if f.e.Number("SELECT count(*) FROM upstream_repository WHERE repository_id = $1 AND NOT address_overridden", f.id("quay")) != 1 {
			t.Fatal("quay still reads overridden")
		}
	})

	t.Run("R-HEX-016 a release that changes the preset's keys drops the key lists checked with the old ones", func(t *testing.T) {
		f := f.at(t)
		// The two key lists a remote of hex.pm read through the root keys, as its fill stores them (formats/hex.md Q-HEX-110).
		id := f.id(hex.PresetHexPM)
		f.e.Exec(`INSERT INTO hex_key_lists (repo_id, list, body) VALUES ($1, 'intermediate', '\x01'), ($1, 'signing', '\x02')`, id)
		lists := func() int64 { return f.e.Number("SELECT count(*) FROM hex_key_lists WHERE repo_id = $1", id) }
		if err := reconcile(t, f.e, nil); err != nil || lists() != 2 {
			t.Fatalf("a run that keeps the keys: err %v, %d key lists, want 2", err, lists())
		}
		// The release keeps one of hex.pm's root keys, and declares a second Hex preset after it: the drop's data ports leave the
		// creation of a repository with signing keys in the same run as it was.
		all := registry.HexPMRootKeysPEM()
		end := "-----END PUBLIC KEY-----"
		one, err := json.Marshal(map[string]string{"upstreamRootKeys": all[:strings.Index(all, end)+len(end)] + "\n"})
		if err != nil {
			t.Fatal(err)
		}
		cat := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			for i := range ps {
				if ps[i].ID == hex.PresetHexPM {
					ps[i].Settings = one
					ps = append(ps, catalog.UpstreamPreset{ID: "hex-other", DisplayName: "Another Hex", URL: "https://hex.example.org/", Settings: one})
					break
				}
			}
			return ps
		})
		if err := reconcile(t, f.e, cat); err != nil {
			t.Fatal(err)
		}
		if f.config(hex.PresetHexPM, "{hex,upstreamRootKeys}") == all {
			t.Fatal("the preset kept the release's old keys")
		}
		if n := lists(); n != 0 {
			t.Errorf("%d key lists checked with the old keys stayed", n)
		}
		if n := f.e.Number(`SELECT count(*) FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'upstream' AND r.key = 'hex-other'`); n != 1 {
			t.Error("the second preset was not created")
		}
	})

	t.Run("R-REPO-067 R-DEB-020 a key a Debian preset drops takes the mark of the releases it verified with it", func(t *testing.T) {
		f := f.at(t)
		id := f.id("debian")
		key := func(n int) string { return f.config("debian", fmt.Sprintf("{deb,upstreamKeyList,%d,fingerprint}", n)) }
		kept, dropped := key(0), key(1)
		for dir, fingerprint := range map[string]string{"dists/stable": kept, "dists/testing": dropped} {
			f.e.Exec(`INSERT INTO deb_remote_releases (repo_id, dir, document, sha256, release_date, by_hash, verified_by, upstream)
			          VALUES ($1, $2, 'InRelease', decode(repeat('0a', 32), 'hex'), now(), false, $3, $4)`, id, dir, fingerprint, f.config("debian", "{remote,url}"))
		}
		marks := func() string {
			return f.e.Text(`SELECT string_agg(dir || '=' || coalesce(verified_by, 'none'), ' ' ORDER BY dir) FROM deb_remote_releases WHERE repo_id = $1`, id)
		}
		f.listVirtual("web", "debian-all", "deb", "debian")
		virtual := f.e.Number(`SELECT virtual_id FROM virtual_members WHERE member_id = $1`, id)
		queuedFor := func(repo int64) int64 {
			return f.e.Number(`SELECT count(*) FROM job WHERE kind = 'deb-index' AND dedup_key = 'index:' || $1::bigint`, repo)
		}
		queued := func() int64 { return queuedFor(id) }
		if err := reconcile(t, f.e, nil); err != nil || queued() != 0 || marks() != "dists/stable="+kept+" dists/testing="+dropped {
			t.Fatalf("a run that keeps the keys: err %v, %d jobs, releases %s", err, queued(), marks())
		}
		cat := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			for i := range ps {
				if ps[i].ID == "debian" {
					ps[i].Settings = firstKey(t, ps[i].Settings)
				}
			}
			return ps
		})
		if err := reconcile(t, f.e, cat); err != nil {
			t.Fatal(err)
		}
		if key(0) != kept || key(1) != "<none>" {
			t.Fatalf("the preset's keys after the run: %s", f.config("debian", "{deb,upstreamKeyList}"))
		}
		if got := marks(); got != "dists/stable="+kept+" dists/testing=none" {
			t.Errorf("the releases after the run: %s, want the one of the dropped key %s unmarked", got, dropped)
		}
		if n := queued(); n != 1 {
			t.Errorf("%d jobs verify the releases again, want 1", n)
		}
		if n := queuedFor(virtual); n != 1 {
			t.Errorf("R-DEB-026 %d jobs build the virtual repository that lists the preset, want 1", n)
		}
	})

	for _, c := range []struct {
		rule, format, preset string
		change               func(*testing.T, *catalog.UpstreamPreset)
	}{
		{"R-RPM-021 a key an RPM preset drops", "rpm", "rocky", func(t *testing.T, p *catalog.UpstreamPreset) { p.Settings = firstKey(t, p.Settings) }},
		{"R-GEMS-020 a new address of the RubyGems preset", "rubygems", "rubygems", func(_ *testing.T, p *catalog.UpstreamPreset) { p.URL = "https://gems.example.org" }},
	} {
		t.Run("R-REPO-067 "+c.rule+" builds the virtual repository that lists the preset once", func(t *testing.T) {
			f := f.at(t)
			f.listVirtual("web", c.format+"-all", c.format, c.preset)
			virtual := f.e.Number(`SELECT virtual_id FROM virtual_members WHERE member_id = $1`, f.id(c.preset))
			queued := func() int64 {
				return f.e.Number(`SELECT count(*) FROM job WHERE kind = $1 AND dedup_key = 'index:' || $2::bigint`, c.format+"-index", virtual)
			}
			if err := reconcile(t, f.e, nil); err != nil || queued() != 0 {
				t.Fatalf("a run that changes nothing: err %v, %d jobs", err, queued())
			}
			changed := catalogWith(t, func(_ catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
				for i := range ps {
					if ps[i].ID == c.preset {
						c.change(t, &ps[i])
					}
				}
				return ps
			})
			// The second change, back to the catalog of the binary, finds the build of the first still waiting.
			for run, cat := range []*catalog.Registry{changed, nil} {
				if err := reconcile(t, f.e, cat); err != nil {
					t.Fatal(err)
				}
				if n := queued(); n != 1 {
					t.Errorf("after change %d, %d jobs build the virtual repository, want 1", run+1, n)
				}
			}
		})
	}

	t.Run("R-REPO-067 R-AUTHZ-031 a level the product narrows again is journaled", func(t *testing.T) {
		f := f.at(t)
		f.e.Exec(`UPDATE repositories SET visibility_artifacts = 'internal' WHERE id = $1`, f.id("scanner-trivy"))
		if err := reconcile(t, f.e, nil); err != nil {
			t.Fatal(err)
		}
		if got := f.e.Text(`SELECT visibility_artifacts FROM repositories WHERE id = $1`, f.id("scanner-trivy")); got != "private" {
			t.Fatalf("the level of scanner-trivy after the run: %s", got)
		}
		if n := f.events("authz.settings.changed", "scanner-trivy"); n != 1 {
			t.Errorf("%d events authz.settings.changed of scanner-trivy, want 1", n)
		}
	})

	f.listVirtual("web", "galaxy-all", "ansible", "galaxy")
	t.Run("step 5 a preset the catalog no longer declares is retired and keeps its rows", func(t *testing.T) {
		f := f.at(t)
		cat := catalogWith(t, func(id catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			if id == "ansible" {
				return nil
			}
			return ps
		})
		if err := reconcile(t, f.e, cat); err != nil {
			t.Fatal(err)
		}
		if f.e.Number("SELECT count(*) FROM upstream_repository WHERE repository_id = $1 AND retired_at IS NOT NULL", f.id("galaxy")) != 1 {
			t.Fatal("galaxy is not retired")
		}
		if f.detail("repository.disabled", "galaxy", "reason") != "retired" || f.detail("repository.disabled", "galaxy", "listedBy") != `["web/galaxy-all"]` {
			t.Errorf("repository.disabled %s %s", f.detail("repository.disabled", "galaxy", "reason"), f.detail("repository.disabled", "galaxy", "listedBy"))
		}
		if f.e.Number("SELECT count(*) FROM revocation_outbox WHERE event = 'repository.disabled'") == 0 {
			t.Error("R-AUTHZ-031 the retirement is not journaled")
		}
		if f.e.Number("SELECT count(*) FROM job WHERE kind = 'upstream-purge' AND target_key = 'upstream/galaxy'") != 1 {
			t.Error("no purge of galaxy was queued")
		}
		// R-ARCH-016 the row of the declared kind, as a replica's registry writes it (Q-ARCH-1392).
		if got, want := f.jobRow("upstream-purge", "galaxy"), fmt.Sprintf(`default | 100 | 10 | 0 | queued | exclusive | upstream-purge:%[1]d | `+
			`{"key": "upstream/galaxy", "repoId": %[1]d} | repository | - | - | -`, f.id("galaxy")); got != want {
			t.Errorf("the purge's row\n got %s\nwant %s", got, want)
		}
		if f.e.Number("SELECT count(*) FROM virtual_members WHERE member_id = $1", f.id("galaxy")) != 1 {
			t.Error("the virtual repository of web no longer lists galaxy")
		}
	})
	t.Run("R-REPO-067 step 4 a retired preset declared again is no longer retired and stays off", func(t *testing.T) {
		f := f.at(t)
		if err := reconcile(t, f.e, nil); err != nil {
			t.Fatal(err)
		}
		if f.e.Number("SELECT count(*) FROM upstream_repository WHERE repository_id = $1 AND retired_at IS NULL", f.id("galaxy")) != 1 ||
			f.config("galaxy", "{disabled}") != "true" {
			t.Fatal("galaxy is still retired, or was switched on")
		}
	})
	t.Run("R-REPO-067 step 6 a declared key of another format fails the run and changes nothing", func(t *testing.T) {
		f := f.at(t)
		cat := catalogWith(t, func(id catalog.ID, ps []catalog.UpstreamPreset) []catalog.UpstreamPreset {
			switch id {
			case "npm":
				return nil
			case "oci":
				return append(ps, catalog.UpstreamPreset{ID: "npmjs", DisplayName: "npm as OCI", URL: "https://oci.example.org/"})
			}
			return ps
		})
		before := f.e.Number("SELECT count(*) FROM audit_event")
		err := reconcile(t, f.e, cat)
		if err == nil || !strings.Contains(err.Error(), "upstream/npmjs") {
			t.Fatalf("err = %v", err)
		}
		if f.e.Number("SELECT count(*) FROM audit_event") != before || f.config("npmjs", "{remote,url}") != "https://registry.npmjs.org/" {
			t.Fatal("the failed run changed something")
		}
	})
	t.Run("R-REPO-067 step 5 a system repository the catalog no longer declares is removed, not kept as a tombstone", func(t *testing.T) {
		f := f.at(t)
		// The owner's development database: upstream/scanner-clamav of a release that is gone, retired and purged by an earlier run.
		f.e.Exec(`WITH r AS (
				INSERT INTO repositories (key, class, format, config, project_id, visibility_artifacts, visibility_wiki)
				VALUES ('scanner-clamav', 'local', 'generic', '{"description":"Malware scan database","disabled":true}', $1::uuid, 'private', 'private')
				RETURNING id)
			INSERT INTO upstream_repository (repository_id, kind, retired_at) SELECT id, 'system', now() FROM r`, wellknown.ProjectID)
		id := f.id("scanner-clamav")
		if err := reconcile(t, f.e, nil); err != nil {
			t.Fatal(err)
		}
		if f.e.Text("SELECT lifecycle FROM repositories WHERE id = $1", id) != "deleting" || f.detail("repository.deleted", "scanner-clamav", "reason") != "retired" ||
			f.detail("repository.deleted", "scanner-clamav", "phase") != "started" {
			t.Fatalf("lifecycle %s, reason %s", f.e.Text("SELECT lifecycle FROM repositories WHERE id = $1", id), f.detail("repository.deleted", "scanner-clamav", "reason"))
		}
		if f.e.Number("SELECT count(*) FROM job WHERE kind = 'repository-delete' AND target_key = 'upstream/scanner-clamav'") != 1 ||
			f.e.Number("SELECT count(*) FROM revocation_outbox WHERE event = 'repository.deleted'") == 0 {
			t.Fatal("no deletion job was queued, or the deletion is not journaled")
		}
		if got, want := f.jobRow("repository-delete", "scanner-clamav"), fmt.Sprintf(`default | 100 | 10 | 0 | queued | exclusive | repository-delete:%[1]d | `+
			`{"key": "upstream/scanner-clamav", "actor": {"CI": null, "ID": "", "Kind": "system", "Name": "catalog", "TokenID": "", "AuthMethod": ""}, `+
			`"reason": "retired", "repoId": %[1]d} | repository | - | - | -`, id); got != want {
			t.Errorf("the deletion's row\n got %s\nwant %s", got, want)
		}
		events := f.e.Number("SELECT count(*) FROM audit_event WHERE repository = 'upstream/scanner-clamav'")
		if err := reconcile(t, f.e, nil); err != nil || f.e.Number("SELECT count(*) FROM audit_event WHERE repository = 'upstream/scanner-clamav'") != events {
			t.Fatalf("a run while the deletion runs: err %v, or it recorded again", err)
		}
		// The last transaction of the deletion job (finishDelete): the restricting row of upstream_repository first, then the repository.
		f.e.Exec("DELETE FROM upstream_repository WHERE repository_id = $1", id)
		f.e.Exec("DELETE FROM repositories WHERE id = $1 AND lifecycle = 'deleting'", id)
		if f.e.Number("SELECT count(*) FROM repositories WHERE id = $1", id) != 0 {
			t.Fatal("the row stayed")
		}
	})
}

// firstKey is a Debian preset's settings with the first of its keys alone.
func firstKey(t *testing.T, settings json.RawMessage) json.RawMessage {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(settings, &m); err != nil {
		t.Fatal(err)
	}
	certs, err := openpgp.ParseStoredCertificates([]byte(m["upstreamKeys"].(string)), openpgp.DefaultLimits())
	if err != nil || len(certs) < 2 {
		t.Fatalf("the preset carries %d keys (%v), want two at least", len(certs), err)
	}
	m["upstreamKeys"] = string(openpgp.ArmorCertificates(certs[0]))
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
