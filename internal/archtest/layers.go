package archtest

import (
	"fmt"
	"sort"
	"strings"
)

// layer orders the packages of R-ARCH-002. A package may import packages of its
// own layer or a lower one; a lower layer never imports a higher one.
type layer int

const (
	layerLeaf layer = iota // every package the table below marks layerLeaf (config, errs, the formats' rules): usable from every layer

	layerInfra  // meta/postgres, blob, cluster, outbound, secrets
	layerDomain // repository, proxy, virtual, formatdata, authz, project, auth, jobs, audit, backup, manual, mirror, remotecuration/{rules/store,catalogue,queue,requests,retention}
	layerEdge   // httpserver, api/v1, webui, formats
	layerApp    // the composition root
	layerCmd    // the binaries
)

func (l layer) String() string {
	switch l {
	case layerLeaf:
		return "leaf"
	case layerInfra:
		return "infrastructure"
	case layerDomain:
		return "domain"
	case layerEdge:
		return "edge"
	case layerApp:
		return "composition root"
	case layerCmd:
		return "command"
	}
	return fmt.Sprintf("layer(%d)", int(l))
}

type layerRule struct {
	prefix string
	layer  layer
}

// layerTable assigns a layer by the longest matching path prefix. A package
// under internal/ that matches none fails the test, so a new package cannot
// escape the rules: add it here (and to R-ARCH-003).
func layerTable() []layerRule {
	return []layerRule{
		{"internal/config", layerLeaf},
		{"internal/errs", layerLeaf},
		{"internal/buildinfo", layerLeaf},
		// The identity of a repository and of the objects of a project, and the one parser of protocol and raw-file
		// paths (Q-REPO-212): standard library only, so that the authorization engine, the formats, the edge and the
		// Bastion spell one address.
		{"internal/qname", layerLeaf},
		{"internal/observability", layerLeaf},
		{"internal/cache", layerLeaf},
		{"internal/meta", layerLeaf},
		{"internal/backup/tables", layerLeaf},
		// The port of the backup target and its in-memory fake: standard library only, so that the backup target over S3 (internal/blob/s3/s3target)
		// implements it without importing a domain package (R-BAK-002, Q-BAK-15).
		{"internal/backup/target", layerLeaf},
		// The on-target format of backups (IDs, layout, manifest, blob lists): standard library and zstd only, a leaf so that the
		// S3 sink of a restore (internal/blob/s3/s3target) can name its digest type without importing a domain package (R-BAK-021).
		{"internal/backup/format", layerLeaf},
		{"internal/tlsfiles", layerLeaf},
		// The one write of a large local file, flushed every 32 MiB (vulnerability-scanning.md Q-VULN-225, storage.md Q-STOR-486):
		// standard library only, so the scanner units, the upload spool and the Bastion write their files the same way.
		{"internal/syncwrite", layerLeaf},
		// The turn of a write-only buffer's flushes (architecture.md R-ARCH-032, Q-ARCH-48830): standard library only, so that every
		// buffer, of a domain package or of the tokens, waits the same way.
		{"internal/flushslot", layerLeaf},
		// The one case fold of text (ha-and-helm.md R-HA-013, Q-HA-511): standard library and golang.org/x/text only, so that the
		// writers that store a folded column, the searches that fold a question and the migration Job's fill fold alike.
		{"internal/textfold", layerLeaf},
		// The one rule for foreign text the database takes (architecture.md Q-ARCH-1564): standard library only, so that a format, a data
		// port, the signature checks and a sign-in clean or refuse the same characters.
		{"internal/storedtext", layerLeaf},
		// The row decision of a listing compiled into data a statement applies (api-and-ui.md Q-API-165): the catalog's rewrite rules
		// and the standard library only, a leaf so that the decision point compiles it, the package view and a format's search hand it
		// to their statements and the tests evaluate it in Go.
		{"internal/rowfilter", layerLeaf},
		// The OpenPGP signer and verifier of the Debian repositories (R-DEB-015, R-DEB-016, R-DEB-020, Q-ARCH-383): with the verifier of
		// OpenPGP signatures on artifacts (internal/signatures/scheme/openpgp, signatures.md R-SIG-006) the only importer
		// of the OpenPGP module, standard library otherwise. A leaf so that the format (edge), its data port (domain) and the
		// repository service's creation hook can all use it.
		{"internal/openpgp", layerLeaf},
		{"internal/formats/catalog", layerLeaf},
		// The built-in project upstream (R-REPO-066 to R-REPO-070, ADR-209): its names, the states of its repositories and the
		// repositories the product declares from the catalog. The catalog, qname and the standard library only, so that the
		// repository model, the project service, the authorization engine and the edge read one set of names.
		{"internal/wellknown", layerLeaf},
		// The renderer of the status badges (api-and-ui.md R-API-087): the standard library only, a pure function of a state, so that
		// the main installation's address and a Bastion's draw the same pictures and the Bastion imports nothing of the main installation.
		{"internal/statusbadge", layerLeaf},
		// The main installation's kept badges (00172): the table's one door, below the renderer it stores the pictures of.
		{"internal/statusbadge/store", layerDomain},
		// The links to one stored file (storage.md R-STOR-112, 00173): the table's one door, the lookup of the link route and the replay
		// of a revocation. A domain package beside the item store, which revokes a removed file's links through it.
		{"internal/filelinks", layerDomain},
		// The rows a serve-time check decides on, read by the item lookup (R-ARCH-027): plain types, no imports. A leaf so that
		// the item store, the format contract and the remote engine spell one type.
		{"internal/servefacts", layerLeaf},
		// The one builder of an upstream address below a remote's URL (repositories-and-proxy.md R-REPO-025): errs and the standard
		// library only, a leaf so that the remote engine and every format's adapter encode each path segment the same way.
		{"internal/upstreamurl", layerLeaf},
		// The one rule of a host pattern (repositories-and-proxy.md R-REPO-024, R-REPO-034): the standard library only, a leaf so that a
		// remote's extraHosts and a client certificate's hosts are refused alike.
		{"internal/hostpattern", layerLeaf},
		// The checksum files beside a stored file (storage.md R-STOR-010): errs and the standard library only, a leaf so that the
		// generic layer, a format that declares catalog.Facts.ChecksumSidecars and the conformance kit read and check them alike.
		{"internal/sidecar", layerLeaf},
		{"internal/hopmark", layerLeaf},
		// The one way to run code off a request's goroutine (R-ARCH-028): the standard library only, a leaf so that the engines, the
		// formats, the Bastion and the documentation site start their goroutines through it and a panic there is a request's 500, not
		// the end of the process.
		{"internal/panics", layerLeaf},
		// The bidirectional controls (R-ARCH-005): the standard library alone, a leaf so that the path rule, the formats' name rules and
		// the display names refuse one set.
		{"internal/bidi", layerLeaf},
		// The network a client address counts as (R-AUTH-038): the standard library only, a leaf so that the limits, the audit
		// aggregation of the CI exchange, the Bastion and the documentation search fold an address alike.
		{"internal/clientnet", layerLeaf},
		// The one way to print a text Quader did not write in a command's plain output (R-ARCH-001, Q-BAK-900): the standard library only.
		{"internal/termtext", layerLeaf},
		// The charge of a request's own work memory (R-ARCH-005 step 4, Q-ARCH-1080): the standard library only, a leaf so that the
		// formats and the avatar processor charge a parse or a decode to the memory guard of the edge through the request's context.
		{"internal/workmem", layerLeaf},
		// The untrusted-content limits and bounded readers import errs, workmem, the decoders and the standard library. They are a leaf since
		// the vulnerability scanning (Q-VULN-23): the OSV decoder (internal/vuln/osv, a leaf like the other pure parsers)
		// reads the advisory archives through them, and a leaf may not import an edge package.
		{"internal/formats/untrusted", layerLeaf},
		// The encoding of a version's stored sort key imports only the standard library: a leaf so that the formats, their rule
		// libraries (the Debian version order, the image tag order) and the host's package writer spell one encoding (Q-API-429).
		{"internal/formats/versionkey", layerLeaf},
		// The rules every format that builds its index shares (R-REPO-081): the time an index is dated with, the retention of superseded
		// generations, the outcomes of a build and the wait list of the index state read. The standard library alone, a leaf so that each
		// format's builder (domain) and the management API (edge) decide by one rule.
		{"internal/formats/indexbuild", layerLeaf},
		// The tag that stands for a member of a virtual repository in an answer (endpoints.md R-EP-018): the standard library alone, a
		// leaf so that a format (edge) and the job that merges its index (domain) write and read one tag.
		{"internal/formats/membertag", layerLeaf},
		// The scan that bounds a YAML document's node tree before the YAML module builds it, and the tree's cost (formats/rubygems.md
		// Q-GEMS-34): the standard library alone, a leaf so that RubyGems' specification and pub's pubspec are bounded by one count.
		{"internal/formats/yamlscan", layerLeaf},
		{"internal/formats/scripttext", layerLeaf},
		// The NuGet rule libraries import only errs, the standard library and each other. They are leaves so that
		// the format (edge), its data port (domain) and the jobs that reindex can all use one parser (R-NUGET-003, R-NUGET-005).
		{"internal/formats/nuget/id", layerLeaf},
		{"internal/formats/nuget/version", layerLeaf},
		{"internal/formats/nuget/nupkg", layerLeaf},
		{"internal/formats/nuget/nuspec", layerLeaf},
		// The reader of a NuGet v2 query and the writer of the v2 documents (R-NUGET-040 to R-NUGET-042) import only errs, the rule
		// libraries above, the format's rows and the standard library: a leaf so that the format's v2 handlers and its remote's reader
		// of an upstream's v2 feed spell one syntax.
		{"internal/formats/nuget/odata", layerLeaf},
		// The symbol package rules and the PDB reader (R-NUGET-020, R-NUGET-021) import only the libraries above and the standard
		// library: a leaf so that the symbol push (edge) checks the signatures and the indexing job (domain) reads the keys one way.
		{"internal/formats/nuget/symbols", layerLeaf},
		// The NuGet v2 protocol (R-NUGET-040, R-NUGET-045) imports only the standard library: a leaf so that the format (edge)
		// reads an upstream's v2 feed and writes its own with one reader and writer.
		{"internal/formats/nuget/odata", layerLeaf},
		// The npm version order imports only errs and the standard library. It is a leaf so that the format (edge) and its data
		// port (domain) apply one dist-tag rule: the restore's journal replay withholds a version and moves the tags off it
		// (R-NPM-016, R-NPM-047).
		{"internal/formats/npm/semver", layerLeaf},
		// The npm manifest rules and the tarball reader import only errs, internal/formats/untrusted, the standard library and each
		// other. They are leaves so that the format (edge) and its data port (domain) read a tarball one way: the publish validates it,
		// and the job that describes a version a remote cached reads the stored one (R-NPM-050, R-NPM-051).
		{"internal/formats/npm/manifest", layerLeaf},
		{"internal/formats/npm/tarball", layerLeaf},
		// The Debian rule libraries import only errs, internal/formats/untrusted, internal/formats/indexbuild, the standard library and each other: the deb822
		// parser and writer (control), the package archive reader (debfile), dpkg's version order (version) and the index renderers
		// (index). They are leaves so that the format (edge), its data port and its jobs share one parser (R-DEB-002, R-DEB-007,
		// R-DEB-011, Q-ARCH-383). The values of the data port are internal/formats/deb/rows, a leaf by the rule below.
		{"internal/formats/deb/control", layerLeaf},
		{"internal/formats/deb/debfile", layerLeaf},
		{"internal/formats/deb/version", layerLeaf},
		{"internal/formats/deb/index", layerLeaf},
		// The reader of a Release document of an APT archive (Date, names, checksum section): control and rows only, shared by the
		// remote's format, its jobs and the builds that merge remote members (R-DEB-019, R-DEB-021).
		{"internal/formats/deb/release", layerLeaf},
		// The archive keyrings of the Debian and Ubuntu presets (Q-REPO-379): three embedded files and nothing else, a leaf so that the
		// format (edge) gives them to its presets and the signatures (domain) ship two of them as anchors (R-SIG-017).
		{"internal/formats/deb/archivekeys", layerLeaf},
		// The keys a Debian package is matched by against Debian's advisories (Q-DEB-149): the release table and the source rule, standard
		// library only, a leaf so that the format's adapter (edge) maps the advisory side and the scanning's store the stored side with one
		// rule (R-VULN-009).
		{"internal/formats/deb/advisorykey", layerLeaf},
		// The Ansible Galaxy rule libraries import only errs, internal/formats/untrusted, internal/formats/yamlscan (collection and
		// docgen, for the YAML tree's bound), internal/workmem (docgen, for what it holds), the standard library, the YAML module (one scalar of meta/runtime.yml) and each other: semantic versions and their sort key (version), the collection archive reader
		// (collection, with collectiontest, its builder of archives for tests), the Galaxy documents (galaxydoc), the generator and the markup
		// converter of the documentation of a collection (docgen, R-ANS-034, R-ANS-039) and the pure merge of
		// version lists (merge). They are leaves so that the format (edge), its data port and the importer share one reader and one
		// renderer (R-ANS-002, R-ANS-004, R-ANS-010, R-ANS-022). The values of the data port are internal/formats/ansible/rows, a leaf
		// by the rule below.
		{"internal/formats/ansible/version", layerLeaf},
		{"internal/formats/ansible/collection", layerLeaf},
		{"internal/formats/ansible/galaxydoc", layerLeaf},
		{"internal/formats/ansible/docgen", layerLeaf},
		{"internal/formats/ansible/merge", layerLeaf},
		// The reader of ClamAV's definition files imports only internal/formats/untrusted, errs and the standard library: the header,
		// the names, the functionality levels, the members of a container and a detached signature's count. A leaf so that the format
		// (edge), its data port and the malware scanning's database task share one parser (R-CLAMAV-003, R-MAL-033). The values of the
		// data port are internal/formats/clamav/rows, a leaf by the rule below.
		{"internal/formats/clamav/cvd", layerLeaf},
		// The OCI manifest and configuration reader imports only errs, internal/formats/untrusted, the format's rows and the standard
		// library. A leaf so that the format (edge) and its data port's job oci-describe read a stored manifest and its configuration one
		// way (R-OCI-040, Q-OCI-271).
		{"internal/formats/oci/manifest", layerLeaf},
		// The readers of a Helm chart import only internal/formats/untrusted, internal/openpgp, the YAML module and the standard library.
		// A leaf that names no format, so that the OCI and Helm formats read a chart's files, image list and provenance one way
		// (architecture.md Q-ARCH-1195, Q-ARCH-1210).
		{"internal/formats/chartarchive", layerLeaf},
		// The Terraform version grammar and its sort key import only internal/formats/versionkey and the standard library. A leaf so
		// that the format (edge) and its data port's job terraform-reindex order a module's versions one way (formats/terraform.md
		// R-TF-003, R-TF-011).
		{"internal/formats/terraform/version", layerLeaf},
		// The reader of a module's README imports only internal/formats/untrusted, the format's rows and the standard library. A leaf so
		// that the format (edge) reads it at a publish and a fill, and its data port's job terraform-reindex from a stored archive, one way
		// (formats/terraform.md R-TF-022).
		{"internal/formats/terraform/moduledoc", layerLeaf},
		{"internal/formats/terraform/hclread", layerLeaf},
		// The reader of a provider's documentation archive, shared by the publish and its data port's reindex (R-TF-023).
		{"internal/formats/terraform/providerdocs", layerLeaf},
		// The PyPI rule libraries import only internal/formats/versionkey, the standard library and each other: PEP 440's versions,
		// their sort key and specifier sets (pep440), PEP 503's project names (names) and the distribution files (dist). Leaves so that
		// the format (edge), its data port and the grading of Requires-Python (internal/vuln/runtimeeol) read a version one way
		// (formats/pypi.md R-PYPI-003 to R-PYPI-005).
		{"internal/formats/pypi/pep440", layerLeaf},
		{"internal/formats/pypi/names", layerLeaf},
		{"internal/formats/pypi/dist", layerLeaf},
		// The Conda rule libraries import only internal/formats/untrusted, internal/formats/versionkey, internal/formats/scripttext, errs,
		// workmem (condapkg, for the charge of its decoder), the standard library and each other: conda's VersionOrder and its sort key (version) and CEP-26's names,
		// the package file readers and the record (condapkg). Leaves so that the format (edge) and its data port read a file and order a
		// version one way (formats/conda.md R-CONDA-003 to R-CONDA-005, Q-CONDA-23).
		{"internal/formats/conda/version", layerLeaf},
		{"internal/formats/conda/condapkg", layerLeaf},
		// The codecs of a channel's indexes import only internal/formats/untrusted, condapkg, errs, the Zstandard module and the standard
		// library: the shard index and shards, the classic index's streaming writer and reader, the merge of a virtual's members. A leaf
		// so that the format (a local's indexes, a remote's read) and the job that builds a virtual's classic index write and read an
		// index one way (formats/conda.md R-CONDA-006, R-CONDA-007, R-CONDA-018, Q-CONDA-28).
		{"internal/formats/conda/repodata", layerLeaf},
		// The Helm version rule imports only github.com/Masterminds/semver/v3, internal/formats/versionkey and the standard library. A
		// leaf so that the format (edge) and its data port's extractor of kubeVersion, and the OCI format for a chart's dependencies,
		// read a constraint one way (formats/helm.md R-HELM-004, R-HELM-022; formats/oci.md Q-OCI-13060).
		{"internal/formats/helm/version", layerLeaf},
		// The Go module rule libraries import only golang.org/x/mod (never its zip, which starts processes), internal/formats/untrusted,
		// internal/formats/versionkey, errs, the standard library and each other: module paths and their case escape (modpath),
		// versions and their order (version), a go.mod's facts (gomodfile) and the module zip with its h1: hash (modzip). Leaves so that
		// the format (edge) and its data port read a module one way (formats/go.md R-GO-003 to R-GO-005).
		{"internal/formats/go/modpath", layerLeaf},
		{"internal/formats/go/version", layerLeaf},
		{"internal/formats/go/gomodfile", layerLeaf},
		{"internal/formats/go/modzip", layerLeaf},
		// The RPM rule libraries import only internal/formats/untrusted, the zstd and YAML modules, the standard library and each
		// other: the reader of a package file (rpmfile), rpm's version order and the name grammar (rpmver), the metadata's rendering,
		// reading and merging (repodata) and the writer of minimal packages for tests (rpmtest). Leaves so that the format (edge), its
		// data port and its jobs read a package and its metadata one way (formats/rpm.md R-RPM-003 to R-RPM-005).
		{"internal/formats/rpm/rpmfile", layerLeaf},
		{"internal/formats/rpm/rpmver", layerLeaf},
		{"internal/formats/rpm/repodata", layerLeaf},
		{"internal/formats/rpm/rpmtest", layerLeaf},
		// The rules of a local repository's index build that need no database (formats/rpm.md R-RPM-002, R-RPM-012): the root of a path at
		// the folder depth, the files of a generation, what a build gives up and when a retired root goes. It imports the leaves repodata
		// and formats/indexbuild; a leaf so that the format cuts a root and the data port's job builds and moves roots one way.
		{"internal/formats/rpm/build", layerLeaf},
		// The release keys of the presets' distributions, embedded and nothing else (formats/rpm.md R-RPM-017, Q-RPM-61): a leaf so that
		// the format and the signatures read them one way.
		{"internal/formats/rpm/keys", layerLeaf},
		// The keys an RPM package is matched by against Rocky Linux's, AlmaLinux's and openSUSE's advisories (formats/rpm.md R-RPM-027): the
		// release a package or its path names and the host rule of a remote, standard library only, a leaf so that the format's adapter
		// (edge) and the scanning's evaluation and report (domain) spell one key (R-VULN-009).
		{"internal/formats/rpm/advisorykey", layerLeaf},
		// The apk rule libraries import only errs, internal/formats/untrusted, internal/formats/versionkey, internal/formats/scripttext, the
		// standard library and each other: apk's version order and dependency grammar (version), the reader of a v2 package and its signatures (apkfile), the ADB
		// files of a v3 package and index (adb), the v2 index (apkindex) and the renderer of a directory's two indexes (dirindex). Leaves
		// so that the format (edge) reads a package and the data port's index build (domain) writes the indexes one way (formats/alpine.md
		// R-APK-003 to R-APK-008, architecture.md Q-ARCH-1334).
		{"internal/formats/apk/version", layerLeaf},
		{"internal/formats/apk/apkfile", layerLeaf},
		{"internal/formats/apk/adb", layerLeaf},
		{"internal/formats/apk/apkindex", layerLeaf},
		{"internal/formats/apk/dirindex", layerLeaf},
		{"internal/formats/apk/alpinekeys", layerLeaf},
		{"internal/formats/apk/openwrtkeys", layerLeaf},
		// The key an apk package is matched by against Alpine's advisories (formats/alpine.md R-APK-023): the branch a path names and the
		// host rule of a remote, standard library only, a leaf so that the format's adapter (edge) and the scanning's evaluation and report
		// (domain) spell one key (R-VULN-009).
		{"internal/formats/apk/advisorykey", layerLeaf},
		// The rules of the Maven 2 layout import only internal/formats/versionkey, the standard library and each other: Maven
		// Resolver's version order, its ranges and their sort key (version) and the layout's paths (layout). Leaves that name no
		// format, so that the formats maven and generic read a path and a version one way (formats/maven.md R-MVN-003, R-MVN-004;
		// formats/generic.md R-GENERIC-012, ADR-523).
		{"internal/formats/maven2/version", layerLeaf},
		{"internal/formats/maven2/layout", layerLeaf},
		// The Maven rule libraries import only the Maven 2 layout's leaves, internal/formats/untrusted, the standard library and each
		// other: the POM's facts (pom), the computed maven-metadata.xml (metadata), the archetype-catalog.xml (archetypes) and a JAR's
		// plugin prefix, class-file version and archetype's descriptor (jar). Leaves so that the format (edge), its data port and its
		// vulnerability adapter read a POM one way (formats/maven.md R-MVN-007, R-MVN-010, R-MVN-023, R-MVN-4900).
		{"internal/formats/maven/pom", layerLeaf},
		{"internal/formats/maven/metadata", layerLeaf},
		{"internal/formats/maven/jar", layerLeaf},
		{"internal/formats/maven/archetypes", layerLeaf},
		// The Cargo rule libraries import only errs, internal/formats/untrusted, internal/formats/versionkey, BurntSushi/toml (cargo/crate
		// alone, for Cargo.toml), the standard library and each other: crates.io's names, the canonical name and the index paths
		// (names), versions and Cargo's requirements (semver), the publish frame, its JSON and the index line (index) and the .crate
		// with its Cargo.toml (crate). Leaves so that the format (edge) and its data port read a crate one way (formats/cargo.md
		// R-CARGO-004, R-CARGO-005, R-CARGO-007, R-CARGO-010, Q-CARGO-29).
		{"internal/formats/cargo/names", layerLeaf},
		{"internal/formats/cargo/semver", layerLeaf},
		{"internal/formats/cargo/index", layerLeaf},
		{"internal/formats/cargo/crate", layerLeaf},
		// The Composer rule libraries import only errs, internal/formats/untrusted, internal/formats/versionkey (semver alone, for the
		// sort key), the standard library and each other: package names (names), versions and constraints after composer/semver
		// (semver), the metadata minifier (minify), composer.json found in the zip (archive) and a local's entry read from it (entry).
		// Leaves so that the format (edge), its data port and its vulnerability adapter read a name, a version and a constraint one way
		// (formats/composer.md R-COMPOSER-003 to R-COMPOSER-005, R-COMPOSER-010).
		{"internal/formats/composer/names", layerLeaf},
		{"internal/formats/composer/semver", layerLeaf},
		{"internal/formats/composer/minify", layerLeaf},
		{"internal/formats/composer/archive", layerLeaf},
		{"internal/formats/composer/entry", layerLeaf},
		// The RubyGems rule libraries import only errs, workmem and internal/formats/yamlscan (gemfile, for the YAML tree's bound and
		// charge), internal/formats/untrusted, internal/formats/versionkey, go.yaml.in/yaml/v3 (gemfile alone, its node API), the standard
		// library and each other: RubyGems' names and the paths of the index (names), versions, platforms and requirements (gemver), the
		// .gem and its specification (gemfile), the Marshal writer of the .rz and the specs files (marshal) and the compact index's lines
		// (index). Leaves so that the format (edge), its data port and its jobs read a gem one way (formats/rubygems.md R-GEMS-003 to
		// R-GEMS-006, Q-GEMS-4, Q-GEMS-5).
		{"internal/formats/rubygems/names", layerLeaf},
		{"internal/formats/rubygems/gemver", layerLeaf},
		{"internal/formats/rubygems/gemfile", layerLeaf},
		{"internal/formats/rubygems/marshal", layerLeaf},
		{"internal/formats/rubygems/index", layerLeaf},
		// The pub rule libraries import only errs, internal/formats/versionkey (pubver alone, for the sort key), the standard library and
		// each other: the client's name rule (names) and versions and constraints after pub_semver 2.2.1 (pubver). Leaves so that the
		// format (edge), its data port and its vulnerability adapter read a name, a version and a constraint one way (formats/pub.md R-PUB-003).
		{"internal/formats/pub/names", layerLeaf},
		{"internal/formats/pub/pubver", layerLeaf},
		// The pub readers of a package archive import only errs, workmem and internal/formats/yamlscan (pubspec, for the YAML tree's
		// bound and charge), internal/formats/untrusted (archive), go.yaml.in/yaml/v3 (pubspec alone, its node API), the standard library
		// and each other: the pubspec as JSON as Dart reads it (pubspec) and the archive with its paths, links and texts (archive)
		// (formats/pub.md R-PUB-004, Q-PUB-7).
		{"internal/formats/pub/pubspec", layerLeaf},
		{"internal/formats/pub/archive", layerLeaf},
		// The Conan rule libraries import only errs, internal/formats/versionkey, the standard library and each other: references, their
		// two forms and the search's pattern (refs) and versions and ranges after Conan 2.35.0 (version). Leaves so that the format
		// (edge), its data port and its exposure read a reference, a version and a range one way (formats/conan.md R-CONAN-003, R-CONAN-004).
		{"internal/formats/conan/refs", layerLeaf},
		{"internal/formats/conan/version", layerLeaf},
		// The Conan readers of a revision's leaves import only errs, internal/formats/untrusted (archive), the standard library and each
		// other: the manifest and its hash (manifest), conaninfo.txt and the package ID (conaninfo), the archives' members held to the
		// manifest (archive) and the recipe's facts read as written (recipe, the standard library alone). Leaves so that the upload, the
		// remote's fetch and the screens check and read a revision one way (formats/conan.md R-CONAN-012, R-CONAN-027).
		{"internal/formats/conan/manifest", layerLeaf},
		{"internal/formats/conan/conaninfo", layerLeaf},
		{"internal/formats/conan/archive", layerLeaf},
		{"internal/formats/conan/recipe", layerLeaf},
		// What a package signing plugin's file names (internal/formats/untrusted, the standard library): the format detects the file and
		// internal/signatures/scheme/conanplugin reads it (formats/conan.md R-CONAN-029).
		{"internal/formats/conan/pkgsign", layerLeaf},
		// The values that cross the Conan data port; the format (edge) and internal/formatdata/conan (domain) import it and neither
		// imports the other.
		{"internal/formats/conan/rows", layerLeaf},
		// The CRAN rule libraries import only errs, internal/formats/versionkey (version, for the sort key), internal/formats/untrusted
		// (the bounded xz reader), the standard library and each other: R's DCF, the reader of a DESCRIPTION and an index and the
		// renderer that writes only what it reads back (dcf), names, versions and dependencies after R 4.6.2's package_version
		// (version), and R's serialization of PACKAGES.rds and archive.rds (rds). Leaves so that the format (edge), its data port and its exposure read a DESCRIPTION, a version and an RDS stream one way
		// (formats/cran.md R-CRAN-003, R-CRAN-004, R-CRAN-005, R-CRAN-018).
		{"internal/formats/cran/dcf", layerLeaf},
		{"internal/formats/cran/version", layerLeaf},
		{"internal/formats/cran/rds", layerLeaf},
		// The reader of an R package file imports only errs, internal/formats/untrusted, the CRAN rule libraries above,
		// golang.org/x/text's charmap (for a DESCRIPTION's latin1 and latin2) and the standard library: the archive in a stream, its one top
		// directory, the DESCRIPTION, Built and the sums files held to the members. A leaf so that the upload, the remote's stored file and
		// the screens read a package file one way (formats/cran.md R-CRAN-004).
		{"internal/formats/cran/pkgfile", layerLeaf},
		// The Hex term formats import only the standard library and each other: the external term format of the API's bodies
		// (etf) and metadata.config's terms as hex_core reads them, never evaluated (erlterm, which returns etf's terms). Leaves so
		// that the format (edge), the tarball's reader and the remote read a client's term one way, within bounds and creating
		// nothing (formats/hex.md R-HEX-005, R-HEX-008).
		{"internal/formats/hex/etf", layerLeaf},
		{"internal/formats/hex/erlterm", layerLeaf},
		// The values that cross the CRAN data port; the format (edge) and internal/formatdata/cran (domain) import it and neither imports
		// the other.
		{"internal/formats/cran/rows", layerLeaf},
		// The Hex registry imports only errs, internal/formats/untrusted (the gzip bound), protowire and the standard library: the
		// messages of registry v2 with their unknown fields kept, the one RSA key's signature, and the root keys, key lists and
		// freshness header of an upstream like hex.pm. A leaf so that the format's renderer, its remote and the stub of an upstream
		// sign and verify one way (formats/hex.md R-HEX-004, R-HEX-016).
		{"internal/formats/hex/registry", layerLeaf},
		// Hex's names, versions and requirements import only the standard library: hex.pm's name rule, Elixir's Version with its
		// order, and Version.Requirement with its match. A leaf so that the format, its tarball's reader, its remote and its exposure
		// read a name, a version and a requirement one way (formats/hex.md R-HEX-003).
		{"internal/formats/hex/hexver", layerLeaf},
		// The Hex tarball's reader imports only errs, internal/formats/untrusted (the bounds of both tars and the gzip ratio), the Hex
		// leaves etf, erlterm and hexver, and the standard library: the four members, both checksums, the fields of metadata.config and
		// the README of contents.tar.gz, read in a stream and writing nothing. A leaf so that a publish, the remote and the malware
		// gate read a tarball one way (formats/hex.md R-HEX-005).
		{"internal/formats/hex/tarball", layerLeaf},
		// The values that cross the Hex data port; the format (edge) and internal/formatdata/hex (domain) import it and neither imports
		// the other.
		{"internal/formats/hex/rows", layerLeaf},
		// The VS Code extension rule libraries import only errs, internal/formats/versionkey (version alone, for the sort key), the
		// standard library and each other: extension IDs, their fold and the gallery's UUIDs (names), SemVer 2.0 as Open VSX holds it
		// (version), the target platforms (platform) and the gallery query's body with its bounds (query). Leaves so that the format
		// (edge), its data port and its exposure read an ID, a version, a platform and a query one way (formats/vsx.md R-VSX-003,
		// R-VSX-007, R-VSX-009).
		{"internal/formats/vsx/names", layerLeaf},
		{"internal/formats/vsx/version", layerLeaf},
		{"internal/formats/vsx/platform", layerLeaf},
		{"internal/formats/vsx/query", layerLeaf},
		// The vsx readers of a .vsix and its signature import only errs, internal/formats/untrusted, workmem (vsix alone, for what a
		// package.json costs to read), filippo.io/edwards25519 (sigzip alone, for the streaming Ed25519 check), the standard library and
		// each other: the two members that say what a .vsix is, both as written with their disagreements (vsix), and Open VSX's .sigzip
		// with its check against a PEM key (sigzip). Leaves so that a remote's fill and a local's publish read and check a .vsix one way
		// (formats/vsx.md R-VSX-014, R-VSX-015, Q-VSX-39).
		{"internal/formats/vsx/vsix", layerLeaf},
		{"internal/formats/vsx/sigzip", layerLeaf},
		// The key open-vsx.org signs with, the preset's vsx.upstreamKeys (formats/vsx.md R-VSX-016): one embedded file.
		{"internal/formats/vsx/openvsxkeys", layerLeaf},
		// The values that cross the VS Code extension data port; the format (edge) and internal/formatdata/vsx (domain) import it and
		// neither imports the other.
		{"internal/formats/vsx/rows", layerLeaf},
		{"internal/auth/scope", layerLeaf},
		// The CI federation's pure parts (R-CI-004, R-CI-010 to R-CI-014): reason names, the claim engine
		// and the subject-token validation import only the standard library and each other, so that the
		// authorization engine and the token package can carry their types. internal/auth/jws is the
		// shared compact-JWS verifier that internal/auth/oidc and the subject validation both use (Q-CI-19).
		{"internal/ci/reason", layerLeaf},
		{"internal/ci/claims", layerLeaf},
		{"internal/ci/subject", layerLeaf},
		{"internal/auth/jws", layerLeaf},
		// The vulnerability scanning's pure parts (R-VULN-006 to R-VULN-009, Q-VULN-23): the normalized advisory
		// records, the matcher over a format's version order and the OSV and KEV decoders import only the standard
		// library, errs, the untrusted-content limits and each other, so that the format contract can hand advisories to
		// a format and the format's adapter can be matched without the format importing the scanning's domain.
		{"internal/vuln/advisory", layerLeaf},
		{"internal/vuln/match", layerLeaf},
		{"internal/vuln/osv", layerLeaf},
		{"internal/vuln/metrics", layerLeaf}, // the collectors and names of R-VULN-024: the Prometheus client only
		// The verdict on the runtimes versions declare and the reader of the end-of-life data (R-VULN-038, R-VULN-056): the standard library,
		// the bounded JSON reader and the version rules of npm and Ansible Galaxy, all leaves, so that the formats' extractors and the report
		// judge with one rule.
		{"internal/vuln/runtimeeol", layerLeaf},
		// The mirror's discovery contract (R-REPO-050 to R-REPO-055, ADR-152): the types a format's lister and the mirror
		// engine share, standard library only, so the contract and the formats speak them and the engine imports no edge.
		{"internal/mirror/discover", layerLeaf},
		{"internal/mirror/quota", layerLeaf},
		{"docs/manual", layerLeaf}, // the embedded files of the manual, nothing but embed (R-API-054)
		// A scanner replica's report of itself (R-OPS-048, Q-OPS-223): the route, the body, its bounds and the loop that sends it. The
		// configuration's kinds, a UUID parser and the standard library only, so that the scanner (the composition root), the scan
		// listener's stage (auth) and its handler (edge) share one shape.
		{"internal/scanreport", layerLeaf},
		// The quader Bastion (R-BAS-001, Q-BAS-51): the wire contract, the answers' validity rules and the metrics are
		// leaves that the main installation's side and the Bastion's share or read; they import nothing of the module.
		{"internal/bastion/iface", layerLeaf},
		// Whether a Bastion's downloads are known to a sweep that deletes by a last download (R-BAS-140): pure, over iface. The main
		// installation's decision, so it lives beside the main side's packages and stays out of the Bastion's tree.
		{"internal/bastionmain/servedknown", layerLeaf},
		// The one reading of a forward both sides judge by (R-BAS-003, R-BAS-014): over iface and qname, outside iface, which imports the
		// standard library only.
		{"internal/bastion/forwardable", layerLeaf},
		// The bounds of the public catalogue's transfer (R-BAS-101, Q-BAS-345): figures both sides read, outside the interface's
		// shape so that a measurement moves them without a raise.
		{"internal/bastion/cataloguebounds", layerLeaf},
		{"internal/bastion/answers", layerLeaf},
		{"internal/bastion/metrics", layerLeaf},
		// The imprint and the privacy notice of an installation (R-UI-225, R-BAS-100): the choice of the text a locale shows, over a
		// renderer the caller hands in; the standard library only, so the main installation and the Bastion share it.
		{"internal/legaltext", layerLeaf},

		{"internal/meta/postgres", layerInfra},
		{"internal/blob", layerInfra},
		{"internal/cluster", layerInfra},
		{"internal/outbound", layerInfra},
		{"internal/secrets", layerInfra},
		// The Bastion's clients and stores: the main installation's client, the link client of a handover, the cache
		// backends, the shared state.
		{"internal/bastion/mainclient", layerInfra},
		{"internal/bastion/handover", layerInfra},
		{"internal/bastion/cache", layerInfra},
		{"internal/bastion/shared", layerInfra},
		// The in-process main installation of the Bastion's tests (and the spool double of the download buffer's).
		{"internal/bastion/maintest", layerInfra},

		{"internal/repository", layerDomain},
		// The custody of the repositories' signing keys (R-REPO-080): states, sealing, journal, replay; one for every format that
		// declares keys.
		{"internal/repokeys", layerDomain},
		{"internal/files", layerDomain},
		// The storage quotas of repositories and projects (storage.md R-STOR-029): their admission, the project quota and quota-watch.
		{"internal/quota", layerDomain},
		// The model of item properties (storage.md R-STOR-020, R-STOR-009): key and value rules, the reserved namespaces, the merge
		// patch, the header and the matrix parameters; no store, so the item store, the generic layer and the format host share it.
		{"internal/properties", layerLeaf},
		// The administrator's property sets (R-STOR-021) and their assignments to repositories.
		{"internal/properties/sets", layerDomain},
		{"internal/items", layerDomain},
		{"internal/packages", layerDomain},
		{"internal/uploads", layerDomain}, // the multi-request upload sessions (R-STOR-011)
		{"internal/manual", layerDomain},  // the embedded manual of the help area (R-API-054)
		// The docs search over the manual (R-AGENT-016 to R-AGENT-018): its own index database and its embedding model, linked by
		// cmd/quader-docs-search alone (CheckDocsSearchImports).
		{"internal/docssearch", layerDomain},
		// The Bastion's legal pages, rendered at start from its own configuration (R-BAS-100).
		{"internal/bastion/legal", layerDomain},
		{"internal/avatar", layerDomain}, // the user avatar: processing of the upload and the store (R-API-055)
		// The support bundles (operations-and-observability.md R-OPS-027): the store, the redaction, the parts, the collector and the job.
		{"internal/support", layerDomain},
		{"internal/proxy", layerDomain},
		{"internal/virtual", layerDomain},
		{"internal/formatdata", layerDomain},
		{"internal/authz", layerDomain},
		{"internal/project", layerDomain},    // projects, the unit of delegated administration (R-AUTHZ-026)
		{"internal/managed", layerDomain},    // the marker of what a provisioning pipeline writes (R-TFP-013)
		{"internal/visibility", layerDomain}, // the installation's default visibility level and the rules of levels the project and repository services share (R-AUTHZ-033, R-API-056)
		{"internal/ci", layerDomain},         // the GitLab CI OIDC federation (R-CI-001 to R-CI-030)
		// The vulnerability scanning (R-VULN-001 to R-VULN-029): the shared domain types and ports at the root, and the
		// store, sync, evaluate, triage and report packages below it (the pure parts are leaves above).
		{"internal/vuln", layerDomain},
		// The mirror engine of remote repositories (R-REPO-053 to R-REPO-058): dispatch, passes, throttling, status.
		{"internal/mirror", layerDomain},
		// The downloads from the upstreams of remote repositories (operations-and-observability.md R-OPS-049 to R-OPS-052): the tracker
		// behind the remote engine's port proxy.DownloadTracker, the publisher and the store. The engine does not import it.
		{"internal/fills", layerDomain},
		// The curation of a remote repository (remote-curation.md R-CUR-001 to R-CUR-023). The vocabulary and the ports at the root and the
		// compiled delivery rules with their refusal (rules) are leaves: standard library, errs and qname only, so that the format contract
		// hands a format the rules of the request's repository and a format filters its documents by them (R-CUR-003, R-ARCH-008,
		// Q-CUR-41). The rules' store and the record of a refusal (rules/store), the catalogue's engine, the queue, the requests and the
		// retention are domain packages below it.
		{"internal/remotecuration", layerLeaf},
		{"internal/remotecuration/rules/store", layerDomain},
		{"internal/remotecuration/catalogue", layerDomain},
		{"internal/remotecuration/queue", layerDomain},
		{"internal/remotecuration/requests", layerDomain},
		{"internal/remotecuration/retention", layerDomain},
		// The cleanup rules (storage.md R-STOR-037 to R-STOR-042): the rules, their runs, marks and exceptions, the selection over the
		// stored versions and the removal through the item store. A domain package beside the item store it removes through.
		{"internal/cleanup", layerDomain},
		// The task remote-cache-cleanup (storage.md R-STOR-045): removes a remote's cached files no client used for its period, through the
		// item store.
		{"internal/remotecache", layerDomain},
		// The import tooling (R-IMP-001 to R-IMP-010): a client of a source registry and of a quader repository's publish protocol.
		{"internal/importer", layerDomain},
		{"internal/auth", layerDomain},
		{"internal/jobs", layerDomain},
		{"internal/audit", layerDomain},
		{"internal/backup", layerDomain},
		{"internal/maintenance", layerDomain},  // the deletion pause: pause-deletions, resume-deletions (R-HA-025)
		{"internal/releasecheck", layerDomain}, // the look-up of the newest released version (R-OPS-1080); sysstate keeps its result
		{"internal/sysstate", layerDomain},     // the banner and the read-only maintenance mode in system_state (R-OPS-024, R-OPS-025)
		{"internal/journal", layerDomain},      // the revocation journal: object, ports, replay handlers (R-HA-054)
		// The main installation's side of the Bastion (seams, recognition, registrations, marking) and the Bastion's
		// guard and download buffer.
		{"internal/bastionmain", layerDomain},
		{"internal/bastion/guard", layerDomain},
		{"internal/bastion/downloads", layerDomain},
		// The replica's standing connection to the main installation (handshake, feed, reachability).
		{"internal/bastion/link", layerDomain},
		// The configuration a replica applies (R-BAS-093): the handshake's member, held whole, stored for a restart.
		{"internal/bastion/settings", layerDomain},
		// The throughput between the main installation and a Bastion (R-BAS-097): the pacer of every body the replica reads, over
		// the shared byte counters and the applied configuration; the client of the main installation reads it as an interface.
		{"internal/bastion/throughput", layerDomain},
		// The budgets of a Bastion's place (R-BAS-096): the subjects, the figures over the shared counters and the applied
		// configuration, and the replica's usage buffer that the reporting batch carries (R-LIM-045).
		{"internal/bastion/budget", layerDomain},
		{"internal/bastion/usage", layerDomain},
		// The public catalogue of the web interface at a replica (W-35, R-BAS-109 to R-BAS-113): the sync from the main
		// installation, the store in the cache backend, the age and the reader the pages read; it reads the main installation and
		// the store through interfaces of its own.
		{"internal/bastion/catalogue", layerDomain},
		// The download limits (usage-and-limits.md): the figures, rules, resolution, counters, decisions and buffers, the usage
		// store and the store of the settings. The remote engine (internal/proxy) charges through them.
		{"internal/limits", layerDomain},
		// The delivery by signed links of the object store (storage.md R-STOR-014, R-STOR-070 to R-STOR-074): the switch's store and
		// snapshot, each connection's state and link check, the signing. The format host asks it at the serve point.
		{"internal/downloadlinks", layerDomain},
		// The assistant's server half (agent.md R-AGENT-001 to R-AGENT-009, R-AGENT-020): the setting of the model endpoint, the turn's
		// loop on openai-go with its one dispatch point, the daily counters and the MCP client of the manual's search.
		{"internal/agent", layerDomain},
		// The assistant's tool registry (agent.md R-AGENT-010 to R-AGENT-012): the tools with their JSON schemas, standard library and
		// the schema validator only, so the loop and the generated registry share it.
		{"internal/agent/tools", layerLeaf},
		// The named outbound proxies (repositories-and-proxy.md R-REPO-037): the store, the API's operations and the replica's
		// snapshot the outbound factory asks per request.
		{"internal/outboundproxies", layerDomain},
		// The named client certificates (repositories-and-proxy.md R-REPO-034): the store, the API's operations and the replica's
		// snapshot the TLS handshake of a remote repository asks.
		{"internal/clientcerts", layerDomain},
		// The malware scanning (malware-scanning.md): the verdicts, releases, the switch and the gate's decision at the root, the
		// store of the malware_* tables below it. The item store carries a verdict and the format host decides on it.
		{"internal/malware", layerDomain},
		// The one rule of a path that names a pickle (malware-scanning.md R-MAL-044): the standard library only, a leaf so that the
		// scanning and a format that serves one content under several names read it alike.
		{"internal/malware/picklename", layerLeaf},
		// Signatures on artifacts (signatures.md): the vocabulary at the root, the store of the signature tables below it. The format
		// host turns a format's candidates into the store's batch and records it in the hook's transaction.
		{"internal/signatures", layerDomain},
		// Quader's own signing identity (signatures.md stage 2): the material, the states and the public parts at the root, the private
		// key below it in internal/signing/key, the store of the signing tables and the worker's job beside it (R-SIG-049).
		{"internal/signing", layerDomain},

		// The vocabulary the dispatcher and the registry root share about a request below /v2/ (Q-OCI-56): the standard
		// library and internal/qname only, so the dispatcher needs neither the registry root nor the authentication stage.
		{"internal/api/registry/route", layerLeaf},

		{"internal/httpserver", layerEdge},
		{"internal/api", layerEdge},
		// SCIM 2.0 provisioning (identity-and-authentication.md R-AUTH-039): the protocol's routes over principal.Manager, an edge
		// beside the management API that hands its operations to it.
		{"internal/scim", layerEdge},
		{"internal/webui", layerEdge},
		// The documentation site under /docs/ (R-API-054): the handler around the renderer of internal/manual.
		{"internal/docserver", layerEdge},
		// The public documentation site of a release (R-ARCH-039): the same renderer, served by cmd/quader-docs alone
		// (CheckDocsSiteImports).
		{"internal/docsite", layerEdge},
		{"internal/formats", layerEdge},
		{"internal/formathost", layerEdge},
		// The HTTP side of the download limits: the caller of a request, the counting and pacing writer, the request log.
		{"internal/limits/httplimit", layerEdge},
		// The Bastion's request flow and its role: they answer HTTP.
		{"internal/bastion/engine", layerEdge},
		{"internal/bastion/server", layerEdge},
		// The Bastion's read-only web interface (R-BAS-116): its pages and the data they read, from the public catalogue.
		{"internal/bastion/gui", layerEdge},
		// The scenario of the whole role in one process (R-BAS-048): it starts the server.
		{"internal/bastion/roletest", layerEdge},
		// The Terraform provider (terraform-provider.md R-TFP-001): a client of the management API over HTTP in a binary of its
		// own, which imports nothing of the module but its tree and the build's version (CheckTerraformProvider).
		{"internal/tfprovider", layerEdge},

		{"internal/app", layerApp},
		{"cmd", layerCmd},
	}
}

