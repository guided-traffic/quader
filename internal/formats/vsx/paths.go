package vsx

import (
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
)

// The stored layout (R-VSX-012, R-VSX-013), of which a local holds the .vsix files alone: Open VSX's own paths, with the namespace and the name folded, so that one
// extension is one set of paths whatever spelling a client asks with. The upstream is asked at the same path below its URL, or at the
// address its document names (the URL map, R-REPO-043), which keeps the upstream's spelling.
//
//	api/<ns>/<ext>                                 the extension's document (the package document)
//	api/v2/-/query/<ns>/<ext>/<offset>             a page of its versions, api/v2/-/query?namespaceName=…&includeAllVersions=true
//	api/<ns>/<ext>/[<tp>/]<v>/file/<ns>.<ext>-<v>[@<tp>].vsix     the .vsix of a version and a platform (content)
//	                                               … .sha256 and .sigzip beside it (documents)
//	                                               … .manifest, .vsixmanifest, .readme, .changelog, .license, .icon: the version's
//	                                               documents the gallery serves as assets (R-VSX-008), asked at the address the page
//	                                               named, as the upstream names them by files of their own (README.md, icon.png)
//	api/-/public-key/<id>                          a key that signs .vsix files (a document)

// The literal segments of the layout and of the routes.
const (
	segAPI      = "api"
	segFile     = "file"
	segDash     = "-"
	segV2       = "v2"
	segQuery    = "query"
	segSearch   = "search"
	segKey      = "public-key"
	segDelete   = "delete"
	segVersions = "versions"

	pathVersion   = "api/version"
	pathSearch    = "api/-/search"
	pathQueryV1   = "api/-/query"
	pathQueryV2   = "api/v2/-/query"
	pathKeyPrefix = "api/-/public-key/"
	pathControl   = "vscode/control"
)

// The suffixes of a version's files.
const (
	extVSIX   = ".vsix"
	extSHA256 = ".sha256"
	extSigzip = ".sigzip"
)

// pageSize is how many versions a page of the upstream's version list asks for: Open VSX's largest page of api/v2/-/query [V-doc].
const pageSize = 100

// maxPages bounds the pages of one extension a remote reads: 50 pages are 5,000 versions and platforms, more than any extension on
// open-vsx.org lists [V-live: the largest, ms-python.python, about 1,900].
const maxPages = 50

// extension is an extension's folded identity.
type extension struct{ ns, name string }

// extensionOf folds an ID as a client spelled it; ok is false for one Open VSX's rule refuses.
func extensionOf(ns, name string) (extension, bool) {
	if names.ValidNamespace(ns) != nil || names.ValidName(name) != nil {
		return extension{}, false
	}
	return extension{ns: names.Fold(ns), name: names.Fold(name)}, true
}

// parseFolded reads a path's namespace and name, which the layout stores folded.
func parseFolded(ns, name string) (extension, bool) {
	e, ok := extensionOf(ns, name)
	return e, ok && e.ns == ns && e.name == name
}

// id is the extension's folded ID, the package's name in Quader.
func (e extension) id() string { return e.ns + "." + e.name }

// document is the path of the extension's document.
func (e extension) document() string { return segAPI + "/" + e.ns + "/" + e.name }

// page is the path of the page of versions that starts at offset.
func (e extension) page(offset int) string {
	return pathQueryV2 + "/" + e.ns + "/" + e.name + "/" + strconv.Itoa(offset)
}

// fileKind is what a file of a version is.
type fileKind int

const (
	fileVSIX fileKind = iota
	fileSHA256
	fileSigzip
	// The version's documents the gallery's assets answer (R-VSX-008): its package.json, its extension.vsixmanifest, its README, its
	// CHANGELOG, its licence and its icon, each as the upstream serves it.
	fileManifest
	fileVSIXManifest
	fileReadme
	fileChangelog
	fileLicense
	fileIcon
)

// fileKinds are every kind of a version's file the layout stores.
func fileKinds() []fileKind {
	return []fileKind{fileVSIX, fileSHA256, fileSigzip, fileManifest, fileVSIXManifest, fileReadme, fileChangelog, fileLicense, fileIcon}
}

