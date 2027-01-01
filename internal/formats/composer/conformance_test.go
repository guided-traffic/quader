package composer

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the classes local and remote (R-COMPOSER-001, R-COMPOSER-002): an upload goes through its
// route into the in-memory twin of the data port and is read back through the package's documents and the archive; a removal, a restore
// and a copy keep the rows in step (R-COMPOSER-013); a remote's documents and archives are read over a fake upstream
// (remoteConformance); the README in the archive is wiki content (R-COMPOSER-025, R-AUTHZ-034); a virtual's document is merged from
// a local's part and a remote's document (mergeFixture).
func conformance() formattest.Fixture {
	hello := composertest.Spec{Name: "acme/hello", Description: "Says hello.", Readme: readmeSample}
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
	fx := formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"packages.json/x", "p2/acme.json", "p2/acme/hello.txt", "p2/Acme/Hello.json", "p2/acme/hello/x.json", "acme/hello/1.0.0.tar",
			"acme/hello.zip", "acme/hello/.zip", "acme/he%20llo/1.0.0.zip", "-acme/hello/1.0.0.zip", "acme/hello/x/1.0.0.zip",
			"dist/acme/hello/1.0.0/1.0.0.rar", "dist/acme/hello/1.0.0/.zip", "dist/acme/hello/1.0.0/-x.zip", "dist/Acme/hello/1.0.0/x.zip",
			"dist/acme/hello/-1/x.zip", "dist/acme/hello/x.zip", "api/security-advisories/x",
		},
		Paths: []formattest.PathCase{
			{Path: "acme/hello/1.0.0.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/hello", Version: "1.0.0"}},
			{Path: "acme/hello/v2.0.0-RC1.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/hello", Version: "v2.0.0-RC1"}},
			{Path: "p2/acme/hello.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/hello"}},
			{Path: "p2/acme/hello~dev.json", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme/hello"}},
			{Path: FileRoot, Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: pathAdvisories, Want: formats.PathInfo{Kind: formats.PathVolatile}},
			{Path: "dist/acme/hello/1.0.0/0a1b.zip", Want: formats.PathInfo{Kind: formats.Content, Package: "acme/hello", Version: "1.0.0"}},
			{Path: "notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: UpstreamDiscoveryPath, Want: formats.PathInfo{Kind: formats.PathMetadata}},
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
			{Name: "an archive", Path: "acme/hello/1.0.0.zip", Seed: held, WikiInArtifact: "the README inside the archive is the archive's"},
			{Name: "an archive, HEAD", Method: http.MethodHead, Path: "acme/hello/1.0.0.zip", Seed: held},
			{Name: "an archive the repository does not hold", Path: "acme/hello/9.0.0.zip", Seed: held, Status: http.StatusNotFound},
			{Name: "a remote's archive in a local repository", Path: "dist/acme/hello/1.0.0/0a1b.zip", Seed: held, Status: http.StatusNotFound},
			{Name: "the advisories", Method: http.MethodPost, Path: pathAdvisories, Body: []byte("packages[]=acme/hello"), Status: http.StatusNotFound},
			{Name: "the advisories, GET", Path: pathAdvisories + "?packages[]=acme/hello", Status: http.StatusNotFound},
		},
		NoContent: map[string]string{
			routeDist: "a remote's archive: the kit's fake upstream answers it without the admission of Host.Serve, so the answers are " +
				"covered against a remote engine and the counting stub in test/integration/composerremote (formats/composer.md R-COMPOSER-016)",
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
		WikiSamples: []string{readmeSample},
		Exposure: &formattest.ExposureFixture{
			// A constraint of R-COMPOSER-004 as composer's solver reads it, a pre-release in its release's range: the rule's prereleases
			// decides a pre-release (R-COMPOSER-027).
			Ranges: []formattest.ExposureRange{
				{Range: ">=1.0 <2.0", In: []string{"1.0.0", "v1.0.1", "1.9.9", "1.0.0-RC1"}, Out: []string{"2.0.0.0", "0.1.0", "2.0.0-beta1"}},
				{Range: "~1.0.0", In: []string{"1.0.0-alpha1", "1.0.0", "v1.0.1"}, Out: []string{"1.1.0", "2.0.0.0"}},
				{Range: "~0.1.0 || ^2.0", In: []string{"0.1.0", "2.0.0.0"}, Out: []string{"1.0.0", "0.2.0"}},
			},
			Refused: []string{"", "  ", ">=", "1.0 <<2", ">=1.0 " + strings.Repeat("<9.9.9 ", 40)},
			// Check 35 (R-COMPOSER-027): the package's document of releases, with the newest hidden.
			Documents: []string{"p2/acme/hello.json"},
			Hidden:    "2.0.0.0",
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme/hello", Prereleases: []string{"1.0.0-alpha1", "1.0.0-beta.2", "1.0.0-RC1"},
			// One line for every numbered version, the first three numbers of the normalized version, a pre-release in its release's; a dev
			// branch is a line of its own (R-COMPOSER-026).
			Lines: map[string]formattest.Line{
				"0.1.0": {Major: "0", Minor: "1", Patch: "0"}, "1.0.0-alpha1": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.0-beta.2": {Major: "1", Minor: "0", Patch: "0"}, "1.0.0-RC1": {Major: "1", Minor: "0", Patch: "0"},
				"1.0.0": {Major: "1", Minor: "0", Patch: "0"}, "v1.0.1": {Major: "1", Minor: "0", Patch: "1"},
				"2.0.0.0": {Major: "2", Minor: "0", Patch: "0"},
			},
			// A constraint as composer's solver reads it (R-COMPOSER-004): a caret and a tilde by their next significant release, an
			// "or" of ranges; a pre-release in the range of its release, whose stability composer judges apart.
			Ranges: []formattest.RangeCase{
				{Range: "^1.2", Version: "1.9.0", Want: formats.RangeHolds},
				{Range: "^1.2", Version: "2.0.0", Want: formats.RangeOutside},
				{Range: "~1.2.0", Version: "1.2.9", Want: formats.RangeHolds},
				{Range: "~1.2.0", Version: "1.3.0", Want: formats.RangeOutside},
				{Range: ">=1.0 <1.5 || ^2.0", Version: "2.3.0", Want: formats.RangeHolds},
				{Range: ">=1.0 <1.5 || ^2.0", Version: "1.5.0", Want: formats.RangeOutside},
				{Range: "^1.0", Version: "1.1.0-RC1", Want: formats.RangeHolds},
				{Range: "<1.0", Version: "1.0.0-RC1", Want: formats.RangeOutside},
				{Range: "", Version: "1.0.0", Want: formats.RangeUnknown},
				{Range: ">=", Version: "1.0.0", Want: formats.RangeUnknown},
				{Range: "^1.0", Version: "not-a-version", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := stored(hello, v)(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Merge:       mergeFixture(),
		OptionNames: optionNames(),
	}
	remoteConformance(&fx)
	return fx
}

// readmeSample is the README of the fixture's package: wiki content, so check 15 looks for it in every answer to a caller who may not
// read the wiki.
const readmeSample = "Hello greets the world from its README."

// TestR_COMPOSER_001_Conformance runs the conformance kit over the format (R-COMPOSER-001, R-COMPOSER-002, R-ARCH-010): the routes and
// their examples, the error shape, the crafted zips of check 6, the package rows of an upload, the documents for every caller, the
// Bastion's checks, the view. About a second; archives of a few hundred bytes.
func TestR_COMPOSER_001_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// TestR_STOR_022_VersionsOfOneMomentCarryOneTimeInTheDocument: what the kit's check 36 compares is stored at the Host's clock, the format's
// rows included. Two versions stored in one second differ in no time, so the minified document names it once (R-COMPOSER-005); with a twin
// on the wall clock it named it twice whenever a second began between the two. A few milliseconds, two archives of a few hundred bytes.
func TestR_STOR_022_VersionsOfOneMomentCarryOneTimeInTheDocument(t *testing.T) {
	o := hostOptions()
	o.Now = func() time.Time { return time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC) }
	h := formattest.NewHost(New(), o)
	hello := composertest.Spec{Name: "acme/hello"}
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if err := stored(hello, v)(h); err != nil {
			t.Fatal(err)
		}
	}
	r, err := send(h, http.MethodGet, "p2/acme/hello.json", nil)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("the document: %v %d", err, r.Code)
	}
	const at = `"time":"2026-01-02T03:04:05+00:00"`
	if doc := r.Body.String(); strings.Count(doc, at) != 1 || strings.Count(doc, `"time":`) != 1 {
		t.Fatalf("the document of two versions stored at one moment names another time, or it twice: %s", doc)
	}
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
