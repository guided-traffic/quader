package terraform

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// ValidProviderNamespace reports whether s is a provider namespace (R-TF-003): 1 to 64 ASCII letters, digits, "-" and "_", not starting
// or ending with "-" or "_", and no "--".
func ValidProviderNamespace(s string) bool { return providerWord(s, true) }

// ValidProviderType reports whether s is a provider type (R-TF-003): 1 to 64 ASCII letters, digits and "-", not starting or ending with
// "-", and no "--".
func ValidProviderType(s string) bool { return providerWord(s, false) }

func providerWord(s string, underscore bool) bool {
	if s == "" || len(s) > maxPart || !alnum(s[0]) || !alnum(s[len(s)-1]) || strings.Contains(s, "--") {
		return false
	}
	for i := 1; i < len(s)-1; i++ {
		if c := s[i]; !alnum(c) && c != '-' && (c != '_' || !underscore) {
			return false
		}
	}
	return true
}

// Provider is the address of a provider below a repository's host: <ns>/<type> as written.
type Provider struct {
	Namespace, Type string
}

// ParseProvider checks the two parts of a provider address against R-TF-003.
func ParseProvider(ns, typ string) (Provider, bool) {
	if !ValidProviderNamespace(ns) || !ValidProviderType(typ) {
		return Provider{}, false
	}
	return Provider{Namespace: ns, Type: typ}, true
}

// Package is the normalized package name of the provider: "<ns>/<type>" in lower case (R-TF-003).
func (p Provider) Package() string { return strings.ToLower(p.Display()) }

// Display is the address as written.
func (p Provider) Display() string { return p.Namespace + "/" + p.Type }

// Release names the files of a version of the provider, the type in lower case as the stored names spell it.
func (p Provider) Release(ver string) providerRelease {
	return providerRelease{Type: strings.ToLower(p.Type), Version: ver}
}

// SplitProvider reads a normalized provider package name; ok is false for every other string.
func SplitProvider(name string) (Provider, bool) {
	ns, typ, ok := strings.Cut(name, "/")
	if !ok || name != strings.ToLower(name) {
		return Provider{}, false
	}
	return ParseProvider(ns, typ)
}

// The stored layout of a provider (R-TF-006): providers/<ns>/<type>/<version>/<file> for the zips and Quader's SHA256SUMS and its
// signature, the address in lower case; the publisher's manifest, SHA256SUMS and signature below publisher/ of the version's folder,
// which no protocol route serves (R-TF-008). The protocol serves the version's files below v1/ (R-TF-007).
const (
	dirProviders = "providers"
	dirPublisher = "publisher"
	// SigningKeyPath is the repository's armored public key (R-TF-008).
	SigningKeyPath = "signing-key.asc"
)

// ProviderFilePath is the stored path of a file of a provider version; file is a name of the release, or "publisher/<name>".
func ProviderFilePath(pkg, ver, file string) string {
	return dirProviders + "/" + pkg + "/" + ver + "/" + file
}

// ProviderVersionsPath is the canonical path of a provider's version list, the document that stands for the package (R-REPO-029).
func ProviderVersionsPath(pkg string) string { return dirProviders + "/" + pkg + "/" + fileVersions }

// ProviderDownloadPath is the canonical path of a platform's download answer.
func ProviderDownloadPath(pkg, ver, osName, arch string) string {
	return dirProviders + "/" + pkg + "/" + ver + "/" + fileDownload + "/" + osName + "/" + arch
}

// ProviderStored is a canonical path of a provider the format names.
type ProviderStored struct {
	Package, Version string
	// File is the stored file below the version's folder ("" for a document): a name of the release, or "publisher/<name>".
	File string
	// Kind is the kind of the file; Publisher marks the publisher's uploaded SHA256SUMS, signature or manifest.
	Kind      providerFileKind
	Publisher bool
	// OS and Arch are a zip's platform, or a download answer's.
	OS, Arch string
	// Document is fileVersions or fileDownload for a document, "" for a file.
	Document string
}

// ParseProviderPath reads a canonical path of a provider; ok is false for every other path.
func ParseProviderPath(p string) (ProviderStored, bool) {
	seg := strings.Split(p, "/")
	if len(seg) < 4 || seg[0] != dirProviders {
		return ProviderStored{}, false
	}
	pr, ok := SplitProvider(seg[1] + "/" + seg[2])
	if !ok {
		return ProviderStored{}, false
	}
	s := ProviderStored{Package: pr.Package()}
	if len(seg) == 4 && seg[3] == fileVersions {
		s.Document = fileVersions
		return s, true
	}
	if len(seg) < 5 || !version.Valid(seg[3]) {
		return ProviderStored{}, false
	}
	s.Version = seg[3]
	rel := pr.Release(s.Version)
	switch {
	case len(seg) == 7 && seg[4] == fileDownload && providerPlatformWord.MatchString(seg[5]) && providerPlatformWord.MatchString(seg[6]):
		s.Document, s.OS, s.Arch = fileDownload, seg[5], seg[6]
		return s, true
	case len(seg) == 5:
		f, err := rel.classify(seg[4])
		if err != nil || f.Kind == providerFileManifest || f.Kind == providerFileDocs || f.Name != canonicalName(rel, f) {
			return ProviderStored{}, false
		}
		s.File, s.Kind, s.OS, s.Arch = seg[4], f.Kind, f.OS, f.Arch
		return s, true
	case len(seg) == 6 && seg[4] == dirPublisher:
		f, err := rel.classify(seg[5])
		if err != nil || f.Kind == providerFileZip || f.Name != canonicalName(rel, f) {
			return ProviderStored{}, false
		}
		s.File, s.Kind, s.Publisher = dirPublisher+"/"+seg[5], f.Kind, true
		return s, true
	}
	return ProviderStored{}, false
}

// canonicalName is the stored spelling of a file of the release: the type in lower case.
func canonicalName(rel providerRelease, f providerFile) string {
	switch f.Kind {
	case providerFileZip:
		return rel.ZipName(f.OS, f.Arch)
	case providerFileManifest:
		return rel.ManifestName()
	case providerFileDocs:
		return rel.DocsName()
	case providerFileSums:
		return rel.SumsName()
	default:
		return rel.SumsSigName()
	}
}

// providerFolderOf is the provider and the version a path below providers/ lies in, folder or not.
func providerFolderOf(p string) (pkg, ver string) {
	seg := strings.Split(p, "/")
	if len(seg) < 3 || seg[0] != dirProviders {
		return "", ""
	}
	pr, ok := SplitProvider(seg[1] + "/" + seg[2])
	if !ok {
		return "", ""
	}
	if len(seg) > 3 && version.Valid(seg[3]) {
		ver = seg[3]
	}
	return pr.Package(), ver
}
