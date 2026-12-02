package oci

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// TestR_OCI_033_TheBlobsOfAWithheldImageAreWithheldWithIt: in an image name with a withheld manifest a blob is served only while a
// manifest of the name that is not withheld references it; a blob only the withheld manifest names answers the 404 of a missing blob,
// one a kept manifest shares stays, a name without a mark costs no lookup, and the reinstated manifest's blobs are served again
// (R-OCI-033, Q-OCI-278).
func TestR_OCI_033_TheBlobsOfAWithheldImageAreWithheldWithIt(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	cfg := fx.blob("app", []byte("{}"))
	only := fx.blob("app", []byte("only the withheld image"))
	shared := fx.blob("app", []byte("shared"))
	withheld := imageManifestBytes(cfg, only, shared)
	fx.wantStatus(fx.put("app/manifests/1", withheld, ctImage), http.StatusCreated, "")
	fx.wantStatus(fx.put("app/manifests/2", imageManifestBytes(cfg, shared), ctImage), http.StatusCreated, "")
	orphan := fx.blob("app", []byte("named by no manifest"))
	fx.image("other", "1", "a layer of another name")
	otherLayer := sha([]byte("a layer of another name"))
	repo := fx.h.Ref()
	blobKey := func(name, digest string) formats.ServeKey {
		return fx.f.ServeFactsKey(fx.h, repo, formats.Path{Path: BlobPath(name, digest)})
	}
	lookups := func() int {
		fx.twin.mu.Lock()
		defer fx.twin.mu.Unlock()
		return fx.twin.calls["BlobServed"]
	}

	for _, d := range []string{cfg, only, shared, orphan} {
		fx.wantStatus(fx.get("app/blobs/"+d), http.StatusOK, "")
	}
	if lookups() != 0 || !blobKey("app", only).Zero() {
		t.Fatalf("a name without a mark asked the rows %d times, key %+v", lookups(), blobKey("app", only))
	}

	fx.twin.withheld[mkey{repo.ID, "app", hexOf(sha(withheld))}] = true
	t.Run("a blob only the withheld manifest names is the 404 of a missing blob", func(t *testing.T) {
		if k := blobKey("app", only); k.Kind != formats.ServeOCILocalBlob || k.Package != "app" {
			t.Fatalf("key %+v", k)
		}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			if resp := fx.request(method, "app/blobs/"+only, nil, ""); resp.Code != http.StatusNotFound {
				t.Errorf("%s: %d", method, resp.Code)
			}
		}
		fx.wantStatus(fx.get("app/blobs/"+only), http.StatusNotFound, "BLOB_UNKNOWN")
		fx.wantStatus(fx.get("app/blobs/"+orphan), http.StatusNotFound, "BLOB_UNKNOWN")
	})
	t.Run("a blob a kept manifest shares is served", func(t *testing.T) {
		fx.wantStatus(fx.get("app/blobs/"+shared), http.StatusOK, "")
		fx.wantStatus(fx.get("app/blobs/"+cfg), http.StatusOK, "")
	})
	t.Run("a name without a mark reads nothing", func(t *testing.T) {
		before := lookups()
		if k := blobKey("other", otherLayer); !k.Zero() {
			t.Fatalf("key %+v", k)
		}
		fx.wantStatus(fx.get("other/blobs/"+otherLayer), http.StatusOK, "")
		if lookups() != before {
			t.Errorf("the blob of a name without a mark asked the rows")
		}
	})
	t.Run("a replica that has not read its set names the key, and the rows decide alike", func(t *testing.T) {
		fx.twin.namesUnread = true
		defer func() { fx.twin.namesUnread = false }()
		if k := blobKey("other", otherLayer); k.Kind != formats.ServeOCILocalBlob {
			t.Fatalf("key %+v", k)
		}
		fx.wantStatus(fx.get("other/blobs/"+otherLayer), http.StatusOK, "")
		fx.wantStatus(fx.get("app/blobs/"+only), http.StatusNotFound, "BLOB_UNKNOWN")
	})
	t.Run("the facts of the lookup decide without the port", func(t *testing.T) {
		before := lookups()
		key := blobKey("app", only)
		p := BlobPath("app", only)
		check := func(served bool) error {
			return fx.f.ServeCheck(context.Background(), fx.h, repo,
				formats.ItemRef{Repo: repo, Path: p, Facts: servefacts.Facts{Key: key, OCIBlobServed: served}}, formats.ServeStored)
		}
		if err := check(true); err != nil {
			t.Errorf("served: %v", err)
		}
		if err := check(false); errs.KindOf(err) != errs.NotFound {
			t.Errorf("not served: %v", err)
		}
		if lookups() != before {
			t.Error("the check asked the port beside the facts")
		}
	})

	delete(fx.twin.withheld, mkey{repo.ID, "app", hexOf(sha(withheld))})
	t.Run("the reinstated manifest's blobs are served again", func(t *testing.T) {
		fx.wantStatus(fx.get("app/blobs/"+only), http.StatusOK, "")
		fx.wantStatus(fx.get("app/blobs/"+orphan), http.StatusOK, "")
	})
}
