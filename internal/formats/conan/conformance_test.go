package conan

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
)

// conformance is the fixture of the kit over the local class (R-CONAN-001, R-CONAN-002): recipes and binaries go through the upload into
// the in-memory twin of the data port and are read back. The removals answer 405 until package CONAN-5, and the checks of the remote and the
// virtual class are skipped until their packages join.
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
		return uploaded(conantest.Revision{Ref: recipe.Ref, RRev: recipe.RRev, Files: []conantest.File{{Name: "metadata/build.log", Data: []byte("ok\n")}}})(h)
	}
	ref := "v2/conans/acme-core/1.0.0/_/_"
	versions := []string{"1.2", "1.2.3-rc.1", "1.2.3", "1.2.3@acme", "1.2.3@acme/stable", "1.2.10", "1.10"}
	noContent := map[string]string{}
	login := "the kit's caller is anonymous and sends no credentials: TestR_CONAN_008_Login serves the route"
	noContent[routeAuthenticate], noContent[routeCheckLogin] = login, login
	noRemoval := "the removals through the client come with package CONAN-5 (formats/conan.md R-CONAN-015): until then the route answers 405"
	return formattest.Fixture{
		Host: hostOptions,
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
		},
		NoContent: noContent,
		// What a client asks of a name is the recipe search with q=<name>/*, whose path names no package (R-CONAN-019).
		Protocol: func(string) string { return pathSearch },
		NoRevision: map[string]string{
			routeRecipeDelete: noRemoval, routeBinariesDelete: noRemoval, routePackageDelete: noRemoval,
			"OnItemsRemoved": "the removal of a revision's rows and the next lead file are R-CONAN-015's (package CONAN-5); the base hook changes nothing",
		},
		View: &formattest.ViewFixture{
			Versions: versions, Package: "acme-core", Prereleases: []string{"1.2.3-rc.1"},
			NoVersionLine:  "the version lines of Conan's ranges come with the view data of package CONAN-9 (formats/conan.md R-CONAN-026)",
			NoDependencies: "the dependencies of a recipe come with the view data of package CONAN-9 (formats/conan.md R-CONAN-026)",
			Seed: func(h *formattest.Host) error {
				for _, v := range versions {
					if err := uploaded(conantest.Recipe("acme-core/"+v, "one"))(h); err != nil {
						return err
					}
				}
				return nil
			},
		},
		Skip: map[formattest.Check]string{
			formattest.CheckRewrite:         "local class only: the remote class joins with R-CONAN-017 (package CONAN-6)",
			formattest.CheckMerge:           "local class only: the virtual class joins with R-CONAN-022 (package CONAN-8)",
			formattest.CheckDelivery:        "local class only: no remote class, so no delivery rules (remote-curation.md R-CUR-023)",
			formattest.CheckUpstreamDeleted: "local class only: no remote class, so no upstream that deletes (repositories-and-proxy.md R-REPO-029)",
			formattest.CheckCatalogue:       "local class only: no remote class, so no upstream catalogue (remote-curation.md R-CUR-023)",
			formattest.CheckVersionPlan:     "local class only: no remote class, so no download ahead and no mirror pass (remote-curation.md R-CUR-011)",
			formattest.CheckWiki:            "no wiki content: a recipe holds no README (formats/conan.md R-CONAN-001)",
			formattest.CheckSetup:           "no clients yet: the setup snippets and the guide of Conan are R-CONAN-027's (package CONAN-10)",
		},
	}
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
