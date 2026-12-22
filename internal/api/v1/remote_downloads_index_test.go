package v1

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	_ "github.com/guided-traffic/quader/internal/formats/npm"
)

// TestR_CUR_010_AReadOfAnIndexNobodyHoldsIsNotApplicable: a download of the level index on a format whose catalogue asks its upstream
// itself is 422 not_applicable, the format's own lack and no refusal of the upstream's (Q-ARCH-1530). Microseconds.
func TestR_CUR_010_AReadOfAnIndexNobodyHoldsIsNotApplicable(t *testing.T) {
	_, err := indexSubject("npm", "trixie")
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeNotApplicable || e.Status() != 422 {
		t.Fatalf("got %v, want 422 not_applicable", err)
	}
}
