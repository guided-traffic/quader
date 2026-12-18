package composer

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_COMPOSER_011_ATrashedOrDeletedVersionIsUploadedOnce: an upload of a version in the trash is 409 naming the trash can; restored
// and then deleted for good, its tombstone refuses other bytes as a version uploaded once and the same bytes naming the trash can, from
// which alone a deleted version comes back, and stores nothing (R-COMPOSER-011, R-COMPOSER-013). About 20 ms; archives of a few hundred
// bytes.
func TestR_COMPOSER_011_ATrashedOrDeletedVersionIsUploadedOnce(t *testing.T) {
	ctx := context.Background()
	h := formattest.NewHost(New(), hostOptions())
	hello := composertest.Spec{Name: "acme/hello"}
	other := composertest.Spec{Name: "acme/hello", Data: "<?php // other bytes\n"}
	const archive = "acme/hello/1.0.0.zip"
	if err := stored(hello, "1.0.0")(h); err != nil {
		t.Fatal(err)
	}
	removed := func(reason string) {
		t.Helper()
		rq, err := h.NewRequest(ctx, http.MethodGet, archive, nil)
		if err == nil {
			err = h.Remove(ctx, rq, reason, archive)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	upload := func(s composertest.Spec, v, says string) {
		t.Helper()
		r, err := send(h, http.MethodPut, composertest.Path(s.Name, v), composertest.Archive(s))
		if err != nil || r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), says) ||
			!strings.Contains(r.Body.String(), `"code":"composer_version_exists"`) {
			t.Fatalf("upload of %s: %d %s %v, want 409 saying %q", v, r.Code, r.Body.String(), err, says)
		}
	}
	removed("trash")
	upload(hello, "1.0.0", "is in the trash can")
	upload(hello, "v1.0.0", "is in the trash can")
	if err := h.Restore(ctx, nil, archive); err != nil {
		t.Fatal(err)
	}
	removed("delete")
	upload(other, "1.0.0", "a version is uploaded once")
	upload(hello, "1.0.0", "comes back only from the trash can")
	if r, err := send(h, http.MethodGet, "p2/acme/hello.json", nil); err != nil || r.Code != http.StatusNotFound {
		t.Errorf("the document of a package whose last version is deleted: %v %v", r, err)
	}
	if n := len(twinOf(h).versions); n != 1 || twinOf(h).versions[0].State != "deleted" {
		t.Errorf("the rows %+v", twinOf(h).versions)
	}
}
