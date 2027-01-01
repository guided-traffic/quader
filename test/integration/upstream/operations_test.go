//go:build integration

package upstream

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/stack"
)

// TestR_REPO_073_TheOperationsOfTheWellKnownRepositories runs each operation of R-API-083 over HTTP on two replicas, every answer
// checked against the document: its success, each error of its table once, the events of R-REPO-068 and the permissions of
// R-AUTHZ-041 (Q-AUTHZ-303, Q-API-361, Q-API-362, Q-REPO-384). The secrets are references, which need no key ring.
func TestR_REPO_073_TheOperationsOfTheWellKnownRepositories(t *testing.T) {
	f := newFixture(t)
	f.listVirtual("web", "npm-all", "npm", "npmjs")
	f.listVirtual("web", "npm-build", "npm", "npmjs")
	f.listVirtual("ops", "npm-all", "npm", "npmjs")
	// nuget-org is listed four times: the list names the first three in byte order and counts the fourth (R-UI-187).
	for _, v := range [][2]string{{"web", "nuget-b"}, {"web", "nuget-a"}, {"ops", "nuget-z"}, {"web", "nuget-c"}} {
		f.listVirtual(v[0], v[1], "nuget", "nuget-org")
	}
	// carol owns the project web and holds no capability of the instance; dave reads in it.
	carol, dave, erin := f.e.User("carol"), f.e.User("dave"), f.e.User("erin")
	f.e.Member("web", carol, "owner")
	f.e.Member("web", dave, "reader")
	f.e.Member("web", erin, "owner") // confirms terms, and her account is deleted
	f.start()

	t.Run("R-REPO-073 the list holds the presets in catalog order and the system repositories last", func(t *testing.T) {
		f := f.at(t)
		r := f.do(f.admin, "GET", items, nil)
		wantStatus(t, r, 200, "")
		list := r.Items(t)
		presets, all := declared()
		// The system repositories: Trivy's database (a remote), Grype's (R-VULN-057, a generic local one) and ClamAV's definitions.
		if len(list) != all || all != presets+3 || list[0]["key"] != "galaxy" || list[presets]["key"] != "scanner-trivy" ||
			list[presets+1]["key"] != "scanner-grype" || list[presets+2]["key"] != "clamav" {
			t.Fatalf("%d items of %d declared, first %v, last %v", len(list), all, list[0]["key"], list[len(list)-1]["key"])
		}
		grype := list[presets+1]
		if grype["state"] != nil || grype["kind"] != "system" || grype["format"] != "generic" || grype["visibility"] != "private" ||
			grype["displayName"] != "Image scanning database (Grype)" || grype["clients"] != nil {
			t.Errorf("scanner-grype %v", grype)
		}
		sys := list[presets]
		if sys["state"] != nil || sys["inUse"] != false || fmt.Sprint(sys["fixed"]) != "[state visibility]" || sys["kind"] != "system" ||
			sys["displayName"] != "Image scanning database (Trivy)" {
			t.Errorf("scanner-trivy %v", sys)
		}
		// R-REPO-075, Q-REPO-412: the local system repository has no address and no account an administrator could set.
		clam := list[presets+2]
		addr, _ := clam["address"].(map[string]any)
		clients, _ := clam["clients"].(map[string]any)
		if clam["state"] != nil || clam["kind"] != "system" || clam["format"] != "clamav" || clam["visibility"] != "private" ||
			clam["displayName"] != "ClamAV definitions" || fmt.Sprint(clam["fixed"]) != "[state visibility address account]" || addr["url"] != "" ||
			clients["enabled"] != false || !strings.HasSuffix(fmt.Sprint(clients["address"]), "/api/clamav/upstream/clamav") || sys["clients"] != nil {
			t.Errorf("clamav %v", clam)
		}
		for _, it := range list[:presets] {
			if it["state"] != "not-switched-on" || it["inUse"] != nil {
				t.Errorf("%v: state %v, inUse %v", it["key"], it["state"], it["inUse"])
			}
			if names, ok := it["listedByNames"].([]any); !ok || (it["key"] != "npmjs" && it["key"] != "nuget-org" && len(names) != 0) {
				t.Errorf("Q-API-363 %v: listedByNames %v", it["key"], it["listedByNames"])
			}
		}
		item := func(key string) map[string]any {
			return list[slices.IndexFunc(list, func(it map[string]any) bool { return it["key"] == key })]
		}
		npm := item("npmjs")
		if npm["listedBy"] != float64(3) || npm["listedByProjects"] != float64(2) || fmt.Sprint(npm["listedByNames"]) != "[ops/npm-all web/npm-all web/npm-build]" {
			t.Errorf("Q-API-363 npmjs listed by %v %v in %v projects, want 3 in 2", npm["listedBy"], npm["listedByNames"], npm["listedByProjects"])
		}
		// R-UI-187: the list names the first three in byte order, the status hint counts the rest from listedBy.
		if nuget := item("nuget-org"); nuget["listedBy"] != float64(4) || fmt.Sprint(nuget["listedByNames"]) != "[ops/nuget-z web/nuget-a web/nuget-b]" {
			t.Errorf("R-UI-187 nuget-org listed by %v, names %v", nuget["listedBy"], nuget["listedByNames"])
		}
	})
	t.Run("R-REPO-073 each item says what the repository holds: the folded counter plus the deltas the fold has not taken", func(t *testing.T) {
		f := f.at(t)
		// Docker Hub's cache: 3 files and 3 KiB folded, one file of 1 KiB written since; quay holds nothing. The figures are the rows'
		// own, without an item behind them, so no task of the stack changes their sum (the fold moves a delta, it never recounts).
		f.e.Exec(`INSERT INTO repository_usage (repo_id, logical_bytes, files) VALUES ($1, 3072, 3)`, f.id("docker-hub"))
		f.e.Exec(`INSERT INTO storage_usage_deltas (repo_id, logical_bytes, files) VALUES ($1, 1024, 1)`, f.id("docker-hub"))
		list := f.do(f.admin, "GET", items, nil).Items(t)
		for _, it := range list {
			files, bytes := float64(0), float64(0)
			if it["key"] == "docker-hub" {
				files, bytes = 4, 4096
			}
			if it["storedFiles"] != files || it["storedBytes"] != bytes {
				t.Errorf("R-REPO-073 %v holds %v files of %v bytes, want %v of %v", it["key"], it["storedFiles"], it["storedBytes"], files, bytes)
			}
		}
		if hub := f.do(f.admin, "GET", items+"/docker-hub", nil).JSON(t); hub["storedFiles"] != float64(4) || hub["storedBytes"] != float64(4096) {
			t.Errorf("R-REPO-073 the item of docker-hub holds %v files of %v bytes", hub["storedFiles"], hub["storedBytes"])
		}
		f.e.Exec(`DELETE FROM storage_usage_deltas WHERE repo_id = $1`, f.id("docker-hub"))
		f.e.Exec(`DELETE FROM repository_usage WHERE repo_id = $1`, f.id("docker-hub"))
	})
	t.Run("R-REPO-073 an item carries its ETag, its listing and its archive keys", func(t *testing.T) {
		f := f.at(t)
		r := f.do(f.admin, "GET", items+"/npmjs", nil)
		wantStatus(t, r, 200, "")
		if r.Header.Get("ETag") != fmt.Sprintf(`"%v"`, r.JSON(t)["configVersion"]) || r.JSON(t)["listedBy"] != float64(3) || r.JSON(t)["name"] != "upstream/npmjs" {
			t.Errorf("%v %v", r.Header.Get("ETag"), r.JSON(t))
		}
		if names := fmt.Sprint(r.JSON(t)["listedByNames"]); names != "[ops/npm-all web/npm-all web/npm-build]" || r.JSON(t)["listedByProjects"] != float64(2) {
			t.Errorf("Q-API-363 listed by %s in %v projects", names, r.JSON(t)["listedByProjects"])
		}
		deb := f.do(f.admin, "GET", items+"/debian", nil).JSON(t)["address"].(map[string]any)
		if keys, _ := deb["upstreamKeys"].([]any); len(keys) != 9 {
			t.Errorf("debian keys %v", deb["upstreamKeys"])
		}
		wantStatus(t, f.do(f.admin, "GET", items+"/nope", nil), 404, "repository_not_found")
	})
	t.Run("R-AUTHZ-041 the auditor reads and is refused the writes; a caller without the capability gets 403", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.auditor, "GET", items, nil), 200, "")
		wantStatus(t, f.do(f.auditor, "PUT", items+"/npmjs/state", map[string]any{"state": "on"}), 403, "")
		wantStatus(t, f.do(f.alice, "GET", items, nil), 403, "")
		wantStatus(t, f.do(f.alice, "GET", items+"/npmjs", nil), 403, "")
	})
	t.Run("R-REPO-068 switching on and off records its events and its listing", func(t *testing.T) {
		f := f.at(t)
		on := f.do(f.admin, "PUT", items+"/npmjs/state", map[string]any{"state": "on"})
		wantStatus(t, on, 200, "")
		if on.JSON(t)["state"] != "active" || f.detail("repository.updated", "npmjs", "reason") != "switched_on" ||
			f.e.Number("SELECT count(*) FROM upstream_repository WHERE repository_id = $1 AND first_switched_on_at IS NOT NULL", f.id("npmjs")) != 1 {
			t.Fatalf("%v, reason %s", on.JSON(t)["state"], f.detail("repository.updated", "npmjs", "reason"))
		}
		if f.e.Number(`SELECT count(*) FROM cluster_change WHERE area = 'repo_config' AND payload->'p'->>'key' = 'upstream/npmjs'
		               AND (payload->'p'->>'version')::bigint = $1`, int64(on.JSON(t)["configVersion"].(float64))) != 1 {
			t.Error("R-REPO-068 the switch-on wrote no change of repo_config, so no replica's snapshot takes the member up")
		}
		virtual := f.e.Number("SELECT config_version FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'web' AND r.key = 'npm-all'")
		off := f.do(f.admin, "PUT", items+"/npmjs/state", map[string]any{"state": "off"})
		wantStatus(t, off, 200, "")
		if off.JSON(t)["state"] != "switched-off" || f.detail("repository.disabled", "npmjs", "reason") != "switched_off" ||
			f.detail("repository.disabled", "npmjs", "listedBy") != `["ops/npm-all", "web/npm-all", "web/npm-build"]` ||
			fmt.Sprint(off.JSON(t)["listedByNames"]) != "[ops/npm-all web/npm-all web/npm-build]" {
			t.Fatalf("%v, %s", off.JSON(t)["state"], f.detail("repository.disabled", "npmjs", "listedBy"))
		}
		if v := f.e.Number("SELECT config_version FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = 'web' AND r.key = 'npm-all'"); v != virtual {
			t.Error("Q-REPO-383 the virtual repository that lists it changed")
		}
		before := f.events("repository.updated", "npmjs")
		wantStatus(t, f.do(f.admin, "PUT", items+"/npmjs/state", map[string]any{"state": "off"}), 200, "")
		if f.events("repository.updated", "npmjs") != before {
			t.Error("a write that changes nothing recorded an event")
		}
	})
	t.Run("R-REPO-068 a retired repository is not switched on, and a system repository has no state", func(t *testing.T) {
		f := f.at(t)
		f.e.Exec("UPDATE upstream_repository SET retired_at = now() WHERE repository_id = $1", f.id("ubuntu-ports"))
		wantStatus(t, f.do(f.admin, "PUT", items+"/ubuntu-ports/state", map[string]any{"state": "on"}), 409, "upstream_retired")
		wantStatus(t, f.do(f.admin, "PUT", items+"/scanner-trivy/state", map[string]any{"state": "on"}), 409, "managed_by_product")
	})
	t.Run("R-API-083 the member picker's read answers an Owner the state and the level, and nothing else", func(t *testing.T) {
		f := f.at(t)
		const picker = "/api/v1/formats/%s/upstream-repositories"
		wantStatus(t, f.do(stack.Person{}, "GET", fmt.Sprintf(picker, "npm"), nil), 401, "")
		wantStatus(t, f.do(dave, "GET", fmt.Sprintf(picker, "npm"), nil), 403, "")
		wantStatus(t, f.do(carol, "GET", fmt.Sprintf(picker, "nope"), nil), 404, "not_found")
		npm := f.do(carol, "GET", fmt.Sprintf(picker, "npm"), nil)
		wantStatus(t, npm, 200, "")
		got := npm.Items(t)
		if len(got) != 1 || fmt.Sprint(got[0]) != "map[displayName:npm public registry key:npmjs name:upstream/npmjs state:switched-off visibility:internal]" {
			t.Errorf("npm %v", got)
		}
		var keys []string
		for _, format := range []string{"oci", "deb"} {
			for _, it := range f.do(carol, "GET", fmt.Sprintf(picker, format), nil).Items(t) {
				keys = append(keys, fmt.Sprint(it["key"]))
			}
		}
		if strings.Join(keys, ",") != "docker-hub,quay,ghcr,gitlab,debian,debian-security,ubuntu,ubuntu-security,debian-archive,ubuntu-old-releases" {
			t.Errorf("R-REPO-070 neither scanner-trivy nor the retired ubuntu-ports is a member to choose: %v", keys)
		}
	})
	t.Run("R-REPO-068 Switch all on switches on what is off and not retired, internal, and leaves the active ones' levels", func(t *testing.T) {
		f := f.at(t)
		// quay is lowered to private and switched on: an active repository's level is an administrator's, which Switch all on keeps.
		wantStatus(t, f.do(f.admin, "PUT", items+"/quay/visibility", map[string]any{"level": "private"}), 200, "")
		wantStatus(t, f.do(f.admin, "PUT", items+"/quay/state", map[string]any{"state": "on"}), 200, "")
		r := f.do(f.admin, "POST", items+"/switch-on-all", nil, "Idempotency-Key", "all-on-1")
		wantStatus(t, r, 200, "")
		body := r.JSON(t)
		presets, _ := declared()
		want := presets - 2 - len(withTerms()) - len(oldReleases())
		if n := len(body["items"].([]any)); n != want {
			t.Fatalf("switched on %d, want %d (every preset but quay, active, ubuntu-ports, retired, those with terms and those of old releases)", n, want)
		}
		for _, k := range withTerms() {
			if r := f.do(f.admin, "GET", items+"/"+k, nil).JSON(t); r["state"] == "active" {
				t.Errorf("R-REPO-062 Switch all on switched on %s, whose provider attaches terms", k)
			}
		}
		for _, k := range oldReleases() {
			if r := f.do(f.admin, "GET", items+"/"+k, nil).JSON(t); r["state"] == "active" || r["oldReleases"] != true {
				t.Errorf("Q-DEB-105280 %s after Switch all on: state %v, oldReleases %v, want it off and named as an archive of old releases", k, r["state"], r["oldReleases"])
			}
		}
		bulk := body["bulkId"].(string)
		if f.e.Number("SELECT count(*) FROM audit_event WHERE action = 'repository.updated' AND details->>'bulkId' = $1", bulk) != int64(want) {
			t.Error("the events do not carry the bulk ID")
		}
		quay := f.do(f.admin, "GET", items+"/quay", nil).JSON(t)
		trivy := f.do(f.admin, "GET", items+"/scanner-trivy", nil).JSON(t)
		npm := f.do(f.admin, "GET", items+"/npmjs", nil).JSON(t)
		if quay["visibility"] != "private" || trivy["visibility"] != "private" || npm["visibility"] != "internal" || npm["state"] != "active" {
			t.Errorf("quay %v, scanner-trivy %v, npmjs %v %v", quay["visibility"], trivy["visibility"], npm["visibility"], npm["state"])
		}
		again := f.do(f.admin, "POST", items+"/switch-on-all", nil, "Idempotency-Key", "all-on-1")
		if again.Header.Get("Idempotency-Replayed") != "true" {
			t.Error("R-API-014 a retried bulk ran again")
		}
	})
	t.Run("R-REPO-068 the archive of Debian's old releases is switched on in its row, with both its settings", func(t *testing.T) {
		f := f.at(t)
		const key = "debian-archive"
		r := f.do(f.admin, "PUT", items+"/"+key+"/state", map[string]any{"state": "on"})
		wantStatus(t, r, 200, "")
		if s := r.JSON(t)["state"]; s != "active" {
			t.Errorf("%s is %v, want active", key, s)
		}
		repo := f.do(f.admin, "GET", "/api/v1/projects/upstream/repositories/"+key, nil)
		wantStatus(t, repo, 200, "")
		if deb, _ := repo.JSON(t)["deb"].(map[string]any); deb["acceptExpiredKeys"] != true || deb["acceptExpiredReleases"] != true {
			t.Errorf("%s has the settings %v %v, want both on", key, deb["acceptExpiredKeys"], deb["acceptExpiredReleases"])
		}
		wantStatus(t, f.do(f.admin, "PUT", items+"/"+key+"/state", map[string]any{"state": "off"}), 200, "")
	})
	t.Run("R-REPO-062 a remote uses an upstream whose provider attaches terms only once they are confirmed, and the confirmation is audited", func(t *testing.T) {
		f := f.at(t)
		r := f.do(f.admin, "PUT", items+"/anaconda-main/state", map[string]any{"state": "on"})
		wantTermsRequired(t, r)
		terms, _ := r.JSON(t)["terms"].(map[string]any)
		preset, _ := r.JSON(t)["preset"].(map[string]any)
		if terms["note"] != "anaconda" || terms["version"] != "2025-07-15" || terms["url"] != "https://www.anaconda.com/legal/terms/terms-of-service" ||
			preset["id"] != "anaconda-main" {
			t.Errorf("the refusal names %v and %v", terms, preset)
		}
		if f.events("repository.updated", "anaconda-main") != 0 {
			t.Error("the refused switch stored a change")
		}
		wantTermsRequired(t, f.do(f.admin, "PUT", items+"/anaconda-main/state?termsAccepted=2024-01-01", map[string]any{"state": "on"}))
		wantStatus(t, f.do(f.admin, "PUT", items+"/anaconda-main/state?termsAccepted=2025-07-15", map[string]any{"state": "on"}), 200, "")
		if f.events("repository.upstream_terms.accepted", "anaconda-main") != 1 || f.detail("repository.upstream_terms.accepted", "anaconda-main", "preset") != "anaconda-main" {
			t.Error("the confirmation is not audited with its preset")
		}
		if item := f.do(f.admin, "GET", items+"/anaconda-main", nil).JSON(t); item["state"] != "active" || item["terms"] == nil {
			t.Errorf("anaconda-main after the confirmation: %v, terms %v", item["state"], item["terms"])
		}
		// A remote of a project on a URL typed on the provider's host is bound by the same terms (Q-REPO-651).
		doc := map[string]any{"key": "conda-anaconda", "class": "remote", "format": "conda", "remote": map[string]any{"url": "https://repo.anaconda.com/pkgs/free/"}}
		create := f.do(f.admin, "POST", "/api/v1/projects/web/repositories", doc, "Idempotency-Key", "terms-1")
		wantTermsRequired(t, create)
		if p, _ := create.JSON(t)["preset"].(map[string]any); p["id"] != "anaconda-main" {
			t.Errorf("a typed URL of the host names the preset %v", p)
		}
		created := f.do(f.admin, "POST", "/api/v1/projects/web/repositories?termsAccepted=2025-07-15", doc, "Idempotency-Key", "terms-2")
		wantStatus(t, created, 201, "")
		if n := f.e.Number("SELECT count(*) FROM audit_event WHERE action = 'repository.upstream_terms.accepted' AND repository = 'web/conda-anaconda'"); n != 1 {
			t.Errorf("the confirmed create recorded %d confirmations, want 1", n)
		}
		if server := f.e.Text("SELECT details->>'remote' FROM audit_event WHERE action = 'repository.upstream_terms.accepted' AND repository = 'web/conda-anaconda'"); server != "https://repo.anaconda.com" {
			t.Errorf("the confirmation names the remote's address %q, want its server alone", server)
		}
		f.theRemoteNamesWhoConfirmed(created, erin)
	})
	t.Run("R-REPO-073 the level of one and of all; scanner-trivy's is fixed", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.admin, "PUT", items+"/scanner-trivy/visibility", map[string]any{"level": "internal"}), 409, "managed_by_product")
		wantStatus(t, f.do(f.admin, "PUT", items+"/clamav/visibility", map[string]any{"level": "internal"}), 409, "managed_by_product")
		r := f.do(f.admin, "PUT", items+"/npmjs/visibility", map[string]any{"level": "public"})
		wantStatus(t, r, 200, "")
		if r.JSON(t)["visibility"] != "public" {
			t.Fatalf("%v", r.JSON(t))
		}
		all := f.do(f.admin, "POST", items+"/set-visibility", map[string]any{"level": "internal"}, "Idempotency-Key", "vis-1")
		wantStatus(t, all, 200, "")
		if n := len(all.JSON(t)["items"].([]any)); n != 2 { // npmjs from public, quay from private
			t.Fatalf("changed %d", n)
		}
	})

	f.e.Exec(`UPDATE repositories SET config = jsonb_set(jsonb_set(config, '{remote,authMode}', '"basic"'), '{remote,password}', '{"secretRef":{"file":"docker.io/hub"}}')
	          WHERE id = $1`, f.id("docker-hub"))
	f.e.Exec(`INSERT INTO repository_secrets (repo_id, field, secret_ref) VALUES ($1, '/remote/password', '{"file":"docker.io/hub"}')`, f.id("docker-hub"))
	f.e.Exec("UPDATE repositories SET config_version = config_version + 1 WHERE id = $1", f.id("docker-hub"))
	t.Run("R-REPO-069 an address that moves the account's host needs the account; the reset brings the product's back", func(t *testing.T) {
		f := f.at(t)
		cur := f.do(f.admin, "GET", items+"/docker-hub", nil)
		tag := cur.Header.Get("ETag")
		wantStatus(t, f.do(f.admin, "PUT", items+"/docker-hub/address", map[string]any{"url": "https://mirror.example.com/"}), 428, "precondition_required")
		wantStatus(t, f.do(f.admin, "PUT", items+"/docker-hub/address", map[string]any{"url": "https://mirror.example.com/"}, "If-Match", `"1"`), 412, "")
		refused := f.do(f.admin, "PUT", items+"/docker-hub/address", map[string]any{"url": "https://mirror.example.com/"}, "If-Match", tag)
		// The marker of the stored password is no new account (Q-REPO-741).
		marker := f.do(f.admin, "PUT", items+"/docker-hub/address", map[string]any{
			"url": "https://mirror.example.com/", "account": map[string]any{"authMode": "basic", "username": "hub", "password": map[string]any{"set": true}},
		}, "If-Match", tag)
		for what, r := range map[string]stack.Response{"no account": refused, "the stored password's marker": marker} {
			if r.Status != 422 || r.Code() != "secret_value_required" || !hasField(t, r, "/account/password", "value_needed") {
				t.Errorf("%s: %d %s", what, r.Status, r.Body)
			}
		}
		ok := f.do(f.admin, "PUT", items+"/docker-hub/address", map[string]any{"url": "https://mirror.example.com/", "account": nil}, "If-Match", tag)
		wantStatus(t, ok, 200, "")
		addr := ok.JSON(t)["address"].(map[string]any)
		if addr["overridden"] != true || addr["url"] != "https://mirror.example.com/" || ok.JSON(t)["account"].(map[string]any)["authMode"] != "none" {
			t.Fatalf("%v %v", addr, ok.JSON(t)["account"])
		}
		reset := f.do(f.admin, "DELETE", items+"/docker-hub/address", nil, "If-Match", ok.Header.Get("ETag"))
		wantStatus(t, reset, 200, "")
		addr = reset.JSON(t)["address"].(map[string]any)
		if addr["overridden"] != false || addr["url"] != "https://registry-1.docker.io/" {
			t.Fatalf("%v", addr)
		}
		wantStatus(t, f.do(f.admin, "PUT", items+"/npmjs/address", map[string]any{"upstreamKeys": "x"}, "If-Match", "*"), 422, "not_for_kind")
	})
	t.Run("R-REPO-3270 R-REPO-069 the pace is part of the address: an administrator's, none included, stands beside the product's, and the reset brings the product's back", func(t *testing.T) {
		f := f.at(t)
		tag := f.do(f.admin, "GET", items+"/chocolatey", nil).Header.Get("ETag")
		const member = "maxUpstreamRequestsPerMinute"
		r := f.do(f.admin, "PUT", items+"/chocolatey/address", map[string]any{member: 0}, "If-Match", tag)
		if r.Status != 422 || !hasField(t, r, "/"+member, "out_of_range") {
			t.Errorf("a pace of 0: %d %s", r.Status, r.Body)
		}
		ok := f.do(f.admin, "PUT", items+"/chocolatey/address", map[string]any{member: 30}, "If-Match", tag)
		wantStatus(t, ok, 200, "")
		addr := ok.JSON(t)["address"].(map[string]any)
		if addr[member] != float64(30) || addr["overridden"] != true || addr["url"] != "https://community.chocolatey.org/api/v2/" || addr["product"].(map[string]any)[member] != float64(15) {
			t.Errorf("%v", addr)
		}
		none := f.do(f.admin, "PUT", items+"/chocolatey/address", map[string]any{member: nil}, "If-Match", ok.Header.Get("ETag"))
		wantStatus(t, none, 200, "")
		if addr := none.JSON(t)["address"].(map[string]any); addr[member] != nil || addr["overridden"] != true {
			t.Errorf("a pace of null %v", addr)
		}
		reset := f.do(f.admin, "DELETE", items+"/chocolatey/address", nil, "If-Match", none.Header.Get("ETag"))
		wantStatus(t, reset, 200, "")
		if addr := reset.JSON(t)["address"].(map[string]any); addr[member] != float64(15) || addr["overridden"] != false {
			t.Errorf("after the reset %v", addr)
		}
	})
	t.Run("R-REPO-11280 a registry whose provider asks for a contact says so at its own address, and at no other", func(t *testing.T) {
		f := f.at(t)
		asks := func(key string) any { return f.do(f.admin, "GET", items+"/"+key, nil).JSON(t)["asksContact"] }
		if asks("packagist") != true || asks("npmjs") != false {
			t.Fatalf("packagist %v, npmjs %v", asks("packagist"), asks("npmjs"))
		}
		moved := f.do(f.admin, "PUT", items+"/packagist/address", map[string]any{"url": "https://composer.example.org/"}, "If-Match", "*")
		wantStatus(t, moved, 200, "")
		if moved.JSON(t)["asksContact"] != false {
			t.Errorf("a mirror's address still asks: %s", moved.Body)
		}
		reset := f.do(f.admin, "DELETE", items+"/packagist/address", nil, "If-Match", moved.Header.Get("ETag"))
		if reset.JSON(t)["asksContact"] != true {
			t.Errorf("after the reset: %d %s", reset.Status, reset.Body)
		}
	})
	t.Run("R-REPO-069 an account is stored without its secret and removed; a reference is refused", func(t *testing.T) {
		f := f.at(t)
		// Q-REPO-487: an account from a file is the configuration's (R-REPO-077), so the operation takes a value only.
		ref := f.do(f.admin, "PUT", items+"/quay/account", map[string]any{"authMode": "basic", "username": "robot", "password": map[string]any{"secretRef": map[string]any{"file": "quay.io/robot"}}}, "If-Match", "*")
		if !hasField(t, ref, "/password/secretRef", "value_needed") {
			t.Fatalf("a reference: %d %s", ref.Status, ref.Body)
		}
		set := f.do(f.admin, "PUT", items+"/quay/account", map[string]any{"authMode": "basic", "username": "robot", "password": map[string]any{"value": "dummy-quay-3c"}}, "If-Match", "*")
		wantStatus(t, set, 200, "")
		acct := set.JSON(t)["account"].(map[string]any)
		if acct["authMode"] != "basic" || acct["username"] != "robot" || fmt.Sprint(acct["password"]) != "map[set:true]" || acct["source"] != "api" {
			t.Fatalf("%v", acct)
		}
		wantStatus(t, f.do(f.admin, "PUT", items+"/quay/account", map[string]any{"authMode": "basic", "password": map[string]any{"set": false}}, "If-Match", "*"), 422, "secret")
		gone := f.do(f.admin, "DELETE", items+"/quay/account", nil, "If-Match", set.Header.Get("ETag"))
		wantStatus(t, gone, 200, "")
		if gone.JSON(t)["account"].(map[string]any)["authMode"] != "none" {
			t.Fatalf("%v", gone.JSON(t)["account"])
		}
	})
	t.Run("R-LIM-015 a remote of Docker Hub starts with an anonymous ceiling while it has no account", func(t *testing.T) {
		f := f.at(t)
		startingCeiling(t, f)
	})
	t.Run("R-REPO-067 the reconcile plans again under the lock of the row it writes", func(t *testing.T) {
		f := f.at(t)
		planUnderLocks(t, f)
	})
	t.Run("R-REPO-068 R-REPO-077 a single operation decides by what a write it waited for stored", func(t *testing.T) {
		f := f.at(t)
		operationsMeetTheMigrator(t, f)
	})
	t.Run("R-REPO-068 R-REPO-073 a bulk operation leaves a registry that another write changed before the bulk held it", func(t *testing.T) {
		f := f.at(t)
		bulkOperationsChooseUnderTheLocks(t, f)
	})
	t.Run("R-REPO-075 clamav has no state, no address and no account", func(t *testing.T) {
		f := f.at(t)
		wantStatus(t, f.do(f.admin, "PUT", items+"/clamav/state", map[string]any{"state": "on"}), 409, "managed_by_product")
		wantStatus(t, f.do(f.admin, "PUT", items+"/clamav/address", map[string]any{"url": "https://db.example.org/"}, "If-Match", "*"), 409, "managed_by_product")
		wantStatus(t, f.do(f.admin, "PUT", items+"/clamav/account", map[string]any{"authMode": "basic", "username": "u", "password": map[string]any{"secretRef": map[string]any{"file": "quay.io/robot"}}}, "If-Match", "*"), 409, "managed_by_product")
		wantStatus(t, f.do(f.admin, "DELETE", items+"/clamav/account", nil, "If-Match", "*"), 409, "managed_by_product")
		if f.config("clamav", "{remote}") != "<none>" || f.config("clamav", "{disabled}") != "false" {
			t.Fatalf("clamav: remote %q, disabled %q", f.config("clamav", "{remote}"), f.config("clamav", "{disabled}"))
		}
	})
	t.Run("R-REPO-070 scanner-trivy takes an administrator's address", func(t *testing.T) {
		f := f.at(t)
		r := f.do(f.admin, "PUT", items+"/scanner-trivy/address", map[string]any{"url": "https://ghcr.example.org/"}, "If-Match", "*")
		wantStatus(t, r, 200, "")
		scope, ok := f.trivyScope("scanner-trivy")
		if f.config("scanner-trivy", "{remote,url}") != "https://ghcr.example.org/" || !ok {
			t.Fatalf("%s %s", f.config("scanner-trivy", "{remote,url}"), scope)
		}
	})
}
