package all

import (
	"maps"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_API_079_EveryFormatWithPackageScreensCountsTheFetchesOfItsVersionsByItsProtocol holds the rule of what a fetch of a version
// is for every registered format (ADR-205): each format with package screens declares it, and each declaration is the one its protocol
// calls for. A format added to Quader is in this list or the test fails.
func TestR_API_079_EveryFormatWithPackageScreensCountsTheFetchesOfItsVersionsByItsProtocol(t *testing.T) {
	want := map[formats.ID]formats.VersionFetch{
		"npm":     formats.FetchLeadFile, // the tarball; the packument and the provenance bundle are none
		"nuget":   formats.FetchLeadFile, // the .nupkg; the registration, the flat-container index and the .nuspec are none
		"ansible": formats.FetchLeadFile, // the collection archive; the version documents are none
		"deb":     formats.FetchAnyFile,  // the package file of every architecture; the indexes are none
		"oci":     formats.FetchDocument, // the tag's manifest by the tag or by its digest; a HEAD and the platform manifests are none
		"clamav":  formats.FetchLeadFile, // the container of the version; its detached signature is none (R-CLAMAV-007)
		// The module archive; the versions list and the download answer are none (R-TF-005).
		"terraform": formats.FetchLeadFile,
		// Any file of the commit: each is what a client asked for of the version; the model info, the tree and the refs are none (R-HF-002).
		"huggingface": formats.FetchAnyFile,
		// The tag's manifest by the tag; its blobs and a manifest by digest are none (formats/ollama.md R-OLL-003).
		"ollama": formats.FetchDocument,
		// Any wheel or sdist: each is the whole version for its platform; the pages and a wheel's .metadata are none (R-PYPI-008).
		"pypi": formats.FetchAnyFile,
		// The chart archive; its provenance file and the index are none (formats/helm.md R-HELM-001).
		"helm": formats.FetchLeadFile,
		// The module zip; its .mod, which the module graph reads of many versions, its .info and the list are none (formats/go.md R-GO-001).
		"go": formats.FetchLeadFile,
		// The POM, which every resolve reads; the JARs, the checksum files and the documents are none (formats/maven.md Q-MVN-24).
		"maven": formats.FetchLeadFile,
		// The package file of any architecture directory: each is the whole version for its architecture; the indexes are none
		// (formats/alpine.md R-APK-001).
		"apk": formats.FetchAnyFile,
		// The package file of any subdir and build: each is the whole version for its subdir and build; the indexes and the shards are
		// none (formats/conda.md R-CONDA-001, Q-CONDA-33).
		"conda": formats.FetchAnyFile,
		// The package file of any root: each is the whole version for its architecture; the metadata and the key files are none
		// (formats/rpm.md R-RPM-002).
		"rpm": formats.FetchAnyFile,
		// The .crate; an index file, which a resolution reads of many crates, config.json and the web API are none
		// (formats/cargo.md R-CARGO-001).
		"cargo": formats.FetchLeadFile,
		// The archive; packages.json and a package's documents, which a resolution reads of many packages, are none (formats/composer.md
		// R-COMPOSER-001).
		"composer": formats.FetchLeadFile,
		// Any .gem: each is the whole version for its platform; the compact index, the specs files, a .rz and the attestations kept beside a
		// .gem are none (formats/rubygems.md R-GEMS-001, Q-GEMS-37).
		"rubygems": formats.FetchAnyFile,
		// The archive; a listing and a version's document, which a resolution reads of many packages, are none (formats/pub.md
		// R-PUB-001).
		"pub": formats.FetchLeadFile,
		// conanfile.py of every recipe revision, which every install of the version reads first; a binary's files are none
		// (formats/conan.md R-CONAN-001, Q-CONAN-42, architecture.md Q-ARCH-1407).
		"conan": formats.FetchLeadName,
		// Any package file: each is the whole version for its contrib directory; an index, which an install reads of every package, is
		// none (formats/cran.md R-CRAN-001).
		"cran": formats.FetchAnyFile,
		// Any platform's .vsix: each is the whole version for its platform; a document, the gallery's answer, a .sigzip and an asset read
		// from a .vsix are none (formats/vsx.md R-VSX-001).
		"vsx": formats.FetchAnyFile,
		// The tarball; packages/<name>, which a resolution reads of many packages, names, versions and the documentation tarball are
		// none (formats/hex.md R-HEX-001).
		"hex": formats.FetchLeadFile,
	}
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		d := f.Descriptor()
		if f.View() == nil {
			if _, listed := want[d.ID]; listed {
				t.Errorf("%s has no package screens any more: take it out of this list", d.ID)
			}
			continue
		}
		seen[d.ID] = true
		rule, ok := want[d.ID]
		switch {
		case !ok:
			t.Errorf("%s has package screens and is not in this list: decide what a fetch of its versions is (R-API-079)", d.ID)
		case d.VersionFetch != rule:
			t.Errorf("%s declares the fetch %s, want %s", d.ID, d.VersionFetch, rule)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and has no package screens", id)
		}
	}
}

