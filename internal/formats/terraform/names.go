package terraform

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// The grammars of a module address (R-TF-003), those of terraform-registry-address v0.5.0: a namespace and a name of 1 to 64 ASCII
// letters, digits, "-" and "_", starting and ending with a letter or a digit, compared case-folded; a target system of 1 to 64 lower-case
// letters and digits.
const (
	maxPart = 64
)

// ValidModulePart reports whether s is a module namespace or name: ^[0-9A-Za-z](?:[0-9A-Za-z-_]{0,62}[0-9A-Za-z])?$.
func ValidModulePart(s string) bool {
	if s == "" || len(s) > maxPart || !alnum(s[0]) || !alnum(s[len(s)-1]) {
		return false
	}
	for i := 1; i < len(s)-1; i++ {
		if c := s[i]; !alnum(c) && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// ValidSystem reports whether s is a module's target system: ^[0-9a-z]{1,64}$.
func ValidSystem(s string) bool {
	if s == "" || len(s) > maxPart {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'z') {
			return false
		}
	}
	return true
}

func alnum(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// Module is the address of a module below a repository's host: <ns>/<name>/<system> as written.
type Module struct {
	Namespace, Name, System string
}

// ParseModule checks the three parts of a module address against R-TF-003.
func ParseModule(ns, name, system string) (Module, bool) {
	if !ValidModulePart(ns) || !ValidModulePart(name) || !ValidSystem(system) {
		return Module{}, false
	}
	return Module{Namespace: ns, Name: name, System: system}, true
}

// Package is the normalized package name of the module: "<ns>/<name>/<system>" in lower case (R-TF-003).
func (m Module) Package() string { return strings.ToLower(m.Display()) }

// Display is the address as written: the name a package shows, from its first publish.
func (m Module) Display() string { return m.Namespace + "/" + m.Name + "/" + m.System }

// SplitPackage reads a normalized module package name; ok is false for every other string.
func SplitPackage(name string) (Module, bool) {
	p := strings.Split(name, "/")
	if len(p) != 3 || name != strings.ToLower(name) {
		return Module{}, false
	}
	return ParseModule(p[0], p[1], p[2])
}

// patternChars are the characters of a name pattern (authorization.md R-AUTHZ-005); a string that holds one is a pattern and is folded
// without a check of the grammar.
const patternChars = `*?[]{},!\`

// names is the package-name rule of the format (R-TF-003, R-TF-019, R-AUTHZ-005): a module is "<ns>/<name>/<system>", a provider
// "<ns>/<type>", a provider of a remote "<hostname>/<ns>/<type>", all compared in lower case. A pattern is folded to lower case as well, which leaves its pattern characters as they are, so that it
// matches the folded names.
type names struct{}

func (names) Normalize(s string) (string, bool) {
	if strings.ContainsAny(s, patternChars) {
		return strings.ToLower(s), true
	}
	p := strings.Split(s, "/")
	if len(p) == 2 {
		// A provider is "<ns>/<type>", both compared case-folded (R-TF-003).
		pr, ok := ParseProvider(p[0], p[1])
		if !ok {
			return "", false
		}
		return pr.Package(), true
	}
	if len(p) != 3 {
		return "", false
	}
	if strings.ContainsAny(p[0], ".:") {
		// A provider of a remote is "<hostname>/<ns>/<type>", its origin address (R-TF-019).
		mp, ok := ParseMirrorProvider(p[0], p[1], p[2])
		if !ok {
			return "", false
		}
		return mp.Package(), true
	}
	// The namespace and the name are compared case-folded; the target system is lower case as written (R-TF-003).
	m, ok := ParseModule(p[0], p[1], p[2])
	if !ok {
		return "", false
	}
	return m.Package(), true
}

// The archive types of a module (R-TF-004), by the suffix of the stored file.
const (
	ArchiveZip   = "zip"
	ArchiveTarGz = "tar.gz"
)

// archiveFile is the last segment of a stored archive: archive.zip or archive.tar.gz.
func archiveFile(typ string) string { return "archive." + typ }

// The stored layout (R-TF-004): modules/<ns>/<name>/<system>/<version>/archive.<type>, the address in lower case. The protocol serves
// the same paths below v1/ (R-TF-005).
const (
	dirModules   = "modules"
	protocolV1   = "v1/"
	fileVersions = "versions"
	fileDownload = "download"
)

// ArchivePath is the stored path of a module version's archive.
func ArchivePath(pkg, ver, typ string) string {
	return dirModules + "/" + pkg + "/" + ver + "/" + archiveFile(typ)
}

// VersionsDocumentPath is the canonical path of a module's version list, the document that stands for the package (R-REPO-029).
func VersionsDocumentPath(pkg string) string { return dirModules + "/" + pkg + "/" + fileVersions }

// DownloadPath is the canonical path of a version's download answer.
func DownloadPath(pkg, ver string) string {
	return dirModules + "/" + pkg + "/" + ver + "/" + fileDownload
}

// Stored is a canonical path of a module the format names.
type Stored struct {
	Package, Version string
	// Archive is the type of a stored archive, "" for a document.
	Archive string
	// Document is fileVersions, fileDownload or a remote's fileLocation or fileRefs for a document, "" for an archive.
	Document string
}

// ParsePath reads a canonical path of the layout; ok is false for every other path.
func ParsePath(p string) (Stored, bool) {
	seg := strings.Split(p, "/")
	if len(seg) < 5 || seg[0] != dirModules {
		return Stored{}, false
	}
	m, ok := SplitPackage(strings.Join(seg[1:4], "/"))
	if !ok {
		return Stored{}, false
	}
	pkg := m.Package()
	switch {
	case len(seg) == 5 && seg[4] == fileVersions:
		return Stored{Package: pkg, Document: fileVersions}, true
	case len(seg) != 6 || !version.Valid(seg[4]):
		return Stored{}, false
	case seg[5] == fileDownload:
		return Stored{Package: pkg, Version: seg[4], Document: fileDownload}, true
	case seg[5] == fileLocation:
		// the upstream's download answer a remote stores (R-TF-017)
		return Stored{Package: pkg, Version: seg[4], Document: fileLocation}, true
	case seg[5] == fileRefs:
		// the refs of a Git repository a remote's location names (R-TF-017, Q-TF-102)
		return Stored{Package: pkg, Version: seg[4], Document: fileRefs}, true
	case seg[5] == archiveFile(ArchiveZip):
		return Stored{Package: pkg, Version: seg[4], Archive: ArchiveZip}, true
	case seg[5] == archiveFile(ArchiveTarGz):
		return Stored{Package: pkg, Version: seg[4], Archive: ArchiveTarGz}, true
	}
	return Stored{}, false
}
