//go:build integration

package oci

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestR_OCI_018_TheRemovalOfATagVersionWithoutARequestLeavesItsManifest: a pushed tag is a version that links its tag item only; the
// manifests and the blobs of the name are shared by digest and link no version. Removing the tag version's files in one item-store
// removal as the system actor "cleanup", with no request (the way a cleanup rule removes a version), takes the tag and its version row and
// nothing else: the manifest stays servable by digest with its blobs, the tag list names the other tag only.
//
// Mechanism of R-STOR-018 (the hook keeps the format's rows consistent for a removal of the item store), not a proof of R-OCI-018's
// criteria. Integration, area oci, one replica, two pushes of a manifest, a config and a layer of under 100 bytes each; about three seconds with the replica's start.
func TestR_OCI_018_TheRemovalOfATagVersionWithoutARequestLeavesItsManifest(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	one, two := newImage("tidy-1"), newImage("tidy-2")
	want(t, p.pushImage(p.as("pusher"), repoLocal, "tidy/app", "1.0", one), 201, "")
	want(t, p.pushImage(p.as("pusher"), repoLocal, "tidy/app", "2.0", two), 201, "")

	linked := p.st.LinkedVersions(repoLocal, "tidy/app/")
	if len(linked) != 8 {
		t.Fatalf("the files of the name: %v, want two tags, two manifests and four blobs", linked)
	}
	for path, v := range linked {
		tag, isTag := strings.CutPrefix(path, "tidy/app/_tags/")
		if isTag && v != tag || !isTag && v != "" {
			t.Errorf("%s links the version %q", path, v)
		}
	}

	files := p.st.VersionFiles(repoLocal, "tidy/app", "1.0")
	if !slices.Equal(files, []string{"tidy/app/_tags/1.0"}) {
		t.Fatalf("the files of the version 1.0: %v", files)
	}
	if err := p.st.RemoveAsCleanup(p.reps[0], repoLocal, files); err != nil {
		t.Fatalf("the removal of 1.0: %v", err)
	}

	if n := p.count(`SELECT count(*) FROM package_versions pv JOIN packages k ON k.id = pv.package_id JOIN repositories r ON r.id = k.repo_id
		WHERE r.key = $1 AND k.name = 'tidy/app'`, repoLocal); n != 1 {
		t.Errorf("%d version rows, want 1", n)
	}
	if n := p.count(`SELECT count(*) FROM oci_manifests m JOIN repositories r ON r.id = m.repo_id WHERE r.key = $1 AND m.name = 'tidy/app'`, repoLocal); n != 2 {
		t.Errorf("%d manifest rows, want both", n)
	}
	if left := p.st.LinkedVersions(repoLocal, "tidy/app/"); len(left) != 7 || left["tidy/app/_tags/2.0"] != "2.0" {
		t.Errorf("the files of the name after the removal: %v, want all but the tag 1.0", left)
	}
	base := repo(repoLocal, "tidy/app")
	want(t, p.as1("reader", "GET", base+"/manifests/1.0", nil), 404, "MANIFEST_UNKNOWN")
	if got := p.as1("reader", "GET", base+"/manifests/"+one.digest(), nil); got.Status != 200 || string(got.Body) != string(one.manifest) {
		t.Errorf("the untagged manifest by digest: %d", got.Status)
	}
	want(t, p.as1("reader", "GET", base+"/blobs/"+digestOf(one.layers[0]), nil), 200, "")
	var list struct{ Tags []string }
	if a := p.as1("reader", "GET", base+"/tags/list", nil); a.Status != 200 || json.Unmarshal(a.Body, &list) != nil || !slices.Equal(list.Tags, []string{"2.0"}) {
		t.Errorf("the tag list: %d %s", a.Status, a.Body)
	}
}