// TestR_REPO_065_EveryFormatDeclaresItsProbes pins, per format, the requests that name exactly one version or file of a remote
// repository without fetching its content and so may start its background download (W-25). A new format with the class remote, and a
// route that becomes a probe or stops being one, fails here until the table says so; a format without the class remote declares none.
// "file" marks a probe of one file, whose download is that file and what it names, not its version (ProbeRoute.File, ADR-552).
func TestR_REPO_065_EveryFormatDeclaresItsProbes(t *testing.T) {
	want := map[formats.ID][]string{
		"npm":     {"GET npm.version.get", "HEAD npm.version.get", "HEAD npm.tarball.get"},
		"nuget":   {"GET nuget.registration.leaf", "HEAD nuget.registration.leaf", "GET nuget.flatcontainer.nuspec", "HEAD nuget.flatcontainer.nuspec", "HEAD nuget.flatcontainer.nupkg", "HEAD nuget.v2.download"},
		"ansible": {"GET ansible.version.get", "HEAD ansible.version.get", "HEAD ansible.artifact.get", "HEAD ansible.role.archive"},
		"deb":     {"HEAD deb.pool.get", "HEAD deb.dists.file", "HEAD deb.flat.file", "HEAD deb.members.get"},
		"oci":     {"GET oci.manifest.get.tag", "HEAD oci.manifest.get.tag", "HEAD oci.manifest.get.digest file", "HEAD oci.blob.get file"},
		"generic": {"HEAD generic.get file"}, // a HEAD of a file names that file (R-GENERIC-023)
		"clamav":  nil,                       // no class remote (R-CLAMAV-001)
		// A HEAD of a mirrored provider's zip; the version document names every platform and is no probe (R-TF-016).
		"terraform": {"HEAD terraform.mirror.archive file"},
		// The model info of a branch or of a revision names one commit; a HEAD of a file names that file (R-HF-012); a dataset's twins
		// are the same probes (R-HF-044).
		"huggingface": {
			"GET huggingface.model.get", "HEAD huggingface.model.get", "GET huggingface.revision.get", "HEAD huggingface.revision.get", "HEAD huggingface.file.get file",
			"GET huggingface.dataset.get", "HEAD huggingface.dataset.get", "GET huggingface.dataset.revision.get", "HEAD huggingface.dataset.revision.get",
			"HEAD huggingface.dataset.file.get file",
		},
		// The manifest of a tag names one model or list; a blob names no version and is fetched under the tag's probe (R-OLL-016).
		"ollama": {"GET ollama.manifest.get.tag", "HEAD ollama.manifest.get.tag"},
		// A HEAD of a distribution file names its version; a page and a .metadata are none (formats/pypi.md Q-PYPI-15).
		"pypi": {"HEAD pypi.file.get"},
		// A HEAD of a chart archive names its version; the index is no probe (formats/helm.md Q-HELM-18).
		"helm": {"HEAD helm.chart.get"},
		// A HEAD of a module zip names its version's .mod and zip; a list is no probe (formats/go.md R-GO-013).
		"go": {"HEAD go.zip.get"},
		// A HEAD of a version's file names its version; a document is no probe (formats/maven.md R-MVN-015).
		"maven": {"HEAD maven.file.get"},
		// A HEAD of a package file names its version; an index is no probe (formats/alpine.md R-APK-015).
		"apk": {"HEAD apk.package.get"},
		// A HEAD of a package file names that file; a version's other builds and subdirs are left alone (formats/conda.md R-CONDA-016).
		"conda": {"HEAD conda.file.get file"},

		// A HEAD of a package file names its version, by its own path or by a virtual repository's member path; metadata are no probe
		// (formats/rpm.md R-RPM-015, R-RPM-019).
		"rpm": {"HEAD rpm.package.get", "HEAD rpm.member.get"},
		// A HEAD of a .crate names its version; an index file is no probe (formats/cargo.md R-CARGO-018).
		"cargo": {"HEAD cargo.crate.get"},
		// A HEAD of a remote's archive names its version; a document is no probe (formats/composer.md R-COMPOSER-018).
		"composer": {"HEAD composer.dist.get"},
		// A HEAD of a remote's .gem names that file of its version; a document and a .rz are no probe (formats/rubygems.md
		// R-GEMS-015).
		"rubygems": {"HEAD rubygems.gem.get file"},
		// A HEAD of a remote's archive names its version; a listing is no probe (formats/pub.md R-PUB-017).
		"pub": {"HEAD pub.archive.get"},
		// A HEAD of a recipe revision's conanfile.py names its version; a JSON answer is no probe (formats/conan.md R-CONAN-020).
		"conan": {"HEAD conan.recipe.file"},
		// A HEAD of a source package or a binary names that file; the version's other files are left alone (formats/cran.md R-CRAN-019).
		"cran": {"HEAD cran.file.get file"},
		// A HEAD of a remote's .vsix names that file of its version and platform; a document is no probe (formats/vsx.md R-VSX-012).
		// The gallery's probes come with its answers (R-VSX-017, package VSX-8).
		"vsx": {"HEAD vsx.file.get file", "HEAD vsx.file.platform.get file"},
		// A HEAD of a remote's tarball names its release; packages/<name> names every release and is no probe (formats/hex.md R-HEX-017).
		"hex": {"HEAD hex.tarball.get"},
	}
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		d := f.Descriptor()
		seen[d.ID] = true
		rule, ok := want[d.ID]
		if !ok {
			t.Errorf("%s is not in this list: declare its probes (R-REPO-065)", d.ID)
			continue
		}
		var got []string
		for _, p := range d.Probes {
			k := p.Method + " " + p.Route
			if p.File {
				k += " file"
			}
			got = append(got, k)
		}
		if strings.Join(got, ", ") != strings.Join(rule, ", ") {
			t.Errorf("%s declares the probes %v, want %v", d.ID, got, rule)
		}
		if !d.Supports(formats.Remote) && len(d.Probes) > 0 {
			t.Errorf("%s has no class remote and declares probes", d.ID)
		}
		if d.Supports(formats.Remote) && len(d.Probes) == 0 {
			t.Errorf("%s has the class remote and declares no probe; the owner's rule holds every format (R-REPO-065)", d.ID)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and not registered", id)
		}
	}
}