func (k fileKind) suffix() string {
	switch k {
	case fileSHA256:
		return extSHA256
	case fileSigzip:
		return extSigzip
	case fileVSIX:
		return extVSIX
	}
	return "." + k.upstreamFile()
}

// upstreamFile is the member of an upstream object's files that names the file of the kind [V-live: open-vsx.org].
func (k fileKind) upstreamFile() string {
	switch k {
	case fileSHA256:
		return "sha256"
	case fileSigzip:
		return "signature"
	case fileManifest:
		return "manifest"
	case fileVSIXManifest:
		return "vsixmanifest"
	case fileReadme:
		return "readme"
	case fileChangelog:
		return "changelog"
	case fileLicense:
		return "license"
	case fileIcon:
		return "icon"
	}
	return "download"
}

// versionDocument reports a kind that is one of the version's documents, not its .vsix or a file beside it.
func (k fileKind) versionDocument() bool { return k >= fileManifest }

// location is a file of one version and platform of an extension.
type location struct {
	ext      extension
	version  string
	platform platform.Platform
	kind     fileKind
}

// fileName is Open VSX's name of the file: <ns>.<ext>-<v>[@<tp>]<suffix>, the platform left out for universal.
func (l location) fileName() string {
	n := l.ext.id() + "-" + l.version
	if l.platform != platform.Universal {
		n += "@" + string(l.platform)
	}
	return n + l.kind.suffix()
}

// dir is the folder of the version's files: Open VSX names the platform in it unless it is universal.
func (l location) dir() string {
	d := l.ext.document() + "/"
	if l.platform != platform.Universal {
		d += string(l.platform) + "/"
	}
	return d + l.version + "/" + segFile
}

// stored is the file's stored path.
func (l location) stored() string { return l.dir() + "/" + l.fileName() }

// as is the location of the version's file of another kind.
func (l location) as(k fileKind) location {
	l.kind = k
	return l
}

// parseStored reads a stored path of a file of a version: the folded layout above, with the name of one of the three files.
func parseStored(p string) (location, bool) {
	parts := strings.Split(p, "/")
	if (len(parts) != 6 && len(parts) != 7) || parts[0] != segAPI || parts[len(parts)-2] != segFile {
		return location{}, false
	}
	e, ok := parseFolded(parts[1], parts[2])
	if !ok {
		return location{}, false
	}
	l := location{ext: e, version: parts[len(parts)-3], platform: platform.Universal}
	if len(parts) == 7 {
		tp := platform.Platform(parts[3])
		if !platform.Known(parts[3]) || tp == platform.Universal {
			return location{}, false
		}
		l.platform = tp
	}
	if _, err := version.Parse(l.version); err != nil {
		return location{}, false
	}
	name := parts[len(parts)-1]
	for _, k := range fileKinds() {
		if name == l.as(k).fileName() {
			l.kind = k
			return l, true
		}
	}
	return location{}, false
}

// parseDocument reads the path of an extension's document.
func parseDocument(p string) (extension, bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 3 || parts[0] != segAPI {
		return extension{}, false
	}
	return parseFolded(parts[1], parts[2])
}

// parsePage reads the path of a page of versions and the offset it starts at.
func parsePage(p string) (extension, int, bool) {
	rest, ok := strings.CutPrefix(p, pathQueryV2+"/")
	if !ok {
		return extension{}, 0, false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 {
		return extension{}, 0, false
	}
	e, ok := parseFolded(parts[0], parts[1])
	offset, err := strconv.Atoi(parts[2])
	if !ok || err != nil || offset < 0 || offset%pageSize != 0 || offset >= pageSize*maxPages || strconv.Itoa(offset) != parts[2] {
		return extension{}, 0, false
	}
	return e, offset, true
}

// keyPath is the stored path of a key by its ID.
func keyPath(id string) string { return pathKeyPrefix + id }

// parseKey reads the path of a key.
func parseKey(p string) (string, bool) {
	id, ok := strings.CutPrefix(p, pathKeyPrefix)
	return id, ok && validKeyID(id)
}

// validKeyID reports a key's ID as Open VSX names one: a UUID [V-live], or any short run of letters, digits and hyphens.
func validKeyID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
