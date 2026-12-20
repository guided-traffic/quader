package conan

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/conan/archive"
	"github.com/guided-traffic/quader/internal/formats/conan/conaninfo"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// The stored layout of a revision's files (R-CONAN-005, Q-CONAN-16):
//
//	<name>/<version>/<user>/<channel>/<rrev>/export/<file>                  a recipe revision
//	<name>/<version>/<user>/<channel>/<rrev>/package/<pkgid>/<prev>/<file>  a package revision
const (
	segExport  = "export"
	segPackage = "package"
	// metadataDir holds the files a client may change without a new revision (R-CONAN-013).
	metadataDir = "metadata/"
	// maxMetadataPath bounds the path of a metadata file in its revision (R-CONAN-013).
	maxMetadataPath = 1024
)

// location names a revision of a reference and, where file is set, one file of it.
type location struct {
	ref  refs.Ref
	rrev string
	// pkgid and prev are "" for a recipe revision.
	pkgid, prev string
	// file is the path in the revision: conanfile.py, metadata/logs/build.log.
	file string
}

func (l location) isRecipe() bool { return l.pkgid == "" }

// revision is the revision the location's files make: the package revision of a binary, else the recipe revision.
func (l location) revision() string {
	if l.isRecipe() {
		return l.rrev
	}
	return l.prev
}

// dir is the stored folder of the revision's files, with its trailing "/".
func (l location) dir() string {
	d := l.ref.Path() + "/" + l.rrev + "/"
	if l.isRecipe() {
		return d + segExport + "/"
	}
	return d + segPackage + "/" + l.pkgid + "/" + l.prev + "/"
}

// folder is the stored folder the revision is removed by: of a recipe revision the one that holds its binaries too.
func (l location) folder() string {
	if l.isRecipe() {
		return l.ref.Path() + "/" + l.rrev
	}
	return strings.TrimSuffix(l.dir(), "/")
}

// reference is the version the revision belongs to.
func (l location) reference() rows.Reference {
	return rows.Reference{Name: l.ref.Name, Version: l.ref.VersionText()}
}

// stored is the path a file of the revision is stored at.
func (l location) stored(file string) string { return l.dir() + file }

// client is the path a client asks for a file of the revision at (R-CONAN-002).
func (l location) client(file string) string { return l.document(segFiles) + "/" + file }

// document is the path of the JSON answer seg of what the location names (R-CONAN-002): latest, revisions and search of a reference;
// files and search of a recipe revision; latest and revisions of a binary, files of its package revision.
func (l location) document(seg string) string {
	p := pathConans + "/" + l.ref.Path() + "/"
	if l.rrev != "" && (seg == segFiles || seg == segSearch || !l.isRecipe()) {
		p += segRevisions + "/" + l.rrev + "/"
	}
	if !l.isRecipe() {
		p += segPackages + "/" + l.pkgid + "/"
		if seg == segFiles {
			p += segRevisions + "/" + l.prev + "/"
		}
	}
	return p + seg
}

// key is the revision's row of a repository.
func (l location) key(repoID int64) rows.Key {
	return rows.Key{RepoID: repoID, Name: l.ref.Name, Version: l.ref.VersionText(), RRev: l.rrev, PackageID: l.pkgid, PRev: l.prev}
}

// fileKind is what a file of a revision is by its path in it.
type fileKind int

const (
	fileUnknown  fileKind = iota
	fileNamed             // conanfile.py of a recipe revision, conaninfo.txt of a package revision
	fileArchive           // conan_export and conan_sources of a recipe revision, conan_package of a package revision
	fileManifest          // conanmanifest.txt, which completes the revision
	fileMetadata          // metadata/<path>
)

// named is the file every revision of the location's kind holds beside its manifest.
func (l location) named() string {
	if l.isRecipe() {
		return recipe.FileName
	}
	return conaninfo.FileName
}

// kind reads what l.file is in a revision of its kind (R-CONAN-011).
func (l location) kind() fileKind {
	switch {
	case l.file == manifest.FileName:
		return fileManifest
	case l.file == l.named():
		return fileNamed
	case isMetadata(l.file) && len(l.file) <= maxMetadataPath && manifest.ValidPath(l.file):
		return fileMetadata
	}
	if a, ok := archive.ParseName(l.file); ok && (a.Kind == archive.Package) != l.isRecipe() {
		return fileArchive
	}
	return fileUnknown
}

// isMetadata reports whether a file of a revision, by its path in it, lies below metadata/.
func isMetadata(path string) bool { return strings.HasPrefix(path, metadataDir) }

// hexText reports n digits of lower-case hexadecimal.
func hexText(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// recipeRevision reports a recipe revision's form: the manifest's hash, or a commit in scm mode (R-CONAN-005).
func recipeRevision(s string) bool { return hexText(s, 32) || hexText(s, 40) }

// packageID and packageRevision report the forms of a package ID, the SHA-1 of conaninfo.txt, and of a package revision, the manifest's
// hash.
func packageID(s string) bool       { return hexText(s, 40) }
func packageRevision(s string) bool { return hexText(s, 32) }

// parseStored reads the stored path of a file of a revision; ok is false for any other path, a file Conan does not upload among them.
func parseStored(p string) (location, bool) {
	parts := strings.Split(p, "/")
	if len(parts) < 7 || !recipeRevision(parts[4]) {
		return location{}, false
	}
	ref, err := refs.FromPath(parts[0], parts[1], parts[2], parts[3])
	if err != nil {
		return location{}, false
	}
	l := location{ref: ref, rrev: parts[4]}
	rest := parts[6:]
	switch parts[5] {
	case segExport:
	case segPackage:
		if len(rest) < 3 || !packageID(rest[0]) || !packageRevision(rest[1]) {
			return location{}, false
		}
		l.pkgid, l.prev, rest = rest[0], rest[1], rest[2:]
	default:
		return location{}, false
	}
	l.file = strings.Join(rest, "/")
	return l, l.kind() != fileUnknown
}
