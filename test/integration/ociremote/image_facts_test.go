//go:build integration

package ociremote

import (
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_OCI_040_ARemotesConfigurationIsReadOnceItIsStored: a client fetches a manifest before its config, so the version's page says
// the configuration is read once the image is pulled through the repository (not-stored); the commit of the config the client then
// fetches queues the job oci-describe, which reads the stored blob and completes the row (R-OCI-040, Q-OCI-271), and the page then
// shows it. The stub's configuration carries the labels title and revision, which become the image's facts of the labels
// (R-OCI-039). The remote starts no download on a probe: the client's GET of the tag is a probe, whose background download would
// store the configuration at a moment of its own (R-REPO-065) and race the page's first answer. One web replica and one worker, one
// image of the stub (a manifest and three blobs of a few KiB); about 3 s.
func TestR_OCI_040_ARemotesConfigurationIsReadOnceItIsStored(t *testing.T) {
	e := newEnv(t, options{})
	const rFacts = "oci-facts"
	e.probeRepo(rFacts, map[string]any{"downloadOnProbe": false})
	reader := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`), Name: "reader", Kind: "user"}
	e.st.Policy("facts-readers", []string{"read"}, []string{rFacts}, reader)
	rep := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	img, err := e.stub.Image("acme/a", "1.0")
	if err != nil {
		t.Fatal(err)
	}
	a := e.get(rep, rFacts, "acme/a/manifests/1.0")
	if a.Status != 200 {
		t.Fatalf("GET of the tag: %d", a.Status)
	}
	digest := a.Header.Get("Docker-Content-Digest")
	e.fetched(rFacts, digest)
	id := e.listing(rep, e.reader, rFacts)["acme/a"]["id"].(string)
	config := func() map[string]any {
		t.Helper()
		d := e.st.Do(rep, "GET", "/api/v1/packages/"+id+"/versions/1.0?repository="+url.QueryEscape(testenv.DefaultProject+"/"+rFacts), e.reader, nil)
		if d.Status != 200 {
			t.Fatalf("the tag's page: %d %s", d.Status, d.Body)
		}
		md := d.JSON(t)["metadata"].(map[string]any)
		configs, _ := md["configs"].(map[string]any)
		c, _ := configs[digest].(map[string]any)
		if c == nil {
			t.Fatalf("the page names no configuration of %s: %v", digest, md)
		}
		return c
	}
	if c := config(); c["unreadable"] != "not-stored" {
		t.Fatalf("before the config is fetched: %v, want not-stored", c)
	}
	e.blob(rep, rFacts, "acme/a", img.Config.Digest)
	var c map[string]any
	testenv.WaitFor(t, "the read of the stored configuration", 30*time.Second, func() bool {
		c = config()
		return c["unreadable"] != "not-read"
	})
	image, _ := c["image"].(map[string]any)
	labels, _ := image["labels"].([]any)
	if c["unreadable"] != nil || len(labels) != 2 {
		t.Fatalf("after the fetch of the config: %v", c)
	}
	if h, _ := image["history"].([]any); len(h) != 2 {
		t.Errorf("the history has %d lines, want the stub's 2", len(h))
	}

	// R-OCI-041: a layer no client fetched has no list of files here, and nothing is asked of the upstream for it; once fetched, the stub's
	// layer says that it is no tar.
	layerFiles := func() testenv.Answer {
		t.Helper()
		return e.st.Do(rep, "GET", "/api/v1/packages/"+id+"/versions/1.0/layers/"+img.Layers[0].Digest+"/files", e.reader, nil)
	}
	if a := layerFiles(); a.Status != 404 {
		t.Errorf("the files of a layer that is not stored: %d %s", a.Status, a.Body)
	}
	e.blob(rep, rFacts, "acme/a", img.Layers[0].Digest)
	testenv.WaitFor(t, "the files of the stored layer", 30*time.Second, func() bool {
		a := layerFiles()
		return a.Status == 200 && a.JSON(t)["state"] == "not_a_tar"
	})

	// A configuration whose download the serve point would not serve the caller is held, with the code of that refusal (R-OCI-040):
	// the remote's delivery rules block the image, as they block a pull of its config.
	e.st.MustPutDeliveryRule(rep, e.admin, rFacts, testenv.PackageRule("acme/a", "block"))
	e.st.WaitDelivered(t, rep, e.admin, rFacts, "acme/a", "", false)
	d := e.st.Do(rep, "GET", "/api/v1/packages/"+id+"/versions/1.0?repository="+url.QueryEscape(testenv.DefaultProject+"/"+rFacts), e.reader, nil)
	md, _ := d.JSON(t)["metadata"].(map[string]any)
	held, _ := md["contentHeld"].(map[string]any)
	if d.Status != 200 || md["configs"] != nil || md["labeled"] != nil || held["code"] != "not_allowed_in_repository" {
		t.Errorf("a blocked image's page: %d, configs %v, contentHeld %v", d.Status, md["configs"] != nil, md["contentHeld"])
	}
	if a := layerFiles(); a.Status != 200 || a.JSON(t)["state"] != "held" || a.JSON(t)["code"] != "not_allowed_in_repository" {
		t.Errorf("the files of a blocked image's layer: %d %s", a.Status, a.Body)
	}
	if b := e.get(rep, rFacts, "acme/a/blobs/"+img.Config.Digest); b.Status != 403 {
		t.Errorf("the pull of the config the page holds: %d, want the refusal", b.Status)
	}
}
