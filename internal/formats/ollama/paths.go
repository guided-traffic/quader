package ollama

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// The storage layout of R-OLL-005. A name has exactly two segments, so the third segment of a path is always the layout's and never a
// name's.
const (
	dirManifests = "_manifests"
	dirTags      = "_tags"
	dirBlobs     = "_blobs"
)

// ManifestPath is the item path of a model or a list by digest, "<name>/_manifests/sha256:<hex>".
func ManifestPath(name, digest string) string { return name + "/" + dirManifests + "/" + digest }

// TagPath is the item path of a tag, "<name>/_tags/<tag>": the bytes of the manifest the tag names.
func TagPath(name, tag string) string { return name + "/" + dirTags + "/" + tag }

// BlobPath is the item path of a blob of a name, "<name>/_blobs/sha256:<hex>": a config, a layer or a list's child.
func BlobPath(name, digest string) string { return name + "/" + dirBlobs + "/" + digest }

// TagsPath is the package document of a name, "<name>/_tags": the folder of its tags, which stands for the name in every decision
// that names no tag.
func TagsPath(name string) string { return name + "/" + dirTags }

// splitLayout splits a canonical path into the name and the layout part after it: kind is one of the directory names and tail what
// follows it ("" for the package document). ok is false for a path outside the layout or below a name that is not stored folded.
func splitLayout(p string) (name, kind, tail string, ok bool) {
	segs := strings.Split(p, "/")
	if len(segs) < 3 || len(segs) > 4 {
		return "", "", "", false
	}
	name = segs[0] + "/" + segs[1]
	if !ValidName(name) || strings.ToLower(name) != name {
		return "", "", "", false
	}
	kind = segs[2]
	switch {
	case len(segs) == 3 && kind == dirTags:
		return name, kind, "", true
	case len(segs) == 4 && (kind == dirManifests || kind == dirTags || kind == dirBlobs):
		return name, kind, segs[3], true
	}
	return "", "", "", false
}

// PackageDocumentPath is the package document of a name: the folder of its tags (R-OLL-005).
func (f *Format) PackageDocumentPath(name string) (formats.Path, bool) {
	n, ok := FoldName(name)
	if !ok {
		return formats.Path{}, false
	}
	return formats.Path{Path: TagsPath(n)}, true
}

// PackageDocumentRewrite implements formats.DocumentRewriter: the document of a name is "<name>/_tags".
func (f *Format) PackageDocumentRewrite() []catalog.Rewrite {
	return []catalog.Rewrite{{Pattern: `(?s)^(.+)$`, Replacement: `\1/` + dirTags}}
}

// Classify says how a canonical path of the layout behaves (R-OLL-005): manifests and blobs are immutable content, a tag is the
// metadata that names its version, and the folder of the tags is the package's document. A path outside the layout is metadata of no
// package.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	name, kind, tail, ok := splitLayout(p.Path)
	if !ok {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	info := formats.PathInfo{Package: name, Kind: formats.PathMetadata}
	switch kind {
	case dirManifests, dirBlobs:
		info.Kind = formats.Content
	case dirTags:
		if tail != "" && ValidTag(tail) && strings.ToLower(tail) == tail {
			info.Version = tail
		}
	}
	return info
}

// StoredPath implements formats.StoredPather (R-OLL-005): a manifest by tag is the tag item, by digest the manifest item, a blob the
// blob item, with the name and the tag folded to lower case; an upload addresses no path before its body is read.
func (f *Format) StoredPath(escaped string) (string, bool) {
	segs := strings.Split(strings.TrimPrefix(escaped, apiRoot+"/"), "/")
	if len(segs) != 4 {
		return "", false
	}
	name := strings.ToLower(segs[0] + "/" + segs[1])
	switch {
	case segs[2] == wordManifests && strings.Contains(segs[3], ":"):
		return ManifestPath(name, segs[3]), true
	case segs[2] == wordManifests:
		return TagPath(name, strings.ToLower(segs[3])), true
	case segs[2] == wordBlobs && segs[3] != wordUploads:
		return BlobPath(name, segs[3]), true
	}
	return "", false
}
