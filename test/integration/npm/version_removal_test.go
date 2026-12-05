//go:build integration

package npm

import (
	"maps"
	"slices"
	"testing"
)

// TestR_NPM_017_TheRemovalOfAVersionsFilesWithoutARequestUnpublishesIt: every file a publish stores for a version (the tarball, its
// lead item, and the provenance bundle) is linked to the version through items.version_id, and removing those files in one item-store
// removal as the system actor "cleanup", with no request (the way a cleanup rule removes a version), unpublishes the version as
// R-NPM-017 does: the package document no longer lists it, no dist-tag names it, its version row is gone and a tombstone holds its number.
//
// Mechanism of R-STOR-018 (the hook keeps the format's documents consistent for a removal of the item store), not a proof of R-NPM-017's
// criteria. Integration, area npm, two publishes of a few hundred bytes and a bundle of 60; about three seconds with the replica's start.
func TestR_NPM_017_TheRemovalOfAVersionsFilesWithoutARequestUnpublishesIt(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "tidy", Version: "1.0.0", Sigstore: []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle+json;version=0.3"}`)})
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "tidy", Version: "2.0.0", Tag: "next"})

	linked := e.st.LinkedVersions("npm-local", "tidy/")
	want := map[string]string{"tidy/-/tidy-1.0.0.tgz": "1.0.0", "tidy/-/tidy-1.0.0.sigstore": "1.0.0", "tidy/-/tidy-2.0.0.tgz": "2.0.0"}
	if !maps.Equal(linked, want) {
		t.Fatalf("the files and the versions they link: %v, want %v", linked, want)
	}
	if tags := e.tags("npm-local", "tidy"); tags["latest"] != "1.0.0" || tags["next"] != "2.0.0" {
		t.Fatalf("dist-tags before the removal: %v", tags)
	}

	files := e.st.VersionFiles("npm-local", "tidy", "1.0.0")
	if !slices.Equal(files, []string{"tidy/-/tidy-1.0.0.sigstore", "tidy/-/tidy-1.0.0.tgz"}) {
		t.Fatalf("the files of 1.0.0: %v", files)
	}
	if err := e.st.RemoveAsCleanup(a, "npm-local", files); err != nil {
		t.Fatalf("the removal of 1.0.0: %v", err)
	}

	if n := e.versions("npm-local", "tidy"); n != 1 {
		t.Errorf("%d live versions, want 1", n)
	}
	if e.tombstones("npm-local", "tidy") != 1 {
		t.Error("no tombstone holds the removed number")
	}
	tags := e.tags("npm-local", "tidy")
	for tag, v := range tags {
		if v != "2.0.0" {
			t.Errorf("dist-tag %s names %s, which is not stored", tag, v)
		}
	}
	doc := e.get(a, "npm-local", "tidy", e.tokA)
	if doc.Status != 200 {
		t.Fatalf("the package document: %d %s", doc.Status, doc.Body)
	}
	var body struct {
		Versions map[string]any    `json:"versions"`
		DistTags map[string]string `json:"dist-tags"`
	}
	if err := jsonUnmarshal(doc.Body, &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body.Versions["1.0.0"]; ok || len(body.Versions) != 1 {
		t.Errorf("the package document lists %v", slices.Collect(maps.Keys(body.Versions)))
	}
	if !maps.Equal(body.DistTags, tags) || body.DistTags["latest"] != "2.0.0" {
		t.Errorf("the document's dist-tags %v, the rows' %v, want latest on 2.0.0", body.DistTags, tags)
	}
	if got := e.get(a, "npm-local", "tidy/-/tidy-1.0.0.tgz", e.tokA); got.Status != 404 {
		t.Errorf("the removed tarball answers %d", got.Status)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.deleted' AND actor_type = 'system' AND actor_name = 'cleanup'`); n != 2 {
		t.Errorf("%d artifact.deleted events of the system actor cleanup, want 2", n)
	}
}
