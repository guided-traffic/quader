package gomod

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_GO_013_AMirrorNamesTheModulePathsItsIncludeNames: a pass discovers by names alone, the include patterns without a wildcard that
// are module paths the scope admits, sorted and paged (R-GO-013, R-REPO-051); a listing or a feed is unavailable. Microseconds.
func TestR_GO_013_AMirrorNamesTheModulePathsItsIncludeNames(t *testing.T) {
	ctx := context.Background()
	if ms, err := (remoteAdapter{}).MirrorMethods(ctx, nil); err != nil || !slices.Equal(ms, []discover.Method{discover.MethodNames}) {
		t.Fatalf("methods %v %v, want names alone", ms, err)
	}
	scope := discover.Scope{
		Include: []string{"golang.org/x/text", "github.com/acme/*", "example.com/b", "not a module path", "example.com/refused", "example.com/b"},
		Admits:  func(n string) bool { return n != "example.com/refused" },
	}
	var got []string
	var cursor discover.Cursor
	for range 3 {
		page, err := (remoteAdapter{}).MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodNames, Scope: scope, Limit: 1, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, page.Names...)
		if page.Done {
			break
		}
		cursor = page.Cursor
	}
	if want := []string{"example.com/b", "golang.org/x/text"}; !slices.Equal(got, want) {
		t.Errorf("names %v, want %v", got, want)
	}
	if _, err := (remoteAdapter{}).MirrorNames(ctx, nil, discover.PageRequest{Method: discover.MethodListing, Scope: scope}); !errors.Is(err, discover.ErrMethodUnavailable) {
		t.Errorf("a listing: %v, want unavailable", err)
	}
}
