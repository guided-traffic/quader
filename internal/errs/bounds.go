package errs

import (
	"strconv"
	"strings"
)

// BoundKey names one bound of Quader's own that an upstream's answer can cross (remote-curation.md R-CUR-034, Q-CUR-330): a key from a
// closed list, which the API answers as `bound.key` and a screen words in its reader's language. A key is made in this file only (its
// members are unexported), so every [WithBound] names one of [BoundKeys]; a new bound of a format adds its key here, to the enum
// `RemoteDownloadBoundKey` of api/openapi.yaml and to the screen's words (docs/developer/formats.md).
//
// Every key says who raises its bound ([Raised]), and its last word is its unit ([BoundUnit]).
type BoundKey struct {
	key, words string
	raised     Raised
}

// Raiser is who raises a bound: the closed list of `bound.raisedBy` in the API.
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

// Raised is who raises a bound and with which setting: Setting is the configuration key or the repository's field, "" with nobody.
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

// Words is what the bound counts, in a few English words: after a number ("layers of a model's manifest"), or what has the size where the
// unit is bytes ("a model's manifest"). A screen words the key itself.
func (k BoundKey) Words() string { return k.words }

// OfArchive reports whether the key is one of an archive of any format (archive_*): its reader stops where the bound is crossed.
func (k BoundKey) OfArchive() bool { return strings.HasPrefix(k.key, "archive_") }

// Raised is who raises the bound. A mark can say otherwise ([RaisedBy], [Bound.Raised]).
func (k BoundKey) Raised() Raised { return k.raised }

// BoundUnit is what a bound's limit and value are numbers of.
type BoundUnit string

// The units, each the last word of its keys but the count's.
const (
	BoundInBytes BoundUnit = "bytes" // a size, which a person reads as one: "16 MiB"
	BoundAsRatio BoundUnit = "ratio" // times the packed size
	BoundCounted BoundUnit = "count" // things, or the seconds of a read
)

// Unit is what the bound's numbers are, by the last word of its key.
func (k BoundKey) Unit() BoundUnit {
	switch {
	case strings.HasSuffix(k.key, "_bytes"):
		return BoundInBytes
	case strings.HasSuffix(k.key, "_ratio"):
		return BoundAsRatio
	}
	return BoundCounted
}

// Past says that something is past a limit of the bound, without how far: "more than 10,000 entries of an archive", "a model's manifest is
// larger than 4 MiB".
func (k BoundKey) Past(limit int64) string {
	if k.Unit() == BoundInBytes {
		return k.words + " is larger than " + SizeText(limit)
	}
	return "more than " + CountText(limit) + " " + k.words
}

// SizeText is a size as an English sentence says it, in binary units with one decimal where the size has one: "16 MiB", "4.5 KiB".
func SizeText(n int64) string {
	const units = "KMGTPE"
	if n < 1<<10 {
		return CountText(n) + " bytes"
	}
	v, unit := float64(n)/(1<<10), 0
	for v >= 1<<10 && unit < len(units)-1 {
		v, unit = v/(1<<10), unit+1
	}
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + " " + units[unit:unit+1] + "iB"
}

