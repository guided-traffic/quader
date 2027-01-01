//go:build integration

package vulnimage

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// R-REPO-065, R-VULN-015: a read of a manifest that a remote refuses because the image is not scanned yet starts the download of the image,
// by tag and by digest, whatever remote.downloadOnProbe says, so a later try passes: a single image by its tag, a platform oci.platforms
// leaves out by its digest, and a single image through a virtual repository, whose member downloads it; with the switch off a single image
// still, while the tag of an index starts nothing ahead. An index by its digest is no image: its first read is served and starts nothing
// (Q-OCI-70660). Integration, about 5 s, the stub's images of kilobytes.
func TestR_VULN_015_ARefusedReadOfARemotesImageBringsTheImageAndALaterTryPasses(t *testing.T) {
	const virtual = "all"
	hub := newHub(t, map[string]any{"platforms": []string{"linux/amd64"}})
	f := newFlowWith(t, hub.options(options{seed: func(st *testenv.Stack) {
		st.Repository(virtual, "virtual", "oci", "{}")
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, virtual, hubKey)
	}}))
	patch := func(body string) {
		t.Helper()
		path := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + hubKey
		if a := f.do("PATCH", path, []byte(body), "If-Match", f.do("GET", path, nil).Header.Get("ETag"),
			"Content-Type", "application/merge-patch+json"); a.Status != http.StatusOK {
			t.Fatalf("change the repository: %d %s", a.Status, a.Body)
		}
	}
	image := func(name, ref string) ocistub.ImageInfo {
		t.Helper()
		img, err := hub.stub.Image(name, ref)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	type read struct{ what, repo, name, ref string }
	get := func(r read) testenv.Answer {
		return f.do("GET", "/v2/"+testenv.DefaultProject+"/"+r.repo+"/"+r.name+"/manifests/"+r.ref, nil,
			"Accept", "application/vnd.oci.image.index.v1+json, "+manifestType)
	}
	downloads := func(r read) int64 {
		return f.st.Number(`SELECT count(*) FROM remote_download WHERE name = $1 AND version = $2`, r.name, r.ref)
	}
	passLater := func(reads ...read) {
		t.Helper()
		for _, r := range reads {
			if a := get(r); a.Status != http.StatusForbidden {
				t.Fatalf("the first read of %s: %d %s", r.what, a.Status, a.Body)
			}
		}
		for _, r := range reads {
			var last testenv.Answer
			testenv.WaitFor(t, r.what+" served", 45*time.Second, func() bool {
				last = get(r)
				return last.Status == http.StatusOK
			})
			if n := downloads(r); n != 1 {
				t.Errorf("%s: %d downloads for its refused reads, want 1", r.what, n)
			}
		}
	}

	patch(`{"vulnerabilities":{"onMissingData":"block"}}`)
	arm, _ := childrenOf(t, image("acme/b", "1.0"), "linux/arm64/v8")
	passLater(
		read{"a single image by its tag", hubKey, "other/c", "1.0"},
		read{"a platform outside oci.platforms by its digest", hubKey, "acme/b", arm.Digest},
		read{"a single image by its tag through a virtual repository", virtual, "library/busybox", "1.35"},
	)

	byDigest := read{"an index by its digest", hubKey, "library/alpine", image("library/alpine", "3.20").Digest}
	if a := get(byDigest); a.Status != http.StatusOK {
		t.Errorf("the first read of %s: %d %s", byDigest.what, a.Status, a.Body)
	}

	patch(`{"remote":{"downloadOnProbe":false}}`)
	passLater(read{"a single image by its tag, the switch off", hubKey, "library/alpine", "3.19"})
	index := read{"an index by its tag, the switch off", hubKey, "acme/b", "latest"}
	if a := get(index); a.Status != http.StatusOK {
		t.Fatalf("%s: %d %s", index.what, a.Status, a.Body)
	}
	testenv.WaitFor(t, "the decision on the index's tag", 30*time.Second, func() bool {
		return testenv.MetricValue(f.api.Metrics(t), `quader_remote_downloads_total{origin="probe",outcome="off",repo="`+testenv.DefaultProject+"/"+hubKey+`"}`) >= 1
	})
	if n := downloads(index); n != 0 {
		t.Errorf("%s started %d downloads", index.what, n)
	}
	if n := downloads(byDigest); n != 0 {
		t.Errorf("%s started %d downloads", byDigest.what, n)
	}
}

// R-VULN-034, R-VULN-042: a scan that ended layer_missing and spent its attempts is due again, with its attempts back, once every blob of
// the manifest is stored and one came after the failure; it waits on while a blob is missing, and so does a row whose blobs were all stored
// before it failed. Integration, a fifth of a second, rows of bytes.
func TestR_VULN_034_AnImageWhoseLayersCameAfterItsLastAttemptIsDueAgain(t *testing.T) {
	w := newWake(t)
	w.st.Repository("docker", "remote", "oci", "")
	for _, name := range []string{"late", "whole"} {
		w.row("docker", name, 0)
		w.st.Exec(`INSERT INTO oci_references (repo_id, name, manifest, target, kind)
			SELECT s.repo_id, s.name, s.digest, sha256(convert_to(s.name || b, 'UTF8')), 'blob' FROM vuln_image_scan s, unnest(ARRAY['config', 'layer']) b WHERE s.name = $1`, name)
	}
	blob := func(name, what string) {
		t.Helper()
		w.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES (sha256(convert_to($1::text, 'UTF8')), decode(repeat('00', 20), 'hex'),
			decode(repeat('00', 16), 'hex'), decode(repeat('00', 64), 'hex'), 1)`, name+what)
		w.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
			SELECT id, $2::text || '/_blobs/sha256:' || encode(sha256(convert_to($3::text, 'UTF8')), 'hex'), $2::text || '/_blobs', 'file', sha256(convert_to($3::text, 'UTF8')), 1
			  FROM repositories WHERE key = $1`, "docker", name, name+what)
	}
	next := func() []store.ImageDue {
		t.Helper()
		if _, err := w.images.LayersCame(t.Context()); err != nil {
			t.Fatal(err)
		}
		return w.due()
	}
	blob("late", "config")
	blob("whole", "config")
	blob("whole", "layer")
	w.st.Exec(`UPDATE vuln_image_scan SET state = 'failed', error_code = 'layer_missing', attempts = 5, failed_at = now(), not_before = now() + interval '1 day'`)
	if due := next(); len(due) != 0 {
		t.Fatalf("%+v due while a layer is missing or the layers were there before the failure", due)
	}
	blob("late", "layer")
	due := next()
	if len(due) != 1 || due[0].Name != "late" || due[0].Attempts != 0 {
		t.Fatalf("%+v due once the last layer is stored, want late with no attempt spent", due)
	}
}
