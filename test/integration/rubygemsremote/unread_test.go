//go:build integration

package rubygemsremote

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rubygemsstub"
)

// unreadRepos writes the repositories of unreadCases before the replica starts: a remote whose versions are matched with the public
// advisories, whatever its upstream's address, with a rule for another gem, so that its versions is a built index (R-GEMS-020), and a
// local a copy names.
func unreadRepos(e *tenv) {
	e.t.Helper()
	e.repo("gems-unread")
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{vulnerabilities}', '{"matchPublicAdvisories":"always"}') WHERE key = $1`, "gems-unread")
	e.st.DeliveryRule("gems-unread", testenv.PackageRule("elsewhere", "block"))
	e.st.Repository("gems-kept", "local", "rubygems", "")
}

// unreadCases: a .gem Quader does not read is a version of the name its path gives (R-GEMS-017, Q-GEMS-2010), in the installation of
// TestR_GEMS_015_…: the advisory of that version is its finding, a triager's block refuses the stored download, its page names the file
// and no fact, no document of Quader's lists it, no copy takes it, and the delete and the next fetch treat it as any gem. The task describe
// reads the stored files again (Q-STOR-8750): one Quader reads by now ends as a fetch leaves it, the others get a stamp. Two files of 17
// bytes and two gems of 4 KB, about thirty requests, about two seconds.
func unreadCases(t *testing.T, e *tenv) {
	const repo, name = "gems-unread", "odd"
	unread := rubygemsstub.Version{Version: "1.0.0", Body: []byte("a file of 17 byte")}
	linux := rubygemsstub.Version{Version: "1.0.0", Part: "x86_64-linux", Body: gemtest.Gem(gemtest.Spec{
		Name: name, Version: "1.0.0", Platform: "x86_64-linux", RequiredRuby: []string{">= 3.2"}, Deps: []gemtest.Dep{{Name: "rack", Req: []string{"~> 3.0"}}},
	})}
	p, page := gemPath(name, "1.0.0"), "/api/v1/packages/"+url.PathEscape(view.ID("rubygems", name))+"/versions/1.0.0"
	e.stub.Publish(name, unread, linux)
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, summary, severity, severity_source, record_sha256)
		VALUES ('RubyGems', 'GHSA-aaaa-aaaa-0002', 'GHSA-aaaa-aaaa-0002', now(), 'vulnerability', 'test', 'high', 'cvss', '\x00')`)
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version, fixed)
		SELECT 'RubyGems', 'GHSA-aaaa-aaaa-0002', ord, name, '[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"1.0.1"}]}]', '{}', false, '{1.0.1}'
		  FROM (VALUES (0, $1), (1, 'kept')) x(ord, name)`, name)

	// state is what the installation holds of the file: its version's life and lead, its row and its properties.
	state := func(e *tenv) string {
		e.t.Helper()
		id := e.repoID(repo)
		text := func(q string, args ...any) string { return e.st.Text(q, args...) }
		return "version " + text(`SELECT coalesce(string_agg(v.version || CASE WHEN v.trashed_at IS NULL THEN ' live' ELSE ' trashed' END, ', ' ORDER BY v.id), 'none')
				FROM package_versions v JOIN packages p ON p.id = v.package_id WHERE p.repo_id = $1`, id) +
			"; items " + text(`SELECT coalesce(string_agg(CASE WHEN i.trashed_at IS NULL THEN 'live' ELSE 'trashed' END ||
				CASE WHEN v.lead_item_id = i.id THEN ' lead' ELSE '' END, ', ' ORDER BY i.id), 'none')
				FROM items i LEFT JOIN package_versions v ON v.id = i.version_id WHERE i.repo_id = $1 AND i.path LIKE 'gems/%.gem' AND i.version_id IS NOT NULL`, id) +
			"; row " + text(`SELECT coalesce(string_agg(f.platform || ' ' || f.state || CASE WHEN f.unread THEN ' unread ' ELSE ' ' END || f.spec::text, ', ' ORDER BY f.name_fold, f.version, f.platform), 'none') FROM rubygems_files f WHERE f.repo_id = $1`, id) +
			"; properties " + text(`SELECT coalesce(string_agg(ip.key || '=' || ip.value, ' ' ORDER BY ip.key, i.id), 'none')
				FROM item_properties ip JOIN items i ON i.id = ip.item_id WHERE i.repo_id = $1 AND ip.key LIKE 'gem.%'`, id)
	}
	const (
		marks  = "gem.name=odd gem.unread=rubygems_invalid_gem gem.version=1.0.0"
		stored = "version 1.0.0 live; items live lead; row ruby live unread {}; properties " + marks
	)
	finding := func(e *tenv) string {
		e.t.Helper()
		return e.st.Text(`SELECT coalesce(string_agg(status || ' ' || coalesce(resolved_reason, ''), ', '), 'none') FROM vuln_finding WHERE package_name = $1`, name)
	}

	t.Run("R-GEMS-017 R-VULN-015 a .gem that is not read is a version, and its block refuses the stored download", func(t *testing.T) {
		e := e.at(t)
		a := e.get(repo, p)
		if status(t, a, http.StatusOK, "the .gem"); !bytes.Equal(a.Body, unread.Body) {
			t.Fatalf("the .gem %q", a.Body)
		}
		if got := state(e); got != stored {
			t.Errorf("after the fetch: %s\nwant %s", got, stored)
		}
		if got := finding(e); got != "needs_triage " {
			t.Fatalf("the findings of odd 1.0.0: %q, want one to triage", got)
		}
		e.triage(name, "confirmed")
		e.triage(name, "blocked")
		if a := e.get(repo, p); a.Status != http.StatusForbidden || !strings.HasPrefix(string(a.Body), "vulnerability_blocked: ") {
			t.Errorf("the stored .gem of a blocked version: %d %.300s, want 403 vulnerability_blocked", a.Status, a.Body)
		}
		e.triage(name, "confirmed")
		status(t, e.get(repo, p), http.StatusOK, "the .gem after the block")
		if n := e.requests(rubygemsstub.KindGem, "odd-1.0.0.gem"); n != 1 {
			t.Errorf("the .gem was asked %d times, want once", n)
		}
	})

	t.Run("R-GEMS-024 R-STOR-019 its page names the file alone, and no copy takes it", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodGet, page, e.admin, nil)
		status(t, a, http.StatusOK, "the page")
		if md, _ := json.Marshal(a.JSON(t)["metadata"]); !strings.Contains(string(md), `"dependencies":[]`) || strings.Contains(string(md), `"gem":`) ||
			!strings.Contains(string(md), `"platform":"ruby"`) {
			t.Errorf("the page's metadata %s", md)
		}
		c := e.st.Do(e.r, http.MethodPost, reposPath+"/"+repo+"/packages/"+name+"/versions/1.0.0/copy", e.admin, map[string]any{"target": project + "/gems-kept"})
		if !strings.Contains(string(c.Body), `"upload_would_be_refused"`) || e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1`, e.repoID("gems-kept")) != 0 {
			t.Errorf("the copy: %d %.500s", c.Status, c.Body)
		}
	})

	// A remote's delete is for good, it has no trash can (storage.md): the version goes with its file and the row stays the file's tombstone.
	t.Run("R-GEMS-013 the delete, and the .gem fetched again", func(t *testing.T) {
		e := e.at(t)
		status(t, e.st.Do(e.r, http.MethodDelete, reposPath+"/"+repo+"/items?path="+url.QueryEscape(p), e.admin, nil), http.StatusNoContent, "the delete")
		if got, want := state(e), "version none; items none; row ruby deleted unread {}; properties none"; got != want {
			t.Errorf("after the delete: %s\nwant %s", got, want)
		}
		if got := finding(e); got != "resolved version_removed" {
			t.Errorf("the finding after the delete: %q", got)
		}
		status(t, e.get(repo, p), http.StatusOK, "the .gem fetched again")
		if got := state(e); got != stored {
			t.Errorf("fetched again: %s\nwant %s", got, stored)
		}
	})

	// The version declares what the file Quader read declares, and that file leads its page; the held line of info is that file's alone.
	t.Run("R-GEMS-016 R-GEMS-025 a file that is read beside it", func(t *testing.T) {
		e := e.at(t)
		status(t, e.get(repo, gemPath(name, "1.0.0-x86_64-linux")), http.StatusOK, "the .gem of x86_64-linux")
		if got := e.st.Text(`SELECT string_agg(d.name || ' ' || d.range, ', ') || '; ' || string_agg(r.product || ' ' || r.declared, ', ')
			FROM package_versions v JOIN packages p ON p.id = v.package_id LEFT JOIN package_dependencies d ON d.version_id = v.id
			LEFT JOIN package_runtimes r ON r.version_id = v.id WHERE p.repo_id = $1`, e.repoID(repo)); got != "rack ~> 3.0; ruby >= 3.2" {
			t.Errorf("the version declares %q", got)
		}
		a := e.st.Do(e.r, http.MethodGet, page, e.admin, nil)
		if status(t, a, http.StatusOK, "the page"); !strings.Contains(string(a.Body), `"requiredRuby":"\u003e= 3.2"`) || strings.Count(string(a.Body), `"platform":"`) != 2 {
			t.Errorf("the page %.900s", a.Body)
		}
		e.stub.Remove(name, "1.0.0")
		e.expire(repo)
		a = e.get(repo, "info/"+name)
		if status(t, a, http.StatusOK, "info/odd"); string(a.Body) != "---\n"+rubygemsstub.Line(linux)+"\n" {
			t.Errorf("info/odd %q, want the line of the file Quader read alone", a.Body)
		}
	})

	// The built versions names a gem with the MD5 of its upstream's info, which the remote serves as it is: a file Quader read and still
	// holds would add its line there and take the MD5 away.
	t.Run("R-GEMS-020 the built index does not count it", func(t *testing.T) {
		e := e.at(t)
		e.stub.Publish("lone", rubygemsstub.Version{Version: "1.0.0", Body: unread.Body}, version("lone", "1.1.0"))
		status(t, e.get(repo, gemPath("lone", "1.0.0")), http.StatusOK, "the .gem of lone")
		e.stub.Remove("lone", "1.0.0")
		a, want := e.get(repo, "versions"), "\nlone 1.1.0 "+index.MD5(e.stub.Info("lone"))+"\n"
		if status(t, a, http.StatusOK, "versions"); !strings.Contains(string(a.Body), want) {
			t.Errorf("versions %q, want the line %q", a.Body, want)
		}
	})

	// The state an older release left of a file it did not read is written into the database: the mark with that release's stamp, the
	// minimal row and a version that declares nothing. Whether the reader takes the file is the only thing that differs of the two.
	t.Run("R-STOR-019 R-GEMS-017 the task describe reads the stored files again", func(t *testing.T) {
		e := e.at(t)
		id := e.repoID(repo)
		facts := func() string {
			return state(e) + e.st.Text(`SELECT string_agg(d.name || ' ' || d.range, ', ') || '; ' || string_agg(r.product || ' ' || r.declared, ', ')
				FROM package_versions v JOIN packages p ON p.id = v.package_id LEFT JOIN package_dependencies d ON d.version_id = v.id
				LEFT JOIN package_runtimes r ON r.version_id = v.id WHERE p.repo_id = $1`, id)
		}
		e.stub.Publish("kept", rubygemsstub.Version{Version: "1.0.0", Body: gemtest.Gem(gemtest.Spec{
			Name: "kept", Version: "1.0.0", RequiredRuby: []string{">= 3.2"}, Deps: []gemtest.Dep{{Name: "rack", Req: []string{"~> 3.0"}}},
		})})
		status(t, e.get(repo, gemPath("kept", "1.0.0")), http.StatusOK, "the .gem of kept")
		e.triage("kept", "confirmed")
		e.triage("kept", "blocked")
		fresh := facts()
		e.st.Exec(`UPDATE rubygems_files SET unread = true, spec = '{}' WHERE repo_id = $1 AND name_fold = 'kept'`, id)
		e.st.Exec(`DELETE FROM package_dependencies d USING package_versions v, packages p WHERE d.version_id = v.id AND p.id = v.package_id AND p.repo_id = $1 AND p.name = 'kept'`, id)
		e.st.Exec(`DELETE FROM package_runtimes d USING package_versions v, packages p WHERE d.version_id = v.id AND p.id = v.package_id AND p.repo_id = $1 AND p.name = 'kept'`, id)
		e.st.Exec(`INSERT INTO item_properties (item_id, key, value) SELECT i.id, x.key, x.value FROM items i,
			(VALUES ('gem.unread', 'rubygems_invalid_gem'), ('gem.unreadBy', 'v0.0.1 00000000')) x(key, value) WHERE i.repo_id = $1 AND i.path = $2`, id, gemPath("kept", "1.0.0"))
		if facts() == fresh {
			t.Fatal("the file does not stand as an older release left it")
		}
		asked := e.requests(rubygemsstub.KindGem, "kept-1.0.0.gem")
		// An older release refused lone with another code, which the second read replaces: a mark that changed raises the gem's revision, one
		// that stays raises nothing (bastion.md R-BAS-105).
		e.st.Exec(`UPDATE item_properties SET value = 'rubygems_older' WHERE key = 'gem.unread' AND item_id IN
			(SELECT id FROM items WHERE repo_id = $1 AND path = $2)`, id, gemPath("lone", "1.0.0"))
		revisions := func() string {
			return e.st.Text(`SELECT string_agg(name || ' ' || rev_seq, ', ' ORDER BY name) FROM packages WHERE repo_id = $1 AND name IN ('lone', 'odd')`, id)
		}
		raised := e.st.Text(`SELECT string_agg(name || ' ' || rev_seq + (name = 'lone')::int, ', ' ORDER BY name) FROM packages WHERE repo_id = $1 AND name IN ('lone', 'odd')`, id)

		// Two files Quader does not read, odd 1.0.0 and lone 1.0.0, and the one it reads by now.
		if n := e.describe(); n != 3 {
			t.Errorf("the task queued %d second reads, want 3", n)
		}
		if got := strings.ReplaceAll(facts(), " gem.unreadBy="+e.st.Text(`SELECT max(value) FROM item_properties WHERE key = 'gem.unreadBy'`), ""); got != fresh {
			t.Errorf("after the second read: %s\nwant what a fetch leaves: %s", got, fresh)
		}
		if got := revisions(); got != raised {
			t.Errorf("the revisions after the second read are %s, want %s", got, raised)
		}
		if n := e.st.Number(`SELECT count(*) FROM item_properties WHERE key = 'gem.unreadBy'`); n != 2 {
			t.Errorf("%d stamps, want one at each file that stays unread", n)
		}
		if n := e.requests(rubygemsstub.KindGem, "kept-1.0.0.gem"); n != asked {
			t.Errorf("the second read asked the upstream for the .gem")
		}
		if a := e.get(repo, gemPath("kept", "1.0.0")); a.Status != http.StatusForbidden || !strings.HasPrefix(string(a.Body), "vulnerability_blocked: ") {
			t.Errorf("the .gem of the blocked version after the second read: %d %.300s, want 403 vulnerability_blocked", a.Status, a.Body)
		}
		if n := e.describe(); n != 0 {
			t.Errorf("the next run queued %d second reads, want none", n)
		}
	})
}

