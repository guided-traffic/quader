//go:build integration

package ociremote

import (
	"encoding/json"
	"strings"
	"testing"
)

// R-OCI-023, Q-OCI-280: two image names of one remote that share their layers fetch each blob from the upstream once. The stub's
// corpus holds app:1 and library/app:1, one image under two names; through a remote that is not Docker Hub they are two names. After
// library/app is pulled, the pull of app links every blob it shares and sends no blob request; each answer says it was linked, and each
// blob is an item of app. A digest no manifest of a name names is asked of the upstream under that name: no link by the digest alone.
// In process against the stack, one replica, the stub's image of a few kilobytes.
func TestR_OCI_023_TwoImageNamesSharingALayerFetchItOnce(t *testing.T) {
	e := newEnv(t, options{})
	rep := e.start(1)[0]
	e.pull(rep, rAnon, "library/app", "1")

	// The pull of app, as pull does it, keeping the answer of every blob.
	var blobs []string
	var walk func(ref string)
	walk = func(ref string) {
		a := e.get(rep, rAnon, "app/manifests/"+ref)
		var m struct {
			Config    *struct{ Digest string }
			Layers    []struct{ Digest string }
			Manifests []struct{ Digest string }
		}
		if a.Status != 200 || json.Unmarshal(a.Body, &m) != nil {
			t.Fatalf("app:%s: %d %.200s", ref, a.Status, a.Body)
		}
		for _, c := range m.Manifests {
			walk(c.Digest)
		}
		if m.Config != nil {
			blobs = append(blobs, m.Config.Digest)
		}
		for _, l := range m.Layers {
			blobs = append(blobs, l.Digest)
		}
	}
	walk("1")
	if len(blobs) < 2 {
		t.Fatalf("app:1 names %d blobs", len(blobs))
	}
	for _, d := range blobs {
		b := e.get(rep, rAnon, "app/blobs/"+d)
		if b.Status != 200 || !strings.Contains(b.Header.Get("Cache-Status"), "detail=shared") {
			t.Errorf("blob %s of app answers %d with Cache-Status %q, want a link", d, b.Status, b.Header.Get("Cache-Status"))
		}
	}
	c := e.stub.Counts()
	for _, d := range blobs {
		if got := c.BlobFetches(d); got != 1 {
			t.Errorf("blob %s was fetched %d times for two names that share it, want 1", d, got)
		}
		if got := c.BlobRequests("app", d, ""); got != 0 {
			t.Errorf("blob %s was asked of the upstream under app %d times", d, got)
		}
	}
	if got := e.itemCount(rAnon, "app/_blobs/"); got != int64(len(blobs)) {
		t.Errorf("app holds %d blob items, want %d", got, len(blobs))
	}

	layer := blobs[len(blobs)-1]
	before := c.BlobRequests("acme/tool", layer, "GET")
	e.get(rep, rAnon, "acme/tool/blobs/"+layer)
	if got := e.stub.Counts().BlobRequests("acme/tool", layer, "GET") - before; got != 1 {
		t.Errorf("a digest no manifest of acme/tool names sent %d upstream requests under that name, want 1 (no link by the digest alone)", got)
	}
	if got := e.itemCount(rAnon, "acme/tool/_blobs/"); got != 0 {
		t.Errorf("acme/tool holds %d blob items after asking for another name's digest", got)
	}
}
