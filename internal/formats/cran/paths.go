package cran

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// The paths below a repository root (R-CRAN-002, Q-CRAN-2): R appends a contrib directory to the root and reads an index, a package file,
// and for remotes' installs of an archived version src/contrib/Meta/archive.rds and src/contrib/Archive/<pkg>/:
//
//	src/contrib/PACKAGES[.gz|.rds]                            the index of the sources                    kindIndex
//	src/contrib/<pkg>_<ver>.tar.gz                            a source package                            kindFile
//	src/contrib/Meta/archive.rds                              the archived versions                       kindArchiveIndex
//	src/contrib/Archive/<pkg>/<pkg>_<ver>.tar.gz              an archived source package                  kindArchived
//	src/contrib/<path>/<file>                                 a remote's file below its upstream's Path   kindNested
//	bin/windows/contrib/<x.y>/<pkg>_<ver>.zip                 a Windows binary                            kindFile
//	bin/macosx[/<build>]/contrib/<x.y>/<pkg>_<ver>.tgz        a macOS binary                              kindFile
//	bin/<system>/<build>/contrib/<x.y>/<pkg>_<ver>[_…].tar.*  an R 4.6 binary of a custom type            kindFile
//
// and the index of each binary directory as of the sources.

// The names of a contrib directory's index (R-CRAN-005) and of the archived versions (R-CRAN-009).
const (
	FilePackages    = "PACKAGES"
	FilePackagesGz  = "PACKAGES.gz"
	FilePackagesRDS = "PACKAGES.rds"
	FileArchiveRDS  = "archive.rds"

	dirSources   = rows.SourceDir
	segArchive   = "Archive"
	segMeta      = "Meta"
	segContrib   = "contrib"
	sysWindows   = "windows"
	sysMacOS     = "macosx"
	maxSegment   = 255
	maxNestDepth = 8
)

// pathKind is what a path below a CRAN repository is.
type pathKind uint8

const (
	// kindFile is a package file in a contrib directory: a source package or a binary.
	kindFile pathKind = iota + 1
	// kindIndex is a contrib directory's PACKAGES, PACKAGES.gz or PACKAGES.rds.
	kindIndex
	// kindArchiveIndex is src/contrib/Meta/archive.rds.
	kindArchiveIndex
	// kindArchived is src/contrib/Archive/<pkg>/<file>: a second address of a source package that is not the newest of its name.
	kindArchived
	// kindNested is src/contrib/<path>/<file>: a remote's file below a directory its upstream's index names (R-CRAN-016).
	kindNested
)

// dirKind is the kind of a contrib directory: the sources or one of R's binary trees.
type dirKind uint8

const (
	dirSource dirKind = iota + 1
	// dirWindows is bin/windows/contrib/<x.y>.
	dirWindows
	// dirMacOS is bin/macosx/contrib/<x.y> (build "") or bin/macosx/<build>/contrib/<x.y>.
	dirMacOS
	// dirCustom is R 4.6's bin/<system>/<build>/contrib/<x.y> of a custom binary type (Q-CRAN-30).
	dirCustom
)

// contribDir is a contrib directory below the root.
type contribDir struct {
	kind   dirKind
	system string
	build  string
	minor  string
}

// String is the directory's path below the root.
func (d contribDir) String() string {
	switch d.kind {
	case dirWindows:
		return "bin/windows/contrib/" + d.minor
	case dirMacOS:
		if d.build == "" {
			return "bin/macosx/contrib/" + d.minor
		}
		return "bin/macosx/" + d.build + "/contrib/" + d.minor
	case dirCustom:
		return "bin/" + d.system + "/" + d.build + "/contrib/" + d.minor
	}
	return dirSources
}

// binary reports a binary tree.
func (d contribDir) binary() bool { return d.kind != dirSource }

// location is a parsed path below the root.
type location struct {
	kind pathKind
	// dir is the contrib directory of a file or an index; the sources for every path below src/contrib.
	dir contribDir
	// file is the last segment.
	file string
	// sub is the directories between src/contrib and the file of a nested or an archived path.
	sub string
	// name and version are what the file's name says, "" for a name that names no package version (fileName).
	name, version string
}

// path is the repository path the location names.
func (l location) path() string {
	switch l.kind {
	case kindArchiveIndex:
		return dirSources + "/" + segMeta + "/" + FileArchiveRDS
	case kindArchived, kindNested:
		return dirSources + "/" + l.sub + "/" + l.file
	}
	return l.dir.String() + "/" + l.file
}

// parsePath reads an unescaped repository path; ok is false for a path outside R-CRAN-002's grammar: a segment that is empty, longer
// than 255 bytes or holds a backslash or a control character, a directory that is none of R's, Meta/ with another file than
// archive.rds, a nesting deeper than eight directories.
func parsePath(p string) (location, bool) {
	segs := strings.Split(p, "/")
	for _, s := range segs {
		if !validSegment(s) {
			return location{}, false
		}
	}
	switch {
	case len(segs) >= 3 && segs[0] == "src" && segs[1] == segContrib:
		return parseSources(segs[2:])
	case len(segs) >= 5 && segs[0] == "bin":
		return parseBinary(segs[1:])
	}
	return location{}, false
}

