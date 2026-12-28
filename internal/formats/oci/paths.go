package oci

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// The storage layout of R-OCI-007. Segments that start with '_' cannot be name components (R-OCI-002), so the layout never
// collides with an image name.
const (
	dirManifests = "_manifests"
	dirTags      = "_tags"
	dirBlobs     = "_blobs"
	fileTaglist  = "_taglist"
)

// ManifestPath is the item path of a manifest by digest, "<name>/_manifests/sha256:<hex>".
func ManifestPath(name, digest string) string { return name + "/" + dirManifests + "/" + digest }

// TagPath is the item path of a tag, "<name>/_tags/<tag>": the bytes of the manifest the tag points at.
func TagPath(name, tag string) string { return name + "/" + dirTags + "/" + tag }

// TaglistPath is the item path of a remote repository's tags list document, "<name>/_taglist" (R-OCI-024).
func TaglistPath(name string) string { return name + "/" + fileTaglist }

// BlobPath is the item path of a blob of an image name ([rows.BlobPath]).
func BlobPath(name, digest string) string { return rows.BlobPath(name, digest) }

// splitLayout splits a canonical path into the image name and the layout part after it: kind is one of the directory names
// and tail what follows it ("" for the tags list). ok is false for a path outside the layout. The directories are tested before
// the tags list file, so "<name>/_tags/_taglist" is the tag "_taglist" of its image: no image name ends in a component that
// starts with '_'.
func splitLayout(p string) (name, kind, tail string, ok bool) {
	segs := strings.Split(p, "/")
	n := len(segs)
	if n >= 3 {
		switch segs[n-2] {
		case dirManifests, dirTags, dirBlobs:
			return strings.Join(segs[:n-2], "/"), segs[n-2], segs[n-1], true
		}
	}
	if n >= 2 && segs[n-1] == fileTaglist {
		return strings.Join(segs[:n-1], "/"), fileTaglist, "", true
	}
	return "", "", "", false
}

// PackageDocumentPath is the package document of an image name: its tags list, "<name>/_taglist" (R-OCI-001).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	n, ok := names{}.Normalize(name)
	if !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: TaglistPath(n)}, true
}

// PackageDocumentRewrite implements formats.DocumentRewriter: the document of an image name is "<name>/_taglist".
func (f *Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{{Pattern: `(?s)^(.+)$`, Replacement: `\1/` + fileTaglist}}
}

// Classify says how a canonical path of the layout behaves (R-OCI-007): manifests and blobs are immutable content, a tag and
// the tags list are metadata that expires on a remote repository. A path outside the layout is metadata of no package.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	name, kind, tail, ok := splitLayout(p.Path)
	if !ok || !ValidName(name) {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	info := formats.PathInfo{Package: name}
	switch kind {
	case dirManifests, dirBlobs:
		info.Kind = formats.Content
	case dirTags:
		info.Kind, info.Version = formats.PathMetadata, tail
		// An attachment tag (the referrers tag schema's `sha256-<hex of the subject>`, the tag Docker with the containerd image store asks
		// for when the referrers API answers 404, and cosign's `.sig`, `.att` and `.sbom` after it) is no version of the image: it names
		// its subject's attachments, which follow the subject, as a manifest by digest does (R-OCI-038, Q-CUR-160, signatures.md
		// R-SIG-024). The tag's handler decides it by its subject, and so does the exposure of an endpoint (R-OCI-057).
		if !ValidTag(tail) || IsAttachmentTag(tail) {
			info.Version = ""
		}
	default:
		info.Kind = formats.PathMetadata
	}
	return info
}

// StoredPath implements formats.StoredPather (R-OCI-007): a manifest by tag is the tag item, a manifest by digest the manifest item, a
// blob the blob item and the tags list the name's tags list document; a route that addresses no item (an upload, the referrers, which
// list the manifests of a subject) has none.
func (f *Format) StoredPath(escaped string) (string, bool) {
	segs := strings.Split(escaped, "/")
	n := len(segs)
	switch {
	case n >= 3 && segs[n-2] == wordManifests && ValidDigest(segs[n-1]):
		return ManifestPath(strings.Join(segs[:n-2], "/"), segs[n-1]), true
	case n >= 3 && segs[n-2] == wordManifests:
		return TagPath(strings.Join(segs[:n-2], "/"), segs[n-1]), true
	case n >= 3 && segs[n-2] == wordBlobs && segs[n-1] != wordUploads:
		return BlobPath(strings.Join(segs[:n-2], "/"), segs[n-1]), true
	case n >= 3 && segs[n-2] == wordTags && segs[n-1] == wordList:
		return TaglistPath(strings.Join(segs[:n-2], "/")), true
	}
	return "", false
}