// unchecked lists the trees the layer rules do not look at: this package, the
// repository's own tooling, the measurements under hack/ and the tests that sit
// outside the production tree.
func unchecked() []string {
	return []string{"internal/archtest", "internal/tools", "test", "tools", "perf", "web", "deploy", "hack"}
}

// isFormatRows reports whether a module-relative path is the rows leaf of a
// format, internal/formats/<id>/rows: the values of that format's data port,
// shared by the format and its internal/formatdata/<id> package (Q-ARCH-193). The
// leaf is a rule, not a list entry (WP3.0r): every format that has a data port
// gets one, and CheckLayers lets it import nothing but internal/errs and the
// standard library.
func isFormatRows(relPath string) bool {
	parts := strings.Split(relPath, "/")
	return len(parts) == 4 && parts[0] == "internal" && parts[1] == "formats" && parts[3] == "rows"
}

// layerOf returns the layer of a package by its module-relative path.
func layerOf(relPath string) (layer, bool) {
	if isFormatRows(relPath) {
		return layerLeaf, true
	}
	best, bestLen, found := layerLeaf, -1, false
	for _, r := range layerTable() {
		if under(relPath, r.prefix) && len(r.prefix) > bestLen {
			best, bestLen, found = r.layer, len(r.prefix), true
		}
	}
	return best, found
}

