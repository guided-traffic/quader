package pypi

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/repository"
)

const (
	sixWheel = "six-1.17.0-py3-none-any.whl"
	sixSdist = "six-1.17.0.tar.gz"
)

// conformance is the fixture of the kit over the local class (R-PYPI-001, R-PYPI-002): an upload goes through the upload route into the
// in-memory twin of the data port, the pages of the simple index are computed from it (R-PYPI-006), and the yank of check 9 is the
// format's (R-PYPI-012); the remote class's fixtures are in remote_conformance_test.go, the virtual class's merge in virtual_test.go.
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
	// The core metadata a wheel carries, and serves apart (PEP 658), holds the long description as the artifact's (H-880).
	const inArtifact = "the core metadata of a wheel holds the long description as the artifact's"
	versions := []string{"1.1", "1.2rc1", "1.2", "2.1.dev1", "2.1"}
	trashed := seed(six, func(h *formattest.Host) error {
		return h.Remove(context.Background(), nil, "trash", FilePath("six", sixWheel))
	})
	return formattest.Fixture{
		Reread: rereadFixture(),                                                   // check 39
		Forms:  map[string][]string{"Accept": {index.MediaJSON, index.MediaHTML}}, // check 12: the two types of a page
		Host: func() formattest.HostOptions {
			// The members of the merge cases, so that a virtual repository's page is read per member as in production (R-PYPI-018).
			o := hostOptions()
			o.Members = []repository.Repository{repoOf(vLocal), repoOf(vRemote), repoOf(vMirror)}
			// The host's check of attestations passes every one of a GitHub job's upload (R-PYPI-026; attestations_test.go).
			o.Verdicts = &formattest.Attestations{Publisher: []byte(ghPublisher)}
			return o
		},
		Rejects: []string{
			"simple/six//", "simple/-six/", "packages/six/seven-1.0.tar.gz", "packages/Six/six-1.0.tar.gz", "packages/six/six-1.0.egg",
			"packages/six/six-1.0.tar.gz.metadata", "packages/six/sub/six-1.0.tar.gz", "pypi/six/json", "simple/six/extra",
		},
		Paths: []formattest.PathCase{
			{Path: FilePath("six", sixWheel), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
			{Path: FilePath("six", sixSdist), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
			{Path: MetadataPath("six", sixWheel), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
			{Path: ProvenancePath("six", sixSdist), Want: formats.PathInfo{Kind: formats.Content, Package: "six", Version: "1.17"}},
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
		// Check 36: a version's wheel with its core metadata and provenance and its sdist; a file name takes no other bytes (R-PYPI-012).
		Again: &formattest.AgainFixture{
			First: func(h *formattest.Host) error {
				if err := attestedSix(h); err != nil {
					return err
				}
				return sdist("six", "1.17.0")(h)
			},
			Second: uploadFile("six", "1.17.0", sixWheel, wheelOf("six", "1.17.0", "other bytes")),
		},
		OtherPackage: &formattest.OtherPackage{Name: "seven", Seed: wheel("seven", "1.0")},
		Inspect: append(
			formattest.InspectZip(FilePath("six", sixWheel), "six-1.17.0.dist-info/METADATA"),
			formattest.InspectTarGz(FilePath("six", sixSdist), "six-1.17.0/PKG-INFO")...,
		),
		// A release's long description is wiki content (R-PYPI-021, R-AUTHZ-034): the version's README and hasReadme, never a page of the
		// simple index. A file and its core metadata hold it as the artifact's (H-880).
		WikiSamples: []string{readmeSample},
		Content: []formattest.ContentCase{
			{Name: "a wheel", Path: "packages/six/" + sixWheel, Seed: six},
			{Name: "a wheel, HEAD", Method: http.MethodHead, Path: "packages/six/" + sixWheel, Seed: six},
			{Name: "an sdist", Path: "packages/six/" + sixSdist, Seed: six},
			{Name: "a wheel's core metadata", Path: "packages/six/" + sixWheel + ".metadata", Seed: six, WikiInArtifact: inArtifact},
			{Name: "a file's provenance", Path: "packages/six/" + sixWheel + ".provenance", Seed: attestedSix},
			{Name: "a file without provenance", Path: "packages/six/" + sixSdist + ".provenance", Seed: six, Status: http.StatusNotFound},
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
		// The attestations (R-PYPI-027, R-SIG-063): attestations_test.go.
		Signatures: signatureCases(),
		GateCases:  gateCases(),
		// A release of a wheel with its core metadata and an sdist: the copy takes both files and the companion (R-PYPI-012).
		Copy: &formattest.CopyFixture{Package: "six", Version: "1.17", Seed: six},
		// The version check 9 yanks, changes the reason of and unyanks (R-PYPI-012, R-API-085).
		Yank: &formattest.YankFixture{Package: "six", Version: "1.17.0", Absent: "9.9", Seed: six},
		// The names the setup snippets and the guide spell although they read like a credential (check 8, setup.go).
		OptionNames: optionNames(),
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
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := wheel("six", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		// The remote class (R-PYPI-013 to R-PYPI-015): remote_conformance_test.go.
		Remote:    remoteFixture(),
		Catalogue: catalogueFixture(),
		Delivery:  remoteDelivery(),
		Probes:    remoteProbes(),
		// The virtual class (R-PYPI-017): virtual_test.go.
		Merge: mergeFixture(),
	}
}

// TestR_PYPI_001_R_PYPI_024_Conformance runs the conformance kit over the format (R-PYPI-001, R-ARCH-010): the routes and their examples,
// the error shape, the content headers, the crafted archives of check 6, the package rows of an upload and a removal, the view.
// Milliseconds to a second; distribution files of a few hundred bytes.
func TestR_PYPI_001_R_PYPI_024_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
