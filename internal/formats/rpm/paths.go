package rpm

import (
	"crypto/sha256"
	"crypto/sha512"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

// The layout of an RPM repository (R-RPM-002, R-RPM-014): packages at any path below the repository, a metadata root per directory at
// the folder depth with its repodata/ folder, the repository's key at the top, a virtual repository's member paths below a root's
// members/ folder (Q-RPM-66), and any other file of a remote's tree.
const (
	// DirRepodata is the folder of a root's metadata, Quader's own in a local and a virtual repository (R-RPM-002).
	DirRepodata = "repodata"
	// dirMembers is the folder of a virtual repository's member paths below a root (R-RPM-019, Q-RPM-66): members/<member tag>/, which no
	// repository takes a package below; any other members/ folder is a folder like every other.
	dirMembers = "members"

	// The files of a root's repodata/ folder with names of their own (R-RPM-005, R-RPM-006).
	RepoMD    = "repomd.xml"
	RepoMDSig = "repomd.xml.asc"
	RepoMDKey = "repomd.xml.key"

	// SigningKeyFile is the repository's public keys at its top (R-RPM-006).
	SigningKeyFile = "signing-key.asc"

	packageExt = ".rpm"

	// maxSegmentBytes bounds a directory or file name, maxPathBytes a path, maxDirs the directories above a file (Q-RPM-41).
	maxSegmentBytes = 255
	maxPathBytes    = rows.MaxPathBytes
	maxDirs         = rows.MaxDirs

	// MaxDepth is the largest folder depth a local repository takes (R-RPM-002).
	MaxDepth = build.MaxDepth
)

// pathKind is what a path of an RPM repository is.
type pathKind uint8

const (
	// kindPackage is `<path>/<file>.rpm` outside repodata/ and the member paths.
	kindPackage pathKind = iota + 1
	// kindRepodata is `<root>/repodata/<file>`.
	kindRepodata
	// kindKey is signing-key.asc at the top.
	kindKey
	// kindMember is `<root>/members/<member tag>/<href>` (R-RPM-019, Q-RPM-66): the member's package `<root>/<href>`.
	kindMember
	// kindDocument is comps.xml, modules.yaml or updateinfo.xml outside repodata/ and the member paths: in a local repository an attached
	// document of the root it lies in (R-RPM-011).
	kindDocument
	// kindOther is any other file: a remote passes it through, a virtual answers it from a member (R-RPM-014).
	kindOther
)

// rpmPath is a path of the layout.
type rpmPath struct {
	kind pathKind
	// segs are the path's segments; file is the last one.
	segs []string
	file string
	// root is the directory before repodata/ of a kindRepodata path and before members/ of a kindMember path, "" for the repository's
	// top.
	root string
	// member is the member's tag (formats.MemberTag) of a kindMember path and rest the member's own path, its root and href.
	member, rest string
}

// isPackage reports whether the path names a package file: one of the layout, or a member path whose rest is one, at any depth, since a
// member may itself be a repository in front of another Quader's virtual repository (R-RPM-015, R-RPM-019).
func (p rpmPath) isPackage() bool {
	for p.kind == kindMember {
		var ok bool
		if p, ok = parsePath(p.rest); !ok {
			return false
		}
	}
	return p.kind == kindPackage
}

// path is the repository path the value names.
func (p rpmPath) path() string { return strings.Join(p.segs, "/") }

// parsePath reads an unescaped repository path of a file; ok is false for one outside the grammar of Q-RPM-41 and its dot files (Q-RPM-54).
func parsePath(p string) (rpmPath, bool) {
	if p == "" || len(p) > maxPathBytes {
		return rpmPath{}, false
	}
	segs := strings.Split(p, "/")
	if len(segs) > maxDirs+1 {
		return rpmPath{}, false
	}
	for _, s := range segs[:len(segs)-1] {
		if !validSegment(s) {
			return rpmPath{}, false
		}
	}
	out := rpmPath{segs: segs, file: segs[len(segs)-1]}
	if !validSegment(out.file) {
		// A dot file of a tree (.treeinfo, .discinfo) is any other file, outside repodata/ and the member paths (Q-RPM-54).
		if !dotFile(out.file) || memberAt(segs) >= 0 || inRepodata(segs[:len(segs)-1]) {
			return rpmPath{}, false
		}
		out.kind = kindOther
		return out, true
	}
	switch {
	case p == SigningKeyFile:
		out.kind = kindKey
	case memberAt(segs) >= 0:
		i := memberAt(segs)
		if inRepodata(segs[:i]) {
			return rpmPath{}, false
		}
		out.kind, out.member = kindMember, segs[i+1]
		out.root, out.rest = strings.Join(segs[:i], "/"), strings.Join(append(slices.Clone(segs[:i]), segs[i+2:]...), "/")
	case len(segs) >= 2 && segs[len(segs)-2] == DirRepodata && !inRepodata(segs[:len(segs)-2]):
		out.kind, out.root = kindRepodata, strings.Join(segs[:len(segs)-2], "/")
	case inRepodata(segs):
		// A file deeper below a repodata/ folder: no client asks for one, and nothing is stored there.
		return rpmPath{}, false
	case strings.HasSuffix(out.file, packageExt) && len(out.file) > len(packageExt):
		out.kind = kindPackage
	case isDocumentName(out.file):
		out.kind = kindDocument
	default:
		out.kind = kindOther
	}
	return out, true
}

// memberAt is the index of the first members/ folder of a path that holds a member's tag and something below it, -1 for none (Q-RPM-66).
func memberAt(segs []string) int {
	for i := range len(segs) - 2 {
		if segs[i] == dirMembers && membertag.Valid(segs[i+1]) {
			return i
		}
	}
	return -1
}

// isDocumentName reports whether a file name is one of a root's attached documents (R-RPM-011).
func isDocumentName(file string) bool {
	_, ok := repodata.AttachedKindOf(file)
	return ok
}

// inRepodata reports whether a segment of segs is repodata.
func inRepodata(segs []string) bool {
	for _, s := range segs {
		if s == DirRepodata {
			return true
		}
	}
	return false
}

// validSegment reports whether s is a directory or file name of Q-RPM-41: 1 to 255 bytes of letters, digits and "._+~^-" that start
// with a letter, a digit or "_", so never "." or "..". It takes every name rpm gives a package file (`<name>-<version>-<release>.<arch>.rpm`
// with rpm's "~" and "^") and the vendors' names a remote's tree may hold (`google-chrome-stable_current_x86_64.rpm`); a local repository
// takes a package only under rpm's name (Q-RPM-42).
func validSegment(s string) bool {
	if s == "" || len(s) > maxSegmentBytes || !alnum(s[0]) && s[0] != '_' {
		return false
	}
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case alnum(c), c == '.', c == '_', c == '+', c == '~', c == '^', c == '-':
		default:
			return false
		}
	}
	return true
}

