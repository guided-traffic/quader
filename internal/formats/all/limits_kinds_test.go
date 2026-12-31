package all_test

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_LIM_036_R_LIM_009_EveryRouteOfEveryFormatCountsByItsKind pins, per format, the kind of each route: the kind is the
// declaration of what the download limits count (usage-and-limits.md R-LIM-007, R-LIM-036), so the table is R-LIM-009's tables of
// the protocol requests of every format. Download is a download (admitted before its status line, paced, a parallel lease);
// Metadata, Computed and Volatile are documents (their bytes count); Upload, Delete and Admin are writes (requests,
// package_write). A route added to a format, or a format added to Quader, fails here until its kinds are listed, the way R-API-079
// holds the fetch of a version. The generic format's local file is a download of the raw-file handler, its remote's file one of its
// route (R-GENERIC-020).
func TestR_LIM_036_R_LIM_009_EveryRouteOfEveryFormatCountsByItsKind(t *testing.T) {
	want := map[formats.ID]map[string]formats.RouteKind{
		"ansible": {
			"ansible.artifact.get":         formats.Download,
			"ansible.collection.deprecate": formats.Admin,
			"ansible.collection.get":       formats.Metadata,
			"ansible.collection.publish":   formats.Upload,
			"ansible.collection.task":      formats.Metadata,
			"ansible.import.get":           formats.Metadata,
			"ansible.role.archive":         formats.Download,
			"ansible.role.versions":        formats.Metadata,
			"ansible.roles.find":           formats.Volatile,
			"ansible.roles.search":         formats.Volatile,
			"ansible.root.get":             formats.Computed,
			"ansible.version.docs":         formats.Metadata,
			"ansible.version.get":          formats.Metadata,
			"ansible.versions.list":        formats.Metadata,
		},
		"deb": {
			"deb.dists.by_hash":   formats.Download,
			"deb.dists.get":       formats.Metadata,
			"deb.dists.file":      formats.Download,
			"deb.flat.file":       formats.Download,
			"deb.flat.index":      formats.Metadata,
			"deb.flat.release":    formats.Metadata,
			"deb.members.get":     formats.Download,
			"deb.pool.delete":     formats.Delete,
			"deb.pool.get":        formats.Download,
			"deb.signing_key.get": formats.Computed,
			"deb.upload.put":      formats.Upload,
		},
		"generic": {"generic.get": formats.Download},
		"npm": {
			"npm.audit.bulk":        formats.Volatile,
			"npm.audit.legacy":      formats.Volatile,
			"npm.deferred.delete":   formats.Admin,
			"npm.deferred.get":      formats.Computed,
			"npm.deferred.post":     formats.Admin,
			"npm.deferred.put":      formats.Admin,
			"npm.disttag.delete":    formats.Admin,
			"npm.disttag.put":       formats.Admin,
			"npm.disttags.get":      formats.Metadata,
			"npm.external.get":      formats.Download, // a generic remote's file (R-NPM-034), admitted once, by the route it is handed to
			"npm.keys.get":          formats.Metadata, // a document of the signatures (R-SIG-028)
			"npm.login.legacy":      formats.Volatile, // an identity route: npm login, no coarse check (ADR-334)
			"npm.login.web":         formats.Volatile, // an identity route: npm login, no coarse check (ADR-334)
			"npm.logout":            formats.Volatile, // an identity route: npm logout (ADR-334)
			"npm.user.get":          formats.Volatile, // an identity route: the caller's own user document (ADR-334)
			"npm.attestations.get":  formats.Metadata, // a document of the signatures (R-SIG-028)
			"npm.document.get":      formats.Metadata,
			"npm.ping":              formats.Volatile,
			"npm.publish":           formats.Upload,
			"npm.root":              formats.Computed,
			"npm.search":            formats.Volatile, // the search (R-NPM-037): a document per caller
			"npm.tarball.get":       formats.Download,
			"npm.unpublish.delete":  formats.Delete,
			"npm.unpublish.put":     formats.Delete,
			"npm.unpublish.tarball": formats.Delete,
			"npm.version.get":       formats.Metadata,
			"npm.whoami":            formats.Volatile,
		},
		"nuget": {
			"nuget.autocomplete":           formats.Volatile,
			"nuget.delete":                 formats.Delete,
			"nuget.flatcontainer.embedded": formats.Metadata,
			"nuget.flatcontainer.index":    formats.Metadata,
			"nuget.flatcontainer.nupkg":    formats.Download,
			"nuget.flatcontainer.nuspec":   formats.Download,
			"nuget.flatcontainer.readme":   formats.Metadata,
			"nuget.index":                  formats.Computed,
			"nuget.push":                   formats.Upload,
			"nuget.registration.index":     formats.Metadata,
			"nuget.registration.leaf":      formats.Metadata,
			"nuget.registration.page":      formats.Metadata,
			"nuget.relist":                 formats.Admin,
			"nuget.search":                 formats.Volatile,
			"nuget.symbolpush":             formats.Upload,
			"nuget.symbols":                formats.Download,
			"nuget.v2.delete":              formats.Delete,
			"nuget.v2.download":            formats.Download,
			"nuget.v2.entry":               formats.Volatile,
			"nuget.v2.findpackagesbyid":    formats.Volatile,
			"nuget.v2.metadata":            formats.Computed,
			"nuget.v2.packages":            formats.Volatile,
			"nuget.v2.push":                formats.Upload,
			"nuget.v2.search":              formats.Volatile,
			"nuget.v2.service":             formats.Computed,
			"nuget.vulnerabilities.index":  formats.Computed,
			"nuget.vulnerabilities.page":   formats.Computed,
		},
		"oci": {
			"oci.blob.delete":         formats.Delete,
			"oci.blob.get":            formats.Download,
			"oci.manifest.delete":     formats.Delete,
			"oci.manifest.get.digest": formats.Download,
			"oci.manifest.get.tag":    formats.Metadata,
			"oci.manifest.put":        formats.Upload,
			"oci.referrers":           formats.Volatile,
			"oci.tags.list":           formats.Metadata,
			"oci.upload.cancel":       formats.Upload,
			"oci.upload.patch":        formats.Upload,
			"oci.upload.put":          formats.Upload,
			"oci.upload.start":        formats.Upload,
			"oci.upload.status":       formats.Upload,
		},
		// The bytes under <db>.cvd change with every new set in use: documents, which no byte figure refuses (Q-CLAMAV-2).
		"clamav": {
			"clamav.container.get": formats.Metadata,
			"clamav.signature.get": formats.Metadata,
			"clamav.local.get":     formats.Metadata, // always 404: the .cld a freshclam asks for first (R-CLAMAV-004)
		},
		// The download answer changes with every request's grant (R-TF-005): volatile; the archive is the one byte stream.
		"huggingface": {
			"huggingface.model.get":       formats.Metadata,
			"huggingface.revision.get":    formats.Metadata,
			"huggingface.tree.get":        formats.Metadata,
			"huggingface.paths_info.post": formats.Metadata, // a read answered from the stored listing (R-HF-005)
			"huggingface.refs.get":        formats.Metadata,
			"huggingface.file.get":        formats.Download,
			"huggingface.whoami.get":      formats.Volatile, // the caller's own name
			// The routes of L3 (R-HF-021): the writes and their steps, the Xet reads and the pages.
			"huggingface.repo.create":         formats.Upload,
			"huggingface.repo.delete":         formats.Delete,
			"huggingface.validate_yaml.post":  formats.Upload,
			"huggingface.preupload.post":      formats.Upload,
			"huggingface.commit.post":         formats.Upload,
			"huggingface.branch.post":         formats.Admin,
			"huggingface.branch.delete":       formats.Delete,
			"huggingface.tag.post":            formats.Admin,
			"huggingface.tag.delete":          formats.Delete,
			"huggingface.lfs.batch.post":      formats.Upload,
			"huggingface.lfs.object.put":      formats.Upload,
			"huggingface.lfs.object.post":     formats.Upload,
			"huggingface.lfs.verify.post":     formats.Upload,
			"huggingface.xet_write_token.get": formats.Upload,
			"huggingface.xet_write.get":       formats.Upload,
			"huggingface.xet_write.post":      formats.Upload,
			// Every Xet read is one caller's (Q-HF-100); a xorb is still a transfer, admitted by ItemStore.OpenRange (R-LIM-007).
			"huggingface.xet_read_token.get":        formats.Volatile,
			"huggingface.xet_reconstruction.get":    formats.Volatile,
			"huggingface.xet_reconstruction_v2.get": formats.Volatile, // always 501 (R-HF-034)
			"huggingface.xet_xorb.get":              formats.Volatile,
			"huggingface.model_page.get":            formats.Computed,
			"huggingface.commit_page.get":           formats.Computed,
			// A dataset's twins (R-HF-042): each of its model route's kind.
			"huggingface.dataset.get":                       formats.Metadata,
			"huggingface.dataset.revision.get":              formats.Metadata,
			"huggingface.dataset.tree.get":                  formats.Metadata,
			"huggingface.dataset.paths_info.post":           formats.Metadata,
			"huggingface.dataset.refs.get":                  formats.Metadata,
			"huggingface.dataset.file.get":                  formats.Download,
			"huggingface.dataset.preupload.post":            formats.Upload,
			"huggingface.dataset.commit.post":               formats.Upload,
			"huggingface.dataset.branch.post":               formats.Admin,
			"huggingface.dataset.branch.delete":             formats.Delete,
			"huggingface.dataset.tag.post":                  formats.Admin,
			"huggingface.dataset.tag.delete":                formats.Delete,
			"huggingface.dataset.lfs.batch.post":            formats.Upload,
			"huggingface.dataset.lfs.object.put":            formats.Upload,
			"huggingface.dataset.lfs.object.post":           formats.Upload,
			"huggingface.dataset.lfs.verify.post":           formats.Upload,
			"huggingface.dataset.xet_write_token.get":       formats.Upload,
			"huggingface.dataset.xet_write.get":             formats.Upload,
			"huggingface.dataset.xet_write.post":            formats.Upload,
			"huggingface.dataset.xet_read_token.get":        formats.Volatile,
			"huggingface.dataset.xet_reconstruction.get":    formats.Volatile,
			"huggingface.dataset.xet_reconstruction_v2.get": formats.Volatile,
			"huggingface.dataset.xet_xorb.get":              formats.Volatile,
			"huggingface.dataset_page.get":                  formats.Computed,
			"huggingface.dataset_commit_page.get":           formats.Computed,
		},
		"terraform": {
			"terraform.discovery.get":     formats.Computed,
			"terraform.module.versions":   formats.Metadata,
			"terraform.module.download":   formats.Volatile,
			"terraform.module.archive":    formats.Download,
			"terraform.module.upload":     formats.Upload,
			"terraform.provider.versions": formats.Metadata,
			"terraform.provider.download": formats.Volatile,
			"terraform.provider.zip":      formats.Download,
			"terraform.provider.file":     formats.Download,
			"terraform.provider.upload":   formats.Upload,
			"terraform.signing_key.get":   formats.Computed,
			"terraform.mirror.index":      formats.Metadata,
			"terraform.mirror.version":    formats.Volatile, // its links carry the caller's download grant
			"terraform.mirror.archive":    formats.Download,
		},
		// A manifest by tag is the document a tag names; by digest it is immutable content, as a blob is (formats/ollama.md R-OLL-003).
		"ollama": {
			"ollama.manifest.get.tag":    formats.Metadata,
			"ollama.manifest.get.digest": formats.Download,
			"ollama.manifest.put":        formats.Upload,
			"ollama.blob.get":            formats.Download,
			"ollama.upload.start":        formats.Upload,
			"ollama.upload.patch":        formats.Upload,
			"ollama.upload.put":          formats.Upload,
		},
		// A page lists the files a project holds now; a file, a wheel's core metadata and a local file's provenance never change under
		// their name (R-PYPI-010, R-PYPI-027); a spelling of a page is redirected without a read (formats/pypi.md R-PYPI-002).
		"pypi": {
			"pypi.index.get":        formats.Metadata,
			"pypi.project.get":      formats.Metadata,
			"pypi.project.redirect": formats.Volatile,
			"pypi.file.get":         formats.Download,
			"pypi.metadata.get":     formats.Download,
			"pypi.provenance.get":   formats.Download,
			"pypi.upload":           formats.Upload,
		},
		// The index lists the charts a repository holds now and is rendered from rows; an archive and its provenance file never change
		// under their name (formats/helm.md R-HELM-002).
		"helm": {
			"helm.index.get":    formats.Computed,
			"helm.chart.get":    formats.Download,
			"helm.prov.get":     formats.Download,
			"helm.upload.chart": formats.Upload,
			"helm.upload.prov":  formats.Upload,
			"helm.chart.delete": formats.Delete,
		},
		// A module's list, @latest and .info are rendered from its version rows at each request; a .mod and a .zip never change under
		// their name (formats/go.md R-GO-002). The checksum database's answers are passed through and never stored (R-GO-014).
		"go": {
			"go.list.get":   formats.Metadata,
			"go.latest.get": formats.Metadata,
			"go.info.get":   formats.Metadata,
			"go.mod.get":    formats.Download,
			"go.zip.get":    formats.Download,
			"go.zip.put":    formats.Upload,
			"go.sumdb.get":  formats.Volatile,
		},
		// A file never changes under its name; the documents and the base-version name are computed from the rows at each request
		// (formats/maven.md R-MVN-002).
		"maven": {
			"maven.file.get":       formats.Download,
			"maven.metadata.get":   formats.Metadata,
			"maven.archetypes.get": formats.Metadata,
			"maven.put":            formats.Upload,
			"maven.step.put":       formats.Upload,
		},
		// A package file never changes under its name (Q-APK-10); an index is a document of its directory, the key list and a key are
		// Quader's own (formats/alpine.md R-APK-002).
		"apk": {
			"apk.index.get":   formats.Metadata,
			"apk.package.get": formats.Download,
			"apk.package.put": formats.Upload,
			"apk.keys.list":   formats.Computed,
			"apk.keys.get":    formats.Computed,
		},
		// A package file never changes under its name (Q-CONDA-6); the indexes and a name's shard are rendered from the channel's rows
		// (formats/conda.md R-CONDA-002, R-CONDA-010); a remote's terms.json is its upstream's document (R-CONDA-013).
		"conda": {
			"conda.terms.get":    formats.Metadata,
			"conda.shards.get":   formats.Computed,
			"conda.shard.get":    formats.Computed,
			"conda.repodata.get": formats.Computed,
			"conda.file.get":     formats.Download,
			"conda.file.put":     formats.Upload,
		},
		// A package file never changes under its name (R-RPM-010); repomd.xml is a document of its root, a metadata file is stored under
		// its checksum, an attached document is replaced under its name and so a document as well, and the key files are Quader's own
		// (formats/rpm.md R-RPM-002, R-RPM-007, R-RPM-011).
		"rpm": {
			"rpm.package.get":     formats.Download,
			"rpm.package.put":     formats.Upload,
			"rpm.package.delete":  formats.Delete,
			"rpm.repomd.get":      formats.Metadata,
			"rpm.repomd_key.get":  formats.Computed,
			"rpm.repodata.get":    formats.Download,
			"rpm.signing_key.get": formats.Computed,
			"rpm.document.get":    formats.Metadata,
			"rpm.document.put":    formats.Upload,
			"rpm.document.delete": formats.Delete,
			// A remote's other file of its tree (.treeinfo, a key file) is a document of its period (formats/rpm.md R-RPM-014).
			"rpm.file.get": formats.Metadata,
			// A package file by a virtual repository's member path is the member's package file (formats/rpm.md R-RPM-019).
			"rpm.member.get": formats.Download,
		},
		// A .crate never changes under its name (R-CARGO-011); config.json is rendered from the registry's rows, an index file is the
		// crate's document (a remote's fetched), the search a remote's query passed through; a yank and a change of owners are the web
		// API's operations (formats/cargo.md R-CARGO-002, Q-CARGO-44).
		"cargo": {
			"cargo.config.get":    formats.Computed,
			"cargo.index.get":     formats.Metadata,
			"cargo.crate.get":     formats.Download,
			"cargo.publish":       formats.Upload,
			"cargo.yank":          formats.Admin,
			"cargo.unyank":        formats.Admin,
			"cargo.search":        formats.Volatile,
			"cargo.owners.get":    formats.Computed,
			"cargo.owners.add":    formats.Admin,
			"cargo.owners.remove": formats.Admin,
			"cargo.me":            formats.Computed,
		},
		// An archive never changes under its path (R-COMPOSER-011); packages.json and a package's documents are rendered from the
		// repository's rows; the advisories are asked by POST and answered at the request (formats/composer.md R-COMPOSER-002).
		"composer": {
			"composer.root.get":        formats.Computed,
			"composer.metadata.get":    formats.Computed,
			"composer.archive.get":     formats.Download,
			"composer.archive.put":     formats.Upload,
			"composer.dist.get":        formats.Download,
			"composer.advisories.post": formats.Volatile,
			"composer.advisories.get":  formats.Volatile,
		},
		// A .gem never changes under its name (R-GEMS-010); versions, info, names, the specs files and a .rz are rendered from the
		// repository's rows; signin and the owners answer where to go instead (formats/rubygems.md R-GEMS-002, R-GEMS-014).
		"rubygems": {
			"rubygems.versions.get":  formats.Computed,
			"rubygems.info.get":      formats.Computed,
			"rubygems.names.get":     formats.Computed,
			"rubygems.gem.get":       formats.Download,
			"rubygems.spec.get":      formats.Computed,
			"rubygems.specs.get":     formats.Computed,
			"rubygems.push":          formats.Upload,
			"rubygems.yank":          formats.Admin,
			"rubygems.signin":        formats.Admin,
			"rubygems.owners.get":    formats.Computed,
			"rubygems.owners.add":    formats.Admin,
			"rubygems.owners.remove": formats.Admin,
		},
		// An archive never changes under its path (R-PUB-010); the listing is a document of every class, the advisories and a version's
		// document are rendered from the repository's rows, and the upload's three requests are writes, its two GETs too (formats/pub.md
		// R-PUB-002, Q-PUB-52).
		"pub": {
			"pub.listing.get":      formats.Metadata,
			"pub.advisories.get":   formats.Computed,
			"pub.version.get":      formats.Computed,
			"pub.archive.get":      formats.Download,
			"pub.publish.new":      formats.Upload,
			"pub.publish.upload":   formats.Upload,
			"pub.publish.finalize": formats.Upload,
		},
		// A file of a revision never changes under its path, which carries the revision (R-CONAN-005); the JSON answers are documents; the
		// login and the search answer for the caller and the query (formats/conan.md R-CONAN-002).
		"conan": {
			"conan.ping.get":           formats.Computed,
			"conan.users.authenticate": formats.Volatile,
			"conan.users.check":        formats.Volatile,
			"conan.search.get":         formats.Volatile,
			"conan.recipe.latest":      formats.Metadata,
			"conan.recipe.revisions":   formats.Metadata,
			"conan.recipe.binaries":    formats.Metadata,
			"conan.recipe.delete":      formats.Delete,
			"conan.recipe.files":       formats.Metadata,
			"conan.recipe.file":        formats.Download,
			"conan.recipe.upload":      formats.Upload,
			"conan.revision.binaries":  formats.Metadata,
			"conan.packages.delete":    formats.Delete,
			"conan.package.latest":     formats.Metadata,
			"conan.package.revisions":  formats.Metadata,
			"conan.package.delete":     formats.Delete,
			"conan.package.files":      formats.Metadata,
			"conan.package.file":       formats.Download,
			"conan.package.upload":     formats.Upload,
		},
		// A package file never changes under its path (Q-CRAN-15); the indexes and archive.rds are rendered from rows (formats/cran.md
		// R-CRAN-002).
		"cran": {
			"cran.index.get":    formats.Computed,
			"cran.archive.get":  formats.Computed,
			"cran.file.get":     formats.Download,
			"cran.archived.get": formats.Download,
			"cran.path.get":     formats.Download,
			"cran.file.put":     formats.Upload,
		},
		// A .vsix never changes under its path, as Open VSX takes a version once (R-VSX-012); the gallery's query is a read with a body
		// and a document; the item and the version answer for the request, the search for its query (formats/vsx.md R-VSX-002). Only the
		// .vsix is a download: a version's documents and the members of its .vsix are documents (Q-VSX-64).
		"vsx": {
			"vsx.gallery.query":               formats.Metadata,
			"vsx.gallery.latest":              formats.Metadata,
			"vsx.gallery.latest.vscode":       formats.Metadata,
			"vsx.gallery.item":                formats.Computed,
			"vsx.gallery.asset":               formats.Download,
			"vsx.gallery.asset.document":      formats.Metadata,
			"vsx.gallery.asset.resource":      formats.Metadata,
			"vsx.gallery.unpkg":               formats.Metadata,
			"vsx.control.get":                 formats.Computed,
			"vsx.extension.get":               formats.Metadata,
			"vsx.extension.version":           formats.Metadata,
			"vsx.extension.platform":          formats.Metadata,
			"vsx.extension.platform.version":  formats.Metadata,
			"vsx.extension.versions":          formats.Metadata,
			"vsx.extension.platform.versions": formats.Metadata,
			"vsx.file.get":                    formats.Download,
			"vsx.file.platform.get":           formats.Download,
			"vsx.file.document":               formats.Metadata,
			"vsx.file.platform.document":      formats.Metadata,
			"vsx.search.get":                  formats.Volatile,
			"vsx.query.get":                   formats.Metadata,
			"vsx.query.v2":                    formats.Metadata,
			"vsx.publickey.get":               formats.Metadata,
			"vsx.version.get":                 formats.Computed,
			// The most bytes a publish takes, asked by ovsx before it sends the file (R-VSX-027): a write's question, which a virtual
			// repository answers for its deploy target (R-VSX-032).
			"vsx.publish.size-limit": formats.Admin,
			"vsx.extension.publish":  formats.Upload,
			"vsx.extension.delete":   formats.Delete,
			"vsx.namespace.create":   formats.Admin,
		},
		// A tarball and a documentation tarball never change under their path (Q-HEX-12); the registry's resources are rendered from rows
		// per caller, the public key and the installs file computed; the API's reads answer for the request (formats/hex.md R-HEX-002,
		// R-HEX-026).
		"hex": {
			"hex.names.get":        formats.Metadata,
			"hex.versions.get":     formats.Metadata,
			"hex.package.get":      formats.Metadata,
			"hex.tarball.get":      formats.Download,
			"hex.docs.get":         formats.Download,
			"hex.public_key.get":   formats.Computed,
			"hex.installs.get":     formats.Computed,
			"hex.release.publish":  formats.Upload,
			"hex.release.revert":   formats.Delete,
			"hex.release.retire":   formats.Admin,
			"hex.release.unretire": formats.Admin,
			"hex.docs.publish":     formats.Upload,
			"hex.docs.delete":      formats.Delete,
			"hex.package.info":     formats.Volatile,
			"hex.release.info":     formats.Volatile,
			"hex.users.me":         formats.Volatile,
		},
	}
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		id := f.Descriptor().ID
		seen[id] = true
		table, ok := want[id]
		if !ok {
			t.Errorf("%s is not in this table: list the kind of each of its routes (R-LIM-036)", id)
			continue
		}
		routes := map[string]bool{}
		for _, r := range f.Routes() {
			routes[r.Name] = true
			k, listed := table[r.Name]
			switch {
			case !listed:
				t.Errorf("%s: route %s (%s) is not in this table: decide whether it is a download, a document or a write (R-LIM-007)", id, r.Name, r.Kind)
			case k != r.Kind:
				t.Errorf("%s: route %s is %s, the table says %s", id, r.Name, r.Kind, k)
			}
		}
		for name := range table {
			if !routes[name] {
				t.Errorf("%s: the table lists %s, which the format does not have", id, name)
			}
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s is listed and not registered", id)
		}
	}
}
