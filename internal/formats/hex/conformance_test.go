package hex

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the three classes (R-HEX-001, R-HEX-002): a publish goes through the API's route
// into the in-memory twin of the data port and is read back through the registry, the tarball's route and the package's information; the
// documentation, the retirement, the revert and the copy run beside it. remoteConformance adds the class remote's; the class virtual's
// documents are the format's own (exposedVirtual, virtual_test.go).
func conformance() formattest.Fixture {
	do := func(fn func(h *formattest.Host) error) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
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
	// remove removes files as the item store does, for a reason: "delete", "trash".
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	held := seed(seedRelease("acme_tiny", "0.1.0"), seedRelease("acme_tiny", "0.1.1"))
	versions := []string{"0.1.0", "0.2.0-rc.1", "0.2.0-rc.10", "0.2.0", "1.0.0", "10.0.0"}
	const release = "api/packages/acme_tiny/releases/0.1.0"
	documented := seed(held, seedDocs("acme_tiny", "0.1.0", "<h1>one</h1>"))
	fx := formattest.Fixture{
		Host:        hostOptions,
		OptionNames: optionNames(),
		// The heading of the README hextest packs at the root of contents.tar.gz: the page's README (Q-HEX-121); the tarball holds it
		// compressed, and no other answer names it.
		WikiSamples: []string{"# acme_tiny\n"},
		Rejects: []string{
			"tarballs/jason-1.4.4.tgz", "tarballs/jason.tar", "tarballs/Jason-1.4.4.tar", "tarballs/a-1.0.0.tar", "tarballs/x/y-1.0.0.tar",
			"packages/a", "packages/jason/x", "keys/intermediate", "keys/signing", "repos/acme/packages/x", "api/oauth/token",
			"api/packages/jason/owners", "installs/hex-1.0.csv", "docs/jason-1.4.4.tar", "api/packages/jason/releases/1.0/retire",
		},
		Paths: []formattest.PathCase{
			{Path: "tarballs/acme_tiny-0.1.1.tar", Want: formats.PathInfo{Kind: formats.Content, Package: "acme_tiny", Version: "0.1.1"}},
			{Path: "tarballs/addressBook-0.2.0-rc.1.tar", Want: formats.PathInfo{Kind: formats.Content, Package: "addressBook", Version: "0.2.0-rc.1"}},
			{Path: "docs/acme_tiny-0.1.1.tar.gz", Want: formats.PathInfo{Kind: formats.Content, Package: "acme_tiny", Version: "0.1.1"}},
			{Path: "packages/acme_tiny", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme_tiny"}},
			{Path: "names", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: "versions", Want: formats.PathInfo{Kind: formats.PathMetadata, NameFiltered: true}},
			{Path: "public_key", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "installs/hex-1.x.csv", Want: formats.PathInfo{Kind: formats.PathComputed}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acme_tiny"}},
			{Spellings: []string{"jason"}},
			{Spellings: []string{"addressBook"}},
			{Spellings: []string{"addressbook"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acme_other", Seed: seedRelease("acme_other", "0.1.0")},
		Content: []formattest.ContentCase{
			{Name: "a tarball", Path: "tarballs/acme_tiny-0.1.0.tar", Seed: held},
			{Name: "a tarball, HEAD", Method: http.MethodHead, Path: "tarballs/acme_tiny-0.1.1.tar", Seed: held},
			{Name: "a tarball the repository does not hold", Path: "tarballs/acme_tiny-9.0.0.tar", Seed: held, Status: http.StatusNotFound},
			{Name: "the package", Path: "packages/acme_tiny", Seed: held},
			{Name: "a package the repository does not hold", Path: "packages/acme_other", Seed: held, Status: http.StatusNotFound},
			{Name: "the names", Path: "names", Seed: held},
			{Name: "the versions", Path: "versions", Seed: held},
			{Name: "the public key", Path: "public_key", Seed: held},
			{Name: "the installs file", Path: "installs/hex-1.x.csv", Seed: held},
			{Name: "documentation", Path: "docs/acme_tiny-0.1.0.tar.gz", Seed: documented},
			{Name: "documentation, HEAD", Method: http.MethodHead, Path: "docs/acme_tiny-0.1.0.tar.gz", Seed: documented},
			{Name: "a release without documentation", Path: "docs/acme_tiny-0.1.1.tar.gz", Seed: documented, Status: http.StatusNotFound},
			{Name: "the package's information", Path: "api/packages/acme_tiny", Seed: held},
			{Name: "a release's information", Path: release, Seed: held},
			{Name: "the information of a package the repository does not hold", Path: "api/packages/acme_other", Seed: held, Status: http.StatusNotFound},
			{Name: "the caller", Path: "api/users/me", Seed: held},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first release (OnCommit)", Package: "acme_tiny", Do: do(seedRelease("acme_tiny", "0.1.0"))},
			{Name: "a second release (OnCommit)", Package: "acme_tiny", Seed: seedRelease("acme_tiny", "0.1.0"), Do: do(seedRelease("acme_tiny", "0.1.1"))},
			{
				Name: "a release deleted (OnItemsRemoved)", Package: "acme_tiny", Seed: held,
				Do: remove("delete", TarballPath("acme_tiny", "0.1.0")),
			},
			{
				Name: "a release to the trash (OnItemsRemoved)", Package: "acme_tiny", Seed: held,
				Do: remove("trash", TarballPath("acme_tiny", "0.1.0")),
			},
			{
				Name: "the restore of a release from the trash (OnItemsRestored)", Package: "acme_tiny",
				Seed: seed(held, func(h *formattest.Host) error {
					return remove("trash", TarballPath("acme_tiny", "0.1.0"))(context.Background(), h)
				}),
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, TarballPath("acme_tiny", "0.1.0"))
				},
			},
			{Name: "documentation published", Package: "acme_tiny", Seed: held, Do: do(seedDocs("acme_tiny", "0.1.0", "<h1>one</h1>"))},
			{Name: "documentation replaced", Package: "acme_tiny", Seed: documented, Do: do(seedDocs("acme_tiny", "0.1.0", "<h1>two</h1>"))},
			{Name: "documentation deleted", Package: "acme_tiny", Seed: documented, Do: do(done(http.StatusNoContent, http.MethodDelete, release+"/docs", nil))},
			{Name: "a release retired", Package: "acme_tiny", Seed: held, Do: do(done(http.StatusNoContent, http.MethodPost, release+"/retire", retireBody("security", "a broken build")))},
			{
				Name: "a release unretired", Package: "acme_tiny",
				Seed: seed(held, done(http.StatusNoContent, http.MethodPost, release+"/retire", retireBody("other", ""))),
				Do:   do(done(http.StatusNoContent, http.MethodDelete, release+"/retire", nil)),
			},
			{Name: "a release reverted", Package: "acme_tiny", Seed: documented, Do: do(done(http.StatusNoContent, http.MethodDelete, release, nil))},
		},
		Yank: &formattest.YankFixture{Package: "acme_tiny", Version: "0.1.0", Absent: "9.0.0", Seed: held},
		// The copy takes a release with its documentation (R-HEX-014).
		Copy: &formattest.CopyFixture{Package: "acme_tiny", Version: "0.1.0", Seed: documented},
		// A tarball is a plain tar; the crafted tar.gz inputs are refused as no tarball, the entries of contents.tar.gz within its bounds.
		Inspect: formattest.InspectTarGz(TarballPath("acme_tiny", "0.1.0"), "metadata.config"),
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme_tiny", Prereleases: []string{"0.2.0-rc.1", "0.2.0-rc.10"},
			// The order takes a pre-release of any length, as Elixir does; a remote's registry holds a version to 128 bytes, a publish to
			// hexver.CheckRelease.
			LongestVersion: "0.0.0-" + strings.Repeat("1.", 60) + "1a",
			// The three numbers, a pre-release in its release's line (R-HEX-024).
			Lines: map[string]formattest.Line{
				"0.1.0": {Major: "0", Minor: "1", Patch: "0"}, "0.2.0-rc.1": {Major: "0", Minor: "2", Patch: "0"},
				"0.2.0-rc.10": {Major: "0", Minor: "2", Patch: "0"}, "0.2.0": {Major: "0", Minor: "2", Patch: "0"},
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "10.0.0": {Major: "10", Minor: "0", Patch: "0"},
			},
			// A requirement by the order alone, as Mix's solver reads it (Q-HEX-80): a pre-release within the bounds is a candidate, one of
			// the bound ~> leaves out is not; "" any version, what Hex does not read unknown.
			Ranges: []formattest.RangeCase{
				{Range: "~> 1.4", Version: "1.9.0", Want: formats.RangeHolds},
				{Range: "~> 1.4", Version: "2.0.0", Want: formats.RangeOutside},
				{Range: "~> 1.4", Version: "1.5.0-rc.1", Want: formats.RangeHolds},
				{Range: "~> 1.4", Version: "1.4.0-rc.1", Want: formats.RangeOutside},
				{Range: "~> 1.4", Version: "2.0.0-rc.1", Want: formats.RangeOutside},
				{Range: ">= 1.0.0 and < 2.0.0 or ~> 3.0", Version: "3.2.0", Want: formats.RangeHolds},
				{Range: ">= 1.0.0 and < 2.0.0 or ~> 3.0", Version: "2.5.0", Want: formats.RangeOutside},
				{Range: ">= 1.0.0 and < 2.0.0 or ~> 3.0", Version: "2.0.0-rc.1", Want: formats.RangeHolds},
				{Range: "", Version: "0.1.0", Want: formats.RangeHolds},
				{Range: "^1.0", Version: "1.0.0", Want: formats.RangeUnknown},
				{Range: "~> 1.0", Version: "latest", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := seedRelease("acme_tiny", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		// An endpoint's range is a requirement read by the order alone (Q-HEX-80); every registry resource and the package's information
		// name what the rule leaves (R-HEX-025).
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: "~> 0.1", In: []string{"0.1.0", "0.2.0", "0.2.0-rc.1"}, Out: []string{"1.0.0", "1.0.0-rc.1", "10.0.0"}},
				{Range: ">= 0.2.0 and < 1.0.0 or == 10.0.0", In: []string{"0.2.0", "10.0.0"}, Out: []string{"0.1.0", "0.2.0-rc.1", "1.0.0"}},
			},
			Refused:   []string{"", " ", "~>", "1.0", "^1.0.0", "!= 1.0.0", ">= 1.0.0, < 2.0.0", "~> 1.0" + strings.Repeat(" or ~> 1.0", 30)},
			Documents: []string{"packages/acme_tiny", "versions", "api/packages/acme_tiny"},
			Hidden:    "10.0.0",
			Reach:     reach,
			Virtual:   exposedVirtual(),
		},
		NoLocalDocument: "the virtual handlers take each release from one member's rows at each request and never ask Resolver.Metadata (R-HEX-019)",
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the core merges no path of the format: its own handlers take each release from one member (R-HEX-019, virtual_test.go)",
		},
	}
	remoteConformance(&fx)
	return fx
}

// reach reads the versions a document of check 35 names: a registry resource is gzipped, its payload holds them as text; the package's
// information holds them as text itself.
func reach(p string, doc []byte, _ func(string) (*formattest.Response, error)) (string, error) {
	if strings.HasPrefix(p, "api/") {
		return string(doc), nil
	}
	z, err := gzip.NewReader(bytes.NewReader(doc))
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(z, maxRendered))
	return string(b), err
}

// TestR_HEX_001_Conformance runs the conformance kit over the format (R-HEX-001, R-HEX-002, R-HEX-026, R-ARCH-010): the routes and their
// examples, the error shapes, the crafted archives, the package rows of a publish, the Bastion's checks, the signature declaration, the
// view. About a second; tarballs of a few hundred bytes built by the test, the crafted ones a few kilobytes that expand.
func TestR_HEX_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
