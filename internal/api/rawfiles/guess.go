package rawfiles

import (
	"maps"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/items"
)

// formEncoded is the type of an HTML form's body, which wget and PowerShell's Invoke-WebRequest put on a request body they were not
// given a type for. A file uploaded with them is no form, so a deploy that carries it stores no type (formats/generic.md
// R-GENERIC-017, Q-GENERIC-12).
const formEncoded = "application/x-www-form-urlencoded"

// octetStream is the type of bytes nobody named; a stored file of this type takes the table's type for its name when it is served.
const octetStream = "application/octet-stream"

// builtinTypes is Quader's own part of the table of content types (operations-and-observability.md R-OPS-034, Q-OPS-486): text a
// browser shows as text or downloads, and the archives and packages the formats store. It is closed and holds no type a browser
// renders as a document or runs: HTML, SVG, XML, JavaScript, CSS, PDF and images are not here, and never will be, so a file of such
// a name is application/octet-stream unless its uploader or an operator's override names a type. Go's mime table is not used: it
// holds those types and reads the host's files, so the same name would be served differently by two images.
func builtinTypes() map[string]string {
	return map[string]string{
		".md": "text/markdown", ".markdown": "text/markdown",
		".txt": "text/plain", ".log": "text/plain",
		".json": "application/json",
		".yaml": "application/yaml", ".yml": "application/yaml",
		".toml": "application/toml",
		".csv":  "text/csv",
		".gz":   "application/gzip", ".tgz": "application/gzip", ".crate": "application/gzip",
		".tar": "application/x-tar", ".gem": "application/x-tar",
		".zip": "application/zip", ".whl": "application/zip", ".nupkg": "application/zip", ".snupkg": "application/zip",
		".jar": "application/java-archive", ".war": "application/java-archive", ".ear": "application/java-archive",
		".bz2": "application/x-bzip2",
		".xz":  "application/x-xz",
		".zst": "application/zstd",
		".7z":  "application/x-7z-compressed",
		".deb": "application/vnd.debian.binary-package",
		".rpm": "application/x-rpm",
		".asc": "application/pgp-signature",
	}
}

// ContentTypes is the table of content types of raw downloads (R-OPS-034): Quader's own part with the configuration's
// content_types.overrides on top, keyed by a lower-case file-name suffix.
type ContentTypes struct {
	bySuffix map[string]string
	longest  int // the most dots of a suffix in the table
}

// NewContentTypes builds the table: the built-in part, then overrides (content_types.overrides, validated at load), which add
// suffixes and replace built-in ones.
func NewContentTypes(overrides map[string]string) *ContentTypes {
	t := &ContentTypes{bySuffix: builtinTypes()}
	for k, v := range overrides {
		t.bySuffix[strings.ToLower(k)] = v
	}
	for k := range t.bySuffix {
		t.longest = max(t.longest, strings.Count(k, "."))
	}
	return t
}

// Lookup returns the type the table gives the last segment of a path, by the longest suffix that matches without case
// (".tar.gz" before ".gz"), or "" when no suffix matches.
func (t *ContentTypes) Lookup(p string) string {
	name := strings.ToLower(path.Base(p))
	if name == "." || name == "/" {
		return ""
	}
	// The suffixes of the name from the shortest to the longest the table holds, each match replacing a shorter one: "a.sbom.json"
	// asks ".json", then ".sbom.json".
	best, dots := "", 0
	for i := len(name) - 1; i >= 0 && dots < t.longest; i-- {
		if name[i] != '.' {
			continue
		}
		dots++
		if v, ok := t.bySuffix[name[i:]]; ok {
			best = v
		}
	}
	return best
}

// served is the Content-Type a stored file is served with on /files/ (R-OPS-034, Q-OPS-487): the type its deploy stored, unless that
// says nothing (none, or application/octet-stream), then the table's type for its name, else application/octet-stream.
func (t *ContentTypes) served(it items.Item) string {
	if it.MediaType != "" && it.MediaType != octetStream {
		return it.MediaType
	}
	if v := t.Lookup(it.Path); v != "" {
		return v
	}
	return octetStream
}

// suffixes returns the table's suffixes and types, for its tests.
func (t *ContentTypes) suffixes() map[string]string { return maps.Clone(t.bySuffix) }
