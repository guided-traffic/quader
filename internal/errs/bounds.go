package errs

// BoundKey names one bound of Quader's own that an upstream's answer can cross (remote-curation.md R-CUR-034, Q-CUR-330): a key from a
// closed list, which the API answers as `bound.key` and a screen words in its reader's language. A key is made in this file only (its
// members are unexported), so every [WithBound] names one of [BoundKeys]; a new bound of a format adds its key here, to the enum
// `RemoteDownloadBoundKey` of api/openapi.yaml and to the screen's words (docs/developer/formats.md).
type BoundKey struct {
	key, words string
}

// String is the key as the API answers it: "model_layers".
func (k BoundKey) String() string { return k.key }

// Words is what the bound counts, in a few English words a sentence can name after a number ("layers of a model's manifest"): the
// server's sentence of a failure, for a script and an administrator. A screen words the key itself.
func (k BoundKey) Words() string { return k.words }

// The bounds of Quader's own, one key per distinct bound in the code. The English words follow a count: "12,000 layers of a model's
// manifest".
var (
	// Ollama (R-OLL-004).
	BoundModelLayers        = BoundKey{"model_layers", "layers of a model's manifest"}
	BoundModelListChildren  = BoundKey{"model_list_children", "children of a model list's manifest"}
	BoundModelManifestBytes = BoundKey{"model_manifest_bytes", "bytes of a model's manifest"}
	// OCI.
	BoundImageManifestBytes       = BoundKey{"image_manifest_bytes", "bytes of an image manifest"}
	BoundImageManifestDescriptors = BoundKey{"image_manifest_descriptors", "descriptors of an image manifest"}
	BoundUpstreamDocumentBytes    = BoundKey{"upstream_document_bytes", "bytes of a document of the upstream"}
	BoundTagListEntries           = BoundKey{"tag_list_entries", "entries of a tags list"}
	BoundTokenBytes               = BoundKey{"token_bytes", "bytes of a token of the upstream's token service"}
	BoundMirrorIndexManifests     = BoundKey{"mirror_index_manifests", "manifests of an index a mirror takes"}
	// Debian.
	BoundReleaseDocumentBytes = BoundKey{"release_document_bytes", "bytes of a release document"}
	// Alpine (R-APK-015).
	BoundAPKDecodedBytes = BoundKey{"apk_decoded_bytes", "bytes that an apk index or a package's info decodes to"}
	// Go.
	BoundGoModBytes     = BoundKey{"gomod_bytes", "bytes of a module's go.mod"}
	BoundModuleZipBytes = BoundKey{"module_zip_bytes", "bytes of a module zip"}
	// PyPI.
	BoundProvenanceBytes = BoundKey{"provenance_bytes", "bytes of a file's provenance"}
	// What an upstream's document of any format holds, for a reader that has no bound of a name of its own (architecture.md R-ARCH-028):
	// the walks of internal/formats/untrusted mark their refusals with these.
	BoundUpstreamDocumentLines  = BoundKey{"upstream_document_lines", "lines of a document of the upstream"}
	BoundUpstreamDocumentValues = BoundKey{"upstream_document_values", "values of a JSON document of the upstream"}
	BoundUpstreamListEntries    = BoundKey{"upstream_list_entries", "entries of a list of the upstream"}
	// Of every format (repositories-and-proxy.md R-REPO-040, architecture.md Q-ARCH-1594): the head of an answer, and a document above the
	// limit of the repository or of the installation, each of which someone can raise.
	BoundUpstreamHeadBytes         = BoundKey{"upstream_head_bytes", "bytes of the head of an upstream's answer"}
	BoundRepositoryDocumentBytes   = BoundKey{"repository_document_bytes", "bytes of a document the repository limits"}
	BoundInstallationDocumentBytes = BoundKey{"installation_document_bytes", "bytes of a document this installation limits"}
	// Generic.
	BoundPathNameBytes = BoundKey{"path_name_bytes", "bytes of the upstream's name of a path"}
	BoundPathRedirects = BoundKey{"path_redirects", "paths of the upstream one path is redirected through"}
	// Ansible.
	BoundRoleDocumentBytes = BoundKey{"role_document_bytes", "bytes of a role document held for the rewrite"}
	// Terraform.
	BoundSumsLines          = BoundKey{"sha256sums_lines", "lines of a SHA256SUMS"}
	BoundSumsSignatureBytes = BoundKey{"sha256sums_signature_bytes", "bytes of a signature over SHA256SUMS"}
	// Helm.
	BoundHelmIndexBytes    = BoundKey{"helm_index_bytes", "bytes of an index.yaml"}
	BoundHelmIndexVersions = BoundKey{"helm_index_versions", "versions of an index.yaml"}
	// VS Code extensions.
	BoundJSONDocumentBytes  = BoundKey{"json_document_bytes", "bytes of a JSON document of the upstream"}
	BoundChecksumOrKeyBytes = BoundKey{"checksum_or_key_bytes", "bytes of a .sha256 or a key of the upstream"}
	BoundVsixBytes          = BoundKey{"vsix_bytes", "bytes of a .vsix"}
	BoundVsixEngineBytes    = BoundKey{"vsix_engine_bytes", "bytes of the editor version a .vsix asks for"}
	BoundVsixReferences     = BoundKey{"vsix_references", "extensions a .vsix depends on or bundles"}
	BoundVsixMemberBytes    = BoundKey{"vsix_member_bytes", "bytes of a member of a .vsix"}
	BoundSigzipMemberBytes  = BoundKey{"sigzip_member_bytes", "bytes of a member of a .sigzip"}
	BoundExtensionPageItems = BoundKey{"extension_page_items", "versions and platforms of an extension's pages"}
	// CRAN.
	BoundCRANDocumentBytes      = BoundKey{"cran_document_bytes", "bytes of an index or archive.rds of the upstream"}
	BoundCRANIndexInflatedBytes = BoundKey{"cran_index_inflated_bytes", "inflated bytes of an index"}
	BoundCRANIndexEntries       = BoundKey{"cran_index_entries", "entries of an index"}
	BoundCRANIndexFieldNames    = BoundKey{"cran_index_field_names", "distinct field names of an index"}
	BoundCRANIndexCells         = BoundKey{"cran_index_cells", "cells of entries times fields of an index"}
	BoundRDSInflatedBytes       = BoundKey{"rds_inflated_bytes", "bytes of an inflated RDS stream"}
	BoundRDSItems               = BoundKey{"rds_items", "items of an RDS stream"}
	BoundRDSLevels              = BoundKey{"rds_levels", "levels of an RDS stream"}
	BoundRDSArchiveFiles        = BoundKey{"rds_archive_files", "files of an archive.rds"}
	BoundRDSArchiveText         = BoundKey{"rds_archive_text_bytes", "bytes of the paths and names of an archive.rds"}
	BoundTestedFileBytes        = BoundKey{"tested_file_bytes", "bytes of the tested file"}
	// Hex (R-HEX-005): the package tarball and its contents.tar.gz.
	BoundHexTarballBytes         = BoundKey{"hex_tarball_bytes", "bytes of a Hex tarball"}
	BoundHexTarballDeclaredBytes = BoundKey{"hex_tarball_declared_bytes", "bytes the members of a Hex tarball declare"}
	BoundHexTarballMemberBytes   = BoundKey{"hex_tarball_member_bytes", "bytes of a member of a Hex tarball"}
	BoundHexMetadataLevels       = BoundKey{"hex_metadata_levels", "levels of a term in a Hex package's metadata.config"}
	BoundHexContentsBytes        = BoundKey{"hex_contents_bytes", "unpacked bytes of a Hex package's contents.tar.gz"}
	BoundHexContentsEntries      = BoundKey{"hex_contents_entries", "entries of a Hex package's contents.tar.gz"}
	BoundHexContentsNameBytes    = BoundKey{"hex_contents_name_bytes", "bytes of the entry names of a Hex package's contents.tar.gz"}
	BoundHexContentsRatio        = BoundKey{"hex_contents_ratio", "times its packed size that a Hex package's contents.tar.gz unpacks to"}
	// Hex (R-HEX-013): a release's documentation, and the term a request's body carries (R-HEX-008).
	BoundHexDocsBytes         = BoundKey{"hex_docs_bytes", "bytes of a Hex release's documentation"}
	BoundHexDocsUnpackedBytes = BoundKey{"hex_docs_unpacked_bytes", "unpacked bytes of a Hex release's documentation"}
	BoundHexDocsEntries       = BoundKey{"hex_docs_entries", "entries of a Hex release's documentation"}
	BoundHexDocsNameBytes     = BoundKey{"hex_docs_name_bytes", "bytes of the entry names of a Hex release's documentation"}
	BoundHexDocsRatio         = BoundKey{"hex_docs_ratio", "times its packed size that a Hex release's documentation unpacks to"}
	BoundHexTermBytes         = BoundKey{"hex_term_bytes", "bytes of the term in a request to Hex's API"}
	// Hex (R-HEX-004): a registry resource Quader renders, which a client decodes up to hex_core's 16 MiB.
	BoundHexRegistryBytes = BoundKey{"hex_registry_bytes", "decoded bytes of a Hex registry resource Quader renders"}
	// Hex (R-HEX-016): what a remote reads of its upstream's registry.
	BoundHexUpstreamBytes  = BoundKey{"hex_upstream_bytes", "decoded bytes of a Hex registry resource of the upstream"}
	BoundHexUpstreamFields = BoundKey{"hex_upstream_fields", "fields of a Hex registry resource of the upstream"}
	BoundHexKeyListBytes   = BoundKey{"hex_key_list_bytes", "bytes of a key list of a Hex upstream"}
	BoundHexUnknownBytes   = BoundKey{"hex_unknown_bytes", "bytes of the fields of a Hex package that Quader does not know"}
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
		BoundPathNameBytes, BoundPathRedirects,
		BoundRoleDocumentBytes,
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
