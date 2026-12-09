package v1

import (
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
)

// The tier of the issuer's mapping routes (R-CI-019, R-CI-023): the system tier by default, a delegation's by its ID, and
// nothing else. A project's tier has its own routes.
func TestR_CI_023_TheTierParameter(t *testing.T) {
	tier := func(s string) *gen.CiTier { return &s }
	for _, tc := range []struct {
		in   *gen.CiTier
		want string
		bad  bool
	}{
		{nil, "", false},
		{tier("system"), "", false},
		{tier("delegation:0190f1d2-0000-7000-8000-000000000001"), "0190f1d2-0000-7000-8000-000000000001", false},
		{tier("delegation:"), "", true},
		{tier("project:web"), "", true},
		{tier("every-job"), "", true},
	} {
		got, err := tierParam(tc.in)
		if (err != nil) != tc.bad || got != tc.want {
			t.Errorf("tierParam(%v) = %q, %v", tc.in, got, err)
		}
		if tc.bad && errs.KindOf(err) != errs.Invalid {
			t.Errorf("tierParam(%v) refuses with %v, want 400", tc.in, err)
		}
	}
}