// CheckLayers implements R-ARCH-002's layer rule: no lower layer imports a
// higher one, and every package under internal/ has a layer.
func CheckLayers(module string, pkgs []Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if underAny(p.Rel, unchecked()) {
			continue
		}
		if isFormatRows(p.Rel) {
			out = append(out, checkFormatRows(module, p)...)
		}
		from, ok := layerOf(p.Rel)
		if !ok {
			out = append(out, Violation{
				Rule: "R-ARCH-002", From: p.Rel,
				Detail: "package has no layer; add it to layerTable in internal/archtest/layers.go and to R-ARCH-003",
			})
			continue
		}
		for _, imp := range p.Imports {
			if len(imp) <= len(module) || imp[:len(module)] != module || imp[len(module)] != '/' {
				continue
			}
			target := rel(module, imp)
			if underAny(target, unchecked()) {
				continue
			}
			to, known := layerOf(target)
			if known && to > from {
				out = append(out, Violation{
					Rule: "R-ARCH-002", From: p.Rel, To: target,
					Detail: fmt.Sprintf("%s layer must not import the %s layer", from, to),
				})
			}
		}
	}
	sortViolations(out)
	return out
}

// checkFormatRows holds a rows leaf to its rule: it imports the standard library
// and internal/errs and nothing else, so that both the format (an edge package) and
// its domain data package can import it without a cycle or a layer breach.
func checkFormatRows(module string, p Package) []Violation {
	var out []Violation
	for _, imp := range p.Imports {
		if first, _, _ := strings.Cut(imp, "/"); !strings.Contains(first, ".") {
			continue // standard library
		}
		if imp == module+"/internal/errs" {
			continue
		}
		out = append(out, Violation{
			Rule: "R-ARCH-002", From: p.Rel, To: rel(module, imp),
			Detail: "a format's rows leaf imports only internal/errs and the standard library",
		})
	}
	return out
}

func sortViolations(vs []Violation) {
	sort.SliceStable(vs, func(i, j int) bool { return vs[i].String() < vs[j].String() })
}
