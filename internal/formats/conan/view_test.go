package conan

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conaninfo"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// zipRecipe is a recipe with the facts the screens show: a description in two strings side by side, a licence, topics, links, settings,
// two options with their defaults, a replacement it is deprecated for, a requirement as an attribute and a tool requirement as a call.
const zipRecipe = `from conan import ConanFile

required_conan_version = ">=2.0"


class ZipConan(ConanFile):
    name = "acme-zip"
    version = "1.3.1"
    description = "A compression library " "of the tests."
    license = "Zlib"
    url = "https://git.example/acme/recipes"
    homepage = "https://acme.example/zip"
    topics = ("compression", "deflate")
    package_type = "library"
    settings = "os", "arch", "compiler", "build_type"
    options = {"shared": [True, False], "fPIC": [True, False]}
    default_options = {"shared": False, "fPIC": True}
    deprecated = "acme-zip-ng"
    requires = "acme-core/[>=1.2 <2]"
    exports_sources = "include/*"

    def build_requirements(self):
        self.tool_requires("cmake/[>=3.20]")
`

// The two binaries of zipRecipe: a static library for Linux with the default options and a shared one for Windows.
const (
	linuxInfo = "[settings]\narch=x86_64\nbuild_type=Release\ncompiler=gcc\ncompiler.version=13\nos=Linux\n" +
		"[options]\nfPIC=True\nshared=False\n[requires]\nacme-core/1.Y.Z\n"
	windowsInfo = "[settings]\narch=x86_64\nbuild_type=Release\ncompiler=msvc\ncompiler.version=194\nos=Windows\n[options]\nshared=True\n"
)

// zip is the recipe revision of zipRecipe and its two binaries.
func zip() (recipe, linux, windows conantest.Revision) {
	recipe = conantest.RecipeOf("acme-zip/1.3.1", zipRecipe, "one")
	lib := map[string]string{"lib/libzip.a": "zip"}
	linux = conantest.BinaryInfo(recipe, linuxInfo, lib, conantest.Member{Name: "lib/libzip.a", Body: "zip"})
	windows = conantest.BinaryInfo(recipe, windowsInfo, lib, conantest.Member{Name: "lib/libzip.a", Body: "zip"})
	return recipe, linux, windows
}