// triage sets the status of the finding of a gem.
func (e *tenv) triage(name, status string) {
	e.t.Helper()
	f := "/api/v1/vulnerabilities/findings/" + e.st.Text(`SELECT id::text FROM vuln_finding WHERE package_name = $1`, name)
	tag := e.st.Do(e.r, http.MethodGet, f, e.admin, nil).Header.Get("ETag")
	if a := e.st.Do(e.r, http.MethodPatch, f, e.admin, []byte(`{"status":"`+status+`","comment":"test"}`),
		"Content-Type", "application/merge-patch+json", "If-Match", tag); a.Status != http.StatusOK {
		e.t.Fatalf("the triage of %s to %s: %d %.300s", name, status, a.Status, a.Body)
	}
}

// describe runs the task describe through the tasks API, waits for the second reads it queued and returns how many they are.
func (e *tenv) describe() int {
	e.t.Helper()
	e.st.WaitJobsOfKind(e.t, "describe")
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/describe/run", e.admin, nil)
	status(e.t, a, http.StatusAccepted, "the run of describe")
	ref, _ := a.JSON(e.t)["job"].(map[string]any)
	id, _ := ref["id"].(string)
	var res struct {
		State   string         `json:"state"`
		Rereads map[string]int `json:"rereads"`
	}
	if end := e.st.WaitJob(e.t, id); json.Unmarshal([]byte(end.Result), &res) != nil || res.State != "done" {
		e.t.Fatalf("the run of describe %s: result %q", id, end.Result)
	}
	e.st.WaitJobsOfKind(e.t, "remote-reread")
	return res.Rereads["rubygems"]
}
