//go:build integration

package backup

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_NPM_047_TheReplayActsOnTheRepositoryTheEntryNames: npm.unpublish acts on a local npm repository only, takes a number the
// restored database never held, and leaves a version of other bytes, its document and its revision as they are.
func TestR_NPM_047_TheReplayActsOnTheRepositoryTheEntryNames(t *testing.T) {
	e := newFormatsEnv(t)
	r := e.replica("web-1")
	name := "@acme/table"
	integrity := e.publish(r, repoNPMLocal, npmPkg{Name: name, Version: "1.0.0"})
	e.publish(r, repoNPMLocal, npmPkg{Name: name, Version: "1.1.0"})
	at := time.Now()
	entry := func(mut func(m map[string]any)) map[string]any {
		m := e.unpublishEntry(repoNPMLocal, name, "1.1.0", integrity)
		mut(m)
		return m
	}
	// 1.1.0 was published with other bytes than the entry's integrity, so every case below that names `integrity` for 1.1.0
	// is an entry about other bytes.
	real110 := e.st.Text(`SELECT nv.integrity FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id WHERE pv.version = '1.1.0'`)

	untouched := func(t *testing.T, what string) {
		t.Helper()
		if src, _ := e.tombstone(repoNPMLocal, name, "1.1.0"); src != "" {
			t.Fatalf("%s wrote a tombstone (%s)", what, src)
		}
		if vs, _ := e.npmDoc(r, repoNPMLocal, name); len(vs) != 2 {
			t.Fatalf("%s changed the document: %v", what, vs)
		}
	}
	for _, c := range []struct {
		name string
		e    map[string]any
		want journal.Outcome
	}{
		{"a version the repository holds with other bytes is subject unknown", entry(func(m map[string]any) { m["integrity"] = integrity }), journal.SubjectUnknown},
		{"a number the repository does not hold is taken", entry(func(m map[string]any) { m["version"] = "9.9.9" }), journal.Applied},
		{"a number of a package the repository does not hold is taken", entry(func(m map[string]any) { m["package"] = "@acme/none" }), journal.Applied},
		{"a repository that does not exist is subject unknown", entry(func(m map[string]any) { m["repositoryId"] = 987654; m["integrity"] = real110 }), journal.SubjectUnknown},
		{"a NuGet repository is subject unknown", entry(func(m map[string]any) { m["repositoryId"] = e.repoID(repoNuGet); m["integrity"] = real110 }), journal.SubjectUnknown},
		{"a remote npm repository is subject unknown", entry(func(m map[string]any) { m["repositoryId"] = e.repoID(repoNPMRemote); m["integrity"] = real110 }), journal.SubjectUnknown},
		{"a virtual npm repository is subject unknown", entry(func(m map[string]any) { m["repositoryId"] = e.repoID(repoNPMAll); m["integrity"] = real110 }), journal.SubjectUnknown},
		{"an entry without a version is skipped", entry(func(m map[string]any) { delete(m, "version") }), journal.Skipped},
		{"an entry with a weak integrity is skipped", entry(func(m map[string]any) { m["integrity"] = "sha1-AAAA" }), journal.Skipped},
	} {
		t.Run("R-NPM-047 "+c.name, func(t *testing.T) {
			e := e.at(t)
			rev := e.revSeq(repoNPMLocal, name)
			res := e.replay(audit.EventNPMUnpublish, c.e, at)
			if res.Outcome != c.want {
				t.Fatalf("outcome %q, want %q: %+v", res.Outcome, c.want, res)
			}
			untouched(t, c.name)
			if got := e.revSeq(repoNPMLocal, name); got != rev {
				t.Errorf("rev_seq %d -> %d", rev, got)
			}
		})
	}

	t.Run("R-NPM-047 a hand-written entry for a live version with its correct integrity takes it, and the actor is not trusted", func(t *testing.T) {
		e := e.at(t)
		res := e.replay(audit.EventNPMUnpublish, entry(func(m map[string]any) { m["integrity"] = real110; m["actorId"] = "not a uuid" }), at)
		if res.Outcome != journal.Applied {
			t.Fatalf("outcome %q", res.Outcome)
		}
		if got := e.st.Text(`SELECT unpublished_by::text FROM npm_tombstones WHERE name = $1 AND version = '1.1.0'`, name); got != "00000000-0000-0000-0000-000000000000" {
			t.Errorf("unpublished_by = %s, want the nil UUID for an actor that is no UUID", got)
		}
		if n := e.storedVersions(repoNPMLocal, name); n != 2 {
			t.Errorf("%d stored versions: the replay deleted a row", n)
		}
	})
	t.Run("R-NPM-047 a version tombstoned by a client's unpublish is already in effect, whatever the entry's integrity", func(t *testing.T) {
		e := e.at(t)
		res := e.replay(audit.EventNPMUnpublish, entry(func(m map[string]any) { m["integrity"] = integrity }), at)
		if res.Outcome != journal.AlreadyInEffect {
			t.Errorf("outcome %q", res.Outcome)
		}
	})
}