// describeVersion describes a version of a host with the fields, its metadata as JSON reads it.
func describeVersion(t *testing.T, h *formattest.Host, name, version string, want formats.ViewFields) (formats.ViewData, map[string]any) {
	t.Helper()
	_, row, ok := h.VersionRows(name, version)
	if !ok {
		t.Fatalf("no version row of %s/%s", name, version)
	}
	vv := formats.ViewVersion{ID: row.ID, Repo: h.Ref(), Package: name, Version: version}
	got, err := New().View().Describe(context.Background(), h, []formats.ViewVersion{vv}, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := got[row.ID]
	if d.Metadata == nil {
		return d, nil
	}
	raw, err := json.Marshal(d.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	var md map[string]any
	if err := json.Unmarshal(raw, &md); err != nil {
		t.Fatal(err)
	}
	return d, md
}

// TestR_CONAN_027_AVersionIsDescribedByItsNewestRecipe is the view data of R-CONAN-027 that R-CONAN-026's pages show: the summary is the
// recipe's description and topics with its deprecation and replacement; the details add the licence, the facts as written, the newest
// recipe revision with its time and count, and the requirements with their kinds and ranges; the facts add the recipe revisions with their
// binaries, each named by its configuration, and no unfinished upload. A recipe of about a kilobyte and two binaries of one small file,
// milliseconds.
func TestR_CONAN_027_AVersionIsDescribedByItsNewestRecipe(t *testing.T) {
	rcp, linux, windows := zip()
	h, _ := newHost(t, hostOptions(), uploaded(rcp, linux, windows))

	sum, md := describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary)
	if sum.Description != "A compression library of the tests." || !slices.Equal(sum.Keywords, []string{"compression", "deflate"}) ||
		sum.Licenses != nil || md != nil {
		t.Fatalf("summary = %+v", sum)
	}
	if sum.Deprecation == nil || sum.Deprecation.Alternate == nil || sum.Deprecation.Alternate.Package != "acme-zip-ng" {
		t.Fatalf("deprecation = %+v", sum.Deprecation)
	}

	det, md := describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary|formats.ViewDetails)
	if !slices.Equal(det.Licenses, []string{"Zlib"}) || md["kind"] != "conan-recipe" || md["revisions"] != nil {
		t.Fatalf("details = %+v, metadata %v", det, md)
	}
	r := md["recipe"].(map[string]any)
	if r["homepage"] != "https://acme.example/zip" || r["packageType"] != "library" || r["requiredConanVersion"] != ">=2.0" ||
		r["replacement"] != "acme-zip-ng" || r["version"] != "1.3.1" {
		t.Fatalf("recipe = %v", r)
	}
	rev := md["revision"].(map[string]any)
	if rev["revision"] != rcp.RRev || rev["count"] != float64(1) {
		t.Fatalf("revision = %v", rev)
	}
	var deps strings.Builder
	enc := json.NewEncoder(&deps)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(md["dependencies"])
	if want := `[{"kind":"requires","name":"acme-core","range":"[>=1.2 <2]","ref":"acme-core/[>=1.2 <2]"},` +
		`{"kind":"tool_requires","name":"cmake","range":"[>=3.20]","ref":"cmake/[>=3.20]"}]` + "\n"; deps.String() != want {
		t.Fatalf("dependencies = %s, want %s", deps.String(), want)
	}

	_, md = describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	revs := md["revisions"].([]any)
	if len(revs) != 1 || len(md["pending"].([]any)) != 0 || md["upstream"] != nil {
		t.Fatalf("revisions = %v, pending %v, upstream %v", revs, md["pending"], md["upstream"])
	}
	newest := revs[0].(map[string]any)
	bs := newest["binaries"].([]any)
	if newest["revision"] != rcp.RRev || newest["time"] == "" || len(bs) != 2 || newest["binariesTotal"] != float64(2) {
		t.Fatalf("the revision = %v", newest)
	}
	configs := map[string]string{}
	for _, b := range bs {
		b := b.(map[string]any)
		c, _ := json.Marshal(b["configuration"])
		configs[b["packageId"].(string)] = string(c)
		if b["size"].(float64) <= 0 || b["revision"] == "" {
			t.Fatalf("binary = %v", b)
		}
	}
	if configs[linux.PkgID] != `["Linux","x86_64","gcc 13","Release"]` || configs[windows.PkgID] != `["Windows","x86_64","msvc 194","Release","shared"]` {
		t.Fatalf("configurations = %v", configs)
	}
}

// TestR_CONAN_027_TheNewestRecipeRevisionDescribesItsVersion holds the view to the newest recipe revision the repository holds: a newer
// revision whose recipe the reader cannot read leaves the version without facts and counts two revisions, both listed with the older one's
// binary under it, and the mark of an archive a remote stored unchecked stands on the version and on its binary (Q-CONAN-49). Bytes,
// milliseconds.
func TestR_CONAN_027_TheNewestRecipeRevisionDescribesItsVersion(t *testing.T) {
	rcp, linux, _ := zip()
	unreadable := conantest.RecipeOf("acme-zip/1.3.1", "class Broken(ConanFile:\n", "two")
	h, _ := newHost(t, hostOptions(), uploaded(rcp, linux))
	time.Sleep(2 * time.Millisecond) // a later revision is a later commit
	if err := uploaded(unreadable)(h); err != nil {
		t.Fatal(err)
	}
	d, md := describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	rev := md["revision"].(map[string]any)
	if d.Description != "" || d.Deprecation != nil || rev["revision"] != unreadable.RRev || rev["count"] != float64(2) {
		t.Fatalf("newest = %+v, revision %v", d, rev)
	}
	revs := md["revisions"].([]any)
	if len(revs) != 2 || revs[0].(map[string]any)["revision"] != unreadable.RRev || md["unchecked"] != nil {
		t.Fatalf("revisions = %v, unchecked %v", revs, md["unchecked"])
	}
	if bs := revs[0].(map[string]any)["binaries"].([]any); len(bs) != 0 {
		t.Fatalf("binaries of the newest = %v", bs)
	}
	if bs := revs[1].(map[string]any)["binaries"].([]any); len(bs) != 1 || revs[1].(map[string]any)["revision"] != rcp.RRev {
		t.Fatalf("the older revision = %v", revs[1])
	}

	h, tw := newHost(t, hostOptions(), uploaded(rcp, linux))
	tw.mu.Lock()
	tw.unchecked = linux.Stored("conan_package.tgz")
	tw.mu.Unlock()
	_, md = describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	bs := md["revisions"].([]any)[0].(map[string]any)["binaries"].([]any)
	if md["unchecked"] != true || bs[0].(map[string]any)["unchecked"] != true {
		t.Fatalf("unchecked = %v, binaries %v", md["unchecked"], bs)
	}
}

