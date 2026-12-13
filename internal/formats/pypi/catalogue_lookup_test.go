package pypi

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_APyPILookupTakesTheNameAndTheRequirementPypiOrgShows: a project's name, and the requirement <name>==<version> of its
// page's pip command, read as the name; anything else answers 400 validation_failed on /name. pypi.org names its site's search, a private
// index none.
func TestR_CUR_029_APyPILookupTakesTheNameAndTheRequirementPypiOrgShows(t *testing.T) {
	for in, want := range map[string]string{"requests": "requests", " zope.interface ": "zope.interface", "requests==2.32.3": "requests"} {
		if got, err := lookupProject(in); err != nil || got != want {
			t.Errorf("lookupProject(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"six/1.17.0", "-six", "pip install six", "==1.0"} {
		_, err := lookupProject(in)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("lookupProject(%q) = %v, want 400 validation_failed on /name", in, err)
		}
	}
	for base, want := range map[string][]discover.SiteSearch{
		upstreamIndex:                       {{Kind: discover.SitePackages, URL: "https://pypi.org/search/", Query: "q"}},
		"https://pypi.example.test/simple/": nil,
	} {
		u, _ := url.Parse(base)
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), &mirrorUpstream{base: u})
		if err != nil || caps.Guide != discover.NameGuidePyPI || !slices.Equal(caps.Sites, want) {
			t.Errorf("the caps of %s = %q %+v, %v; want pypi %+v", base, caps.Guide, caps.Sites, err, want)
		}
	}
}