// CountText writes n with a comma between each group of three digits: 12,000.
func CountText(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

// The bounds of Quader's own, one key per distinct bound in the code.
var (
	// Ollama (R-OLL-004).
	BoundModelLayers         = BoundKey{"model_layers", "layers of a model's manifest", nobody()}
	BoundModelListChildren   = BoundKey{"model_list_children", "children of a model list's manifest", nobody()}
	BoundModelManifestBytes  = BoundKey{"model_manifest_bytes", "a model's manifest", nobody()}
	BoundModelManifestValues = BoundKey{"model_manifest_values", "JSON values of a model's manifest", nobody()}
	// OCI.
	BoundImageManifestBytes       = BoundKey{"image_manifest_bytes", "an image manifest", nobody()}
	BoundImageManifestDescriptors = BoundKey{"image_manifest_descriptors", "descriptors of an image manifest", nobody()}
	BoundUpstreamDocumentBytes    = BoundKey{"upstream_document_bytes", "a document of the upstream", nobody()}
	BoundTagListEntries           = BoundKey{"tag_list_entries", "entries of a tags list", nobody()}
	BoundTokenBytes               = BoundKey{"token_bytes", "a token of the upstream's token service", nobody()}
	BoundMirrorIndexManifests     = BoundKey{"mirror_index_manifests", "manifests of an index a mirror takes", nobody()}
	// Debian.
	BoundReleaseDocumentBytes = BoundKey{"release_document_bytes", "a release document", nobody()}
	// Alpine (R-APK-015).
	BoundAPKDecodedBytes = BoundKey{"apk_decoded_bytes", "what an apk index or a package's info decodes to", nobody()}
	BoundAPKIndexBytes   = BoundKey{"apk_index_bytes", "an unpacked apk index", nobody()}
	// Go.
	BoundGoModBytes     = BoundKey{"gomod_bytes", "a module's go.mod", nobody()}
	BoundModuleZipBytes = BoundKey{"module_zip_bytes", "a module zip", nobody()}
	// PyPI.
	BoundProvenanceBytes = BoundKey{"provenance_bytes", "a file's provenance", nobody()}
	// What an upstream's document of any format holds, for a reader that has no bound of a name of its own (architecture.md R-ARCH-028):
	// the walks of internal/formats/untrusted mark their refusals with these.
	BoundUpstreamDocumentLines     = BoundKey{"upstream_document_lines", "lines of a document of the upstream", nobody()}
	BoundUpstreamDocumentValues    = BoundKey{"upstream_document_values", "values of a JSON document of the upstream", nobody()}
	BoundUpstreamListEntries       = BoundKey{"upstream_list_entries", "entries of a list of the upstream", nobody()}
	BoundUpstreamDocumentDepth     = BoundKey{"upstream_document_depth", "nested levels in one document of the upstream", nobody()}
	BoundUpstreamDocumentLineBytes = BoundKey{"upstream_document_line_bytes", "a line of a document of the upstream", nobody()}
	BoundUpstreamEntryBytes        = BoundKey{"upstream_entry_bytes", "one entry of a document of the upstream", nobody()}
	// What a reader of internal/formats/untrusted takes in one piece, and what a compressed stream makes its decoder hold (R-ARCH-028).
	BoundReadBytes          = BoundKey{"read_bytes", "what Quader reads at once", nobody()}
	BoundDecoderWindowBytes = BoundKey{"decoder_window_bytes", "the memory a compressed file asks its reader for", nobody()}
	// A signature beside or in a file of any format.
	BoundSignatureBytes   = BoundKey{"signature_bytes", "a signature", nobody()}
	BoundSignaturePackets = BoundKey{"signature_packets", "packets of a signature", nobody()}
	// Of every format (repositories-and-proxy.md R-REPO-040, architecture.md Q-ARCH-1594): the head of an answer, and a document above the
	// limit of the repository or of the installation.
	BoundUpstreamHeadBytes         = BoundKey{"upstream_head_bytes", "the head of an upstream's answer", nobody()}
	BoundRepositoryDocumentBytes   = BoundKey{"repository_document_bytes", "a document the repository limits", repository("limits.maxMetadataBytes")}
	BoundInstallationDocumentBytes = BoundKey{"installation_document_bytes", "a document this installation limits", operator("proxy.max_metadata_bytes")}
	// An artifact above the limit of its repository or of the installation (repositories-and-proxy.md R-REPO-040): the repository's own value
	// overrides the installation's, also upwards.
	BoundRepositoryArtifactBytes   = BoundKey{"repository_artifact_bytes", "a file the repository limits", repository("limits.maxArtifactBytes")}
	BoundInstallationArtifactBytes = BoundKey{"installation_artifact_bytes", "a file this installation limits", repository("limits.maxArtifactBytes")}
	// What the replica has for one fill (storage.md R-STOR-114, R-STOR-118).
	BoundSpoolBytes           = BoundKey{"spool_bytes", "a file in the whole spool of a replica", operator("storage.spool.max_bytes")}
	BoundStagedFillBytes      = BoundKey{"staged_fill_bytes", "a file in one caller's share of the staged fills", operator("proxy.staged_fills.max_bytes")}
	BoundStagedFillPartsBytes = BoundKey{"staged_fill_parts_bytes", "a file in the parts of a staged fill", operator("storage.uploads.part_size")}
	// An archive of any format (architecture.md R-ARCH-028): the readers of internal/formats/untrusted and the formats' own mark their
	// refusals with these. A format whose limit is a setting says so at its mark ([RaisedBy]).
	BoundArchiveEntries       = BoundKey{"archive_entries", "entries of an archive", nobody()}
	BoundArchiveUnpackedBytes = BoundKey{"archive_unpacked_bytes", "the unpacked size of an archive", nobody()}
	BoundArchiveReadBytes     = BoundKey{"archive_read_bytes", "the size of the files read from an archive", nobody()}
	BoundArchiveEntryBytes    = BoundKey{"archive_entry_bytes", "a file read from an archive", nobody()}
	BoundArchiveNameBytes     = BoundKey{"archive_name_bytes", "the length of the entry names of an archive", nobody()}
	BoundArchiveLinkBytes     = BoundKey{"archive_link_bytes", "the length of the names an archive's links lead through", nobody()}
	BoundArchiveRatio         = BoundKey{"archive_ratio", "times its packed size, and 64 MiB for the archive as a whole, that an archive or one file in it unpacks to", nobody()}
	// The time a reader has for one file of any format (architecture.md R-ARCH-028): the seconds of untrusted.Limits.Deadline.
	BoundReadSeconds = BoundKey{"read_seconds", "seconds reading a file may take", nobody()}
	// Generic.
	BoundPathNameBytes = BoundKey{"path_name_bytes", "the upstream's name of a path", nobody()}
	BoundPathRedirects = BoundKey{"path_redirects", "paths of the upstream one path is redirected through", nobody()}
	// Ansible.
	BoundRoleDocumentBytes = BoundKey{"role_document_bytes", "a role document held for the rewrite", nobody()}
	BoundRoleArchiveBytes  = BoundKey{"role_archive_bytes", "a role's archive", operator("ansible.role_archive_max_bytes")}
	// Terraform.
	BoundSumsLines          = BoundKey{"sha256sums_lines", "lines of a SHA256SUMS", nobody()}
	BoundSumsSignatureBytes = BoundKey{"sha256sums_signature_bytes", "a signature over SHA256SUMS", nobody()}
	// Helm.
	BoundHelmIndexBytes    = BoundKey{"helm_index_bytes", "an index.yaml", nobody()}
	BoundHelmIndexVersions = BoundKey{"helm_index_versions", "versions of an index.yaml", nobody()}
	// VS Code extensions.
	BoundJSONDocumentBytes  = BoundKey{"json_document_bytes", "a JSON document of the upstream", nobody()}
	BoundChecksumOrKeyBytes = BoundKey{"checksum_or_key_bytes", "a .sha256 or a key of the upstream", nobody()}
	BoundVsixBytes          = BoundKey{"vsix_bytes", "a .vsix", nobody()}
	BoundVsixEngineBytes    = BoundKey{"vsix_engine_bytes", "the editor version a .vsix asks for", nobody()}
	BoundVsixReferences     = BoundKey{"vsix_references", "extensions a .vsix depends on or bundles", nobody()}
	BoundVsixMemberBytes    = BoundKey{"vsix_member_bytes", "a member of a .vsix", nobody()}
	BoundSigzipMemberBytes  = BoundKey{"sigzip_member_bytes", "a member of a .sigzip", nobody()}
	BoundExtensionPageItems = BoundKey{"extension_page_items", "versions and platforms of an extension's pages", nobody()}
	// CRAN.
	BoundCRANDocumentBytes      = BoundKey{"cran_document_bytes", "an index or archive.rds of the upstream", nobody()}
	BoundCRANIndexInflatedBytes = BoundKey{"cran_index_inflated_bytes", "an inflated index", nobody()}
	BoundCRANIndexEntries       = BoundKey{"cran_index_entries", "entries of an index", nobody()}
	BoundCRANIndexFieldNames    = BoundKey{"cran_index_field_names", "distinct field names of an index", nobody()}
	BoundCRANIndexCells         = BoundKey{"cran_index_cells", "cells of entries times fields of an index", nobody()}
	BoundRDSInflatedBytes       = BoundKey{"rds_inflated_bytes", "an inflated RDS stream", nobody()}
	BoundRDSItems               = BoundKey{"rds_items", "items of an RDS stream", nobody()}
	BoundRDSLevels              = BoundKey{"rds_levels", "levels of an RDS stream", nobody()}
	BoundRDSArchiveFiles        = BoundKey{"rds_archive_files", "files of an archive.rds", nobody()}
	BoundRDSArchiveText         = BoundKey{"rds_archive_text_bytes", "the length of the paths and names of an archive.rds", nobody()}
	BoundTestedFileBytes        = BoundKey{"tested_file_bytes", "the tested file", nobody()}
	// Hex (R-HEX-005): the package tarball and its contents.tar.gz.
	BoundHexTarballBytes         = BoundKey{"hex_tarball_bytes", "a Hex tarball", nobody()}
	BoundHexTarballDeclaredBytes = BoundKey{"hex_tarball_declared_bytes", "what the members of a Hex tarball declare", nobody()}
	BoundHexTarballMemberBytes   = BoundKey{"hex_tarball_member_bytes", "a member of a Hex tarball", nobody()}
	BoundHexMetadataLevels       = BoundKey{"hex_metadata_levels", "levels of a term in a Hex package's metadata.config", nobody()}
	BoundHexContentsBytes        = BoundKey{"hex_contents_bytes", "the unpacked contents.tar.gz of a Hex package", nobody()}
	BoundHexContentsEntries      = BoundKey{"hex_contents_entries", "entries of a Hex package's contents.tar.gz", nobody()}
	BoundHexContentsNameBytes    = BoundKey{"hex_contents_name_bytes", "the length of the entry names of a Hex package's contents.tar.gz", nobody()}
	BoundHexContentsRatio        = BoundKey{"hex_contents_ratio", "times its packed size, and 64 MiB, that a Hex package's contents.tar.gz unpacks to", nobody()}
	// Hex (R-HEX-013): a release's documentation, and the term a request's body carries (R-HEX-008).
	BoundHexDocsBytes         = BoundKey{"hex_docs_bytes", "a Hex release's documentation", nobody()}
	BoundHexDocsUnpackedBytes = BoundKey{"hex_docs_unpacked_bytes", "the unpacked documentation of a Hex release", nobody()}
	BoundHexDocsEntries       = BoundKey{"hex_docs_entries", "entries of a Hex release's documentation", nobody()}
	BoundHexDocsNameBytes     = BoundKey{"hex_docs_name_bytes", "the length of the entry names of a Hex release's documentation", nobody()}
	BoundHexDocsRatio         = BoundKey{"hex_docs_ratio", "times its packed size, and 64 MiB, that a Hex release's documentation unpacks to", nobody()}
	BoundHexTermBytes         = BoundKey{"hex_term_bytes", "the term in a request to Hex's API", nobody()}
	// Hex (R-HEX-004): a registry resource Quader renders, which a client decodes up to hex_core's 16 MiB.
	BoundHexRegistryBytes = BoundKey{"hex_registry_bytes", "a decoded Hex registry resource Quader renders", nobody()}
	// Hex (R-HEX-016): what a remote reads of its upstream's registry.
	BoundHexUpstreamBytes  = BoundKey{"hex_upstream_bytes", "a decoded Hex registry resource of the upstream", nobody()}
	BoundHexUpstreamFields = BoundKey{"hex_upstream_fields", "fields of a Hex registry resource of the upstream", nobody()}
	BoundHexKeyListBytes   = BoundKey{"hex_key_list_bytes", "a key list of a Hex upstream", nobody()}
	BoundHexUnknownBytes   = BoundKey{"hex_unknown_bytes", "what a Hex package holds in fields Quader does not know", nobody()}
)

// BoundKeys lists every key, in the order of the enum `RemoteDownloadBoundKey` of api/openapi.yaml.
func BoundKeys() []BoundKey {
	return []BoundKey{
		BoundModelLayers, BoundModelListChildren, BoundModelManifestBytes, BoundModelManifestValues,
		BoundImageManifestBytes, BoundImageManifestDescriptors, BoundUpstreamDocumentBytes, BoundTagListEntries, BoundTokenBytes,
		BoundMirrorIndexManifests,
		BoundReleaseDocumentBytes,
		BoundAPKDecodedBytes, BoundAPKIndexBytes,
		BoundGoModBytes, BoundModuleZipBytes,
		BoundProvenanceBytes,
		BoundUpstreamDocumentLines, BoundUpstreamDocumentValues, BoundUpstreamListEntries,
		BoundUpstreamDocumentDepth, BoundUpstreamDocumentLineBytes, BoundUpstreamEntryBytes,
		BoundReadBytes, BoundDecoderWindowBytes, BoundSignatureBytes, BoundSignaturePackets,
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
