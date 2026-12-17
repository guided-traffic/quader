package apk

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// The names of the routes: "apk.<resource>.<operation>" (R-APK-002).
const (
	routeIndexGet   = "apk.index.get"
	routePackageGet = "apk.package.get"
	routePackagePut = "apk.package.put"
	routeKeysList   = "apk.keys.list"
	routeKeysGet    = "apk.keys.get"

	paramName = "name"
)

// The layout's bounds and names (R-APK-002, R-APK-011).
const (
	// maxDirs is the number of directories of a path, the architecture directory included: zero to six above it.
	maxDirs = 7
	// maxDirBytes bounds a directory name; maxFileBytes a file name.
	maxDirBytes  = 64
	maxFileBytes = 255
	// maxKeyFileBytes bounds a key file's name: the repository key of at most 64 characters, a dash, 8 hex digits and .rsa.pub.
	maxKeyFileBytes = 81

	// IndexV2 and IndexV3 are the two indexes of an architecture directory (R-APK-006).
	IndexV2 = "APKINDEX.tar.gz"
	IndexV3 = "Packages.adb"
	// IndexOpenWrt is the one index of an OpenWrt feed, a v3 index a remote passes through (R-APK-015).
	IndexOpenWrt = "packages.adb"

	// reserved is the first segment of Quader's own paths (R-APK-002): -/keys/.
	reserved = "-"
	keysDir  = "keys"

	packageExt = ".apk"
	keyExt     = ".rsa.pub"
)

// pathKind is what a path of an apk repository is.
type pathKind uint8

const (
	// kindPackage is `<path>/<arch>/<file>.apk`; name and version are set when the file name is `<name>-<version>.apk`.
	kindPackage pathKind = iota + 1
	// kindIndex is `<path>/<arch>/APKINDEX.tar.gz`, `Packages.adb` or another `*.adb` and its `*.adb.asc` (R-APK-015).
	kindIndex
	// kindKeyList is `-/keys/`, kindKey `-/keys/<keyfile>` (R-APK-011).
	kindKeyList
	kindKey
)

// apkPath is a path of the layout (R-APK-002).
type apkPath struct {
	kind pathKind
	// dir is `<path>/<arch>`, arch its last directory, file the last segment.
	dir, arch, file string
	name, version   string
}

// path is the repository path the value names.
func (p apkPath) path() string {
	switch p.kind {
	case kindKeyList:
		return reserved + "/" + keysDir + "/"
	case kindKey:
		return reserved + "/" + keysDir + "/" + p.file
	}
	return p.dir + "/" + p.file
}

// parsePath reads an unescaped repository path; ok is false for one outside the layout.
func parsePath(p string) (apkPath, bool) {
	if rest, ok := strings.CutPrefix(p, reserved+"/"); ok {
		return parseReserved(rest)
	}
	segs := strings.Split(p, "/")
	n := len(segs)
	if n < 2 || n > maxDirs+1 {
		return apkPath{}, false
	}
	for _, s := range segs[:n-1] {
		if !validDir(s) {
			return apkPath{}, false
		}
	}
	out := apkPath{dir: strings.Join(segs[:n-1], "/"), arch: segs[n-2], file: segs[n-1]}
	if !apkfile.ValidArch(out.arch) || !validFile(out.file) {
		return apkPath{}, false
	}
	switch {
	case strings.HasSuffix(out.file, packageExt):
		out.kind = kindPackage
		out.name, out.version, _ = splitFile(out.file)
	case isIndex(out.file):
		out.kind = kindIndex
	default:
		return apkPath{}, false
	}
	return out, true
}

// parseReserved reads what follows `-/`: `keys/` and `keys/<keyfile>`.
func parseReserved(rest string) (apkPath, bool) {
	file, ok := strings.CutPrefix(rest, keysDir+"/")
	switch {
	case !ok:
		return apkPath{}, false
	case file == "":
		return apkPath{kind: kindKeyList}, true
	case len(file) > maxKeyFileBytes || !strings.HasSuffix(file, keyExt) || !validFile(strings.TrimSuffix(file, keyExt)):
		return apkPath{}, false
	}
	return apkPath{kind: kindKey, file: file}, true
}

// validDir reports whether s is a directory name of R-APK-002: 1 to 64 characters of [A-Za-z0-9._+-] starting with a letter or a digit,
// so never `.`, `..` or Quader's `-`.
func validDir(s string) bool {
	return len(s) <= maxDirBytes && apkfile.ValidArch(s)
}

// validFile reports whether s can be a file name of the layout: 1 to 255 characters of [A-Za-z0-9._+~-] starting with a letter or a
// digit. `~` is a version's commit hash (`5.0.2~6fe92d1a-r5`, R-APK-005), which OpenWrt's file names carry.
func validFile(s string) bool {
	if s == "" || len(s) > maxFileBytes || !alnum(s[0]) {
		return false
	}
	for i := range len(s) {
		if c := s[i]; !alnum(c) && c != '.' && c != '_' && c != '+' && c != '~' && c != '-' {
			return false
		}
	}
	return true
}

