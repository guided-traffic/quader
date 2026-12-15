package oci

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// An image stored before the parser refused foreign layers (R-OCI-056, Q-OCI-346): unit tier over the kit's host and the format's twin,
// no database, manifests of a few hundred bytes, blobs of a few bytes. The row of a pushed image is given a layer of the Docker foreign
// type, as a push before the refusal recorded it.

// storedForeign makes the first layer the row of a stored manifest records one of the Docker foreign type, and returns the layer's digest.
func storedForeign(t *testing.T, tw *twin, repo int64, name, digest string) string {
	t.Helper()
	sum, _ := manifest.ParseDigest(digest)
	tw.mu.Lock()
	defer tw.mu.Unlock()
	k := mkey{repo, name, sum}
	m, ok := tw.manifests[k]
	var ib rows.ImageBlobs
	if !ok || json.Unmarshal(m.Blobs, &ib) != nil || len(ib.Layers) == 0 {
		t.Fatalf("no row with layers for %s", digest)
	}
	ib.Layers[0].MediaType = manifest.MediaTypeDockerForeignLayer
	raw, err := json.Marshal(ib)
	if err != nil {
		t.Fatal(err)
	}
	m.Blobs = raw
	tw.manifests[k] = m
	return ib.Layers[0].Digest
}

// TestR_OCI_056_AnImageStoredWithAForeignLayerIsNotServedCopiedOrRestored: a local repository answers a pull of the tag and of the digest,
// GET and HEAD, as the push would (400 MANIFEST_INVALID naming the layer, the HEAD without a body); a copy of the tag is refused on the manifest with the same code;
// a restore of the manifest from the trash can is refused with it and leaves the image in the trash.
func TestR_OCI_056_AnImageStoredWithAForeignLayerIsNotServedCopiedOrRestored(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, d := fx.image("app", "1", "layer")
	layer := storedForeign(t, fx.twin, fx.h.Ref().ID, "app", d)
	for _, path := range []string{"app/manifests/1", "app/manifests/" + d} {
		resp := fx.get(path)
		fx.wantStatus(resp, http.StatusBadRequest, "MANIFEST_INVALID")
		if !strings.Contains(resp.Body.String(), layer) {
			t.Errorf("GET %s: %s does not name the layer %s", path, resp.Body, layer)
		}
		if head := fx.request(http.MethodHead, path, nil, ""); head.Code != http.StatusBadRequest {
			t.Errorf("HEAD %s: %d, want 400", path, head.Code)
		}
	}

	items, err := fx.f.VersionClosure(t.Context(), fx.h, fx.h.Ref(), formats.CopyVersion{Package: "app", Version: "1", TargetPackage: "app", TargetVersion: "2"})
	if err != nil {
		t.Fatal(err)
	}
	refused := ""
	for _, it := range items {
		if e, ok := errs.As(it.Refusal); ok {
			refused += it.Source + " !" + e.Code + "\n"
		}
	}
	if refused != ManifestPath("app", d)+" !"+errs.CodeOCIManifestInvalid+"\n" {
		t.Errorf("refusals of the copy:\n%swant the manifest's %s alone", refused, errs.CodeOCIManifestInvalid)
	}

	ctx := context.Background()
	if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	err = fx.h.Restore(ctx, nil, ManifestPath("app", d))
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != errs.CodeOCIManifestInvalid || !strings.Contains(e.Detail, layer) {
		t.Fatalf("restore: %v, want %s naming the layer", err, errs.CodeOCIManifestInvalid)
	}
	if fx.live(ManifestPath("app", d)) {
		t.Error("the refused restore brought the manifest back")
	}
}

// TestR_OCI_056_ARemoteServesNoStoredImageWithAForeignLayer: a remote repository answers a stored tag and a stored manifest by digest whose
// row records a foreign layer as its fill would: 502, the upstream's manifest refused.
func TestR_OCI_056_ARemoteServesNoStoredImageWithAForeignLayer(t *testing.T) {
	cfg, l := []byte("cfg"), []byte("layer")
	body := imageManifestBytes(sha(cfg), sha(l))
	fx, _ := remoteFixture(t, map[string][]byte{TagPath("app", "1"): body}, map[string][]byte{ManifestPath("app", sha(body)): body}, nil)
	sum, _ := manifest.ParseDigest(sha(body))
	blobs, err := json.Marshal(rows.ImageBlobs{Layers: []rows.BlobDescriptor{{Digest: sha(l), MediaType: manifest.MediaTypeDockerForeignLayer, Size: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	seedRow(fx.twin, fx.h.Ref().ID, rows.Manifest{Name: "app", Digest: sum, MediaType: ctImage, Blobs: blobs})
	for _, path := range []string{"app/manifests/1", "app/manifests/" + sha(body)} {
		resp := fx.get(path)
		if resp.Code != http.StatusBadGateway || !strings.Contains(resp.Body.String(), sha(l)) {
			t.Errorf("%s: %d %s, want 502 naming the layer", path, resp.Code, resp.Body)
		}
	}
}