// TestR_REPO_065_AProbeIsAProbeThroughAVirtualRepositoryToo pins that a format with the classes remote and virtual answers its probes
// through a virtual address as well: every probe route serves the class virtual, unless this list names why the virtual repository
// serves that request on another route that is itself a probe. Each format's own test asserts that the virtual handler tells the host.
func TestR_REPO_065_AProbeIsAProbeThroughAVirtualRepositoryToo(t *testing.T) {
	remoteOnly := map[string]string{
		// A flat repository is an upstream's layout; a virtual repository serves its files by the member path of its index.
		"deb.flat.file": "deb.members.get",
		// So is the layout of an archive that keeps its package files below dists/.
		"deb.dists.file": "deb.members.get",
	}
	for _, f := range formats.List() {
		d := f.Descriptor()
		if !d.Supports(formats.Remote) || !d.Supports(formats.Virtual) {
			continue
		}
		routes := map[string]*formats.Route{}
		for _, r := range f.Routes() {
			routes[r.Name] = &r
		}
		probes := map[string]bool{}
		for _, p := range d.Probes {
			probes[p.Route] = true
		}
		for _, p := range d.Probes {
			if routes[p.Route].ServesClass(formats.Virtual) {
				continue
			}
			instead, ok := remoteOnly[p.Route]
			switch {
			case !ok:
				t.Errorf("%s: the probe %s %s does not serve the class virtual; a probe through a virtual repository starts the download too (Q-REPO-367)", d.ID, p.Method, p.Route)
			case !probes[instead] || !routes[instead].ServesClass(formats.Virtual):
				t.Errorf("%s: %s is answered on %s through a virtual repository, which is no probe of the class virtual", d.ID, p.Route, instead)
			}
		}
	}
}

// TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs holds the table of R-OPS-049 "The unit per format" (the owner's rule of
// 2026-11-26, ADR-295): every format with the class remote declares what one download from an upstream is for it, and the declaration
// is the table's. A format added later fails here until its row says what a person asks for when its client downloads.
func TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs(t *testing.T) {
	want := map[formats.ID]formats.DownloadUnit{
		"npm":         formats.DownloadUnitVersion, // a version's tarball
		"nuget":       formats.DownloadUnitVersion, // a version's package, with its symbols package fetched at once
		"ansible":     formats.DownloadUnitVersion, // a collection version's archive; a role's archive
		"deb":         formats.DownloadUnitVersion, // a binary package's file; a source package's .dsc with its tarballs
		"oci":         formats.DownloadUnitImage,   // the image with its manifests, configs, layers and attestations
		"generic":     formats.DownloadUnitFile,    // one file (R-GENERIC-023)
		"clamav":      formats.DownloadUnitUndeclared,
		"terraform":   formats.DownloadUnitFile,    // one platform's zip of a provider version (R-TF-016)
		"huggingface": formats.DownloadUnitVersion, // the files of one commit one caller fetches (R-HF-002)
		"ollama":      formats.DownloadUnitImage,   // a tag pulled with its manifest, its config and its layers (R-OLL-016)
		"pypi":        formats.DownloadUnitVersion, // the files of one version one caller fetches (R-PYPI-014)
		"helm":        formats.DownloadUnitVersion, // a chart archive and its .prov one caller fetches (R-HELM-001)
		"go":          formats.DownloadUnitVersion, // a version's .mod and zip one caller fetches (formats/go.md R-GO-001)
		"maven":       formats.DownloadUnitVersion, // a version's POM, JAR and sources one caller fetches (formats/maven.md Q-MVN-24)
		"apk":         formats.DownloadUnitVersion, // a package file one caller fetches (formats/alpine.md R-APK-015)
		"conda":       formats.DownloadUnitVersion, // a package file one caller fetches (formats/conda.md R-CONDA-001)

		"rpm": formats.DownloadUnitVersion, // the package files of one version one caller fetches (formats/rpm.md R-RPM-001)
		// A version is one .crate (formats/cargo.md R-CARGO-001).
		"cargo": formats.DownloadUnitVersion,
		// A version is one archive (formats/composer.md R-COMPOSER-016).
		"composer": formats.DownloadUnitVersion,
		// A version is one .gem of each platform it is built for (formats/rubygems.md R-GEMS-015).
		"rubygems": formats.DownloadUnitVersion,
		// A version is one archive (formats/pub.md R-PUB-001).
		"pub": formats.DownloadUnitVersion,
		// The files of a recipe and of a binary of one version one caller fetches (formats/conan.md R-CONAN-018).
		"conan": formats.DownloadUnitVersion,
		// A package file one caller fetches: a source package or one binary (formats/cran.md R-CRAN-019).
		"cran": formats.DownloadUnitVersion,
		// A version is one .vsix of each target platform it is built for (formats/vsx.md R-VSX-001).
		"vsx": formats.DownloadUnitVersion,
		// A release is one tarball (formats/hex.md R-HEX-017).
		"hex": formats.DownloadUnitVersion,
	}
	for _, f := range formats.List() {
		d := f.Descriptor()
		rule, ok := want[d.ID]
		switch {
		case !ok:
			t.Errorf("%s is not in this list: write its row into R-OPS-049 and here (R-OPS-053)", d.ID)
		case d.DownloadUnit != rule:
			t.Errorf("%s declares the download unit %d, want %d", d.ID, d.DownloadUnit, rule)
		}
	}
}

// TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck lists every registered format with the routes that declare that every client
// of the format checks a digest (Route.ClientDigest.Checks, ADR-243), the only routes that may hand a download to a signed link of the
// object store (R-STOR-070). A format added later, or a declaration changed, fails here until its row says so: a declaration is a
// reviewed act with its evidence, never a default (the rule of evidence and the table of R-STOR-071).
func TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck(t *testing.T) {
	want := map[formats.ID][]string{
		"oci":     {"oci.blob.get"},         // the digest in the path; the manifest by digest declares nothing
		"npm":     nil,                      // Yarn 4 installs a tarball whose object was altered (Q-STOR-354)
		"ansible": {"ansible.artifact.get"}, // artifact.sha256 of the collection version; a role archive declares nothing
		"nuget":   nil,                      // no client's check was read
		"deb":     nil,                      // apt's hash path was not read
		"generic": nil,                      // no routes; /files/ is never a link
		"clamav":  nil,                      // freshclam was not researched, and its routes are Metadata
		// A provider zip: shasum and its line of the signed SHA256SUMS; SHA256SUMS, its signatures and a module archive declare nothing
		// (formats/terraform.md R-TF-005, R-TF-007).
		"terraform": {"terraform.provider.zip"},
		// No client's check was read: huggingface_hub compares the size of a download with the HEAD's, llama.cpp checks nothing
		// (formats/huggingface.md, the platform facts), so no route may hand a download to a signed link.
		"huggingface": nil,
		// Ollama checks the digest of every blob, but a signed link would leave the host its grant names (formats/ollama.md Q-OLL-5).
		"ollama": nil,
		// No client's check of a download was read for this declaration; the pages that name each file's SHA-256 are not built yet.
		"pypi": nil,
		// Helm checks an archive against the index's digest, but the index is not served yet (formats/helm.md R-HELM-006).
		"helm": nil,
		// The go command checks a zip and a .mod against go.sum and the checksum database; which routes may hand a download to a signed
		// link is decided with the class remote (formats/go.md R-GO-011, package GO-4).
		"go": nil,
		// Maven checks a download against its .sha1, by default with a warning only; which routes may hand a download to a signed link
		// is decided with the class remote (formats/maven.md R-MVN-012, package MVN-4).
		"maven": nil,
		// apk checks a package against the identity its signed index names, but the indexes are not built yet (formats/alpine.md
		// R-APK-006, package APK-3).
		"apk": nil,
		// conda, mamba and pixi are said to check a file against the sha256 its record names; no client has been run against Quader
		// to show it yet (formats/conda.md R-CONDA-005, package CONDA-13).
		"conda": nil,
		// dnf checks a package against the checksum its signed repomd.xml names, but the metadata is not built yet (formats/rpm.md
		// R-RPM-005, package RPM-5).
		"rpm": nil,
		// A .crate: Cargo checks it against the cksum of its index line (formats/cargo.md R-CARGO-002).
		"cargo": {"cargo.crate.get"},
		// A local's archive: Composer checks it against the shasum of its dist; a remote's archive declares nothing, since a
		// version-control host's dist names no shasum (formats/composer.md R-COMPOSER-006, Q-COMPOSER-21).
		"composer": {"composer.archive.get"},
		// Bundler checks a .gem against the checksum of its info line, gem install checks nothing, so no route declares
		// (formats/rubygems.md Q-GEMS-40).
		"rubygems": nil,
		// An archive: dart pub checks it against the listing's archive_sha256 and follows a redirect to another origin without its token
		// (formats/pub.md R-PUB-002).
		"pub": {"pub.archive.get"},
		// Conan compares no download with a digest; it looks only that the manifest is among the files (formats/conan.md R-CONAN-002).
		"conan": nil,
		// R checks a downloaded file against the index's MD5sum, but the index is not served yet; R-STOR-071's row comes with package
		// CRAN-6 (formats/cran.md R-CRAN-005).
		"cran": nil,
		// No editor compares a .vsix with a digest; VSCodium and code-server switch VS Code's own signature check off (formats/vsx.md
		// R-VSX-015).
		"vsx": nil,
		// A tarball: Mix and rebar3 follow a redirect to another origin and check it against the outer checksum of the signed
		// packages/<name>; documentation has no checksum in the registry and declares nothing (formats/hex.md Q-HEX-57).
		"hex": {"hex.tarball.get"},
	}
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		d := f.Descriptor()
		seen[d.ID] = true
		rule, ok := want[d.ID]
		if !ok {
			t.Errorf("%s is not in this list: add its row with the routes whose clients check a digest, none without evidence (R-STOR-071)", d.ID)
			continue
		}
		var got []string
		for _, r := range f.Routes() {
			if !r.ClientDigest.Checks {
				continue
			}
			got = append(got, r.Name)
			if r.ClientDigest.Against == "" || r.ClientDigest.Evidence == "" {
				t.Errorf("%s: route %s declares without what its clients compare against and the evidence", d.ID, r.Name)
			}
		}
		if strings.Join(got, ", ") != strings.Join(rule, ", ") {
			t.Errorf("%s declares that the clients of %v check a digest, want %v", d.ID, got, rule)
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and not registered", id)
		}
	}
}

