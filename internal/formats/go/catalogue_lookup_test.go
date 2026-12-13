package gomod

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// atBase is an upstream of which the capabilities read the address alone.
type atBase string

func (b atBase) Base() *url.URL          { u, _ := url.Parse(string(b)); return u }
func (atBase) Settings() json.RawMessage { return nil }
func (atBase) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: 404}, nil
}

func (atBase) Document(context.Context, string, string) ([]byte, bool, error) { return nil, false, nil }

func (atBase) Artifact(context.Context, string, int64) ([]byte, bool, error) { return nil, false, nil }

// TestR_CUR_029_TheGoModuleMirrorNamesPkgGoDev: the Go module mirror's repository names pkg.go.dev's search, which lists its modules;
// another module proxy names none; both name the guide of module paths.
func TestR_CUR_029_TheGoModuleMirrorNamesPkgGoDev(t *testing.T) {
	for base, want := range map[atBase][]discover.SiteSearch{
		"https://proxy.golang.org/": {{Kind: discover.SitePackages, URL: "https://pkg.go.dev/search", Query: "q"}},
		kitUpstream:                 nil,
	} {
		caps, err := (remoteAdapter{}).CatalogueCaps(context.Background(), base)
		if err != nil || caps.Guide != discover.NameGuideGoModule || !slices.Equal(caps.Sites, want) {
			t.Errorf("the caps of %s = %q %+v, %v; want goModule %+v", base, caps.Guide, caps.Sites, err, want)
		}
	}
}
