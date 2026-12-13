//go:build integration

package nuget

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_NUGET_007_TheRemovalOfAVersionsFilesWithoutARequestDeletesIt: every file a push stores for a version (the .nupkg, its lead
// item, the generated .nuspec and the symbol package) is linked to the version through items.version_id, and removing those files in one
// item-store removal as the system actor "cleanup", with no request (the way a cleanup rule removes a version), deletes the version as
// R-NUGET-007's delete does: the .nuspec that goes with its .nupkg is no refused generated file, the flat container and the registration
// list the other version only, the version row and the symbol package's row are gone and a tombstone holds the number.
//
// Mechanism of R-STOR-018 (the hook keeps the format's documents consistent for a removal of the item store), not a proof of
// R-NUGET-007's criteria. Integration, area nuget, two packages and a symbol package of a few hundred bytes each; about three seconds with the replica's start.
func TestR_NUGET_007_TheRemovalOfAVersionsFilesWithoutARequestDeletesIt(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Tidy", version: "1.0.0"}))
	if ans := e.pushSymbols(a, "nuget-local", e.tokDev, snupkg(t, "Acme.Tidy", "1.0.0", "", nil)); ans.Status != 201 {
		t.Fatalf("symbols: %d %s", ans.Status, ans.Body)
	}
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Tidy", version: "2.0.0"}))

	linked := e.st.LinkedVersions("nuget-local", "acme.tidy/")
	want := map[string]string{
		"acme.tidy/1.0.0/acme.tidy.1.0.0.nupkg": "1.0.0", "acme.tidy/1.0.0/acme.tidy.nuspec": "1.0.0", "acme.tidy/1.0.0/acme.tidy.1.0.0.snupkg": "1.0.0",
		"acme.tidy/2.0.0/acme.tidy.2.0.0.nupkg": "2.0.0", "acme.tidy/2.0.0/acme.tidy.nuspec": "2.0.0",
	}
	if !maps.Equal(linked, want) {
		t.Fatalf("the files and the versions they link: %v, want %v", linked, want)
	}

	files := e.st.VersionFiles("nuget-local", "acme.tidy", "1.0.0")
	if len(files) != 3 {
		t.Fatalf("the files of 1.0.0: %v", files)
	}
	if err := e.st.RemoveAsCleanup(a, "nuget-local", files); err != nil {
		t.Fatalf("the removal of 1.0.0: %v", err)
	}

	if n := e.versions("nuget-local", "acme.tidy"); n != 1 {
		t.Errorf("%d live versions, want 1", n)
	}
	if e.listed("nuget-local", "acme.tidy", "1.0.0") != "none" {
		t.Error("the NuGet row of 1.0.0 stayed")
	}
	if e.symbolPackages("nuget-local") != 0 {
		t.Error("the symbol package's row stayed")
	}
	if kind, _ := e.tombstone("nuget-local", "acme.tidy", "1.0.0"); kind == "" {
		t.Error("no tombstone holds the removed number")
	}
	get := func(path string) []byte {
		t.Helper()
		ans := e.st.Do(a, "GET", "/api/nuget/it/nuget-local/"+path, e.tokReader, nil)
		if ans.Status != 200 {
			t.Fatalf("%s: %d %s", path, ans.Status, ans.Body)
		}
		return ans.Body
	}
	var flat struct{ Versions []string }
	if err := json.Unmarshal(get("v3/flatcontainer/acme.tidy/index.json"), &flat); err != nil || !slices.Equal(flat.Versions, []string{"2.0.0"}) {
		t.Errorf("the flat container lists %v (%v)", flat.Versions, err)
	}
	var reg struct {
		Items []struct {
			Items []struct {
				CatalogEntry struct{ Version string } `json:"catalogEntry"`
			}
		}
	}
	if err := json.Unmarshal(get("v3/registration/acme.tidy/index.json"), &reg); err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, page := range reg.Items {
		for _, leaf := range page.Items {
			listed = append(listed, leaf.CatalogEntry.Version)
		}
	}
	if !slices.Equal(listed, []string{"2.0.0"}) {
		t.Errorf("the registration lists %v", listed)
	}
}

// TestR_NUGET_007_AFolderDeleteTakesTheVersionWithItsNuspec: a delete of a version's folder through /files/ removes the version with
// its .nuspec and leaves a tombstone, a delete of the .nuspec alone is refused while its package stays, and a delete of the package's
// folder removes the rest: the .nuspec is an ordinary item the removal hook guards, no generated one that refuses the subtree (R-STOR-018,
// Q-NUGET-185).
//
// Integration, area nuget, two packages of a few hundred bytes; about three seconds with the replica's start.
func TestR_NUGET_007_AFolderDeleteTakesTheVersionWithItsNuspec(t *testing.T) {
	e := newWriteEnv(t)
	a := e.replica("web-a")
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Tidy", version: "1.0.0"}))
	e.mustPush(a, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Tidy", version: "2.0.0"}))
	del := func(path string) testenv.Answer {
		return e.st.Do(a, "DELETE", "/files/it/nuget-local/"+path, e.tokDev, nil)
	}
	if ans := del("acme.tidy/1.0.0"); ans.Status != 204 {
		t.Fatalf("the folder of 1.0.0: %d %s", ans.Status, ans.Body)
	}
	if n := e.files("nuget-local", "acme.tidy", "1.0.0"); n != 0 || e.versions("nuget-local", "acme.tidy") != 1 {
		t.Errorf("%d files of 1.0.0 stay, %d live versions", n, e.versions("nuget-local", "acme.tidy"))
	}
	if kind, _ := e.tombstone("nuget-local", "acme.tidy", "1.0.0"); kind == "" {
		t.Error("no tombstone holds the removed number")
	}
	if ans := del("acme.tidy/2.0.0/acme.tidy.nuspec"); ans.Status != 409 {
		t.Errorf("the .nuspec alone: %d %s", ans.Status, ans.Body)
	}
	if ans := del("acme.tidy"); ans.Status != 204 {
		t.Fatalf("the package's folder: %d %s", ans.Status, ans.Body)
	}
	if n := e.versions("nuget-local", "acme.tidy"); n != 0 {
		t.Errorf("%d live versions after the package's folder went", n)
	}
}
