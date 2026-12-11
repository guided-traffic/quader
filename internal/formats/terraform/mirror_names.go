package terraform

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// The names and paths of a remote's providers (R-TF-015, R-TF-019, Q-TF-11): a provider of a remote keeps its origin address, so its
// package name is "<hostname>/<ns>/<type>" in lower case, the hostname as Terraform and OpenTofu write it in the network mirror's paths
// (the registry's host, with its port when it is not 443). A hostname holds a "." or a ":", which no module namespace holds, so the
// three segments of a mirrored provider and of a module are told apart by their first.
//
// The stored layout below mirror/<hostname>/<ns>/<type>/:
//
//	versions                          the upstream's version list (metadata of the package)
//	<version>/download/<os>/<arch>    the upstream's download answer of a platform (metadata of the version)
//	<version>/<SHA256SUMS>            the upstream's SHA256SUMS and its signature, at the stored names of a local version
//	<version>/<SHA256SUMS>.sig
//	<version>/<zip>                   a platform's zip (content of the version)
const (
	dirMirror = "mirror"
	// UpstreamDiscoveryPath is the stored service discovery document of a remote's upstream, which names the base of each of its
	// registry protocols.
	UpstreamDiscoveryPath = "upstream/terraform.json"
	// mirrorV1 is the network mirror protocol's prefix below the repository (R-TF-015).
	mirrorV1 = "mirror/v1/"
	// maxHostname bounds a hostname of a mirrored provider: a DNS name and a port.
	maxHostname = 253 + 6
)

// ValidHostname reports whether s is the hostname segment of a mirrored provider: a lower-case DNS name of letters, digits, "-" and ".",
// optionally followed by ":" and a port of 1 to 65535, holding a "." or a port. A name with neither ("localhost") would read as a module
// namespace and is refused.
func ValidHostname(s string) bool {
	if s == "" || len(s) > maxHostname {
		return false
	}
	name, port, hasPort := strings.Cut(s, ":")
	if hasPort {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	} else if !strings.Contains(name, ".") {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			if c := label[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// UpstreamHostname is the hostname segment the clients write for a registry URL: its host in lower case, without the port 443 of https
// (and 80 of http). ok is false for a URL whose host is no such segment.
func UpstreamHostname(u *url.URL) (string, bool) {
	if u == nil {
		return "", false
	}
	host := strings.ToLower(u.Host)
	switch {
	case u.Scheme == "https" && strings.HasSuffix(host, ":443"):
		host = strings.TrimSuffix(host, ":443")
	case u.Scheme == "http" && strings.HasSuffix(host, ":80"):
		host = strings.TrimSuffix(host, ":80")
	}
	return host, ValidHostname(host)
}

// MirrorProvider is the origin address of a remote's provider: <hostname>/<ns>/<type>.
type MirrorProvider struct {
	Hostname string
	Provider
}

// ParseMirrorProvider checks the three parts of an origin address; the hostname is compared in lower case.
func ParseMirrorProvider(host, ns, typ string) (MirrorProvider, bool) {
	pr, ok := ParseProvider(ns, typ)
	host = strings.ToLower(host)
	if !ok || !ValidHostname(host) {
		return MirrorProvider{}, false
	}
	return MirrorProvider{Hostname: host, Provider: pr}, true
}

// Package is the normalized package name: "<hostname>/<ns>/<type>" in lower case (R-TF-019).
func (m MirrorProvider) Package() string { return m.Hostname + "/" + m.Provider.Package() }

// Display is the address as written, with the hostname in lower case.
func (m MirrorProvider) Display() string { return m.Hostname + "/" + m.Provider.Display() }

// SplitMirrorProvider reads a normalized package name of a mirrored provider; ok is false for every other string.
func SplitMirrorProvider(name string) (MirrorProvider, bool) {
	seg := strings.Split(name, "/")
	if len(seg) != 3 || name != strings.ToLower(name) {
		return MirrorProvider{}, false
	}
	return ParseMirrorProvider(seg[0], seg[1], seg[2])
}

// MirrorVersionsPath is the stored version list of a mirrored provider, the document that stands for the package (R-REPO-029).
func MirrorVersionsPath(pkg string) string { return dirMirror + "/" + pkg + "/" + fileVersions }

// MirrorDownloadPath is the stored download answer of a platform of a version.
func MirrorDownloadPath(pkg, ver, osName, arch string) string {
	return dirMirror + "/" + pkg + "/" + ver + "/" + fileDownload + "/" + osName + "/" + arch
}

// MirrorFilePath is the stored path of a file of a version: a zip, SHA256SUMS or its signature, at the names of a local version.
func MirrorFilePath(pkg, ver, file string) string {
	return dirMirror + "/" + pkg + "/" + ver + "/" + file
}

// MirrorStored is a canonical path of a mirrored provider.
type MirrorStored struct {
	Provider         MirrorProvider
	Package, Version string
	// File is a zip, SHA256SUMS or its signature; Kind its kind; OS and Arch a zip's platform or a download answer's.
	File     string
	Kind     providerFileKind
	OS, Arch string
	// Document is fileVersions or fileDownload for a document, "" for a file.
	Document string
}

// ParseMirrorPath reads a canonical path of a mirrored provider; ok is false for every other path.
func ParseMirrorPath(p string) (MirrorStored, bool) {
	seg := strings.Split(p, "/")
	if len(seg) < 5 || seg[0] != dirMirror {
		return MirrorStored{}, false
	}
	mp, ok := SplitMirrorProvider(strings.Join(seg[1:4], "/"))
	if !ok {
		return MirrorStored{}, false
	}
	s := MirrorStored{Provider: mp, Package: mp.Package()}
	if len(seg) == 5 && seg[4] == fileVersions {
		s.Document = fileVersions
		return s, true
	}
	if len(seg) < 6 || !version.Valid(seg[4]) {
		return MirrorStored{}, false
	}
	s.Version = seg[4]
	switch {
	case len(seg) == 8 && seg[5] == fileDownload && providerPlatformWord.MatchString(seg[6]) && providerPlatformWord.MatchString(seg[7]):
		s.Document, s.OS, s.Arch = fileDownload, seg[6], seg[7]
		return s, true
	case len(seg) == 6:
		rel := mp.Release(s.Version)
		f, err := rel.classify(seg[5])
		if err != nil || f.Kind == providerFileManifest || f.Kind == providerFileDocs || f.Name != canonicalName(rel, f) {
			return MirrorStored{}, false
		}
		s.File, s.Kind, s.OS, s.Arch = seg[5], f.Kind, f.OS, f.Arch
		return s, true
	}
	return MirrorStored{}, false
}

// mirrorFolderOf is the provider and the version a path below mirror/ lies in, folder or not.
func mirrorFolderOf(p string) (pkg, ver string) {
	seg := strings.Split(p, "/")
	if len(seg) < 4 || seg[0] != dirMirror {
		return "", ""
	}
	mp, ok := SplitMirrorProvider(strings.Join(seg[1:4], "/"))
	if !ok {
		return "", ""
	}
	if len(seg) > 4 && version.Valid(seg[4]) {
		ver = seg[4]
	}
	return mp.Package(), ver
}
