package pypi

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_APyPILookupTakesTheNameAndTheRequirementPypiOrgShows: a project's name, a requirement, an install command and the
// project's page on pypi.org read as the project and the version they pin; anything else answers 422 validation_failed on /name.
// pypi.org names its site's search, a private index none.
func TestR_CUR_029_APyPILookupTakesTheNameAndTheRequirementPypiOrgShows(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"requests", "requests", ""},
		{" zope.interface ", "zope.interface", ""},
		{"requests==2.32.3", "requests", "2.32.3"},
		{"requests[socks]==2.32.3; python_version > '3.8'", "requests", "2.32.3"},
		{"Django>=5.0,<6", "Django", ""},
		{"pip install six", "six", ""},
		{`pip install "requests==2.32.3"`, "requests", "2.32.3"},
		{"python -m pip install -U pip", "pip", ""},
		{"!pip install -q --index-url https://example.test/simple transformers", "transformers", ""},
		{"uv add httpx", "httpx", ""},
		{"poetry add pendulum@^3.0", "pendulum", ""},
		{"https://pypi.org/project/requests/", "requests", ""},
		{"https://pypi.org/project/requests/2.32.3/", "requests", "2.32.3"},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"six/1.17.0", "-six", "pip install", "==1.0", "https://example.com/project/six"} {
		_, err := lookupProject(in)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
			t.Errorf("lookupProject(%q) = %v, want 422 validation_failed on /name", in, err)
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
