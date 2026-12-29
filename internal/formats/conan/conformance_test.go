package conan

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/pkgsign"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
)

// conformance is the fixture of the kit over the classes local, remote and virtual (R-CONAN-001, R-CONAN-002; the remote's in
// remote_conformance_test.go, the virtual's merges in virtual_test.go): recipes and binaries go through the upload into the in-memory twin
// of the data port, are read back, removed, restored and copied.
func conformance() formattest.Fixture {
	recipe := conantest.Recipe("acme-core/1.0.0", "one")
	newer := conantest.Recipe("acme-core/1.0.0", "two")
	binary := conantest.Binary(recipe, "Linux", "one")
	held := uploaded(recipe, binary)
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
	metadata := func(h *formattest.Host) error {
		return uploaded(recipe.Just("metadata/build.log", []byte("ok\n")))(h)
	}
	ref := "v2/conans/acme-core/1.0.0/_/_"
	versions := []string{"1.2", "1.2.3-rc.1", "1.2.3", "1.2.3@acme", "1.2.3@acme/stable", "1.2.10", "1.10"}
	noContent := map[string]string{}
	login := "the kit's caller is anonymous and sends no credentials: TestR_CONAN_008_Login serves the route"
	noContent[routeAuthenticate], noContent[routeCheckLogin] = login, login
	signed := seed(held, func(h *formattest.Host) error { return uploaded(recipe.Just(pkgsign.File, pluginSignatures))(h) })
	deleted := func(p string) func(context.Context, *formattest.Host) error {
		return func(_ context.Context, h *formattest.Host) error {
			res, err := send(h, http.MethodDelete, p, nil)
			if err == nil && res.Code != http.StatusOK {
				err = fmt.Errorf("DELETE %s: %d %s", p, res.Code, res.Body.String())
			}
			return err
		}
	}
	fx := formattest.Fixture{
		OptionNames: optionNames(),
		Host:        hostOptions,
		Rejects: []string{
			"v1", "v2", "v1/conans/zlib/1.3.1/_/_", "v1/ping/x", "v2/ping", "v2/users", "v2/conans", "v2/conans/zlib/1.3.1/_/_",
			"v2/conans/zlib/1.3.1/latest", ref + "/revisions/ABC/files", ref + "/revisions/" + strings.ToUpper(recipe.RRev) + "/files",
			ref + "/revisions/" + recipe.RRev + "/packages/" + recipe.RRev + "/latest",
			ref + "/revisions/" + recipe.RRev + "/packages/" + binary.PkgID + "/revisions/" + binary.PkgID + "/files",
			ref + "/revisions/" + recipe.RRev + "/export/conanfile.py", recipe.Stored("conanfile.py"),
		},
		Paths: []formattest.PathCase{
			{Path: recipe.Stored("conanfile.py"), Want: formats.PathInfo{Kind: formats.Content, Package: "acme-core", Version: "1.0.0"}},
			{Path: binary.Stored("conan_package.tgz"), Want: formats.PathInfo{Kind: formats.Content, Package: "acme-core", Version: "1.0.0"}},
			{Path: recipe.Stored("metadata/build.log"), Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme-core", Version: "1.0.0"}},
			{
				Path: strings.Replace(recipe.Stored("conanfile.py"), "/_/_/", "/acme/stable/", 1),
				Want: formats.PathInfo{Kind: formats.Content, Package: "acme-core", Version: "1.0.0@acme/stable"},
			},
			{Path: ref + "/latest", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme-core", Version: "1.0.0"}},
			{Path: pathSearch, Want: formats.PathInfo{Kind: formats.PathVolatile, NameFiltered: true}},
			{Path: "v2/conans/search/acme-core", Want: formats.PathInfo{Kind: formats.PathMetadata, Package: "acme-core"}},
			{Path: recipe.Stored("notes.txt"), Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "v1/ping", Want: formats.PathInfo{Kind: formats.PathMetadata}},
			{Path: "notes.txt", Want: formats.PathInfo{Kind: formats.PathMetadata}},
		},
		Names: []formattest.NameCase{
			{Spellings: []string{"acme-core"}},
			{Spellings: []string{"acme_core"}},
			{Spellings: []string{"7zip"}},
			{Spellings: []string{"acme.core+x"}},
		},
		// Check 36: a reference with its binary, uploaded again as another recipe revision (R-CONAN-015).
		Again:        &formattest.AgainFixture{First: held, Second: uploaded(newer)},
		OtherPackage: &formattest.OtherPackage{Name: "acme-other", Seed: uploaded(conantest.Recipe("acme-other/0.1.0", "one"))},
		Inspect:      inspectCases(recipe, binary),
		Content: []formattest.ContentCase{
			{Name: "the ping", Path: pathPing},
			{Name: "the name of an anonymous caller", Path: pathCheckLogin, Status: http.StatusUnauthorized},
			{Name: "a login without credentials", Path: pathAuthenticate, Status: http.StatusUnauthorized},
			{Name: "the recipe search", Path: pathSearch + "?q=acme-core/*", Seed: held},
			{Name: "the latest recipe revision", Path: ref + "/latest", Seed: held},
			{Name: "the latest recipe revision, HEAD", Method: http.MethodHead, Path: ref + "/latest", Seed: held},
			{Name: "the recipe revisions", Path: ref + "/revisions", Seed: held},
			{Name: "the binaries of a reference", Path: ref + "/search", Seed: held},
			{Name: "the files of a recipe revision", Path: recipe.Dir() + "/files", Seed: held},
			{Name: "a file of a recipe revision", Path: recipe.Path("conanfile.py"), Seed: held},
			{Name: "a metadata file", Path: recipe.Path("metadata/build.log"), Seed: seed(held, metadata)},
			{Name: "the binaries of a recipe revision", Path: recipe.Dir() + "/search", Seed: held},
			{Name: "the latest package revision", Path: recipe.Dir() + "/packages/" + binary.PkgID + "/latest", Seed: held},
			{Name: "the package revisions", Path: recipe.Dir() + "/packages/" + binary.PkgID + "/revisions", Seed: held},
			{Name: "the files of a package revision", Path: binary.Dir() + "/files", Seed: held},
			{Name: "a file of a package revision", Path: binary.Path("conan_package.tgz"), Seed: held},
			{Name: "a reference the repository does not hold", Path: "v2/conans/acme-none/1.0.0/_/_/latest", Seed: held, Status: http.StatusNotFound},
		},
		Changes: []formattest.ChangeCase{
			{Name: "a first recipe revision (OnCommit)", Package: "acme-core", Seed: started(recipe), Do: do(uploaded(only(recipe, "conanmanifest.txt")))},
			{Name: "a second recipe revision (OnCommit)", Package: "acme-core", Seed: seed(held, started(newer)), Do: do(uploaded(only(newer, "conanmanifest.txt")))},
			{
				Name: "a binary (OnCommit)", Package: "acme-core", Seed: seed(uploaded(recipe), started(binary)),
				Do: do(uploaded(only(binary, "conanmanifest.txt"))),
			},
			{Name: "a metadata file (OnCommit)", Package: "acme-core", Seed: held, Do: do(metadata)},
			{Name: "conan remove of a version's last recipe revision", Package: "acme-core", Seed: signed, Do: deleted(recipe.Dir())},
			{Name: "conan remove of the newest of two recipe revisions", Package: "acme-core", Seed: seed(held, uploaded(newer)), Do: deleted(newer.Dir())},
			{Name: "conan remove of every binary", Package: "acme-core", Seed: held, Do: deleted(recipe.Dir() + "/packages")},
			{Name: "conan remove of a package revision", Package: "acme-core", Seed: held, Do: deleted(binary.Dir())},
			{
				Name: "a file of a recipe revision removed by its path (OnItemsRemoved)", Package: "acme-core", Seed: held,
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Remove(ctx, nil, "trash", recipe.Stored("conanfile.py"))
				},
			},
			{
				Name: "a restore from the trash (OnItemsRestored)", Package: "acme-core",
				Seed: seed(held, func(h *formattest.Host) error {
					return h.Remove(context.Background(), nil, "trash", recipe.Stored("conanmanifest.txt"))
				}),
				Do: func(ctx context.Context, h *formattest.Host) error {
					return h.Restore(ctx, nil, recipe.Stored("conanmanifest.txt"))
				},
			},
		},
		NoContent: noContent,
		// What a client asks of a name is the recipe search with q=<name>/*, whose path names no package (R-CONAN-019).
		Protocol: func(string) string { return pathSearch },
		Copy:     &formattest.CopyFixture{Package: "acme-core", Version: "1.0.0", Seed: seed(signed, uploaded(newer))},
		Signatures: []formattest.SignatureCase{
			{Kind: "package signing plugin", Path: recipe.Stored(pkgsign.File), Commit: signed, Want: pluginCandidate(recipe)},
			{Kind: "package signing plugin", Path: recipe.Stored("conanmanifest.txt"), Commit: signed, Want: pluginCandidate(recipe)},
		},
		GateCases: []formattest.GateCase{
			{Name: "a recipe's file", Seed: signed, Path: recipe.Stored("conanfile.py"), Attested: true},
			{Name: "a binary's archive", Seed: signed, Path: binary.Stored("conan_package.tgz"), Attested: true},
			{Name: "the signing plugin's file", Seed: signed, Path: recipe.Stored(pkgsign.File)},
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme-core", Prereleases: []string{"1.2.3-rc.1"},
			// The first three numbers of the main part; a user and a channel are a line of their own (R-CONAN-027).
			Lines: map[string]formattest.Line{
				"1.2": {Major: "1", Minor: "2", Patch: "0"}, "1.2.3-rc.1": {Major: "1", Minor: "2", Patch: "3"}, "1.2.3": {Major: "1", Minor: "2", Patch: "3"},
				"1.2.3@acme": {Major: "1", Minor: "2", Patch: "3", Line: "acme"}, "1.2.3@acme/stable": {Major: "1", Minor: "2", Patch: "3", Line: "acme/stable"},
				"1.2.10": {Major: "1", Minor: "2", Patch: "10"}, "1.10": {Major: "1", Minor: "10", Patch: "0"},
			},
			// Conan's ranges (R-CONAN-004): a pre-release only by include_prerelease, a user and a channel matched as written.
			Ranges: []formattest.RangeCase{
				{Range: "[>=1.2 <2]", Version: "1.10", Want: formats.RangeHolds},
				{Range: "[>=1.2 <2]", Version: "1.2.3-rc.1", Want: formats.RangeOutside},
				{Range: "[>=1.2 <2]", Version: "2.0", Want: formats.RangeOutside},
				{Range: "[~1.2]", Version: "1.2.10", Want: formats.RangeHolds},
				{Range: "[~1.2]", Version: "1.10", Want: formats.RangeOutside},
				{Range: "[^1.2 || >=3]", Version: "1.10", Want: formats.RangeHolds},
				{Range: "[^1.2 || >=3]", Version: "3.1", Want: formats.RangeHolds},
				{Range: "[^1.2 || >=3]", Version: "2.0", Want: formats.RangeOutside},
				{Range: "[>=1.0, include_prerelease]", Version: "1.2.3-rc.1", Want: formats.RangeHolds},
				{Range: "1.2.3", Version: "1.2.3", Want: formats.RangeHolds},
				{Range: "1.2.3", Version: "1.2.3@acme", Want: formats.RangeOutside},
				{Range: "[>=1.0]@acme/stable", Version: "1.2.3@acme/stable", Want: formats.RangeHolds},
				{Range: "[>=1.0]@acme/stable", Version: "1.2.3", Want: formats.RangeOutside},
				{Range: "", Version: "1.2", Want: formats.RangeUnknown},
				{Range: "[>=1.2", Version: "1.2", Want: formats.RangeUnknown},
				{Range: "[>=1.2 <2]", Version: "1.2 beta", Want: formats.RangeUnknown},
			},
			Runs: runCases(),
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := uploaded(conantest.Recipe("acme-core/"+v, "one"))(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Exposure: &formattest.ExposureFixture{
			Ranges: []formattest.ExposureRange{
				{Range: ">=1.2 <1.3", In: []string{"1.2", "1.2.3", "1.2.10", "1.2.3@acme/stable"}, Out: []string{"1.10", "1.2.3-rc.1"}},
				{Range: ">=1.2.3, include_prerelease", In: []string{"1.2.3-rc.1", "1.10"}, Out: []string{"1.2"}},
			},
			Refused:   []string{"", " ", "[>=1.2]", ">=1.2, 3", strings.Repeat("1", 300)},
			Documents: []string{pathSearch + "?q=acme-core/*"},
			Hidden:    "1.10",
			Virtual:   exposedVirtual(),
		},
		Skip: map[formattest.Check]string{
			formattest.CheckWiki: "no wiki content: a recipe holds no README (formats/conan.md R-CONAN-001)",
		},
	}
	remoteConformance(&fx)
	fx.Merge = mergeFixture()
	return fx
}

// pluginSignatures is the file a package signing plugin writes into a revision (R-CONAN-029).
var pluginSignatures = []byte(`{"signatures": [{"method": "openssl-dgst", "provider": "acme", "sign_artifacts": {"signature": "pkgsign-manifest.json.sig"}}]}`)

// pluginCandidate is what the commit of either file of the pair names.
func pluginCandidate(r conantest.Revision) []formats.SignatureCandidate {
	return []formats.SignatureCandidate{{
		Object: formats.SignatureLocator{Path: r.Stored(pkgsign.File)}, SubjectPath: r.Stored("conanmanifest.txt"),
		Role: formats.SignatureRolePublisher, SchemeHint: formats.SignatureSchemeUnknown, Source: formats.SignatureSourceSibling,
		Location: r.Stored(pkgsign.File),
	}}
}

// only is a revision's identity with one of its files.
func only(r conantest.Revision, file string) conantest.Revision {
	r.Files = []conantest.File{r.File(file)}
	return r
}

// inspectCases are the crafted files of check 6 (R-CONAN-012): each is refused with a client error within the deadline.
func inspectCases(recipe, binary conantest.Revision) []formattest.InspectCase {
	cases := []struct {
		name, path string
		data       []byte
	}{
		{"an archive that is no gzip", recipe.Stored("conan_sources.tgz"), []byte("this is not an archive")},
		{"an archive expanding to 512 MiB of zeros", binary.Stored("conan_package.tgz"), crafted.GzipZeros(512 << 20)},
		{"an archive with a member outside it", binary.Stored("conan_package.tgz"), conantest.Tar(conantest.Member{Name: "../../etc/passwd", Body: "x"})},
		{"a manifest of another revision", recipe.Stored("conanmanifest.txt"), binary.File("conanmanifest.txt").Data},
		{"a manifest that is none", recipe.Stored("conanmanifest.txt"), []byte("{}")},
		{"a conaninfo.txt of another package ID", binary.Stored("conaninfo.txt"), []byte("[settings]\nos=Windows\n")},
		{"a conaninfo.txt longer than its bound", binary.Stored("conaninfo.txt"), bytes.Repeat([]byte("x\n"), 1<<20)},
		{"a file Conan does not upload", recipe.Stored("notes.txt"), []byte("x")},
	}
	out := make([]formattest.InspectCase, 0, len(cases))
	for _, c := range cases {
		out = append(out, formattest.InspectCase{Name: c.name, Path: c.path, MediaType: mediaArchive, Input: crafted.Input{
			Name: c.name, Size: int64(len(c.data)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(c.data)) },
			ReaderAt: bytes.NewReader(c.data),
		}})
	}
	return out
}

// TestR_CONAN_001_Conformance runs the conformance kit over the format (R-CONAN-001, R-CONAN-002, R-ARCH-010): the routes and their
// examples, the error shape, the crafted files of check 6, the package rows of an upload, the Bastion's checks. Files of about 200 bytes;
// the crafted ones are gzips of a few kilobytes that expand.
func TestR_CONAN_001_Conformance(t *testing.T) {
	formattest.Run(t, noting{New()}, conformance())
}

// FuzzR_ARCH_028_Match: Match never resolves a path that is not clean and never panics.
func FuzzR_ARCH_028_Match(f *testing.F) { formattest.FuzzMatch(f, New()) }
