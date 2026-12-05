package deb

import (
	"context"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// listedPort is the data port with what a repository lists of one package; every other method panics on the nil interface.
type listedPort struct {
	Store
	listed []rows.Listed
}

func (p listedPort) Listed(context.Context, int64, string) ([]rows.Listed, error) {
	return p.listed, nil
}

type portsOf struct{ data any }

func (p portsOf) FormatData(formats.ID) any { return p.data }

// TestCleanupKeepsTheNewestOfEverySuiteComponentAndArchitecture: a cleanup rule keeps, by the dpkg order, the newest version of the
// package each suite lists for each component and architecture, `all` a group of its own, and a remote repository protects nothing
// (R-DEB-009, storage.md R-STOR-038). Debian has no version line (the owner's answer to O3 of W-82). Unit, milliseconds, no data.
func TestCleanupKeepsTheNewestOfEverySuiteComponentAndArchitecture(t *testing.T) {
	ports := portsOf{listedPort{listed: []rows.Listed{
		{Suite: "bookworm", Component: "main", Architecture: "amd64", Version: "1.0-1"},
		{Suite: "bookworm", Component: "main", Architecture: "amd64", Version: "1.0-1~bpo12+1"},
		{Suite: "bookworm", Component: "main", Architecture: "amd64", Version: "1:0.9-1"},
		{Suite: "bookworm", Component: "main", Architecture: "arm64", Version: "1.0-1"},
		{Suite: "bookworm", Component: "main", Architecture: "all", Version: "0.5-1"},
		{Suite: "trixie", Component: "main", Architecture: "amd64", Version: "2.0-1"},
	}}}
	got, err := New().CleanupProtected(context.Background(), ports, formats.RepoRef{ID: 3, Class: formats.Local}, "hello")
	if err != nil {
		t.Fatal(err)
	}
	p := func(where string) formats.Protection {
		return formats.Protection{Kind: formats.ProtectedSuiteNewest, Detail: where}
	}
	want := map[string][]formats.Protection{
		"1:0.9-1": {p("bookworm/main/amd64")}, // the epoch wins over the upstream part
		"1.0-1":   {p("bookworm/main/arm64")},
		"0.5-1":   {p("bookworm/main/all")},
		"2.0-1":   {p("trixie/main/amd64")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got, err := New().CleanupProtected(context.Background(), ports, formats.RepoRef{ID: 3, Class: formats.Remote}, "hello"); err != nil || len(got) != 0 {
		t.Fatalf("a remote: %v, %v", got, err)
	}
	if formats.CapabilitiesOf(New()).VersionLine != nil {
		t.Fatal("Debian reads a version line; the owner chose that it has none (O3 of W-82)")
	}
}
