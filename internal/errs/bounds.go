package errs

import "strings"

// BoundKey names one bound of Quader's own that an upstream's answer can cross (remote-curation.md R-CUR-034, Q-CUR-330): a key from a
// closed list, which the API answers as `bound.key` and a screen words in its reader's language. A key is made in this file only (its
// members are unexported), so every [WithBound] names one of [BoundKeys]; a new bound of a format adds its key here, to the enum
// `RemoteDownloadBoundKey` of api/openapi.yaml and to the screen's words (docs/developer/formats.md).
//
// A key also says who raises its bound ([Raised]), where that is known: a failed download names a remedy only then (R-UI-299).
type BoundKey struct {
	key, words string
	raised     Raised
}

// Raiser is who raises a bound: the closed list of `bound.raisedBy` in the API, "" where a key does not say.
type Raiser string

// The raisers.
const (
	// RaisedByNobody: the bound is a constant of the code, or a setting at its own maximum.
	RaisedByNobody Raiser = "nobody"
	// RaisedByOperator: a setting of the installation's configuration.
	RaisedByOperator Raiser = "operator"
	// RaisedByRepository: a field of the repository's settings, which a Maintainer or Owner changes.
	RaisedByRepository Raiser = "repository"
)

// Raised is who raises a bound and with which setting: Setting is the configuration key or the repository's field, "" with nobody and
// where By says nothing.
type Raised struct {
	By      Raiser
	Setting string
}

// nobody, operator and repository are the three answers a key gives.
func nobody() Raised                   { return Raised{By: RaisedByNobody} }
func operator(setting string) Raised   { return Raised{By: RaisedByOperator, Setting: setting} }
func repository(setting string) Raised { return Raised{By: RaisedByRepository, Setting: setting} }

// String is the key as the API answers it: "model_layers".
func (k BoundKey) String() string { return k.key }

// Words is what the bound counts, in a few English words a sentence can name after a number ("layers of a model's manifest"): the
// server's sentence of a failure, for a script and an administrator. A screen words the key itself.
func (k BoundKey) Words() string { return k.words }

// OfArchive reports whether the key is one of an archive of any format (archive_*): its reader stops where the bound is crossed.
func (k BoundKey) OfArchive() bool { return strings.HasPrefix(k.key, "archive_") }

// Raised is who raises the bound, the zero value where the key does not say. A mark can say otherwise ([RaisedBy], [Bound.Raised]).
func (k BoundKey) Raised() Raised { return k.raised }

