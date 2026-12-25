package npm

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
)

// The suffixes of the files of a version (R-NPM-006, R-NPM-015).
const (
	tarballSuffix  = ".tgz"
	sigstoreSuffix = ".sigstore"
)

// TarballFile is the file name of a version's tarball, "<basename>-<version>.tgz",
// the basename being the name without its scope (R-NPM-015).
func TarballFile(n name.Name, version string) string {
	return n.Package() + "-" + version + tarballSuffix
}

// SigstoreFile is the file name of a version's provenance bundle.
func SigstoreFile(n name.Name, version string) string {
	return n.Package() + "-" + version + sigstoreSuffix
}

// maxFileName is the longest file name a path takes (repository.MaxSegmentBytes, which a format cannot import).
const maxFileName = 255

// checkFileName refuses a publish whose file could not be stored: a name and a version that are each valid may be too long together, and
// the item store, which refuses the path, knows neither.
func checkFileName(file string) error {
	if len(file) <= maxFileName {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeInvalidPath, fmt.Sprintf(
		"The name and the version are too long together: the file name <name>-<version>%s, without the scope, would have %d bytes, and at most %d are allowed. Publish a shorter name or version.",
		file[strings.LastIndexByte(file, '.'):], len(file), maxFileName))
}

// TarballPath is the canonical path of a version's tarball, the path of its item:
// "@acme/ui/-/ui-1.2.0.tgz" (R-NPM-003, R-NPM-006).
func TarballPath(n name.Name, version string) string {
	return n.String() + "/-/" + TarballFile(n, version)
}

// SigstorePath is the canonical path of a version's provenance bundle.
func SigstorePath(n name.Name, version string) string {
	return n.String() + "/-/" + SigstoreFile(n, version)
}

// documentTarget is the target of an operation on the package document of n, or on
// what it holds (a version's entry, the dist-tags): the name, the version when the
// operation names one, and the document's canonical path, the name itself
// (PackageDocumentPath). A grant's path patterns are matched against that path, as
// /files/ matches them against the paths it serves (R-AUTHZ-005, Q-AUTHZ-250).
func documentTarget(n name.Name, version string, actions ...formats.Action) formats.Target {
	return formats.Target{Package: n.String(), Version: version, Path: n.String(), Actions: actions}
}

// tarballTarget is the target of an operation on the tarball of a version: the
// tarball's canonical path, the path of its item.
func tarballTarget(n name.Name, version string, actions ...formats.Action) formats.Target {
	return formats.Target{Package: n.String(), Version: version, Path: TarballPath(n, version), Actions: actions}
}

// sigstoreTarget is the target of a write of a version's provenance bundle: the bundle's
// canonical path, a file of its own that a publish stores with the tarball (Q-NPM-83).
func sigstoreTarget(n name.Name, version string, actions ...formats.Action) formats.Target {
	return formats.Target{Package: n.String(), Version: version, Path: SigstorePath(n, version), Actions: actions}
}

// VersionOfFile returns the version a file name of a package names, when the file
// is "<basename>-<version><suffix>" and the version is canonical (R-NPM-015: the
// version is what remains after removing "<basename>-" and the suffix and must be
// canonical; otherwise the request is a 404).
func VersionOfFile(n name.Name, file, suffix string) (string, bool) {
	rest, ok := strings.CutPrefix(file, n.Package()+"-")
	if !ok {
		return "", false
	}
	version, ok := strings.CutSuffix(rest, suffix)
	if !ok {
		return "", false
	}
	return canonicalVersion(version)
}

// canonicalVersion reports whether s is a version in the canonical form that
// quader stores and compares: SemVer 2.0.0 as written, without build metadata.
func canonicalVersion(s string) (string, bool) {
	if _, ok := semver.ParseCanonical(s); !ok {
		return "", false
	}
	return s, true
}

// StoredPath implements formats.StoredPather (repositories-and-proxy.md R-REPO-019, Q-NPM-129): a version's document and the dist-tags
// are forms of the package document, which a remote stores and a virtual repository plans, so they read as the document of the name; a
// package document, a tarball or a provenance bundle, the keys and a version's attestations are stored at the path the client asks. The
// registry root, ping, whoami, the search, the audit and the endpoints npm defines and Quader does not serve name nothing stored, and
// neither does an external dependency's file, which the virtual repository hands to a generic remote of its project and no member
// stores (R-NPM-034, Q-NPM-130).
func (f *Format) StoredPath(escaped string) (string, bool) {
	r, params, err := f.Match(http.MethodGet, escaped)
	if err != nil {
		return "", false
	}
	switch strings.TrimPrefix(r.Name, "npm.") {
	case "version.get", "disttags.get":
		return params.Get("name"), true
	case "document.get", "tarball.get", "keys.get", "attestations.get":
		return escaped, true
	}
	return "", false
}