// TestR_ARCH_008_TheRoutesThatReadContentAsADocument pins every registered route that declares that it reads content as a document
// (Route.ContentAsDocument, Q-ARCH-140600), with the requirement or decision that allows it: a read on such a route is no artifact read,
// so a declaration is a reviewed line here. Unit tier, milliseconds, no data.
func TestR_ARCH_008_TheRoutesThatReadContentAsADocument(t *testing.T) {
	want := map[string]string{
		"clamav.container.get": "Q-CLAMAV-2",
		"clamav.signature.get": "Q-CLAMAV-2",
		"npm.attestations.get": "R-SIG-028",
		"oci.referrers":        "Q-OCI-140",
		// The cut of a root's repomd.xml is made of the root's stored lists.
		"rpm.repomd.get": "Q-RPM-93",
		// A version's manifest, readme, licence and icon are members of its stored .vsix.
		"vsx.file.document":          "R-VSX-008",
		"vsx.file.platform.document": "R-VSX-008",
		"vsx.gallery.asset.document": "R-VSX-008",
	}
	got := map[string]string{}
	for _, f := range formats.List() {
		for _, r := range f.Routes() {
			if r.ContentAsDocument.Declared() {
				got[r.Name] = r.ContentAsDocument.Decided
			}
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("the routes that read content as a document are %v, want %v", got, want)
	}
}

func TestCatalog(t *testing.T) {
	t.Run("R-GENERIC-001 R-REPO-003 the generic format is in the catalog and lists the local, the remote and the virtual class", func(t *testing.T) {
		f, ok := formats.Lookup("generic")
		if !ok {
			t.Fatal("generic is not registered by formats/all")
		}
		d := f.Descriptor()
		if d.ID != "generic" || !d.Supports(formats.Local) || !d.Supports(formats.Remote) || !d.Supports(formats.Virtual) {
			t.Fatalf("descriptor = %+v", d)
		}
	})
}