// The bounds of Quader's own, one key per distinct bound in the code. The English words follow a count: "12,000 layers of a model's
// manifest".
var (
	// Ollama (R-OLL-004).
	BoundModelLayers        = BoundKey{"model_layers", "layers of a model's manifest", Raised{}}
	BoundModelListChildren  = BoundKey{"model_list_children", "children of a model list's manifest", Raised{}}
	BoundModelManifestBytes = BoundKey{"model_manifest_bytes", "bytes of a model's manifest", nobody()}
	// OCI.
	BoundImageManifestBytes       = BoundKey{"image_manifest_bytes", "bytes of an image manifest", nobody()}
	BoundImageManifestDescriptors = BoundKey{"image_manifest_descriptors", "descriptors of an image manifest", Raised{}}
	BoundUpstreamDocumentBytes    = BoundKey{"upstream_document_bytes", "bytes of a document of the upstream", nobody()}
	BoundTagListEntries           = BoundKey{"tag_list_entries", "entries of a tags list", Raised{}}
	BoundTokenBytes               = BoundKey{"token_bytes", "bytes of a token of the upstream's token service", Raised{}}
	BoundMirrorIndexManifests     = BoundKey{"mirror_index_manifests", "manifests of an index a mirror takes", Raised{}}
	// Debian.
	BoundReleaseDocumentBytes = BoundKey{"release_document_bytes", "bytes of a release document", Raised{}}
	// Alpine (R-APK-015).
	BoundAPKDecodedBytes = BoundKey{"apk_decoded_bytes", "bytes that an apk index or a package's info decodes to", Raised{}}
	// Go.
	BoundGoModBytes     = BoundKey{"gomod_bytes", "bytes of a module's go.mod", Raised{}}
	BoundModuleZipBytes = BoundKey{"module_zip_bytes", "bytes of a module zip", Raised{}}
	// PyPI.
	BoundProvenanceBytes = BoundKey{"provenance_bytes", "bytes of a file's provenance", Raised{}}
	// What an upstream's document of any format holds, for a reader that has no bound of a name of its own (architecture.md R-ARCH-028):
	// the walks of internal/formats/untrusted mark their refusals with these.
	BoundUpstreamDocumentLines  = BoundKey{"upstream_document_lines", "lines of a document of the upstream", Raised{}}
	BoundUpstreamDocumentValues = BoundKey{"upstream_document_values", "values of a JSON document of the upstream", Raised{}}
	BoundUpstreamListEntries    = BoundKey{"upstream_list_entries", "entries of a list of the upstream", Raised{}}
	// Of every format (repositories-and-proxy.md R-REPO-040, architecture.md Q-ARCH-1594): the head of an answer, and a document above the
	// limit of the repository or of the installation.
	BoundUpstreamHeadBytes         = BoundKey{"upstream_head_bytes", "bytes of the head of an upstream's answer", Raised{}}
	BoundRepositoryDocumentBytes   = BoundKey{"repository_document_bytes", "bytes of a document the repository limits", repository("limits.maxMetadataBytes")}
	BoundInstallationDocumentBytes = BoundKey{"installation_document_bytes", "bytes of a document this installation limits", operator("proxy.max_metadata_bytes")}
	// An artifact above the limit of its repository or of the installation (repositories-and-proxy.md R-REPO-040): the repository's own value
	// overrides the installation's, also upwards.
	BoundRepositoryArtifactBytes   = BoundKey{"repository_artifact_bytes", "bytes of a file the repository limits", repository("limits.maxArtifactBytes")}
	BoundInstallationArtifactBytes = BoundKey{"installation_artifact_bytes", "bytes of a file this installation limits", repository("limits.maxArtifactBytes")}
	// What the replica has for one fill (storage.md R-STOR-114, R-STOR-118).
	BoundSpoolBytes           = BoundKey{"spool_bytes", "bytes of a file in the whole spool of a replica", operator("storage.spool.max_bytes")}
	BoundStagedFillBytes      = BoundKey{"staged_fill_bytes", "bytes of a file in one caller's share of the staged fills", operator("proxy.staged_fills.max_bytes")}
	BoundStagedFillPartsBytes = BoundKey{"staged_fill_parts_bytes", "bytes of a file in the parts of a staged fill", operator("storage.uploads.part_size")}
	// An archive of any format (architecture.md R-ARCH-028): the readers of internal/formats/untrusted and the formats' own mark their
	// refusals with these. A format whose limit is a setting says so at its mark ([RaisedBy]).
	BoundArchiveEntries       = BoundKey{"archive_entries", "entries of an archive", nobody()}
	BoundArchiveUnpackedBytes = BoundKey{"archive_unpacked_bytes", "unpacked bytes of an archive", nobody()}
	BoundArchiveReadBytes     = BoundKey{"archive_read_bytes", "bytes of the files read from an archive", nobody()}
	BoundArchiveEntryBytes    = BoundKey{"archive_entry_bytes", "bytes of a file read from an archive", nobody()}
	BoundArchiveNameBytes     = BoundKey{"archive_name_bytes", "bytes of the entry names of an archive", nobody()}
	BoundArchiveLinkBytes     = BoundKey{"archive_link_bytes", "bytes of the names an archive's links lead through", nobody()}
	BoundArchiveRatio         = BoundKey{"archive_ratio", "times its packed size that an archive, or one file in it, unpacks to", nobody()}
	// The time a reader has for one file of any format (architecture.md R-ARCH-028): the seconds of untrusted.Limits.Deadline.
	BoundReadSeconds = BoundKey{"read_seconds", "seconds reading a file may take", nobody()}
	// Generic.
	BoundPathNameBytes = BoundKey{"path_name_bytes", "bytes of the upstream's name of a path", Raised{}}
	BoundPathRedirects = BoundKey{"path_redirects", "paths of the upstream one path is redirected through", Raised{}}
	// Ansible.
	BoundRoleDocumentBytes = BoundKey{"role_document_bytes", "bytes of a role document held for the rewrite", Raised{}}
	BoundRoleArchiveBytes  = BoundKey{"role_archive_bytes", "bytes of a role's archive", operator("ansible.role_archive_max_bytes")}
	// Terraform.
	BoundSumsLines          = BoundKey{"sha256sums_lines", "lines of a SHA256SUMS", Raised{}}
	BoundSumsSignatureBytes = BoundKey{"sha256sums_signature_bytes", "bytes of a signature over SHA256SUMS", Raised{}}
	// Helm.
	BoundHelmIndexBytes    = BoundKey{"helm_index_bytes", "bytes of an index.yaml", Raised{}}
	BoundHelmIndexVersions = BoundKey{"helm_index_versions", "versions of an index.yaml", Raised{}}
	// VS Code extensions.
	BoundJSONDocumentBytes  = BoundKey{"json_document_bytes", "bytes of a JSON document of the upstream", Raised{}}
	BoundChecksumOrKeyBytes = BoundKey{"checksum_or_key_bytes", "bytes of a .sha256 or a key of the upstream", Raised{}}
	BoundVsixBytes          = BoundKey{"vsix_bytes", "bytes of a .vsix", Raised{}}
	BoundVsixEngineBytes    = BoundKey{"vsix_engine_bytes", "bytes of the editor version a .vsix asks for", Raised{}}
	BoundVsixReferences     = BoundKey{"vsix_references", "extensions a .vsix depends on or bundles", Raised{}}
	BoundVsixMemberBytes    = BoundKey{"vsix_member_bytes", "bytes of a member of a .vsix", Raised{}}
	BoundSigzipMemberBytes  = BoundKey{"sigzip_member_bytes", "bytes of a member of a .sigzip", Raised{}}
	BoundExtensionPageItems = BoundKey{"extension_page_items", "versions and platforms of an extension's pages", Raised{}}
	// CRAN.
	BoundCRANDocumentBytes      = BoundKey{"cran_document_bytes", "bytes of an index or archive.rds of the upstream", Raised{}}
	BoundCRANIndexInflatedBytes = BoundKey{"cran_index_inflated_bytes", "inflated bytes of an index", Raised{}}
	BoundCRANIndexEntries       = BoundKey{"cran_index_entries", "entries of an index", Raised{}}
	BoundCRANIndexFieldNames    = BoundKey{"cran_index_field_names", "distinct field names of an index", Raised{}}
	BoundCRANIndexCells         = BoundKey{"cran_index_cells", "cells of entries times fields of an index", Raised{}}
	BoundRDSInflatedBytes       = BoundKey{"rds_inflated_bytes", "bytes of an inflated RDS stream", Raised{}}
	BoundRDSItems               = BoundKey{"rds_items", "items of an RDS stream", Raised{}}
	BoundRDSLevels              = BoundKey{"rds_levels", "levels of an RDS stream", Raised{}}
	BoundRDSArchiveFiles        = BoundKey{"rds_archive_files", "files of an archive.rds", Raised{}}
	BoundRDSArchiveText         = BoundKey{"rds_archive_text_bytes", "bytes of the paths and names of an archive.rds", Raised{}}
	BoundTestedFileBytes        = BoundKey{"tested_file_bytes", "bytes of the tested file", Raised{}}
	// Hex (R-HEX-005): the package tarball and its contents.tar.gz.
	BoundHexTarballBytes         = BoundKey{"hex_tarball_bytes", "bytes of a Hex tarball", Raised{}}
	BoundHexTarballDeclaredBytes = BoundKey{"hex_tarball_declared_bytes", "bytes the members of a Hex tarball declare", Raised{}}
	BoundHexTarballMemberBytes   = BoundKey{"hex_tarball_member_bytes", "bytes of a member of a Hex tarball", Raised{}}
	BoundHexMetadataLevels       = BoundKey{"hex_metadata_levels", "levels of a term in a Hex package's metadata.config", Raised{}}
	BoundHexContentsBytes        = BoundKey{"hex_contents_bytes", "unpacked bytes of a Hex package's contents.tar.gz", Raised{}}
	BoundHexContentsEntries      = BoundKey{"hex_contents_entries", "entries of a Hex package's contents.tar.gz", Raised{}}
	BoundHexContentsNameBytes    = BoundKey{"hex_contents_name_bytes", "bytes of the entry names of a Hex package's contents.tar.gz", Raised{}}
	BoundHexContentsRatio        = BoundKey{"hex_contents_ratio", "times its packed size that a Hex package's contents.tar.gz unpacks to", Raised{}}
	// Hex (R-HEX-013): a release's documentation, and the term a request's body carries (R-HEX-008).
	BoundHexDocsBytes         = BoundKey{"hex_docs_bytes", "bytes of a Hex release's documentation", Raised{}}
	BoundHexDocsUnpackedBytes = BoundKey{"hex_docs_unpacked_bytes", "unpacked bytes of a Hex release's documentation", Raised{}}
	BoundHexDocsEntries       = BoundKey{"hex_docs_entries", "entries of a Hex release's documentation", Raised{}}
	BoundHexDocsNameBytes     = BoundKey{"hex_docs_name_bytes", "bytes of the entry names of a Hex release's documentation", Raised{}}
	BoundHexDocsRatio         = BoundKey{"hex_docs_ratio", "times its packed size that a Hex release's documentation unpacks to", Raised{}}
	BoundHexTermBytes         = BoundKey{"hex_term_bytes", "bytes of the term in a request to Hex's API", Raised{}}
	// Hex (R-HEX-004): a registry resource Quader renders, which a client decodes up to hex_core's 16 MiB.
	BoundHexRegistryBytes = BoundKey{"hex_registry_bytes", "decoded bytes of a Hex registry resource Quader renders", Raised{}}
	// Hex (R-HEX-016): what a remote reads of its upstream's registry.
	BoundHexUpstreamBytes  = BoundKey{"hex_upstream_bytes", "decoded bytes of a Hex registry resource of the upstream", Raised{}}
	BoundHexUpstreamFields = BoundKey{"hex_upstream_fields", "fields of a Hex registry resource of the upstream", Raised{}}
	BoundHexKeyListBytes   = BoundKey{"hex_key_list_bytes", "bytes of a key list of a Hex upstream", Raised{}}
	BoundHexUnknownBytes   = BoundKey{"hex_unknown_bytes", "bytes of the fields of a Hex package that Quader does not know", Raised{}}
)

