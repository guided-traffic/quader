package all

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage: the test the writers of grants, token scopes, CI inline grants and
// exposure rules refuse a path pattern by (catalog.Entry.InPackage, Q-AUTHZ-255) is derived from each format's own layout, so
// npm's "<name>/-/…", NuGet's "<id>/<version>/…", OCI's "<name>/_tags/…", Ansible's archives, a Debian version's file and
// ClamAV's version folder and a Terraform module version's folder are refused, and a pattern that names a package or a folder above packages is taken. A pattern the
// format cannot place in a package is taken as well: it decides on the paths it matches.
func TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage(t *testing.T) {
	cases := map[string]struct{ inside, taken []string }{
		"npm": {
			inside: []string{"hidden/-/hidden-2.0.0.tgz", "hidden/-/**", "@acme/ui/-/*.tgz", "**/-/**", "hidden/-", "**/*.sigstore"},
			taken:  []string{"hidden", "hidden/**", "@acme/**", "@acme/*", "acme-*", "**", "@acme", "{{project}}/-/**"},
		},
		"nuget": {
			inside: []string{"acme.secret/2.0.0/**", "acme.secret/2.0.0", "acme.secret/2.0.0/acme.secret.2.0.0.nupkg", "acme.core/.registration/**", "**/*.nupkg"},
			taken:  []string{"acme.core/**", "acme.*/**", "acme.core/index.json", "**", "acme.core"},
		},
		"oci": {
			inside: []string{"team/app/_tags/internal-*", "**/_tags/release-*", "**/_manifests/**", "**/_blobs/**"},
			taken:  []string{"team/app/**", "team/**", "**/_taglist", "**"},
		},
		"ansible": {
			inside: []string{"collections/acme/tools/acme-tools-1.0.0.tar.gz", "collections/acme/tools/*.tar.gz", "collections/acme/tools/docs/**"},
			taken:  []string{"collections/acme/tools/**", "collections/acme/**", "collections/**", "**"},
		},
		"deb": {
			inside: []string{"pool/main/h/hello/hello_1.0_amd64.deb"},
			taken:  []string{"pool/main/h/hello/**", "pool/main/**", "pool/**/*.deb"},
		},
		"clamav": {
			inside: []string{"daily/2/**"},
			taken:  []string{"daily/**", "**"},
		},
		"terraform": {
			inside: []string{
				"modules/acme/network/aws/1.0.0/**", "modules/acme/network/aws/1.0.0/archive.tar.gz", "modules/acme/network/aws/*/archive.zip",
				"mirror/registry.terraform.io/hashicorp/null/3.2.4/**", "mirror/registry.terraform.io/hashicorp/null/*/*.zip",
			},
			taken: []string{
				"modules/acme/network/aws/**", "modules/acme/network/**", "modules/acme/**", "modules/**", "**",
				"mirror/registry.terraform.io/hashicorp/null/**", "mirror/registry.terraform.io/**", "mirror/**",
			},
		},
		// A commit's files are inside the model; the model info of api/models/ is its document. A wildcard where the commit stands is placed
		// in no model and is taken: it decides each file it matches (Q-HF-732).
		"huggingface": {
			inside: []string{"models/Qwen/Qwen2.5-0.5B-Instruct/0123456789abcdef0123456789abcdef01234567/**", "models/gpt2/0123456789abcdef0123456789abcdef01234567/config.json"},
			taken:  []string{"api/models/**", "api/models/Qwen/**", "**", "**/*.pkl", "models/gpt2/*/*.pkl"},
		},
		// A name is exactly two segments: a tag, a manifest and a blob lie below its document "<name>/_tags".
		"ollama": {
			inside: []string{"team/llama/_tags/internal-*", "*/*/_tags/q4*", "team/llama/_manifests/**", "Team/Llama/_blobs/**"},
			taken:  []string{"team/llama/**", "team/**", "*/*/_tags", "**"},
		},
		// A project's files lie below packages/<project>/; its document is the page simple/<project>/ (formats/pypi.md R-PYPI-002).
		"pypi": {
			inside: []string{"packages/six/six-1.17.0.tar.gz", "packages/six/*.whl", "packages/six/**", "packages/six/six-1.17.0-py3-none-any.whl.metadata"},
			taken:  []string{"simple/six", "simple/six/**", "simple/**", "packages/**", "**"},
		},
		// A version's archive and its provenance file lie below charts/<name>/; the index is no chart's document (formats/helm.md Q-HELM-2).
		"helm": {
			inside: []string{"charts/nginx/nginx-1.0.0.tgz", "charts/nginx/nginx-1.0.0.tgz.prov"},
			taken:  []string{"charts/nginx/**", "charts/**", "index.yaml", "**"},
		},
		// A version's .zip, .mod and .info lie below <emodule>/@v/; its document is the list <emodule>/@v/list (formats/go.md R-GO-002).
		"go": {
			inside: []string{"git.example.com/acme/lib/@v/v1.0.0.zip", "git.example.com/acme/lib/@v/*.zip", "github.com/!azure/sdk/@v/v1.0.0.mod"},
			taken:  []string{"git.example.com/acme/lib/@v/list", "git.example.com/acme/lib/**", "git.example.com/**", "**"},
		},
		// A version's files lie in its folder <g>/<a>/<v>/; the artifact's document is <g>/<a>/maven-metadata.xml (formats/maven.md
		// R-MVN-003).
		"maven": {
			inside: []string{"org/acme/lib/1.0/lib-1.0.jar", "org/acme/lib/1.0/lib-1.0.jar.sha1", "org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml"},
			taken:  []string{"org/acme/lib/maven-metadata.xml", "org/acme/lib/**", "org/acme/**", "**"},
		},
		// A package file lies in an architecture directory beside other packages' files; the directory's indexes are no package's
		// document (formats/alpine.md R-APK-002).
		"apk": {
			inside: []string{"v3.25/main/x86_64/libfoo-1.0-r0.apk"},
			taken:  []string{"v3.25/main/x86_64/**", "v3.25/main/x86_64/APKINDEX.tar.gz", "v3.25/**", "**"},
		},
		// A package file lies in a subdir beside other packages' files; the subdir's indexes and shards are no package's document
		// (formats/conda.md R-CONDA-002).
		"conda": {
			inside: []string{"noarch/acme-hello-1.0.0-py_0.conda", "linux-64/acme-hello-1.0.0-h0_0.tar.bz2"},
			taken:  []string{"noarch/**", "noarch/repodata.json", "noarch/repodata_shards.msgpack.zst", "**"},
		},
		// A package file lies in a root beside other packages' files; the root's metadata are no package's document (formats/rpm.md
		// R-RPM-002).
		"rpm": {
			inside: []string{"el10/x86_64/hello-1.0-1.el10.x86_64.rpm"},
			taken:  []string{"el10/x86_64/**", "el10/x86_64/repodata/repomd.xml", "el10/**", "**"},
		},
		// A .crate lies below crates/<name>/; a crate's index file is its document (formats/cargo.md R-CARGO-002).
		"cargo": {
			inside: []string{"crates/serde/serde-1.0.228.crate"},
			taken:  []string{"crates/**", "se/rd/serde", "se/**", "config.json", "**"},
		},
		// A version's archive lies below <name>/; the package's documents lie below p2/ (formats/composer.md R-COMPOSER-002).
		"composer": {
			inside: []string{"acme/hello/1.0.0.zip", "acme/hello/v2.0.0-RC1.zip"},
			taken:  []string{"acme/hello/**", "acme/**", "p2/acme/hello.json", "p2/**", "packages.json", "**"},
		},
		// A .gem and the attestations kept beside it are inside their version; a gem's info file is its document (formats/rubygems.md
		// R-GEMS-002).
		"rubygems": {
			inside: []string{"gems/rack-3.2.9.gem", "gems/nokogiri-1.19.7-x86_64-linux-gnu.gem", "gems/rack-3.2.9.gem.attestations.json"},
			taken:  []string{"gems/**", "info/rack", "info/**", "versions", "specs.4.8.gz", "**"},
		},
		// An archive lies below packages/<name>/versions/; a package's listing is its document (formats/pub.md R-PUB-002).
		"pub": {
			inside: []string{"packages/http/versions/1.2.0.tar.gz", "packages/http/versions/2.0.0-beta.1+build.7.tar.gz"},
			taken:  []string{"packages/http/versions/**", "packages/http/**", "packages/**", "api/packages/http", "api/packages/**", "**"},
		},
		// A revision's files lie below <name>/<version>/<user>/<channel>/<rrev>/; the document that stands for a package is its recipe
		// search (formats/conan.md R-CONAN-005).
		"conan": {
			inside: []string{
				"zlib/1.3.1/_/_/cac0f6daea041b0ccf42934163defb20/export/conanfile.py",
				"zlib/1.3.1/_/_/cac0f6daea041b0ccf42934163defb20/package/da39a3ee5e6b4b0d3255bfef95601890afd80709/33cfeacc1d2e3f405162738495a6b7c8/conan_package.tgz",
			},
			taken: []string{"zlib/1.3.1/**", "zlib/**", "v2/conans/search/zlib", "v2/conans/search/**", "**"},
		},
		// A package file lies in a contrib directory beside other packages' files; the directory's index is no package's document
		// (formats/cran.md R-CRAN-002).
		"cran": {
			inside: []string{"src/contrib/acmehello_1.0.0.tar.gz", "bin/windows/contrib/4.6/acmehello_1.0.0.zip"},
			taken:  []string{"src/contrib/**", "src/contrib/PACKAGES.gz", "bin/**", "**"},
		},
		// A version's files lie below api/<ns>/<ext>/[<tp>/]<v>/file/; the extension's document is api/<ns>/<ext> (formats/vsx.md
		// R-VSX-012).
		"vsx": {
			inside: []string{
				"api/redhat/vscode-yaml/1.15.0/file/redhat.vscode-yaml-1.15.0.vsix",
				"api/redhat/vscode-yaml/linux-x64/1.15.0/file/redhat.vscode-yaml-1.15.0@linux-x64.vsix",
			},
			taken: []string{"api/redhat/vscode-yaml/**", "api/redhat/**", "api/**", "api/redhat/vscode-yaml", "**"},
		},
		// A tarball and a documentation tarball lie in directories beside other packages' files; packages/<name> is the package's document
		// (formats/hex.md R-HEX-002).
		"hex": {
			inside: []string{"tarballs/acme_tiny-0.1.0.tar", "docs/acme_tiny-0.1.0-rc.1.tar.gz"},
			taken:  []string{"tarballs/**", "docs/**", "packages/acme_tiny", "packages/**", "names", "**"},
		},
	}
	reg := catalog.Default()
	for _, e := range reg.List() {
		if _, ok := cases[string(e.ID)]; e.InPackage != nil && !ok {
			t.Errorf("%s judges path patterns and has no cases here", e.ID)
		}
	}
	for id, c := range cases {
		e, ok := reg.Lookup(id)
		if !ok || e.InPackage == nil {
			t.Errorf("%s: no InPackage in the catalog", id)
			continue
		}
		for _, p := range c.inside {
			if pkg, inside := e.InPackage(p); !inside || pkg == "" {
				t.Errorf("%s: %q is taken, want it refused as a path inside a package", id, p)
			}
		}
		for _, p := range c.taken {
			if pkg, inside := e.InPackage(p); inside {
				t.Errorf("%s: %q is refused as a path inside the package %q, want it taken", id, p, pkg)
			}
		}
	}
	if e, _ := reg.Lookup("generic"); e.InPackage != nil {
		t.Error("generic: a format without packages judges path patterns")
	}
}

