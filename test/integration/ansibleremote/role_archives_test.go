//go:build integration

package ansibleremote

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/ansiblestub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_ANS_056_ARolesPageShowsWhatItsArchiveNames: the page of a role version installed through a remote carries the licence, the minimum
// Ansible version and the platforms its archive names, and its documentation is its entry points under the role's name, also asked for by a
// virtual repository over the remote; the version whose archive names nothing carries none and no documentation. What was not read is read by
// the reindex the task describe queues, without a request to the upstream, and the row goes with the archive. Integration, about 5 s beside
// the stack: two archives of the stub's role geerlingguy.pip, a few hundred bytes each.
func TestR_ANS_056_ARolesPageShowsWhatItsArchiveNames(t *testing.T) {
	e := newEnv(t, options{})
	repo := e.fresh()
	repoID := e.repoID(repo)
	const over = "ans-over"
	e.st.Repository(over, "virtual", "ansible", "{}")
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, $2::bigint FROM repositories v WHERE v.key = $1`, over, repoID)
	r := e.jobsReplica()
	e.installRole(r, repo)
	const bare = "v1/roles/archives/16/" + ansiblestub.BareRoleTag + ".tar.gz"
	if a := e.get(r, repo, bare); a.Status != http.StatusOK {
		t.Fatalf("%s: %d %.300s", bare, a.Status, a.Body)
	}

	do := func(path string) testenv.Answer { return e.st.Do(r, http.MethodGet, path, e.admin, nil) }
	id, _ := do("/api/v1/packages/lookup?format=ansible&name=role/16").JSON(t)["id"].(string)
	if id == "" {
		t.Fatal("the role has no package")
	}
	page := "/api/v1/packages/" + id + "/versions/2.0.0"
	named := func(when string) {
		t.Helper()
		a := do(page)
		d := a.JSON(t)
		md := obj(d["metadata"])
		if lic := listOf(d["licenses"]); len(lic) != 1 || lic[0] != "MIT" || md["minAnsibleVersion"] != "2.14" {
			t.Errorf("%s: licences %v, minimum Ansible version %v", when, d["licenses"], md["minAnsibleVersion"])
		}
		if !strings.Contains(string(a.Body), `"platforms":[{"name":"Debian","versions":["bookworm","trixie"]},{"name":"EL","versions":["all"]}]`) {
			t.Errorf("%s: platforms %v", when, md["platforms"])
		}
		if docs := obj(md["docs"]); docs["state"] != "available" || docs["source"] != "generated" || docs["entries"] != float64(1) || docs["changelog"] != false {
			t.Errorf("%s: metadata.docs = %v", when, md["docs"])
		}
	}
	named("after the fill")

	for _, repository := range []string{"", "?repository=" + url.QueryEscape(project+"/"+over)} {
		tree := do(page + "/docs" + repository)
		if tree.Status != http.StatusOK || !strings.Contains(string(tree.Body), `"name":"pip"`) || tree.JSON(t)["repository"] != project+"/"+repo {
			t.Errorf("the tree%s: %d %s", repository, tree.Status, tree.Body)
		}
		entry := do(page + "/docs/entries/role/pip" + repository)
		d := entry.JSON(t)
		if entry.Status != http.StatusOK || d["fullName"] != "geerlingguy.pip" || len(listOf(d["entryPoints"])) != 1 {
			t.Fatalf("the entry%s: %d %s", repository, entry.Status, entry.Body)
		}
		main := obj(listOf(d["entryPoints"])[0])
		if o := listOf(main["options"]); main["name"] != "main" || main["shortDescription"] != "Say hello" || len(o) != 1 || obj(o[0])["name"] != "role_greeting" {
			t.Errorf("the entry point%s: %v", repository, main)
		}
	}
	for q, want := range map[string]float64{"greeting": 1, "role_greeting": 1, "nothing": 0} {
		if n := do(page + "/docs?q=" + q).JSON(t)["matchCount"]; n != want {
			t.Errorf("the search %q of the page finds %v entries, want %v", q, n, want)
		}
	}

	// The archive that names nothing: no fact, no announcement, and the tree says none.
	none := "/api/v1/packages/" + id + "/versions/" + ansiblestub.BareRoleTag
	d := do(none).JSON(t)
	md := obj(d["metadata"])
	if len(listOf(d["licenses"])) != 0 || md["minAnsibleVersion"] != nil || md["platforms"] != nil || md["docs"] != nil || obj(md["role"])["name"] != "pip" {
		t.Errorf("the version whose archive names nothing: licences %v, metadata %v", d["licenses"], md)
	}
	if s := do(none + "/docs").JSON(t)["state"]; s != "none" {
		t.Errorf("its documentation has the state %v, want none", s)
	}

	// What no archive read yet, as after a restore, is read by the reindex that the task describe queues; it asks the upstream nothing. The
	// role's README job ends first, whose request is the upstream's.
	eventually(t, 30*time.Second, "the README job", func() bool {
		return e.st.Text(`SELECT readme_state FROM ansible_roles WHERE repo_id = $1 AND role_id = '16'`, repoID) == "available"
	})
	rows := func() int64 {
		return e.st.Number(`SELECT count(*) FROM ansible_role_archives a JOIN items i ON i.id = a.item_id WHERE i.repo_id = $1`, repoID)
	}
	rev := func() int64 {
		return e.st.Number(`SELECT rev_seq FROM packages WHERE repo_id = $1 AND name = 'role/16'`, repoID)
	}
	if n := rows(); n != 2 {
		t.Fatalf("%d rows of two archives", n)
	}
	e.st.Exec(`DELETE FROM ansible_role_archives a USING items i WHERE i.id = a.item_id AND i.repo_id = $1`, repoID)
	if l := listOf(do(page).JSON(t)["licenses"]); len(l) != 0 {
		t.Fatalf("licences without the row: %v", l)
	}
	upstream, before := e.stub.Counts().Total(), rev()
	eventually(t, 60*time.Second, "the task describe to be idle", func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE kind = 'describe' AND state IN ('queued', 'running')`) == 0
	})
	if a := e.st.Do(r, http.MethodPost, "/api/v1/system/tasks/describe/run", e.admin, nil); a.Status != http.StatusAccepted {
		t.Fatalf("run describe: %d %s", a.Status, a.Body)
	}
	eventually(t, 60*time.Second, "the archives read again", func() bool { return rows() == 2 })
	named("after the reindex")
	if n := e.stub.Counts().Total(); n != upstream {
		t.Errorf("the reindex made %d requests to the upstream", n-upstream)
	}
	if rev() <= before {
		t.Error("the reindex did not raise the revision of the role's package")
	}

	// The removal of the cached archive takes its row and leaves the other version's.
	if a := e.st.Do(r, http.MethodDelete, "/api/v1/projects/"+project+"/repositories/"+repo+"/items?path="+url.QueryEscape("roles/16/2.0.0.tar.gz"), e.admin, nil); a.Status >= 300 {
		t.Fatalf("remove the archive: %d %s", a.Status, a.Body)
	}
	if n := rows(); n != 1 {
		t.Errorf("%d rows after one of two archives went, want 1", n)
	}
}