// TestR_CONAN_027_ARemoteKeepsTheFactsOfTheRecipeItFetched holds a remote to what an upload keeps: the check of a fetched conanfile.py
// reads its facts and the commit keeps them (Inspection.Payload). Bytes, milliseconds.
func TestR_CONAN_027_ARemoteKeepsTheFactsOfTheRecipeItFetched(t *testing.T) {
	rcp, _, _ := zip()
	h, _ := remoteHost(t, &formattest.MemRemote{}, fetched(rcp, "conanmanifest.txt", "conanfile.py"))
	d, _ := describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary)
	if d.Description != "A compression library of the tests." {
		t.Fatalf("remote = %+v", d)
	}
}

// TestR_CONAN_027_ABinaryIsNamedByItsConfiguration is Q-CONAN-31's name of a binary: the operating system, the architecture, the
// compiler with its version and the build type, then each option off the recipe's default, a True one by its name; an option whose
// default the recipe does not write as a literal is named, and a binary of no settings is an empty name. Microseconds.
func TestR_CONAN_027_ABinaryIsNamedByItsConfiguration(t *testing.T) {
	defaults := []recipe.Default{{Name: "shared", Value: "False"}, {Name: "with_zstd", Value: "True"}}
	for _, c := range []struct{ info, want string }{
		{linuxInfo, `["Linux","x86_64","gcc 13","Release","fPIC"]`},
		{"[settings]\nos=Macos\narch=armv8\n[options]\nshared=True\nwith_zstd=False\nlevel=9\n", `["Macos","armv8","shared","with_zstd=False","level=9"]`},
		{"[settings]\ncompiler=clang\n", `["clang"]`},
		{"[options]\nshared=False\n", `null`},
		{"", `null`},
	} {
		info, err := conaninfo.Parse([]byte(c.info))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal(Configuration(info, defaults)); string(got) != c.want {
			t.Errorf("Configuration(%q) = %s, want %s", c.info, got, c.want)
		}
	}
}

// TestR_CONAN_026_AVersionNamesItsUnfinishedUploads holds the tab Revisions to R-CONAN-014: a binary whose manifest has not arrived is listed
// as an unfinished upload of the version with its package ID and its files, beside the revision it belongs to, and a remote's version says
// that its times are the upstream's. Bytes, milliseconds.
func TestR_CONAN_026_AVersionNamesItsUnfinishedUploads(t *testing.T) {
	rcp, linux, windows := zip()
	h, _ := newHost(t, hostOptions(), uploaded(rcp, linux), started(windows))
	_, md := describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts)
	pending := md["pending"].([]any)
	if len(pending) != 1 {
		t.Fatalf("pending = %v", pending)
	}
	p := pending[0].(map[string]any)
	if p["revision"] != rcp.RRev || p["packageId"] != windows.PkgID || p["files"] != float64(len(windows.Files)-1) {
		t.Fatalf("the unfinished binary = %v", p)
	}
	if bs := md["revisions"].([]any)[0].(map[string]any)["binaries"].([]any); len(bs) != 1 {
		t.Fatalf("an unfinished binary is listed: %v", bs)
	}

	h, _ = remoteHost(t, &formattest.MemRemote{}, fetched(rcp, "conanmanifest.txt", "conanfile.py"))
	if _, md := describeVersion(t, h, "acme-zip", "1.3.1", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts); md["upstream"] != true {
		t.Fatalf("a remote's version: upstream = %v", md["upstream"])
	}
}
