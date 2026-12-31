package formats

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// testCatalogue is the floor of the upstream catalogue that the contract's fakes with the class remote declare (R-CUR-007).
var testCatalogue = CatalogueDeclaration{Lookup: true, NoSearch: "a format of the contract's tests", NoLevels: "a format of the contract's tests"}

// anyCanon takes every non-empty version as given (R-CUR-006).
type anyCanon struct{}

func (anyCanon) Canonical(v string) (string, bool) { return v, v != "" }

// catalogueRemote is the upstream catalogue of the contract's fake remote adapters: RemoteCaps.Catalogue finds it.
type catalogueRemote struct{}

func (catalogueRemote) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{Search: discover.SearchNone}, nil
}

func (catalogueRemote) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
}

func (catalogueRemote) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

func (catalogueRemote) Package(context.Context, discover.Upstream, string, discover.VersionsRequest) (discover.PackageInfo, error) {
	return discover.PackageInfo{}, nil
}

func (catalogueRemote) VersionProbe(context.Context, discover.Upstream, string, string) (Probe, bool, error) {
	return Probe{}, false, nil
}

// TestR_CUR_007_RegisterRefusesARemoteFormatWithoutACatalogue: a format with the class remote declares its upstream catalogue, whose
// floor is the lookup by exact name, a reason for each call it does not answer and never both, and its version canon; a format without
// the class declares none (Q-CUR-12).
func TestR_CUR_007_RegisterRefusesARemoteFormatWithoutACatalogue(t *testing.T) {
	remote := func(id string, c CatalogueDeclaration, canon catalog.VersionCanon) fake {
		d := valid(id)
		d.Classes, d.Catalogue, d.VersionCanon = []Class{Local, Remote}, c, canon
		d.PackageNames, d.Names = true, identity{}
		d.DownloadUnit = DownloadUnitFile
		return fake{d: d, remote: stubRemote{}}
	}
	for name, c := range map[string]struct {
		decl  CatalogueDeclaration
		canon catalog.VersionCanon
		want  string
	}{
		"no declaration":       {CatalogueDeclaration{}, anyCanon{}, "declares no upstream catalogue"},
		"no lookup":            {CatalogueDeclaration{NoSearch: "x", NoLevels: "y"}, anyCanon{}, "the lookup by exact name is the floor"},
		"search and a reason":  {CatalogueDeclaration{Lookup: true, Search: true, NoSearch: "x", NoLevels: "y"}, anyCanon{}, "search and a reason"},
		"neither search":       {CatalogueDeclaration{Lookup: true, NoLevels: "y"}, anyCanon{}, "search and a reason"},
		"levels and a reason":  {CatalogueDeclaration{Lookup: true, NoSearch: "x", Levels: []string{"scope"}, NoLevels: "y"}, anyCanon{}, "levels and a reason"},
		"neither levels":       {CatalogueDeclaration{Lookup: true, NoSearch: "x"}, anyCanon{}, "levels and a reason"},
		"a level without name": {CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{" "}}, anyCanon{}, "without a name"},
		"no version canon":     {testCatalogue, nil, "no version canon"},
	} {
		t.Run("R-CUR-007 Register panics on "+name, func(t *testing.T) {
			mustPanic(t, remote("cat-bad", c.decl, c.canon), c.want)
		})
	}
	t.Run("R-CUR-007 a format without the class remote declares no catalogue", func(t *testing.T) {
		d := valid("cat-local")
		d.Catalogue = testCatalogue
		mustPanic(t, fake{d: d}, "has no class remote")
	})
	t.Run("R-CUR-007 Register panics on a remote adapter that does not implement the catalogue", func(t *testing.T) {
		f := remote("cat-bare", testCatalogue, anyCanon{})
		f.remote = bareRemote{}
		mustPanic(t, f, "does not implement formats.Catalogue")
	})
	t.Run("R-CUR-007 the floor registers, and the canon reaches the catalog", func(t *testing.T) {
		registerForTest(t, remote("cat-floor", testCatalogue, anyCanon{}))
		if v, ok := catalog.Default().CanonicalVersion("cat-floor", "1.0"); !ok || v != "1.0" {
			t.Fatalf("CanonicalVersion = %q, %v", v, ok)
		}
	})
	t.Run("R-CUR-007 CapabilitiesOf finds an adapter's catalogue", func(t *testing.T) {
		f := remote("cat-full", CatalogueDeclaration{Lookup: true, Search: true, Levels: []string{"scope"}}, anyCanon{})
		registerForTest(t, f)
		if RemoteCapabilities("cat-full").Catalogue == nil {
			t.Fatal("RemoteCaps.Catalogue is nil for an adapter that implements Catalogue")
		}
	})
}

// TestR_CUR_007_ARemoteFormatWithoutPackageNamesDeclaresNoCatalogue: a format with the class remote and no package names declares no
// catalogue and no version canon, and its remote adapter implements no formats.Catalogue: Register refuses each, and takes the format
// that declares none (Q-REPO-545, ADR-410).
func TestR_CUR_007_ARemoteFormatWithoutPackageNamesDeclaresNoCatalogue(t *testing.T) {
	nameless := func(id string, c CatalogueDeclaration, canon catalog.VersionCanon, ra RemoteAdapter) fake {
		d := valid(id)
		d.Classes, d.Catalogue, d.VersionCanon, d.DownloadUnit = []Class{Local, Remote}, c, canon, DownloadUnitFile
		return fake{d: d, remote: ra}
	}
	for name, f := range map[string]fake{
		"the floor of a catalogue":      nameless("path-cat", testCatalogue, nil, bareRemote{}),
		"a reason alone":                nameless("path-reason", CatalogueDeclaration{NoSearch: "x"}, nil, bareRemote{}),
		"a version canon":               nameless("path-canon", CatalogueDeclaration{}, anyCanon{}, bareRemote{}),
		"an adapter with the catalogue": nameless("path-adapter", CatalogueDeclaration{}, nil, stubRemote{}),
	} {
		t.Run("R-CUR-007 Register panics on "+name, func(t *testing.T) {
			mustPanic(t, f, "no package names")
		})
	}
	t.Run("R-CUR-007 a format without package names that declares none registers", func(t *testing.T) {
		registerForTest(t, nameless("path-none", CatalogueDeclaration{}, nil, bareRemote{}))
		if RemoteCapabilities("path-none").Catalogue != nil {
			t.Fatal("RemoteCaps.Catalogue is set for an adapter without it")
		}
	})
}
