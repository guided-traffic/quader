package apk

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit over the local class (R-APK-001, R-APK-002): an upload goes through the PUT route into the
// in-memory twin of the data port and is read back through the GET route; a delete, the trash and its restore move the rows
// (R-APK-014). The indexes and the keys answer 404 until package APK-3 builds them; the checks of the remote and the virtual class are
// skipped until their packages join.
func conformance() formattest.Fixture {
	const lib, dir = "libfoo", "v3.25/main/x86_64"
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
	// remove removes files as the item store does, for a reason: "delete", "trash" (R-APK-014).
	remove := func(reason string, paths ...string) func(context.Context, *formattest.Host) error {
		return func(ctx context.Context, h *formattest.Host) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, paths[0], nil)
			if err != nil {
				return err
			}
			return h.Remove(ctx, rq, reason, paths...)
		}
	}
	file := func(v string) string { return dir + "/" + FileName(lib, v) }
	held := seed(uploaded(dir, lib, "1.0-r0", "x86_64"), uploaded(dir, lib, "1.1-r0", "x86_64"))
	versions := []string{"0.9-r0", "1.0_rc1-r0", "1.0-r0", "1.0-r1", "1.0_p1-r0", "1.1-r0"}
	return formattest.Fixture{
		Host: hostOptions,
		Rejects: []string{
			"v3.25//x86_64/libfoo-1.0-r0.apk", "-/x86_64/libfoo-1.0-r0.apk", "libfoo-1.0-r0.apk", "x86_64/../libfoo-1.0-r0.apk",
			"a/b/c/d/e/f/g/x86_64/libfoo-1.0-r0.apk", strings.Repeat("a", 65) + "/x86_64/libfoo-1.0-r0.apk", "-/keys/x/y",
			"v3.25/main/x86_64/libfoo-1.0-r0.tar.gz", "v3.25/main/x86_64/", ".x/x86_64/APKINDEX.tar.gz",
		},
		Paths: []formattest.PathCase{
			{Path: file("1.0-r0"), Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0-r0"}},
			{Path: "x86_64/" + FileName(lib, "1.0-r0"), Want: formats.PathInfo{Kind: formats.Content, Package: lib, Version: "1.0-r0"}},
			{Path: "releases/25.12.0/packages/aarch64_generic/base/464xlat-13.apk", Want: formats.PathInfo{Kind: formats.Content, Package: "464xlat", Version: "13"}},
			{Path: dir + "/libfoo.apk", Want: formats.PathInfo{Kind: formats.Content}},
			{Path: dir + "/" + IndexV2, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: dir + "/" + IndexV3, Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "-/keys/", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: "-/keys/quader-0123abcd.rsa.pub", Want: formats.PathInfo{Kind: formats.PathComputed}},
			{Path: dir + "/notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{lib}},
			{Spellings: []string{"py3-requests"}},
			{Spellings: []string{"g++"}},
			{Spellings: []string{"Font-DejaVu"}},
		},
		OtherPackage: &formattest.OtherPackage{Name: "tool", Seed: uploaded(dir, "tool", "2.0-r0", "x86_64")},
		Inspect:      formattest.InspectTarGz(file("1.0-r0"), ".PKGINFO"),
		Content: []formattest.ContentCase{
			{Name: "a package file", Path: file("1.0-r0"), Seed: held},
			{Name: "a package file, HEAD", Method: http.MethodHead, Path: file("1.0-r0"), Seed: held},
			{Name: "a package file the repository does not hold", Path: file("9.0-r0"), Seed: held, Status: http.StatusNotFound},
			{Name: "a directory's v2 index", Path: dir + "/" + IndexV2, Seed: held, Status: http.StatusNotFound},
			{Name: "the key list", Path: "-/keys/", Seed: held, Status: http.StatusNotFound},
			{Name: "a key", Path: "-/keys/quader-0123abcd.rsa.pub", Seed: held, Status: http.StatusNotFound},
		},
		NoContent: map[string]string{
			routeIndexGet: "the indexes are built by R-APK-006 to R-APK-009 (package APK-3); until then every index answers 404",
			routeKeysList: "the repository's key is R-APK-010's and R-APK-011's (package APK-3); until then the key list answers 404 apk_no_keys",
			routeKeysGet:  "the repository's key is R-APK-010's and R-APK-011's (package APK-3); until then a key answers 404 apk_no_keys",
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first version (OnCommit)", Package: lib, Do: do(uploaded(dir, lib, "1.0-r0", "x86_64"))},
			{Name: "a second version (OnCommit)", Package: lib, Seed: uploaded(dir, lib, "1.0-r0", "x86_64"), Do: do(uploaded(dir, lib, "1.1-r0", "x86_64"))},
			{
				Name: "a version's file of another architecture (OnCommit)", Package: lib, Seed: uploaded(dir, lib, "1.0-r0", "x86_64"),
				Do: do(uploaded("v3.25/main/aarch64", lib, "1.0-r0", "aarch64")),
			},
			{Name: "the deletion of a version (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("delete", file("1.0-r0"))},
			{Name: "a version to the trash (OnItemsRemoved)", Package: lib, Seed: held, Do: remove("trash", file("1.1-r0"))},
			{
				Name: "the restore of a version from the trash (OnItemsRestored)", Package: lib,
				Seed: seed(held, func(h *formattest.Host) error { return remove("trash", file("1.0-r0"))(context.Background(), h) }),
				Do:   func(ctx context.Context, h *formattest.Host) error { return h.Restore(ctx, nil, file("1.0-r0")) },
			},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: lib,
			NoPrereleases:  "apk installs the highest version an index lists, a _rc or _alpha one included (formats/alpine.md Q-APK-28)",
			NoVersionLine:  "the version line of the cleanup rules comes with the package screens' details (R-APK-022, package APK-8)",
			NoDependencies: "a package's dependencies are not read for the screens yet (R-APK-022, package APK-8)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := uploaded(dir, lib, v, "x86_64")(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-APK-015 (package APK-4)",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-APK-018 (package APK-5)",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a package's description is shown as the version's facts (R-APK-022)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of apk are R-APK-021's (package APK-8)",
		},
	}
}

// TestR_APK_001_R_APK_026_Conformance runs the conformance kit over the format (R-APK-001, R-ARCH-010): the routes and their examples, the
// error shape, the crafted packages of check 6, the package rows of an upload, the view. Milliseconds to a second; packages of a few
// hundred bytes.
func TestR_APK_001_R_APK_026_Conformance(t *testing.T) {
	formattest.Run(t, New(), conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
