package pypi

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

const (
	sixWheel = "six-1.17.0-py3-none-any.whl"
	sixSdist = "six-1.17.0.tar.gz"
)

// conformance is the fixture of the kit over the local class (R-PYPI-001, R-PYPI-002): an upload goes through the upload route into the
// in-memory twin of the data port, the pages of the simple index are computed from it (R-PYPI-006), and the yank of check 9 is the
// format's (R-PYPI-012); the checks of the remote and the virtual class are skipped until those classes join (R-PYPI-013, R-PYPI-017).
func conformance() formattest.Fixture {
	seed := func(steps ...func(h *formattest.Host) error) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			for _, s := range steps {
				if err := s(h); err != nil {
					return err
				}
			}
			return nil
		}
	}
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	remove := func(paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, "packages/six/"+sixWheel, nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, "delete", paths...)
		}
	}
	six := seed(wheel("six", "1.17.0"), sdist("six", "1.17.0"))
	versions := []string{"1.1", "1.2rc1", "1.2", "2.1.dev1", "2.1"}
	trashed := seed(six, func(h *formattest.Host) error {
		return h.Remove(context.Background(), nil, "trash", FilePath("six", sixWheel))
	})
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"simple/six//", "simple/-six/", "packages/six/seven-1.0.tar.gz", "packages/Six/six-1.0.tar.gz", "packages/six/six-1.0.egg",
			"packages/six/six-1.0.tar.gz.metadata", "packages/six/sub/six-1.0.tar.gz", "pypi/six/json", "simple/six/extra",
		},
		Paths: []formattest.PathCase{
			{Path: FilePath("six", sixWheel), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
			{Path: FilePath("six", sixSdist), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
			{Path: MetadataPath("six", sixWheel), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
			{Path: "packages/foo-bar/Foo.Bar-1.0.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "foo-bar", Version: "1"}},
			{Path: "simple/six", Want: formats.PathInfo{Kind: formats.PathVolatile, Package: "six"}},
			{Path: "simple", Want: formats.PathInfo{Kind: formats.PathVolatile}},
			{Path: "packages/six/six-1.0.tar.gz.metadata", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "six"}},
			{Path: "packages/six/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "six"}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"foo-bar", "Foo.Bar", "foo_bar", "FOO--bar"}},
			{Spellings: []string{"zope-interface", "zope.interface"}},
			{Spellings: []string{"six"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "seven", Seed: wheel("seven", "1.0")},
		Inspect: append(
			formattest.InspectZip(FilePath("six", sixWheel), "six-1.17.0.dist-info/METADATA"),
			formattest.InspectTarGz(FilePath("six", sixSdist), "six-1.17.0/PKG-INFO")...,
		),
		Content: []formattest.ContentCase{
			{Name: "a wheel", Path: "packages/six/" + sixWheel, Seed: six},
			{Name: "a wheel, HEAD", Method: http.MethodHead, Path: "packages/six/" + sixWheel, Seed: six},
			{Name: "an sdist", Path: "packages/six/" + sixSdist, Seed: six},
			{Name: "a wheel's core metadata", Path: "packages/six/" + sixWheel + ".metadata", Seed: six},
			{Name: "a file the repository does not hold", Path: "packages/six/six-9.0.tar.gz", Seed: six, Status: http.StatusNotFound},
			{Name: "the project list", Path: "simple/", Seed: six},
			{Name: "a project's page", Path: "simple/six/", Seed: six},
			{Name: "a project the repository does not hold", Path: "simple/seven/", Seed: six, Status: http.StatusNotFound},
			{Name: "a page without its slash", Path: "simple/six", Status: http.StatusMovedPermanently},
			{Name: "a page of another spelling", Path: "simple/Six/", Status: http.StatusMovedPermanently},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first upload (OnCommit)", Package: "six", Do: do(wheel("six", "1.17.0"))},
			{Name: "a second file of the version (OnCommit)", Package: "six", Seed: wheel("six", "1.17.0"), Do: do(sdist("six", "1.17.0"))},
			{Name: "a second version (OnCommit)", Package: "six", Seed: six, Do: do(wheel("six", "1.18.0"))},
			{Name: "the removal of one file of a version (OnItemsRemoved)", Package: "six", Seed: six, Do: remove(FilePath("six", sixWheel))},
			{Name: "the removal of a version's files (OnItemsRemoved)", Package: "six", Seed: six, Do: remove(FilePath("six", sixWheel), FilePath("six", sixSdist))},
			{
				Name: "the restore of a trashed wheel (OnItemsRestored)", Package: "six", Seed: trashed,
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, FilePath("six", sixWheel))
				},
			},
		},
		// The version check 9 yanks, changes the reason of and unyanks (R-PYPI-012, R-API-085).
		Yank: &formattest.YankFixture{Package: "six", Version: "1.17.0", Absent: "9.9", Seed: six},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "six",
			Prereleases: []string{"1.2rc1", "2.1.dev1"},
			Lines: map[string]formattest.Line{
				"1.1": {Major: "1", Minor: "1", Patch: "0"}, "1.2rc1": {Major: "1", Minor: "2", Patch: "0"}, "1.2": {Major: "1", Minor: "2", Patch: "0"},
				"2.1.dev1": {Major: "2", Minor: "1", Patch: "0"}, "2.1": {Major: "2", Minor: "1", Patch: "0"},
			},
			// pip's reading of a Requires-Dist specifier set (R-PYPI-023): a pre-release only where an inclusive clause names one.
			Ranges: []formattest.RangeCase{
				{Range: ">=1.0,<2", Version: "1.2", Want: formats.RangeHolds},
				{Range: ">=1.0,<2", Version: "2.1", Want: formats.RangeOutside},
				{Range: "=>1.0", Version: "1.2", Want: formats.RangeUnknown},
				{Range: ">=2", Version: "2.1.dev1", Want: formats.RangeOutside},
				{Range: ">=2.1.dev0", Version: "2.1.dev1", Want: formats.RangeHolds},
				{Range: "", Version: "1.2", Want: formats.RangeHolds},
				{Range: "", Version: "1.2rc1", Want: formats.RangeOutside},
				{Range: "@ https://files.example/six-1.17.0.tar.gz", Version: "1.2", Want: formats.RangeUnknown},
			},
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := wheel("six", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-PYPI-013",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-PYPI-017",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a project's description is metadata of its version",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of pip, uv, Poetry and Twine are R-PYPI-020's",
		},
	}
}

// TestR_PYPI_001_Conformance runs the conformance kit over the format (R-PYPI-001, R-ARCH-010): the routes and their examples, the
// error shape, the content headers, the crafted archives of check 6, the package rows of an upload and a removal, the view.
// Milliseconds to a second; distribution files of a few hundred bytes.
func TestR_PYPI_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
