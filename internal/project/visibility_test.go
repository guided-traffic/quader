package project

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/visibility"
)

// TestR_AUTHZ_033_TheLevelAProjectIsCreatedWith: a create without a level takes the default that applies, and while public is
// unavailable that is never public (Q-AUTHZ-540).
func TestR_AUTHZ_033_TheLevelAProjectIsCreatedWith(t *testing.T) {
	public := func(restricted ...string) visibility.Rules {
		return visibility.Rules{Default: visibility.Public, Restricted: restricted}
	}
	for _, c := range []struct {
		name     string
		rules    visibility.Rules
		named    string
		publicOK bool
		want     string // the level, or the code of the refusal
	}{
		{"no level, public available", public(), "", true, visibility.Public},
		{"no level, public unavailable", public(), "", false, visibility.Internal},
		{"no level, internal restricted as well", public("internal"), "", false, visibility.Private},
		{"no level left", public("internal", "private"), "", false, errs.CodeVisibilityLevelRestricted},
		{"public named", public(), visibility.Public, false, errs.CodePublicNotAllowed},
		{"internal named", public(), visibility.Internal, false, visibility.Internal},
	} {
		got, err := createLevel(c.rules, c.named, c.publicOK, false)
		if e, ok := errs.As(err); ok {
			got = e.Code
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