// BoundKeys lists every key, in the order of the enum `RemoteDownloadBoundKey` of api/openapi.yaml.
func BoundKeys() []BoundKey {
	return []BoundKey{
		BoundModelLayers, BoundModelListChildren, BoundModelManifestBytes,
		BoundImageManifestBytes, BoundImageManifestDescriptors, BoundUpstreamDocumentBytes, BoundTagListEntries, BoundTokenBytes,
		BoundMirrorIndexManifests,
		BoundReleaseDocumentBytes,
		BoundAPKDecodedBytes,
		BoundGoModBytes, BoundModuleZipBytes,
		BoundProvenanceBytes,
		BoundUpstreamDocumentLines, BoundUpstreamDocumentValues, BoundUpstreamListEntries,
		BoundUpstreamHeadBytes, BoundRepositoryDocumentBytes, BoundInstallationDocumentBytes,
		BoundRepositoryArtifactBytes, BoundInstallationArtifactBytes, BoundSpoolBytes, BoundStagedFillBytes, BoundStagedFillPartsBytes,
		BoundArchiveEntries, BoundArchiveUnpackedBytes, BoundArchiveReadBytes, BoundArchiveEntryBytes, BoundArchiveNameBytes,
		BoundArchiveLinkBytes, BoundArchiveRatio,
		BoundReadSeconds,
		BoundPathNameBytes, BoundPathRedirects,
		BoundRoleDocumentBytes, BoundRoleArchiveBytes,
		BoundSumsLines, BoundSumsSignatureBytes,
		BoundHelmIndexBytes, BoundHelmIndexVersions,
		BoundJSONDocumentBytes, BoundChecksumOrKeyBytes, BoundVsixBytes, BoundVsixEngineBytes, BoundVsixReferences,
		BoundVsixMemberBytes, BoundSigzipMemberBytes, BoundExtensionPageItems,
		BoundCRANDocumentBytes, BoundCRANIndexInflatedBytes, BoundCRANIndexEntries, BoundCRANIndexFieldNames, BoundCRANIndexCells,
		BoundRDSInflatedBytes, BoundRDSItems, BoundRDSLevels, BoundRDSArchiveFiles, BoundRDSArchiveText, BoundTestedFileBytes,
		BoundHexTarballBytes, BoundHexTarballDeclaredBytes, BoundHexTarballMemberBytes, BoundHexMetadataLevels,
		BoundHexContentsBytes, BoundHexContentsEntries, BoundHexContentsNameBytes, BoundHexContentsRatio,
		BoundHexDocsBytes, BoundHexDocsUnpackedBytes, BoundHexDocsEntries, BoundHexDocsNameBytes, BoundHexDocsRatio, BoundHexTermBytes,
		BoundHexRegistryBytes, BoundHexUpstreamBytes, BoundHexUpstreamFields, BoundHexKeyListBytes, BoundHexUnknownBytes,
	}
}

// BoundKeyOf is the key the API names key; ok is false for a key not in the list (one a failure kept before it was removed).
func BoundKeyOf(key string) (BoundKey, bool) {
	for _, k := range BoundKeys() {
		if k.key == key {
			return k, true
		}
	}
	return BoundKey{}, false
}
