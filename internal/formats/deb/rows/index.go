package rows

import (
	"path"
	"sort"
	"strings"
)

// parseSuffixes are the compressions the parse job reads, in the order it prefers them: the smallest download first (R-DEB-023). The
// empty suffix is the plain file.
func parseSuffixes() []string { return []string{".xz", ".gz", ".zst", ".bz2", ""} }

// IndexSuffixes are the compressions an index is stored with, the empty suffix of the plain file among them: the copies of one index
// whose rows the cache cleanup keeps while one of them is stored (storage.md R-STOR-045).
func IndexSuffixes() []string { return parseSuffixes() }

// IndexBase cuts the compression suffix off the path of a Packages or Sources index and reports the suffix. ok is false for every
// other file. The directory part is kept: "main/binary-amd64/Packages.xz" is ("main/binary-amd64/Packages", ".xz").
func IndexBase(p string) (base, suffix string, ok bool) {
	for _, s := range parseSuffixes() {
		b, found := strings.CutSuffix(p, s)
		if !found {
			continue
		}
		name := path.Base(b)
		if name == "Packages" || name == "Sources" {
			return b, s, true
		}
		return "", "", false
	}
	return "", "", false
}

// IsSources reports whether the canonical index path names a Sources index.
func IsSources(indexPath string) bool { return path.Base(indexPath) == "Sources" }

// TranslationName is the file of the long descriptions the parse reads (R-DEB-036, Q-CUR-269): the English one, which apt reads for every
// language and which holds every description of a component.
const TranslationName = "Translation-en"

// TranslationBase cuts the compression suffix off the path of an English translation index, <component>/i18n/Translation-en; ok is false
// for every other file, a translation into another language among them.
func TranslationBase(p string) (base, suffix string, ok bool) {
	for _, s := range parseSuffixes() {
		b, found := strings.CutSuffix(p, s)
		if !found {
			continue
		}
		if path.Base(b) == TranslationName && path.Base(path.Dir(b)) == "i18n" {
			return b, s, true
		}
		return "", "", false
	}
	return "", "", false
}

// IsTranslation reports whether the canonical index path names an English translation index.
func IsTranslation(indexPath string) bool {
	_, _, ok := TranslationBase(indexPath)
	return ok
}

// TranslationOf is the English translation index of a component ("main/i18n/Translation-en").
func TranslationOf(component string) string { return component + "/i18n/" + TranslationName }

// TranslationsInScope lists the English translation indexes of a release whose component is among those named: the long descriptions
// of the packages of the Packages indexes InScope names (Q-CUR-269).
func TranslationsInScope(files []ReleaseFile, components []string) []IndexRef {
	var out []IndexRef
	for _, ref := range Translations(files) {
		if contains(components, path.Dir(path.Dir(ref.Path))) {
			out = append(out, ref)
		}
	}
	return out
}

// ParsedIndexes lists every index the parse reads into rows: the Packages and Sources indexes of PreferredIndexes and the English
// translation of each component, each as the variant the parse prefers, sorted by path.
func ParsedIndexes(files []ReleaseFile) []IndexRef {
	out := PreferredIndexes(files, true)
	out = append(out, preferred(files, TranslationBase)...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Translations lists the English translation indexes a release lists, one per component, each as the variant the parse prefers.
func Translations(files []ReleaseFile) []IndexRef { return preferred(files, TranslationBase) }

// PreferredIndexes lists the Packages indexes (and, when sources is set, the Sources indexes) a release lists, one per canonical path,
// each as the variant the parse job prefers (xz, gz, zst, bz2, plain), sorted by path. A file below a *.diff directory is no index of
// this kind.
func PreferredIndexes(files []ReleaseFile, sources bool) []IndexRef {
	return preferred(files, func(p string) (string, string, bool) {
		base, suffix, ok := IndexBase(p)
		return base, suffix, ok && (sources || !IsSources(base))
	})
}

// preferred lists the files of a release that baseOf names an index of, one per canonical path, each as the variant the parse prefers,
// sorted by path. A file below a *.diff or by-hash directory is none.
func preferred(files []ReleaseFile, baseOf func(string) (string, string, bool)) []IndexRef {
	best := map[string]IndexRef{}
	rank := map[string]int{}
	for i, s := range parseSuffixes() {
		rank[s] = i
	}
	for _, f := range files {
		if strings.Contains(f.Path, ".diff/") || strings.Contains(f.Path, "/by-hash/") {
			continue
		}
		base, suffix, ok := baseOf(f.Path)
		if !ok {
			continue
		}
		cur, have := best[base]
		if have {
			_, curSuffix, _ := baseOf(cur.File)
			if rank[curSuffix] <= rank[suffix] {
				continue
			}
		}
		best[base] = IndexRef{Path: base, File: f.Path, SHA256: f.SHA256, Size: f.Size}
	}
	out := make([]IndexRef, 0, len(best))
	for _, r := range best {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// FileOf finds the entry of a release's file list for a path relative to the release directory.
func FileOf(files []ReleaseFile, p string) (ReleaseFile, bool) {
	for _, f := range files {
		if f.Path == p {
			return f, true
		}
	}
	return ReleaseFile{}, false
}

// InScope reports whether an index of a release directory belongs to the scope of a name question: its component and architecture
// are among those the scope serves. An index at the top of the directory (a flat repository's Packages) is in every scope; a path
// of the form <component>/binary-<arch>/Packages is in it when both are named, and a Sources index when the scope serves its
// component (the architecture "source" is not a scope's).
func InScope(indexPath string, components, architectures []string) bool {
	parts := strings.Split(indexPath, "/")
	if len(parts) < 3 {
		return true
	}
	component := strings.Join(parts[:len(parts)-2], "/")
	kind := parts[len(parts)-2]
	if IsSources(indexPath) {
		return kind == "source" && contains(components, component)
	}
	arch, ok := strings.CutPrefix(kind, "binary-")
	if !ok {
		return false
	}
	return contains(components, component) && (arch == "all" || contains(architectures, arch))
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
