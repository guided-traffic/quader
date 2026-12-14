package oci

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// A manifest in the trash can holds nothing against a deletion, and its restore comes back only with everything it names (Q-OCI-340).
// Unit tier over the kit's host and the format's twin: no database, manifests of a few hundred bytes, blobs of a few bytes.

func (fx *fixture) wantRestoreRefused(path string) {
	fx.t.Helper()
	err := fx.h.Restore(context.Background(), nil, path)
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != errs.CodeOCIManifestBlobUnknown {
		fx.t.Fatalf("restore of %s: %v, want %s", path, err, errs.CodeOCIManifestBlobUnknown)
	}
}

// TestR_OCI_018_ABlobOnlyATrashedManifestNamesIsDeleted: the distribution specification's sequence of a manifest's DELETE and then its
// blobs' DELETE answers 202 for the blobs when the manifest went to the trash can, and the deleted blob answers 404.
func TestR_OCI_018_ABlobOnlyATrashedManifestNamesIsDeleted(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, d := fx.image("app", "1", "layer")
	if err := fx.h.Remove(context.Background(), nil, "trash", ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	layer := sha([]byte("layer"))
	fx.wantStatus(fx.request(http.MethodDelete, "app/blobs/"+layer, nil, ""), http.StatusAccepted, "")
	fx.wantStatus(fx.get("app/blobs/"+layer), http.StatusNotFound, "BLOB_UNKNOWN")
}

// TestR_OCI_018_ABlobALiveManifestNamesStaysRefused: a second manifest that names the same layer and is live still refuses its
// deletion, although the first one is in the trash can.
func TestR_OCI_018_ABlobALiveManifestNamesStaysRefused(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, d := fx.image("app", "1", "layer")
	cfg := fx.blob("app", []byte(`{"os":"linux"}`))
	fx.wantStatus(fx.put("app/manifests/2", imageManifestBytes(cfg, sha([]byte("layer"))), ctImage), http.StatusCreated, "")
	if err := fx.h.Remove(context.Background(), nil, "trash", ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	fx.wantStatus(fx.request(http.MethodDelete, "app/blobs/"+sha([]byte("layer")), nil, ""), http.StatusConflict, "DENIED")
}

// TestR_OCI_007_ARestoreWaitsForTheBlobsItsManifestNames: the restore of a manifest whose layer went to the trash after it is refused
// with oci_manifest_blob_unknown and leaves the image in the trash; once the layer is restored, the manifest comes back with its tag.
func TestR_OCI_007_ARestoreWaitsForTheBlobsItsManifestNames(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, d := fx.image("app", "1", "layer")
	ctx := context.Background()
	if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	layer := BlobPath("app", sha([]byte("layer")))
	if err := fx.h.Remove(ctx, nil, "trash", layer); err != nil {
		t.Fatal(err)
	}
	fx.wantRestoreRefused(ManifestPath("app", d))
	if fx.live(ManifestPath("app", d)) || fx.live(TagPath("app", "1")) {
		t.Fatal("a refused restore brought the manifest or its tag back")
	}
	if err := fx.h.Restore(ctx, nil, layer); err != nil {
		t.Fatal(err)
	}
	if err := fx.h.Restore(ctx, nil, ManifestPath("app", d)); err != nil {
		t.Fatal(err)
	}
	fx.wantStatus(fx.get("app/manifests/1"), http.StatusOK, "")
}

// TestR_OCI_007_AChildOnlyATrashedIndexListsIsDeletedAndTheIndexWaitsForIt: a tagged child that a trashed index lists may be deleted,
// and the index's restore is refused while the child is not live; a tag deleted alone is refused while its manifest is in the trash.
func TestR_OCI_007_AChildOnlyATrashedIndexListsIsDeletedAndTheIndexWaitsForIt(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, child := fx.image("app", "child", "layer")
	idx := indexOf(child + " linux/amd64")
	fx.wantStatus(fx.put("app/manifests/1", idx, ctIndex), http.StatusCreated, "")
	ctx := context.Background()
	if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", sha(idx))); err != nil {
		t.Fatal(err)
	}
	if !fx.live(ManifestPath("app", child)) {
		t.Fatal("the trash of the index took the child its own tag holds")
	}
	if err := fx.h.Remove(ctx, nil, "trash", TagPath("app", "child")); err != nil {
		t.Fatal(err)
	}
	if err := fx.h.Remove(ctx, nil, "trash", ManifestPath("app", child)); err != nil {
		t.Fatalf("the trashed index refused the deletion of its child: %v", err)
	}
	fx.wantRestoreRefused(ManifestPath("app", sha(idx)))
	fx.wantRestoreRefused(TagPath("app", "child"))
	if err := fx.h.Restore(ctx, nil, ManifestPath("app", child)); err != nil {
		t.Fatal(err)
	}
	if err := fx.h.Restore(ctx, nil, ManifestPath("app", sha(idx))); err != nil {
		t.Fatal(err)
	}
	fx.wantStatus(fx.get("app/manifests/1"), http.StatusOK, "")
}
