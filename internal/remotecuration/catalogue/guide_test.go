package catalogue

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// guideCatalogue names the guide and the sites its caps are given, and refuses every name's shape as a format does (R-CUR-029).
type guideCatalogue struct {
	fakeCatalogue
	caps discover.CatalogueCaps
}

func (c *guideCatalogue) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return c.caps, nil
}

func (*guideCatalogue) Package(context.Context, discover.Upstream, string, discover.VersionsRequest) (discover.PackageInfo, error) {
	return discover.PackageInfo{}, errs.E(errs.Invalid, errs.CodeValidation, "A lookup takes <namespace>/<name>.",
		errs.WithFields(errs.FieldError{Pointer: "/name", Code: errs.CodeValidation, Detail: "A lookup takes <namespace>/<name>."}))
}

// TestR_CUR_029_TheEngineOffersASiteOnlyWhereThereIsNoSearchAndPassesAShapeError: the capabilities keep a guide of the list and the
// https searches of a site where the upstream answers no search, and drop an unknown guide, a site of another scheme and every site
// beside a search; a lookup's 400 validation_failed on /name reaches the caller as it is, not as an upstream error. A fake format in process;
// microseconds, no data.
func TestR_CUR_029_TheEngineOffersASiteOnlyWhereThereIsNoSearchAndPassesAShapeError(t *testing.T) {
	ctx := context.Background()
	tg := Target{RepoID: 9, Repo: "it/tf-remote", Format: "terraform", Upstream: "https://registry.terraform.io/"}
	good := discover.SiteSearch{Kind: discover.SiteProviders, URL: "https://registry.terraform.io/search/providers", Query: "q"}
	bad := []discover.SiteSearch{
		{Kind: discover.SiteModules, URL: "http://registry.terraform.io/search/modules", Query: "q"},
		{Kind: "everything", URL: "https://registry.terraform.io/search", Query: "q"},
		{Kind: discover.SitePackages, URL: "https://registry.terraform.io/search#top", Query: "q"},
		{Kind: discover.SitePackages, URL: "https://registry.terraform.io/search", Query: "q=1&x"},
	}
	cat := &guideCatalogue{caps: discover.CatalogueCaps{
		Search: discover.SearchNone, Sizes: "unknown", Guide: discover.NameGuideTerraform, Sites: append([]discover.SiteSearch{good}, bad...),
	}}
	caps, err := newEngine(t, cat, &fakeLender{}, defaults(), time.Now).Caps(ctx, tg)
	if err != nil || caps.Guide != discover.NameGuideTerraform || !slices.Equal(caps.Sites, []discover.SiteSearch{good}) {
		t.Errorf("caps = %q %+v, %v; want the guide terraform and the one https search", caps.Guide, caps.Sites, err)
	}
	cat.caps = discover.CatalogueCaps{Search: discover.SearchUpstream, Sizes: "unknown", Guide: "bogus", Sites: []discover.SiteSearch{good}}
	caps, err = newEngine(t, cat, &fakeLender{}, defaults(), time.Now).Caps(ctx, tg)
	if err != nil || caps.Guide != "" || len(caps.Sites) != 0 {
		t.Errorf("caps beside a search = %q %+v, %v; want no guide and no site", caps.Guide, caps.Sites, err)
	}
	l := &fakeLender{}
	_, err = newEngine(t, cat, l, defaults(), time.Now).Package(ctx, tg, "gitlab", discover.VersionsRequest{})
	if e, ok := errs.As(err); !ok || e.Kind != errs.Invalid || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/name" {
		t.Errorf("a name of no shape answers %v, want 400 validation_failed on /name", err)
	}
	if gets, _ := l.totals(); gets != 0 {
		t.Errorf("a name of no shape sent %d requests", gets)
	}
}
