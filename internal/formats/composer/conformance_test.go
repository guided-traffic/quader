package composer

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-COMPOSER-001, R-COMPOSER-002): an upload goes through its route into the
// in-memory twin of the data port and is read back through the package's documents and the archive; a removal, a restore and a copy
// keep the rows in step (R-COMPOSER-013). The class remote joins with package COMPOSER-4, the class virtual with COMPOSER-8, the view's
// facts with COMPOSER-7.
func conformance() formattest.Fixture {
	hello := composertest.Spec{Name: "acme/hello", Description: "Says hello."}
	other := composertest.Spec{Name: "acme/other"}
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
	do := func(fn func(h *formattest.Host) error) func(ctx context.Context, h *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error { return fn(h) }
	}
	held := seed(stored(hello, "1.0.0"), stored(hello, "v1.1.0-beta.1"))
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-COMPOSER-013).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	archive := "acme/hello/1.0.0.zip"
	versions := []string{"0.1.0", "1.0.0-alpha1", "1.0.0-beta.2", "1.0.0-RC1", "1.0.0", "v1.0.1", "2.0.0.0"}
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"packages.json/x", "p2/acme.json", "p2/acme/hello.txt", "p2/Acme/Hello.json", "p2/acme/hello/x.json", "acme/hello/1.0.0.tar",
			"acme/hello.zip", "acme/hello/.zip", "acme/he%20llo/1.0.0.zip", "-acme/hello/1.0.0.zip", "acme/hello/x/1.0.0.zip",
			"dist/acme/hello/1.0.0.rar", "dist/acme/hello/.zip", "dist/acme/hello/-x.zip", "dist/Acme/hello/x.zip", "api/security-advisories/x",
		},
		Paths: []formattest.PathCase{
			{Path: "acme/hello/1.0.0.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/hello", Version: "1.0.0"}},
			{Path: "acme/hello/v2.0.0-RC1.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/hello", Version: "v2.0.0-RC1"}},
			{Path: "p2/acme/hello.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/hello"}},
			{Path: "p2/acme/hello~dev.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/hello"}},
			{Path: FileRoot, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: pathAdvisories, Want: formats.PathInfo{Kind: formats.PathVolatile}},
			{Path: "dist/acme/hello/" + "0a1b.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/hello"}},
			{Path: "notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acme/hello", "Acme/Hello", "ACME/HELLO"}},
			{Spellings: []string{"a/b"}},
			{Spellings: []string{"symfony/polyfill-php80"}},
			{Spellings: []string{"drupal/core_version.x"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "acme/other", Seed: stored(other, "1.0.0")},
		Inspect:      formattest.InspectZip("acme/hello/1.0.0.zip", "composer.json"),
		Content: []formattest.ContentCase{
			{Name: "packages.json", Path: FileRoot},
			{Name: "packages.json, HEAD", Method: http.MethodHead, Path: FileRoot},
			{Name: "a package's document", Path: "p2/acme/hello.json", Seed: held},
			{Name: "a package's document, HEAD", Method: http.MethodHead, Path: "p2/acme/hello.json", Seed: held},
			{Name: "a package's document of dev versions", Path: "p2/acme/hello~dev.json", Seed: held},
			{Name: "the document of a package the repository does not hold", Path: "p2/acme/absent.json", Seed: held, Status: http.StatusNotFound},
			{Name: "an archive", Path: "acme/hello/1.0.0.zip", Seed: held},
			{Name: "an archive, HEAD", Method: http.MethodHead, Path: "acme/hello/1.0.0.zip", Seed: held},
			{Name: "an archive the repository does not hold", Path: "acme/hello/9.0.0.zip", Seed: held, Status: http.StatusNotFound},
			{Name: "a remote's archive in a local repository", Path: "dist/acme/hello/0a1b.zip", Seed: held, Status: http.StatusNotFound},
			{Name: "the advisories", Method: http.MethodPost, Path: pathAdvisories, Body: []byte("packages[]=acme/hello"), Status: http.StatusNotFound},
			{Name: "the advisories, GET", Path: pathAdvisories + "?packages[]=acme/hello", Status: http.StatusNotFound},
		},
		NoContent: map[string]string{
			routeDist:           "a remote's archive: a local repository holds none, and the class remote joins with package COMPOSER-4 (formats/composer.md R-COMPOSER-006)",
			routeAdvisoriesPost: "the advisories answer 404 until package COMPOSER-6 (formats/composer.md R-COMPOSER-021)",
			routeAdvisoriesGet:  "the advisories answer 404 until package COMPOSER-6 (formats/composer.md R-COMPOSER-021)",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: "acme/hello", Do: do(stored(hello, "1.0.0"))},
			{Name: "a second version (OnCommit)", Package: "acme/hello", Seed: stored(hello, "1.0.0"), Do: do(stored(hello, "1.1.0"))},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: "acme/hello", Seed: held, Do: remove("delete", archive)},
			{Name: "a version to the trash (OnItemsRemoved)", Package: "acme/hello", Seed: held, Do: remove("trash", archive)},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: "acme/hello",
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", archive)(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, archive) },
			},
		},
		GateCases: []formattest.GateCase{
			{Name: "an archive is attested and judged by no gate", Seed: held, Path: archive, Want: formats.GateNone, Attested: true},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme/hello", Prereleases: []string{"1.0.0-alpha1", "1.0.0-beta.2", "1.0.0-RC1"},
			NoVersionLine:  "the version line of a Composer version is package COMPOSER-7's (formats/composer.md R-COMPOSER-025)",
			NoDependencies: "the dependencies of a version are package COMPOSER-7's (formats/composer.md R-COMPOSER-026)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := stored(hello, v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "the class remote joins with package COMPOSER-4 (formats/composer.md R-COMPOSER-015)",
			formattest.CheckMerge:           "the class virtual joins with package COMPOSER-8 (formats/composer.md R-COMPOSER-019)",
			formattest.CheckDelivery:        "the class remote joins with package COMPOSER-4 (formats/composer.md R-COMPOSER-015)",
			formattest.CheckUpstreamDeleted: "the class remote joins with package COMPOSER-4 (formats/composer.md R-COMPOSER-017)",
			formattest.CheckCatalogue:       "the upstream catalogue is package COMPOSER-5's (formats/composer.md R-COMPOSER-018)",
			formattest.CheckVersionPlan:     "the mirror is package COMPOSER-5's (formats/composer.md R-COMPOSER-018)",
			formattest.CheckWiki:            "no wiki content until the readme of package COMPOSER-7 (formats/composer.md R-COMPOSER-025)",
			formattest.CheckSetup:           "the setup snippets are package COMPOSER-9's (formats/composer.md R-COMPOSER-024)",
		},
	}
}

// TestR_COMPOSER_001_Conformance runs the conformance kit over the format (R-COMPOSER-001, R-COMPOSER-002, R-ARCH-010): the routes and
// their examples, the error shape, the crafted zips of check 6, the package rows of an upload, the documents for every caller, the
// Bastion's checks, the view. About a second; archives of a few hundred bytes.
func TestR_COMPOSER_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
