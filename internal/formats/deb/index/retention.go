package index

import (
	"path"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/indexbuild"
)

// CachedOnlyDir is the directory below dists/<suite>/ of a virtual repository that holds the suite's cached-only index: its release
// documents and index files at the paths a client asks for below dists/<suite>/ (Q-DEB-148). A suite or a component of a local or
// virtual repository starts with a letter or a digit, so no client path names it; it is served only in place of the suite's own files.
const CachedOnlyDir = "_cached"

// ByHashPath is the path of an index file's by-hash copy relative to dists/<suite>/: the file's directory, then by-hash/SHA256/<hex>.
func ByHashPath(file, sha256hex string) string {
	dir := path.Dir(file)
	if dir == "." {
		dir = ""
	} else {
		dir += "/"
	}
	return dir + "by-hash/SHA256/" + sha256hex
}

// ByHashSet is the by-hash paths (relative to dists/<suite>/) that the generations name.
func ByHashSet(gens ...indexbuild.Generation) map[string]bool {
	out := map[string]bool{}
	for _, g := range gens {
		for file, sum := range g.Files {
			out[ByHashPath(file, sum)] = true
		}
	}
	return out
}

// Given up are the paths, relative to dists/<suite>/, that a commit removes: the by-hash paths of the dropped generations that no kept
// generation (the new one included) names, and the plain index files of the previous current generation that the new one does not
// have (for instance a Packages.xz after xz was taken out of deb.compression).
func GivenUp(kept, dropped []indexbuild.Generation, previous, next map[string]string) []string {
	keep := ByHashSet(kept...)
	var out []string
	for p := range ByHashSet(dropped...) {
		if !keep[p] {
			out = append(out, p)
		}
	}
	for file := range previous {
		if _, ok := next[file]; !ok {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