// parseSources reads the segments below src/contrib.
func parseSources(segs []string) (location, bool) {
	l := location{dir: contribDir{kind: dirSource}, file: segs[len(segs)-1]}
	switch {
	case len(segs) == 1:
		return withFile(l, kindFile), true
	case segs[0] == segMeta:
		if len(segs) == 2 && segs[1] == FileArchiveRDS {
			l.kind = kindArchiveIndex
			return l, true
		}
		return location{}, false
	case len(segs)-1 > maxNestDepth:
		return location{}, false
	}
	l.sub = strings.Join(segs[:len(segs)-1], "/")
	if segs[0] == segArchive && len(segs) == 3 {
		l.kind = kindArchived
		l.name, l.version, _ = fileName(l.file)
		return l, true
	}
	l.kind = kindNested
	l.name, l.version, _ = fileName(l.file)
	return l, true
}

// parseBinary reads the segments below bin/: <system>/contrib/<x.y>/<file> for windows and macosx, <system>/<build>/contrib/<x.y>/<file>
// for every system but windows.
func parseBinary(segs []string) (location, bool) {
	var d contribDir
	switch {
	case len(segs) == 4 && segs[1] == segContrib && (segs[0] == sysWindows || segs[0] == sysMacOS):
		d = contribDir{kind: dirWindows, minor: segs[2]}
		if segs[0] == sysMacOS {
			d.kind = dirMacOS
		}
	case len(segs) == 5 && segs[2] == segContrib && validSystem(segs[0]) && validBuild(segs[1]):
		d = contribDir{kind: dirCustom, system: segs[0], build: segs[1], minor: segs[3]}
		if segs[0] == sysMacOS {
			d.kind, d.system = dirMacOS, ""
		}
	default:
		return location{}, false
	}
	if !validMinor(d.minor) {
		return location{}, false
	}
	return withFile(location{dir: d, file: segs[len(segs)-1]}, kindFile), true
}

// withFile gives a contrib directory's last segment its kind: an index, or a file with what its name says.
func withFile(l location, kind pathKind) location {
	switch l.file {
	case FilePackages, FilePackagesGz, FilePackagesRDS:
		l.kind = kindIndex
		return l
	}
	l.kind = kind
	l.name, l.version, _ = fileName(l.file)
	return l
}

// validSegment reports one segment of R-CRAN-002's grammar: 1 to 255 bytes of UTF-8 without a slash, a backslash or a control character,
// and not "." or "..".
func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > maxSegment || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r == '/' || r == '\\' || r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return false
		}
	}
	return true
}

// validMinor reports an R minor version as a binary tree names it: [0-9]+\.[0-9]+.
func validMinor(s string) bool {
	major, minor, ok := strings.Cut(s, ".")
	return ok && digits(major) && digits(minor)
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// validSystem reports a system of R 4.6's custom binary type: [a-z][a-z0-9]{0,31}, and not windows, whose tree has no build.
func validSystem(s string) bool {
	if s == "" || len(s) > 32 || s == sysWindows || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !lowerAlnum(s[i]) {
			return false
		}
	}
	return true
}

// validBuild reports a build as R's contrib.url writes it: [a-z0-9][a-z0-9._-]{0,63}, and not contrib.
func validBuild(s string) bool {
	if s == "" || len(s) > 64 || s == segContrib || !lowerAlnum(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !lowerAlnum(c) && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func lowerAlnum(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

// archiveExts are the extensions of R's package files with the archive each names, the longer of a pair first.
var archiveExts = [...]struct {
	ext string
	a   pkgfile.Archive
}{
	{".tar.gz", pkgfile.TarGz},
	{".tgz", pkgfile.Tgz},
	{".zip", pkgfile.Zip},
	{".tar.xz", pkgfile.TarXz},
	{".tar.bz2", pkgfile.TarBz2},
	{".tar.zstd", pkgfile.TarZstd},
	{".tar.zst", pkgfile.TarZstd},
}

// splitExt cuts a package file's extension; ok is false for a name without one of R's.
func splitExt(file string) (stem, ext string, a pkgfile.Archive, ok bool) {
	for _, e := range archiveExts {
		if s, found := strings.CutSuffix(file, e.ext); found && s != "" {
			return s, e.ext, e.a, true
		}
	}
	return "", "", 0, false
}

// fileName reads the package and the version a package file's name begins with, <pkg>_<ver>, followed by the extension or by "_" and
// what R 4.6 writes of a custom binary type (<pkg>_<ver>_R_<system>-<build>.tar.xz); ok is false for a name that names none. R's names
// and versions hold no underscore (R-CRAN-003).
func fileName(file string) (name, ver string, ok bool) {
	stem, _, _, ok := splitExt(file)
	if !ok {
		return "", "", false
	}
	name, rest, ok := strings.Cut(stem, "_")
	if !ok {
		return "", "", false
	}
	ver, _, _ = strings.Cut(rest, "_")
	if !version.ValidName(name) {
		return "", "", false
	}
	if _, err := version.Parse(ver); err != nil {
		return "", "", false
	}
	return name, ver, true
}

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape and for a segment that decodes to a
// slash, which no path of the grammar holds.
func decoded(escaped string) (string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	return strings.Join(parts, "/"), true
}
