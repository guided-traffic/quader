package hex

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-HEX-001, R-HEX-002): a publish goes through the API's route into the
// in-memory twin of the data port and is read back through the registry, the tarball's route and the package's information; the
// documentation, the retirement, the revert and the copy run beside it. The checks of the remote and the virtual class are skipped until
// their packages join.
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
	return formattest.Fixture{
		Host: hostOptions,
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
			NoVersionLine:  "the version line of the cleanup rules is R-HEX-024's (package HEX-11)",
			NoDependencies: "a release's dependencies are read for the screens with the view data (R-HEX-024, package HEX-11)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := seedRelease("acme_tiny", v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-HEX-016 (package HEX-8)",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-HEX-019 (package HEX-10)",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a package's documentation is a tarball, stored and not rendered (R-HEX-013, H-4458)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of Mix and rebar3 are R-HEX-022's (package HEX-12)",
		},
	}
}

// TestR_HEX_001_Conformance runs the conformance kit over the format (R-HEX-001, R-HEX-002, R-HEX-026, R-ARCH-010): the routes and their
// examples, the error shapes, the crafted archives, the package rows of a publish, the Bastion's checks, the signature declaration, the
// view. About a second; tarballs of a few hundred bytes built by the test, the crafted ones a few kilobytes that expand.
func TestR_HEX_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
