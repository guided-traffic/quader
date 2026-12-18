package gomod

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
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

// TestR_CUR_029_AGoLookupReadsGoGetAndThePageOfPkgGoDev: the commands and the pages a person copies read as the path and the version they
// name; a query such as latest names none; a path of no module's shape is the shape error on /name.
func TestR_CUR_029_AGoLookupReadsGoGetAndThePageOfPkgGoDev(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"github.com/spf13/cobra", "github.com/spf13/cobra", ""},
		{"go get github.com/spf13/cobra@latest", "github.com/spf13/cobra", ""},
		{"go get -u github.com/spf13/cobra@v1.8.1", "github.com/spf13/cobra", "v1.8.1"},
		{"go install golang.org/x/tools/gopls@latest", "golang.org/x/tools/gopls", ""},
		{"https://pkg.go.dev/github.com/spf13/cobra", "github.com/spf13/cobra", ""},
		{"https://pkg.go.dev/github.com/spf13/cobra@v1.8.1/doc", "github.com/spf13/cobra/doc", "v1.8.1"},
		{"https://github.com/spf13/cobra", "github.com/spf13/cobra", ""},
		{"https://github.com/spf13/cobra.git", "github.com/spf13/cobra", ""},
		{"https://github.com/spf13/cobra/tree/main/doc", "github.com/spf13/cobra", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"cobra", "go get", "https://pkg.go.dev/net/http"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a module path; want the shape error", in)
		}
	}
}

// TestR_CUR_007_AGoLookupOfAPackagesPathFindsItsModule: the proxy has no list of github.com/spf13/cobra/doc, a package of the module
// github.com/spf13/cobra; the lookup asks for the enclosing path and answers the module, and asks no further than maxEnclosing paths.
func TestR_CUR_007_AGoLookupOfAPackagesPathFindsItsModule(t *testing.T) {
	u, reads, err := formattest.CatalogueUpstream(formattest.CatalogueCase{
		Base: kitUpstream, Documents: map[string][]byte{"github.com/spf13/cobra/@v/list": []byte("v1.8.0\nv1.8.1\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := (remoteAdapter{}).Package(context.Background(), u, "github.com/spf13/cobra/doc", discover.VersionsRequest{})
	if err != nil || !p.Found || p.Name != "github.com/spf13/cobra" || p.Total != 2 {
		t.Fatalf("Package(github.com/spf13/cobra/doc) = %q found %v total %d, %v; want github.com/spf13/cobra with 2", p.Name, p.Found, p.Total, err)
	}
	before := reads()
	p, err = (remoteAdapter{}).Package(context.Background(), u, "example.com/a/b/c/d/e/f", discover.VersionsRequest{})
	if err != nil || p.Found || reads()-before != 1+maxEnclosing {
		t.Fatalf("Package(example.com/a/b/c/d/e/f) = found %v, %v after %d reads; want not found after %d", p.Found, err, reads()-before, 1+maxEnclosing)
	}
}
