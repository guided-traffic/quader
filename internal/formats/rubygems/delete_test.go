package rubygems

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// TestR_GEMS_013_TheAttestationsGoWithTheirGem holds the cascade of a removal (R-GEMS-013, storage.md Q-STOR-744): the attestations a push
// kept beside a .gem are refused alone while the .gem stays (409), go to the trash with it and come back with it, and the version leaves
// the index with its last .gem and returns with it. A gem of 4 KB with one bundle of a few hundred bytes.
func TestR_GEMS_013_TheAttestationsGoWithTheirGem(t *testing.T) {
	o := hostOptions()
	st := o.Data.(*twin)
	h := formattest.NewHost(New(), o)
	s := gemtest.Spec{Name: "acme", Version: "1.0.0"}
	gem, att := gemtest.Path(s), gemtest.Path(s)+attestationsSuffix
	body, ct := gemtest.Multipart(gemtest.Gem(s), "["+gemtest.Bundle("acme-1.0.0.gem")+"]")
	if err := pushedBody(body, ct)(h); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// A removal without a request, as the items API's own removal of a path no route serves.
	remove := func(reason string, paths ...string) error { return h.Remove(ctx, nil, reason, paths...) }
	stored := func(p string) bool { _, ok := h.SignatureEventOf(p, formats.OriginUpload); return ok }
	listed := func() bool {
		r, err := send(h, http.MethodGet, pathVersions, nil)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(r.Body.String(), "\nacme 1.0.0 ")
	}

	if err := remove("delete", att); codeOf(err) != errs.CodeConflict || !stored(att) {
		t.Fatalf("the attestations alone: %v, still stored %v; want 409 and kept", err, stored(att))
	}
	if err := remove("trash", gem); err != nil {
		t.Fatal(err)
	}
	if stored(gem) || stored(att) || listed() || st.files[0].State != rows.StateTrashed {
		t.Fatalf("after the trash: .gem %v, attestations %v, listed %v, row %s", stored(gem), stored(att), listed(), st.files[0].State)
	}
	if err := h.Restore(ctx, nil, gem); err != nil {
		t.Fatal(err)
	}
	if !stored(gem) || !stored(att) || !listed() || st.files[0].State != rows.StateLive {
		t.Fatalf("after the restore: .gem %v, attestations %v, listed %v, row %s", stored(gem), stored(att), listed(), st.files[0].State)
	}
	if err := remove("delete", gem); err != nil {
		t.Fatal(err)
	}
	if stored(att) || listed() || st.files[0].State != rows.StateDeleted || st.files[0].RemovedAt.IsZero() {
		t.Fatalf("after the delete: attestations %v, listed %v, row %+v", stored(att), listed(), st.files[0])
	}
}