// dotFile reports whether a file name is a dot file of a distribution's tree: a dot and a name of Q-RPM-41 (.treeinfo, .discinfo,
// .composeinfo), so never "." or "..", nor a name of two dots, nor one with a package's suffix, which no package name can begin with a
// dot to carry (Q-RPM-54).
func dotFile(s string) bool {
	return len(s) > 1 && s[0] == '.' && validSegment(s[1:]) && !strings.HasSuffix(s, packageExt)
}

func alnum(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// rootOf cuts the directory of a package at the folder depth (R-RPM-002): the root is its first depth directories, href the rest of
// the path below it, as primary's location names it. ok is false for a package above the depth.
func rootOf(p rpmPath, depth int) (root, href string, ok bool) {
	return build.RootOf(p.path(), depth)
}

// hashedName reports whether a metadata file's name carries its digest (`<hex>-<type>.<ext>`), the content-addressed names of R-RPM-005,
// which never change: 64 hex digits of its SHA-256, as Quader and createrepo_c write them, or 128 of its SHA-512, as openSUSE's trees
// do (Q-RPM-64).
func hashedName(file string) bool {
	n := nameDigestLen(file)
	return n == sha256.Size*2 || n == sha512.Size*2
}

// nameDigestLen is the number of lower-case hex digits before the first '-' of a file name, 0 for a name without them.
func nameDigestLen(file string) int {
	for i := 0; i < len(file); i++ {
		switch c := file[i]; {
		case c == '-':
			if i+1 < len(file) {
				return i
			}
			return 0
		case (c < '0' || c > '9') && (c < 'a' || c > 'f'):
			return 0
		}
	}
	return 0
}

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape, an empty segment, one that decodes
// to a slash, and a trailing slash: every path of the layout names a file.
func decoded(escaped string) (string, bool) {
	escaped = strings.TrimPrefix(escaped, "/")
	if escaped == "" || strings.HasSuffix(escaped, "/") {
		return "", false
	}
	parts := strings.Split(escaped, "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	return strings.Join(parts, "/"), true
}

// fileName is the name rpm gives a package file, `<name>-<version>-<release>.<arch>.rpm` (Q-RPM-42): the name a package is stored
// under, so that its path names the package.
func fileName(name, version, release, arch string) string {
	return name + "-" + version + "-" + release + "." + arch + packageExt
}

// fileForm splits a package file's name as fileName writes it: the arch after the last dot, the release and the version after the last
// two hyphens, since rpm allows no hyphen in either. ok is false for a name of another form, a name rpm refuses included.
func fileForm(file string) (name, version, release, arch string, ok bool) {
	base, found := strings.CutSuffix(file, packageExt)
	if !found {
		return "", "", "", "", false
	}
	dot := strings.LastIndexByte(base, '.')
	if dot < 0 {
		return "", "", "", "", false
	}
	nvr, arch := base[:dot], base[dot+1:]
	r := strings.LastIndexByte(nvr, '-')
	if r < 0 {
		return "", "", "", "", false
	}
	nv, release := nvr[:r], nvr[r+1:]
	v := strings.LastIndexByte(nv, '-')
	if v < 0 {
		return "", "", "", "", false
	}
	name, version = nv[:v], nv[v+1:]
	if !rpmver.ValidName(name) || version == "" || release == "" || arch == "" {
		return "", "", "", "", false
	}
	return name, version, release, arch, true
}
