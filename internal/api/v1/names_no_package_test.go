package v1

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose facts are read
)

// TestR_CUR_001_WhatNamesAPackageIsNotApplicableWithoutPackageNames: a request for an allow, an examination, a download ahead (which a
// bulk is) and a sync name a package, so on a remote of a format without package names they answer 422 not_applicable, and a format
// with package names, or one the catalog does not know, passes (R-CUR-001, Q-REPO-545). The handlers ask namesNoPackage after their
// setup; the generic format is the catalog's format without package names.
func TestR_CUR_001_WhatNamesAPackageIsNotApplicableWithoutPackageNames(t *testing.T) {
	err := namesNoPackage("generic", "A sync")
	if e, ok := errs.As(err); !ok || e.Kind != errs.Unprocessable || e.Code != errs.CodeNotApplicable {
		t.Fatalf("generic: %v, want 422 not_applicable", err)
	}
	for _, f := range []string{"npm", "oci", "unknown"} {
		if err := namesNoPackage(f, "A sync"); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if !noPackageNames("generic") || noPackageNames("npm") || noPackageNames("unknown") {
		t.Error("noPackageNames does not follow the catalog's PackageNames")
	}
}
