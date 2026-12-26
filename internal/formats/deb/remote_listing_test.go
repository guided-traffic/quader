package deb

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// entryPort is the data port with the parsed index rows of a remote (R-DEB-022) the test names.
type entryPort struct {
	twinPort
	entries map[string]rows.Entry
}

func (p entryPort) EntryDigest(_ context.Context, _ int64, path string) (rows.Entry, bool, error) {
	e, ok := p.entries[path]
	return e, ok, nil
}

// TestR_API_081_ARemoteListsThePackageFileItCachedAndItsRemovalTakesTheVersion: the fill of a pool file of a remote writes the version
// its parsed index row names, the first file its lead and another architecture's beside it (FetchAnyFile counts both, R-API-079); a
// source package's file, a file no parsed index lists whose control data the fill did not read and an index get no row (a file it read
// is listed by its own control data, R-DEB-036); the removal of the lead takes the version with it (R-API-081).
func TestR_API_081_ARemoteListsThePackageFileItCachedAndItsRemovalTakesTheVersion(t *testing.T) {
	const (
		amd = "pool/main/h/hello/hello_1.0-1_amd64.deb"
		arm = "pool/main/h/hello/hello_1.0-1_arm64.deb"
		dsc = "pool/main/h/hello/hello_1.0-1.dsc"
	)
	port := entryPort{twinPort: twinPort{twinStore: newTwin()}, entries: map[string]rows.Entry{
		amd: {Package: "hello", Version: "1.0-1", Architecture: "amd64", Path: amd},
		arm: {Package: "hello", Version: "1.0-1", Architecture: "arm64", Path: arm},
		dsc: {Package: "hello", Version: "1.0-1", Architecture: "source", Path: dsc},
	}}
	f := New()
	h := formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: port, Resolver: noShadow{}, Remote: &formattest.MemRemote{}})
	ctx := context.Background()
	fill := func(path string) formats.ItemRef {
		t.Helper()
		it := h.PutItem(path, "application/octet-stream", []byte(path))
		if err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return f.OnCommit(ctx, tx, formats.CommitEvent{Origin: formats.OriginFill, Repo: h.Ref(), Item: it, Path: formats.Path{Path: path}, Packages: w, Data: port})
		}); err != nil {
			t.Fatalf("fill %s: %v", path, err)
		}
		return it
	}
	for _, p := range []string{dsc, "pool/main/o/other/other_2.0_amd64.deb", "dists/stable/InRelease"} {
		fill(p)
	}
	if _, found, _ := h.Packages().Package(ctx, h.Ref(), "other"); found {
		t.Fatal("a file no parsed index lists has a package")
	}
	if vs, _, _ := h.Packages().Versions(ctx, h.Ref(), "hello"); len(vs) != 0 {
		t.Fatalf("a source package's file made versions %v", vs)
	}

	lead := fill(amd)
	fill(arm)
	vs, _, err := h.Packages().Versions(ctx, h.Ref(), "hello")
	if err != nil || len(vs) != 1 || vs[0].Version != "1.0-1" || vs[0].LeadItem != lead.ID {
		t.Fatalf("versions = %+v, %v: want 1.0-1 led by the amd64 file", vs, err)
	}

	// The fill of each listed file queues the description of its package (R-DEB-037); the files no index lists queue none.
	hello := fmt.Sprintf("%d/hello", h.Ref().ID)
	if !slices.Equal(port.Describes, []string{hello, hello}) {
		t.Errorf("queued %v, want the description of hello once per fill of its files", port.Describes)
	}
	// Each listed file's suites and components are recorded with it, so a virtual repository can list it after the upstream dropped it
	// (R-DEB-025).
	if len(port.Recorded) != 2 || port.Recorded[0] != lead.ID {
		t.Errorf("recorded the coordinates of %v, want the two files of hello, the amd64 file first", port.Recorded)
	}

	port.packages[int64(vs[0].ID)] = "hello"
	if err := h.Remove(ctx, nil, "delete", amd); err != nil {
		t.Fatal(err)
	}
	if vs, _, _ := h.Packages().Versions(ctx, h.Ref(), "hello"); len(vs) != 0 {
		t.Fatalf("the version outlived its lead file: %+v", vs)
	}
	// The removal takes the row of the removed file's control paragraph (R-DEB-037).
	if len(port.Forgotten) != 1 || port.Forgotten[0] != lead.ID {
		t.Errorf("forgot the rows of %v, want the removed file %d", port.Forgotten, lead.ID)
	}
}