// TestR_AUTHZ_005_EveryFormatSaysWhetherItsPackagesHaveAPath: a format whose packages have no document says so
// (catalog.Facts.NoPackageDocument), and the writers of grants refuse a path pattern that restricts on its repositories
// (Q-AUTHZ-343); kit check 10 holds each format's PackageDocumentPath to what it says. Today these are Debian and the ClamAV
// definitions; every other format with package names has a document per package and takes path patterns as before.
func TestR_AUTHZ_005_EveryFormatSaysWhetherItsPackagesHaveAPath(t *testing.T) {
	without := map[string]bool{"deb": true, "clamav": true, "npm": false, "nuget": false, "oci": false, "ansible": false, "generic": false, "terraform": false, "huggingface": false, "ollama": false, "pypi": false, "helm": true, "go": false, "maven": false, "apk": true, "conda": true, "rpm": true, "cargo": false, "composer": false, "rubygems": false, "pub": false, "conan": false, "cran": true, "vsx": false, "hex": false}
	reg := catalog.Default()
	for _, e := range reg.List() {
		want, ok := without[string(e.ID)]
		if !ok {
			t.Errorf("%s is not in this list: say whether its packages have a document", e.ID)
			continue
		}
		if got := e.NoPackageDocument != ""; got != want {
			t.Errorf("%s: says its packages have no document: %v, want %v", e.ID, got, want)
		}
	}
}
