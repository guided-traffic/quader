//go:build integration

package deblocal

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// TestR_DEB_013_TheRemovalOfAllArchitecturesOfAVersionWithoutARequestDeletesIt: the package file of every architecture of a version is
// linked to the version through items.version_id, and removing the files of both architectures in one item-store removal as the system
// actor "cleanup", with no request (the way a cleanup rule removes a version), deletes the version once: its row goes, both files' rows
// go, and the next generation of the suite lists the other version only, on both architectures. Before the removal, the format protects
// the newest version of each suite, component and architecture from a cleanup rule, and only that one.
//
// Mechanism of R-STOR-018 (the hook keeps the format's indexes consistent for a removal of the item store), not a proof of R-DEB-013's
// criteria. Integration, area deblocal, four generated packages of a few hundred bytes; about seven seconds with the replica's start (two index generations).
func TestR_DEB_013_TheRemovalOfAllArchitecturesOfAVersionWithoutARequestDeletesIt(t *testing.T) {
	e := newEnv(t)
	var last map[string]any
	for _, v := range []string{"2.10-3", "2.11-1"} {
		for _, arch := range []string{"amd64", "arm64"} {
			last = e.mustUpload(e.tokA, "hello_"+v+"_"+arch+".deb", build(t, "hello", v, func(s *debgen.Spec) { s.Architecture = arch }), 201, []string{"stable"})
		}
	}
	e.waitIndex("stable", seqOf(e, last, "stable"))

	linked := e.st.LinkedVersions(repo, "pool/h/hello/")
	want := map[string]string{
		"pool/h/hello/hello_2.10-3_amd64.deb": "2.10-3", "pool/h/hello/hello_2.10-3_arm64.deb": "2.10-3",
		"pool/h/hello/hello_2.11-1_amd64.deb": "2.11-1", "pool/h/hello/hello_2.11-1_arm64.deb": "2.11-1",
	}
	if !maps.Equal(linked, want) {
		t.Fatalf("the files and the versions they link: %v, want %v", linked, want)
	}

	// A cleanup rule keeps the newest version each suite lists per component and architecture: the statement of the data port
	// (DebListedVersions) and the format's order give 2.11-1 on both architectures and nothing for 2.10-3 (storage.md R-STOR-038).
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
	protected, err := deb.New().CleanupProtected(context.Background(), e.r.App.FormatHost(), formats.RepoRef{ID: repoID, Class: formats.Local}, []string{"hello", "absent"})
	if err != nil {
		t.Fatal(err)
	}
	wantProtected := map[string]map[string][]formats.Protection{"hello": {"2.11-1": {
		{Kind: formats.ProtectedSuiteNewest, Detail: "stable/main/amd64"}, {Kind: formats.ProtectedSuiteNewest, Detail: "stable/main/arm64"},
	}}}
	if !reflect.DeepEqual(protected, wantProtected) {
		t.Fatalf("protected %v, want %v", protected, wantProtected)
	}

	files := e.st.VersionFiles(repo, "hello", "2.10-3")
	if !slices.Equal(files, []string{"pool/h/hello/hello_2.10-3_amd64.deb", "pool/h/hello/hello_2.10-3_arm64.deb"}) {
		t.Fatalf("the files of 2.10-3: %v", files)
	}
	if err := e.st.RemoveAsCleanup(e.r, repo, files); err != nil {
		t.Fatalf("the removal of 2.10-3: %v", err)
	}

	if n := e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = 'hello'`, repo); n != 1 {
		t.Errorf("%d version rows, want 1", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_binaries b JOIN repositories r ON r.id = b.repo_id WHERE r.key = $1 AND b.version = '2.10-3'`, repo); n != 0 {
		t.Errorf("%d package rows of 2.10-3 stayed", n)
	}
	if n := e.events("deb.package.deleted"); n != 2 {
		t.Errorf("deb.package.deleted events = %d, want one per file", n)
	}
	e.waitIndex("stable", e.changeSeq("stable"))
	rel, _ := e.release("stable")
	for _, arch := range []string{"amd64", "arm64"} {
		if ps := e.packagesOf("stable", rel, "main/binary-"+arch+"/Packages.gz"); len(ps) != 1 || ps[0].Value("Version") != "2.11-1" {
			t.Errorf("%s after the removal: %v", arch, ps)
		}
	}
}
