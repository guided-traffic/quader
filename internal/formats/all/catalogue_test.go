package all

import (
	"fmt"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CUR_007_EveryRemoteFormatDeclaresItsCatalogue pins, per format, what its remote adapter answers of the upstream catalogue and
// whether it has a catalogue built (remote-curation.md R-CUR-007, Q-CUR-12, Q-CUR-109): the lookup by exact name is every remote
// format's floor, and search and levels are declared or given a reason. A new format with the class remote, and a catalogue the
// catalogue's package builds, fail here until the table says so; a format without the class declares none.
func TestR_CUR_007_EveryRemoteFormatDeclaresItsCatalogue(t *testing.T) {
	type decl struct {
		search, levels string // "" without; the levels joined by " > "
		built          bool   // the remote adapter implements formats.Catalogue
	}
	want := map[formats.ID]*decl{
		"npm":     {search: "search", levels: "scope", built: true},
		"nuget":   {search: "search", built: true},
		"oci":     {search: "search", levels: "namespace", built: true},
		"deb":     {search: "search", levels: "suite > component > architecture", built: true},
		"ansible": {search: "search", levels: "namespace", built: true},
		// No package names, so no catalogue and no canon (Q-REPO-545, ADR-410); the row of a format without the class remote holds the same.
		"generic": nil,
		"clamav":  nil, // no class remote (R-CLAMAV-001)
		// A lookup by address; the registry protocols have no search and no levels (R-TF-016).
		"terraform": {built: true},
		// A lookup by model ID and the Hub's search; a model ID names its organization at once (R-HF-002).
		"huggingface": {search: "search", built: true},
		// A lookup by name, the tags the remote holds and the one looked up; no Ollama registry answers a search or a tags list (R-OLL-016).
		"ollama": {built: true},
		// A lookup by exact name; pypi.org answers no search, and a project name has no levels (R-PYPI-014).
		"pypi": {built: true},
		// A lookup by exact name and the search over the rows of the stored index; a chart name has no levels (formats/helm.md R-HELM-014).
		"helm": {search: "search", built: true},
		// A lookup by exact module path over its list; no module proxy answers a search, and a module path has no levels (R-GO-013).
		"go": {built: true},
		// A lookup by groupId:artifactId over the artifact's document; the layout has no search and lists no folders (R-MVN-015).
		"maven": {built: true},
		// A lookup by exact name and the search over the rows of the stored indexes; a package name has no levels (formats/alpine.md
		// R-APK-015).
		"apk": {search: "search", levels: "directory", built: true},
		// A lookup by exact name over the shards and the search over the names of the stored indexes; a channel's subdirs are no levels
		// (formats/conda.md R-CONDA-016).
		"conda": {search: "search", built: true},

		// A lookup by exact name and the search over the rows of the parsed roots; a tree's roots are no levels (formats/rpm.md Q-RPM-60).
		"rpm": {search: "search", levels: "root", built: true},
		// A lookup by exact name over the crate's index file and the search through the upstream's api; a crate name has no levels
		// (R-CARGO-018).
		"cargo": {search: "search", built: true},
		// A lookup by exact name over the package's two documents and the search through the template of the upstream's packages.json;
		// a package name has no levels (formats/composer.md R-COMPOSER-018).
		"composer": {search: "search", built: true},
		// A lookup by exact name over the gem's info file and the search through the source's search API; a gem name has no levels
		// (formats/rubygems.md R-GEMS-018).
		"rubygems": {search: "search", built: true},
		// A lookup by exact name over the package's listing and the search through the upstream's api/search; a package name has no
		// levels (formats/pub.md R-PUB-017).
		"pub": {search: "search", built: true},
		// A lookup by exact name and the search by a part of a name, both over the upstream's recipe search; a package name has no
		// levels (formats/conan.md R-CONAN-020).
		"conan": {search: "search", built: true},
		// A lookup by exact name over the source index and Meta/archive.rds and the search over the names of the source index; a CRAN
		// layout has no levels (formats/cran.md R-CRAN-019).
		"cran": {search: "search", built: true},
		// A lookup by exact ID over the extension's pages of versions and the search through the upstream's api/-/search, an exact ID
		// first; an ID has no levels (formats/vsx.md R-VSX-018).
		"vsx": {search: "search", built: true},
		// A lookup by exact name over the upstream's Package and the search over the names of its signed list; a package name has no levels
		// (formats/hex.md R-HEX-018).
		"hex": {search: "search", built: true},
	}
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		d := f.Descriptor()
		seen[d.ID] = true
		rule, ok := want[d.ID]
		if !ok {
			t.Errorf("%s is not in this list: declare its upstream catalogue (R-CUR-007)", d.ID)
			continue
		}
		c := d.Catalogue
		if rule == nil {
			if (d.Supports(formats.Remote) && d.PackageNames) || c.Lookup || d.VersionCanon != nil {
				t.Errorf("%s is listed without a catalogue and has the class remote with package names, or declares a catalogue or a canon", d.ID)
			}
			continue
		}
		got := decl{built: formats.CapabilitiesOf(f).Remote.Catalogue != nil}
		if c.Search {
			got.search = "search"
		}
		for i, l := range c.Levels {
			if i > 0 {
				got.levels += " > "
			}
			got.levels += l
		}
		switch {
		case !c.Lookup:
			t.Errorf("%s does not declare the lookup by exact name, the floor of every remote format", d.ID)
		case d.VersionCanon == nil:
			t.Errorf("%s declares no version canon (R-CUR-006)", d.ID)
		case fmt.Sprint(got) != fmt.Sprint(*rule):
			t.Errorf("%s declares %+v, want %+v", d.ID, got, *rule)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and not registered", id)
		}
	}
}