func alnum(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// isIndex reports whether a file name is an index of a directory: the two of R-APK-006, or another ADB index and its detached signature,
// as OpenWrt's feeds name them (R-APK-015).
func isIndex(file string) bool {
	return file == IndexV2 || strings.HasSuffix(file, ".adb") || strings.HasSuffix(file, ".adb.asc")
}

// splitFile cuts `<name>-<version>.apk` into the name and the version of R-APK-005. The cut is unique: a version holds at most one dash,
// before `r` and its digits, and no version starts with `r`, so a dash further left leaves a version part that is none.
func splitFile(file string) (name, v string, ok bool) {
	s, found := strings.CutSuffix(file, packageExt)
	if !found {
		return "", "", false
	}
	for i := range len(s) {
		if s[i] != '-' {
			continue
		}
		if apkfile.ValidName(s[:i]) && version.Valid(s[i+1:]) {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

// FileName is the file name of a package version, `<name>-<version>.apk`.
func FileName(name, v string) string { return name + "-" + v + packageExt }

// decoded unescapes the segments of an escaped repository path; ok is false for a malformed escape, an empty segment and one that decodes
// to a slash, which no path of the layout holds. A trailing slash is kept: `-/keys/` is a path of its own.
func decoded(escaped string) (string, bool) {
	escaped = strings.TrimPrefix(escaped, "/")
	trailing := strings.HasSuffix(escaped, "/")
	parts := strings.Split(strings.TrimSuffix(escaped, "/"), "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || strings.Contains(d, "/") {
			return "", false
		}
		parts[i] = d
	}
	out := strings.Join(parts, "/")
	if trailing {
		out += "/"
	}
	return out, true
}

// matchKind matches the paths of one kind; a package's params name its package when the file name names one.
func matchKind(kinds ...pathKind) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		p, ok := decoded(escaped)
		if !ok {
			return nil, false
		}
		ap, ok := parsePath(p)
		if !ok {
			return nil, false
		}
		for _, k := range kinds {
			if ap.kind == k {
				ps := formats.Params{}
				if ap.name != "" {
					ps[paramName] = ap.name
				}
				return ps, true
			}
		}
		return nil, false
	}
}

func (f *Format) buildRoutes() []formats.Route {
	const read, deploy = formats.ActionRead, formats.ActionDeploy
	packages := []string{
		"v3.25/main/x86_64/libjpeg-9f-r0.apk", "v3.25/community/aarch64/py3-foo-2-1.0_rc1-r3.apk",
		"releases/25.12.6/packages/x86_64/base/464xlat-13.apk", "x86_64/hello-1.0.apk",
	}
	return []formats.Route{
		{
			Name: routeIndexGet, Method: http.MethodGet, Template: "/{path...}/{arch}/{index}", Action: read, Kind: formats.Metadata,
			Examples: []string{
				"v3.25/main/x86_64/" + IndexV2, "v3.25/main/x86_64/" + IndexV3,
				"releases/25.12.6/packages/x86_64/base/packages.adb", "releases/25.12.6/packages/x86_64/base/packages.adb.asc",
			},
			Match: matchKind(kindIndex), Handler: f.handleIndex,
		},
		{
			Name: routePackageGet, Method: http.MethodGet, Template: "/{path...}/{arch}/{name}-{version}.apk", Action: read,
			Kind: formats.Download, Examples: packages, Match: matchKind(kindPackage), PackageParam: paramName, Handler: f.handlePackage,
		},
		{
			Name: routePackagePut, Method: http.MethodPut, Template: "/{path...}/{arch}/{name}-{version}.apk", Action: deploy,
			Kind: formats.Upload, Classes: []formats.Class{formats.Local}, Examples: packages, Match: matchKind(kindPackage),
			PackageParam: paramName, Handler: f.handlePut,
		},
		{
			Name: routeKeysList, Method: http.MethodGet, Template: "/-/keys/", Action: read, Kind: formats.Computed,
			Examples: []string{"-/keys/"}, Match: matchKind(kindKeyList), Handler: f.handleKeys,
		},
		{
			Name: routeKeysGet, Method: http.MethodGet, Template: "/-/keys/{keyfile}", Action: read, Kind: formats.Computed,
			Examples: []string{"-/keys/alpine-local-1a2b3c4d.rsa.pub"}, Match: matchKind(kindKey), Handler: f.handleKeys,
		},
	}
}

// Match resolves a method and the escaped repository-relative path to one route (R-APK-002). A path outside the layout answers 404
// apk_not_found; a write to a path that only a read serves keeps the platform's 405.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	r, p, err := formats.MatchRoutes(f.routes, method, escapedPath)
	if err != nil && errs.KindOf(err) == errs.NotFound {
		return nil, nil, errs.E(errs.NotFound, errs.CodeAPKNotFound,
			"The path is not one of an apk repository: <path>/<arch>/<name>-<version>.apk, the indexes of an architecture directory, or -/keys/.")
	}
	return r, p, err
}

// Classify says how a path behaves (R-APK-002): a package file is content of its package version, which never changes (Q-APK-10); an
// index is a document of its directory, generated in a local repository (R-APK-006) and fetched with the remote's period otherwise
// (R-APK-015); a key file and the key list are Quader's own (R-APK-011). A folder and any other path name nothing.
func (f *Format) Classify(p formats.Path) formats.PathInfo {
	if p.Folder {
		if p.Path == reserved+"/"+keysDir || p.Path == reserved+"/"+keysDir+"/" {
			return formats.PathInfo{Kind: formats.PathComputed}
		}
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	ap, ok := parsePath(p.Path)
	switch {
	case !ok:
		return formats.PathInfo{Kind: formats.PathMetadata}
	case ap.kind == kindPackage && ap.name != "":
		return formats.PathInfo{Kind: formats.Content, Package: ap.name, Version: ap.version}
	case ap.kind == kindPackage:
		// A file name that names no package and version is content that no upload stores (R-APK-013).
		return formats.PathInfo{Kind: formats.Content}
	case ap.kind == kindKeyList, ap.kind == kindKey:
		return formats.PathInfo{Kind: formats.PathComputed}
	}
	return formats.PathInfo{Kind: formats.PathMetadata}
}

// PackageDocumentPath reports ok false for every name: an apk repository has no document per package, only the indexes of its
// directories (R-APK-001).
func (f *Format) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }
