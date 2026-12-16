//go:build integration

package npm

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// The fixture format whose protocol is /files/ itself (testformat.Files): a virtual repository of it takes members of every format
// (Q-REPO-543). It is registered for the whole test binary, so the repository snapshot and the dispatcher know it.
func init() { formats.Register(testformat.Files{}) }

// TestR_REPO_021_AWriteThroughAFilesVirtualRepositoryIsItsTargetsPublish: a PUT through /files/ to a virtual repository whose format
// is served at /files/ and whose deploy target is npm-local is npm's publish of the tarball into npm-local, handed over by the target's
// format (R-REPO-021, R-STOR-007, R-GENERIC-028, Q-REPO-544): 201, Location names the file in the target, npm-local lists the version.
// Without a target the write is 405 no_deploy_target. What every format's deploy through a virtual repository shares (the decisions,
// a checksum file, a disabled target) is the unit test of internal/files; this is the hand-over to the target's format. One tarball of
// a few hundred bytes, one replica.
func TestR_REPO_021_AWriteThroughAFilesVirtualRepositoryIsItsTargetsPublish(t *testing.T) {
	e := newEnv(t)
	files := string(testformat.FilesID)
	e.st.Repository("files-all", "virtual", files, `{}`)
	e.st.Repository("files-ro", "virtual", files, `{}`)
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key IN ('files-all', 'files-ro') AND m.key = 'npm-local'`)
	e.st.Exec(`INSERT INTO virtual_deploy_targets (virtual_id, target_id)
		SELECT v.id, t.id FROM repositories v, repositories t WHERE v.key = 'files-all' AND t.key = 'npm-local'`)
	e.st.Policy("files-readers", []string{"read"}, []string{"files-all", "files-ro"}, e.alice)
	a := e.replica("web-a")
	p := pkg{Name: "@acme/gate", Version: "1.0.0"}
	tgz := tarballOf(t, p)

	t.Run("R-REPO-021 the tarball is npm's publish into the deploy target, and Location names it there", func(t *testing.T) {
		e := e.at(t)
		ans := e.st.Do(a, "PUT", "/files/it/files-all/@acme/gate/-/gate-1.0.0.tgz", e.tokA, tgz)
		if ans.Status != 201 {
			t.Fatalf("deploy through files-all: %d %s", ans.Status, ans.Body)
		}
		if loc := ans.Header.Get("Location"); !strings.HasSuffix(loc, "/files/it/npm-local/@acme/gate/-/gate-1.0.0.tgz") {
			t.Fatalf("Location %q names no file of npm-local", loc)
		}
		var item struct{ Repository, Path string }
		if err := json.Unmarshal(ans.Body, &item); err != nil || item.Repository != "it/npm-local" {
			t.Fatalf("the answer names no item of the deploy target: %s", ans.Body)
		}
		if n := e.versions("npm-local", p.Name); n != 1 || e.events("npm.publish", p.Name, "") != 1 {
			t.Fatalf("%d versions and %d npm.publish events of %s in npm-local", n, e.events("npm.publish", p.Name, ""), p.Name)
		}
	})

	t.Run("R-REPO-021 without a deploy target the write is 405 no_deploy_target", func(t *testing.T) {
		e := e.at(t)
		other := tarballOf(t, pkg{Name: "@acme/gate", Version: "1.0.1"})
		ans := e.st.Do(a, "PUT", "/files/it/files-ro/@acme/gate/-/gate-1.0.1.tgz", e.tokA, other)
		if ans.Status != 405 || problemCode(t, ans) != "no_deploy_target" || ans.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("deploy through files-ro: %d %q %s", ans.Status, ans.Header.Get("Allow"), ans.Body)
		}
		if n := e.versions("npm-local", p.Name); n != 1 {
			t.Fatalf("%d versions of %s after a refused deploy", n, p.Name)
		}
	})
}