// TestR_CUR_006_EveryRemoteFormatHasItsVersionCanon: the canonical form of a version per format, the form a delivery rule stores and
// the decision folds into (R-CUR-006): npm and Ansible Galaxy the SemVer text as given, NuGet its URL form (Q-CUR-3), Debian the
// version as the index row has it, OCI the tag as given, Ollama the tag in lower case; a range, a tag where a version is meant, or an
// empty string is none.
func TestR_CUR_006_EveryRemoteFormatHasItsVersionCanon(t *testing.T) {
	table := map[formats.ID]map[string]string{ // input -> canonical, "" for refused
		"npm":     {"4.17.21": "4.17.21", "1.0.0-rc.1+build.5": "1.0.0-rc.1+build.5", "v1.0.0": "", "^1.0.0": "", "latest": "", "": ""},
		"nuget":   {"1.0": "1.0.0", "1.0.0.0": "1.0.0", "01.2.0.0-RC.1+sha.9f2c": "1.2.0-rc.1", "1.0.0-Beta": "1.0.0-beta", "[1.0,2.0)": "", "": ""},
		"oci":     {"latest": "latest", "v1.2.3": "v1.2.3", "sha256:" + fmt.Sprintf("%064d", 0): "", "-bad": "", "": ""},
		"deb":     {"3.5.1-1+deb13u1": "3.5.1-1+deb13u1", "1:2.10-3": "1:2.10-3", "abc": "", "": ""},
		"ansible": {"9.1.0": "9.1.0", "1.0.0-beta.1": "1.0.0-beta.1", "1.0": "", "": ""},
		"huggingface": {
			"0123456789abcdef0123456789abcdef01234567": "0123456789abcdef0123456789abcdef01234567",
			"0123456789ABCDEF0123456789ABCDEF01234567": "0123456789abcdef0123456789abcdef01234567",
			"main": "", "refs/pr/1": "", "0123456789abcdef": "", "": "",
		},
		"terraform": {"3.2.4": "3.2.4", "v3.2.4": "3.2.4", "1.0.0-rc.1": "1.0.0-rc.1", "1.0.0+build.5": "", "1.0": "", "~> 3.0": "", "": ""},
		"ollama":    {"latest": "latest", "70b-instruct-Q4_K_M": "70b-instruct-q4_k_m", "Q8_0": "q8_0", "-bad": "", "a:b": "", "": ""},
		"pypi":      {"1.17.0": "1.17", "1.0.0rc1": "1rc1", "2.0.POST1": "2.post1", "v1.2": "1.2", "1.0-dev": "1.dev0", "~=1.0": "", "latest": "", "": ""},
		"helm":      {"1.2.3": "1.2.3", "v1.2": "1.2.0", "1.0.0-rc.1+build.7": "1.0.0-rc.1+build.7", "1.0.0.0": "", "^1.0": "", "latest": "", "": ""},
		"go": {
			"v1.2.3": "v1.2.3", " v2.0.0+incompatible ": "v2.0.0+incompatible", "v0.0.0-20261213101500-0123456789ab": "v0.0.0-20261213101500-0123456789ab",
			"1.2.3": "", "v1.2": "", "v1.2.3+build": "", "latest": "", "": "",
		},
		"maven": {"1.0": "1.0", " 4.3-SNAPSHOT ": "4.3-SNAPSHOT", "1.0-RC1": "1.0-RC1", "2.0.v20261213": "2.0.v20261213", "[1.0,2.0)": "", "1.0.": "", "": ""},
		"conda": {"1.26.4": "1.26.4", "2!1.0": "2!1.0", "1.0rc1": "1.0rc1", "1.0-1": "", ">=1.0": "", "": ""},
		"apk":   {"1.2.3-r0": "1.2.3-r0", " 2.0_rc1-r4 ": "2.0_rc1-r4", "1.0.0_git20261213-r1": "1.0.0_git20261213-r1", "1.0": "1.0", "v1.0": "", "1.0-": "", "": ""},
		"cargo": {"1.0.0": "1.0.0", " 1.0.0-rc.1+build.7 ": "1.0.0-rc.1", "0.4.35+zstd.1.5.7": "0.4.35", "v1.0.0": "", "1.0": "", "^1.0": "", "": ""},
		"composer": {
			"1.0.0": "1.0.0", "1.0.0.0": "1.0.0", "v1.2": "1.2.0", " 1.0.0-RC1 ": "1.0.0-RC1", "1.0.0-beta.2": "1.0.0-beta2",
			"1.2.3.4": "1.2.3.4", "2.x-dev": "2.x-dev", "dev-main": "dev-main", "^1.0": "", "latest": "", "": "",
		},
		"rpm": {"1.0-1.el10": "1.0-1.el10", "2:1.0-1": "2:1.0-1", "0:1.0-1": "1.0-1", "1.0~rc1-1": "1.0~rc1-1", "1.0 -1": "", "": ""},
		"rubygems": {
			"1.0.0": "1.0.0", " 2.0 ": "2.0", "7.1.0.beta1": "7.1.0.beta1", "1.0.0-rc1": "1.0.0.pre.rc1", "v1.0": "", "~> 1.0": "", "1..0": "", "": "",
		},
		"conan": {"1.3.1": "1.3.1", " 1.0.0@acme/stable ": "1.0.0@acme/stable", "2024.01": "2024.01", "1.0@": "1.0", "[>=1.0]": "", "A/b": "", "": ""},
		"cran":  {"1.3.7": "1.3.7", " 1.0-1 ": "1.0-1", "0.9.1.9000": "0.9.1.9000", "1": "", "v1.0": "", ">= 1.0": "", "1.0.": "", "": ""},
		"pub":   {"1.2.0": "1.2.0", " 2.0.0-dev.1 ": "2.0.0-dev.1", "1.0.0+1": "1.0.0+1", "v1.0.0": "", "1.0": "", "^1.0.0": "", "any": "", "": ""},
		"vsx":   {"1.15.0": "1.15.0", " 2.0.0-beta.1 ": "2.0.0-beta.1", "1.0.0+build.7": "1.0.0+build.7", "latest": "", "pre-release": "", "1.0": "", "^1.0.0": "", "": ""},
		"hex":   {"1.4.4": "1.4.4", " 2.0.0-rc.1 ": "2.0.0-rc.1", "1.0.0+build.7": "1.0.0+build.7", "v1.0.0": "", "1.0": "", "~> 1.0": "", "": ""},
	}
	for _, f := range formats.List() {
		if d := f.Descriptor(); d.VersionCanon != nil && table[d.ID] == nil {
			t.Errorf("%s declares a version canon and has no cases here", d.ID)
		}
	}
	for id, cases := range table {
		f, ok := formats.Lookup(string(id))
		if !ok {
			t.Fatalf("%s is not registered", id)
		}
		canon := f.Descriptor().VersionCanon
		for in, want := range cases {
			got, ok := canon.Canonical(in)
			if want == "" {
				if ok {
					t.Errorf("%s: %q is accepted as %q, want it refused", id, in, got)
				}
				continue
			}
			if !ok || got != want {
				t.Errorf("%s: %q = %q, %v; want %q", id, in, got, ok, want)
			}
			if again, ok := canon.Canonical(got); !ok || again != got {
				t.Errorf("%s: the canon is not idempotent on %q (%q, %v)", id, got, again, ok)
			}
		}
	}
}
