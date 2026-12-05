//go:build integration

package ansiblelocal

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
)

// TestR_ANS_012_TheRemovalOfAVersionsFilesWithoutARequestDeletesIt: the one file a publish stores for a version (the collection archive,
// its lead item) is linked to the version through items.version_id, and removing it in an item-store removal as the system actor
// "cleanup", with no request (the way a cleanup rule removes a version), deletes the version as R-ANS-012 does: the version list and the
// collection's highest version name the other version only, the version's own document answers 404, its rows are gone and a tombstone
// holds the number.
//
// Mechanism of R-STOR-018 (the hook keeps the format's documents consistent for a removal of the item store), not a proof of R-ANS-012's
// criteria. Integration, area ansiblelocal, two archives of about a kilobyte; about three seconds with the replica's start.
func TestR_ANS_012_TheRemovalOfAVersionsFilesWithoutARequestDeletesIt(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0")
	e.mustPublish("1.1.0")

	linked := e.st.LinkedVersions(repo, "collections/acme/tools/")
	want := map[string]string{archivePath("1.0.0"): "1.0.0", archivePath("1.1.0"): "1.1.0"}
	if !maps.Equal(linked, want) {
		t.Fatalf("the files and the versions they link: %v, want %v", linked, want)
	}

	files := e.st.VersionFiles(repo, "acme.tools", "1.0.0")
	if !slices.Equal(files, []string{archivePath("1.0.0")}) {
		t.Fatalf("the files of 1.0.0: %v", files)
	}
	if err := e.st.RemoveAsCleanup(e.r, repo, files); err != nil {
		t.Fatalf("the removal of 1.0.0: %v", err)
	}

	if n := e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id WHERE p.repo_id = $1 AND p.name = 'acme.tools'`, e.repoID()); n != 1 {
		t.Errorf("%d version rows, want 1", n)
	}
	if n := e.versionRows(); n != 1 {
		t.Errorf("%d collection version rows, want 1", n)
	}
	var list struct{ Data []struct{ Version string } }
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/"); a.Status != 200 || json.Unmarshal(a.Body, &list) != nil || len(list.Data) != 1 || list.Data[0].Version != "1.1.0" {
		t.Errorf("the version list: %d %s", a.Status, a.Body)
	}
	var col struct {
		HighestVersion struct{ Version string } `json:"highest_version"`
	}
	if a := e.get(e.tokC, "v3/collections/acme/tools/"); a.Status != 200 || json.Unmarshal(a.Body, &col) != nil || col.HighestVersion.Version != "1.1.0" {
		t.Errorf("the collection: %d %s", a.Status, a.Body)
	}
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != 404 {
		t.Errorf("the removed version's document: %d", a.Status)
	}
	if got := e.eventCount("ansible.version.deleted"); got != 1 {
		t.Errorf("ansible.version.deleted events = %d", got)
	}
	if a := e.publish(e.tokA, specBytes(spec("1.0.0")), true); a.Status != 409 || code(t, a) != "version_tombstoned" {
		t.Errorf("a publish of the removed number: %d %s", a.Status, a.Body)
	}
}
