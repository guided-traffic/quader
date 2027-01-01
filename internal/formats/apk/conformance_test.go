package apk

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// conformance is the fixture of the kit (R-APK-001, R-APK-002, R-APK-015): an upload goes through the PUT route into the in-memory
// twin of the data port and is read back through the GET route; a delete, the trash and its restore move the rows (R-APK-014). The
// remote passes its upstream's signed indexes and packages through, decided by the rows of the stored indexes (R-APK-015); the virtual
// class merges in its own handlers, so the core's merge check has nothing to ask (merge_test.go, R-APK-018).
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
	const upstream = "https://apk.upstream.test"
	kept, refused, dev := newRemotePkg(lib, "1.0-r0", "x86_64"), newRemotePkg(lib, "2.0-r0", "x86_64"), newRemotePkg(lib+"-dev", "1.0-r0", "x86_64")
	ix2, ix3 := indexV2("x86_64", upstreamKey(), kept, refused, dev), indexV3(upstreamKey(), kept, refused, dev)
	stocked := func(h *formattest.Host) error {
		if err := listed(h, dir, kept, refused, dev); err != nil {
			return err
		}
		bound(h)
		return nil
	}
	held := seed(uploaded(dir, lib, "1.0-r0", "x86_64"), uploaded(dir, lib, "1.1-r0", "x86_64"))
	versions := []string{"0.9-r0", "1.0_rc1-r0", "1.0-r0", "1.0-r1", "1.0_p1-r0", "1.1-r0"}
	return formattest.Fixture{
		Reread: rereadFixture(), // check 39
		NameAnswers: &formattest.NamesFixture{ // check 42
			Seed: func(h *formattest.Host) error { return listed(h, "v3.25/main/x86_64", kept) },
			Query: formats.NameQuery{
				Name: "mine", Path: "v3.25/main/x86_64/mine-1.0-r0.apk", RemoteSettings: json.RawMessage(`{"directories":["v3.25/main/x86_64"],"mirror":{"directories":["v3.25/main/x86_64"]}}`),
			},
			Stored: []string{"v3.25/main/x86_64/" + IndexV2},
		},
		Host:        remoteHost,
		OptionNames: optionNames(),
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
			{Name: "the key list", Path: "-/keys/", Seed: held},
			{Name: "a key", Path: "-/keys/" + testKeyName, Seed: held},
			{Name: "a key the repository does not have", Path: "-/keys/quader-0123abcd.rsa.pub", Seed: held, Status: http.StatusNotFound},
		},
		// A virtual repository serves a file from the member whose index lists it.
		Planned: &formattest.PlannedFixture{Content: []formattest.ContentCase{
			{Name: "a package file its local member's index lists", Path: file("1.0-r0"), Seed: seed(held, indexed(dir))},
			{Name: "a package file its remote member's index lists", Path: file("1.0-r0"), Remote: &formattest.ContentRemote{
				URL: upstream, Document: map[string]any{"apk": keyMember(upstreamKey())}, Upstream: func() *formattest.MemRemote {
					return &formattest.MemRemote{Docs: map[string][]byte{dir + "/" + IndexV2: ix2}, Artifacts: map[string][]byte{file("1.0-r0"): kept.body}}
				},
			}},
		}},
		Signatures: signatureCases(),
		GateCases:  gateCases(held, dir),
		NoContent: map[string]string{
			routeIndexGet: "the indexes are generated items the job apk-index publishes (R-APK-009), which the kit does not run; the integration test apklocal serves them",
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
			NoVersionLine:  "an apk version's leading numbers are the upstream's free text (2024a, a date 20230311): no reliable major and minor (formats/alpine.md Q-APK-57)",
			NoDependencies: "a dependency names a package, a shared object or a command that any package of any repository may provide: no package is its target (formats/alpine.md Q-APK-57)",
			Runs:           runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := uploaded(dir, lib, v, "x86_64")(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Scripts: scriptsFixture(), // check 40
		Remote: &formattest.RemoteFixture{
			Upstream: upstream, Settings: namedMember(upstreamKey(), dir),
			Identity: "an apk upstream's indexes are signed and hold no address: they are passed through byte for byte (R-APK-015)",
			Docs: []formattest.RemoteDoc{
				{Name: "a v2 index", Path: dir + "/" + IndexV2, Body: ix2},
				{Name: "a v3 index", Path: dir + "/" + IndexV3, Body: ix3},
			},
		},
		// The delivery rules of a remote (check 23, R-CUR-004): a package file is decided by the version its stored index lists; the
		// upstream's signed indexes are passed through unchanged, as a Debian remote passes its InRelease (Q-CUR-9).
		Delivery: &formattest.DeliveryFixture{
			Remote: func() *formattest.MemRemote {
				return &formattest.MemRemote{
					Docs:      map[string][]byte{dir + "/" + IndexV2: ix2, dir + "/" + IndexV3: ix3},
					Artifacts: map[string][]byte{file("1.0-r0"): kept.body, file("2.0-r0"): refused.body},
				}
			},
			Upstream: upstream, Package: lib, Refused: "2.0-r0", Kept: "1.0-r0",
			Passthrough: []string{dir + "/" + IndexV2, dir + "/" + IndexV3},
			Artifact:    file("2.0-r0"), KeptArtifact: file("1.0-r0"),
			NoHeld: "a remote serves its upstream's signed indexes unchanged, which Quader cannot change without breaking the upstream's " +
				"signature: a package the upstream dropped stays downloadable by its path; a virtual repository over the remote, whose indexes " +
				"Quader signs, lists only what the delivery rules deliver (R-APK-018)",
			Seed: stocked,
		},
		Exposure: exposureFixture(dir),
		Catalogue: &formattest.CatalogueFixture{Cases: []formattest.CatalogueCase{{
			Name: "a remote with a stored index", Base: upstream + "/", Settings: keyMember(upstreamKey()), Limit: 1,
			Search: lib, Package: lib, Absent: "absent-package",
			Seed: stocked,
		}}},
		Skip: map[formattest.Check]string{
			formattest.CheckMerge: "the core merges no path: the handlers merge a directory's two indexes and sign them with the virtual repository's key (R-APK-018, Q-APK-45)",
			formattest.CheckWiki:  "no wiki content: a package's description is shown as the version's facts (R-APK-022)",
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
