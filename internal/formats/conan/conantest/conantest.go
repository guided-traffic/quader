// Package conantest builds the revisions of the format's tests (formats/conan.md R-CONAN-011, R-CONAN-030): a recipe of one header and a
// binary of one file, each with the manifest, the revision and the package ID Conan 2 gives them, under a kilobyte together. The same
// arguments always give the same bytes and so the same revisions.
package conantest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"  //nolint:gosec // Conan's manifest
	"crypto/sha1" //nolint:gosec // Conan's package ID and X-Checksum-Sha1
	"encoding/hex"
	"io"
	"sort"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/conan/refs"
)

// File is a file of a revision.
type File struct {
	Name string
	Data []byte
}

// SHA1 is the X-Checksum-Sha1 the client sends with the file.
func (f File) SHA1() string {
	s := sha1.Sum(f.Data) //nolint:gosec // Conan's header
	return hex.EncodeToString(s[:])
}

// Revision is a recipe revision, or with PkgID and PRev a package revision, with its files in the order Conan uploads them: by name, so
// that the manifest comes last.
type Revision struct {
	Ref         refs.Ref
	RRev        string
	PkgID, PRev string
	Files       []File
}

// Dir is the client's path of the revision below the remote: v2/conans/<ref>/revisions/<rrev>[/packages/<pkgid>/revisions/<prev>].
func (r Revision) Dir() string {
	d := "v2/conans/" + r.Ref.Path() + "/revisions/" + r.RRev
	if r.PkgID != "" {
		d += "/packages/" + r.PkgID + "/revisions/" + r.PRev
	}
	return d
}

// Path is the client's path of a file of the revision.
func (r Revision) Path(file string) string { return r.Dir() + "/files/" + file }

// Stored is the path a file of the revision is stored at (R-CONAN-005).
func (r Revision) Stored(file string) string {
	d := r.Ref.Path() + "/" + r.RRev
	if r.PkgID != "" {
		return d + "/package/" + r.PkgID + "/" + r.PRev + "/" + file
	}
	return d + "/export/" + file
}

// File is a file of the revision by its name.
func (r Revision) File(name string) File {
	for _, f := range r.Files {
		if f.Name == name {
			return f
		}
	}
	return File{Name: name}
}

// With is the revision with the bytes of a file replaced, or the file added before the manifest: what the revision's identity does not
// name.
func (r Revision) With(name string, data []byte) Revision {
	files := make([]File, 0, len(r.Files)+1)
	for _, f := range r.Files {
		if f.Name != name {
			files = append(files, f)
		}
	}
	r.Files = append(files, File{Name: name, Data: data})
	sort.SliceStable(r.Files, func(i, j int) bool { return r.Files[i].Name < r.Files[j].Name })
	return r
}

// Without is the revision without a file.
func (r Revision) Without(name string) Revision {
	files := make([]File, 0, len(r.Files))
	for _, f := range r.Files {
		if f.Name != name {
			files = append(files, f)
		}
	}
	r.Files = files
	return r
}

// Just is the revision with one file alone: what a client sends to a complete one.
func (r Revision) Just(name string, data []byte) Revision {
	r.Files = []File{{Name: name, Data: data}}
	return r
}

// Zstd is the revision with the archive of the base name (conan_sources) as .tzst in place of .tgz, as a client configured for that
// compression uploads it: the same members, so the same manifest and revision.
func (r Revision) Zstd(base string) Revision {
	zr, err := gzip.NewReader(bytes.NewReader(r.File(base + ".tgz").Data))
	if err != nil {
		panic(err) // an archive of Tar always reads
	}
	var b bytes.Buffer
	zw, err := zstd.NewWriter(&b)
	if err != nil {
		panic(err) // no option that could be refused
	}
	if _, err := io.Copy(zw, zr); err != nil { //nolint:gosec // the test's own archive, below a kilobyte
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return r.Without(base+".tgz").With(base+".tzst", b.Bytes())
}

// Ref parses a reference as Conan writes it; an invalid one is the test's own mistake.
func Ref(s string) refs.Ref {
	r, err := refs.Parse(s)
	if err != nil {
		panic(err)
	}
	return r
}

// Recipe is a recipe revision of a header-only library whose header holds note: another note is another revision.
func Recipe(ref, note string) Revision {
	r := Ref(ref)
	return RecipeOf(ref, "from conan import ConanFile\n\n\nclass Recipe(ConanFile):\n    name = \""+r.Name+"\"\n    version = \""+r.Version+
		"\"\n    exports_sources = \"include/*\"\n", note)
}

// RecipeOf is a recipe revision of a header-only library with the conanfile.py given, whose header holds note.
func RecipeOf(ref, conanfile, note string) Revision {
	r := Ref(ref)
	header := "// " + note + "\n"
	file := "include/" + r.Name + ".h"
	return Sealed(Revision{Ref: r, Files: []File{
		{"conan_sources.tgz", Tar(Member{Name: file, Body: header})},
		{"conanfile.py", []byte(conanfile)},
	}}, map[string]string{"conanfile.py": conanfile, "export_source/" + file: header})
}

// Binary is a package revision of a recipe revision: the configuration is its package ID, the content of its one library its revision.
func Binary(recipe Revision, system, content string) Revision {
	file := "lib/lib" + recipe.Ref.Name + ".a"
	return BinaryOf(recipe, system, map[string]string{file: content}, Member{Name: file, Body: content})
}

// BinaryOf is a package revision whose archive has the members and whose manifest names the files by their content.
func BinaryOf(recipe Revision, system string, files map[string]string, members ...Member) Revision {
	return BinaryInfo(recipe, "[settings]\narch=x86_64\nos="+system+"\n", files, members...)
}

// BinaryInfo is a package revision with the conaninfo.txt given, whose archive has the members and whose manifest names the files by
// their content.
func BinaryInfo(recipe Revision, info string, files map[string]string, members ...Member) Revision {
	lines := map[string]string{"conaninfo.txt": info}
	for p, body := range files {
		lines[p] = body
	}
	s := sha1.Sum([]byte(info)) //nolint:gosec // Conan's package ID
	return Sealed(Revision{Ref: recipe.Ref, RRev: recipe.RRev, PkgID: hex.EncodeToString(s[:]), Files: []File{
		{"conan_package.tgz", Tar(members...)},
		{"conaninfo.txt", []byte(info)},
	}}, lines)
}

// Sealed adds the manifest of the files' contents by their manifest path and sets the revision that is its hash: PRev of a binary, else
// RRev.
func Sealed(r Revision, contents map[string]string) Revision {
	paths := make([]string, 0, len(contents))
	for p := range contents {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var lines strings.Builder
	for _, p := range paths {
		lines.WriteString(p + ": " + md5hex(contents[p]) + "\n")
	}
	r.Files = append(r.Files, File{Name: "conanmanifest.txt", Data: []byte("1766142000\n" + lines.String())})
	rev := md5hex(lines.String())
	if r.PkgID != "" {
		r.PRev = rev
	} else {
		r.RRev = rev
	}
	return r
}

// Member is a member of an archive: a file, or with Link or Hard a symbolic or a hard link.
type Member struct {
	Name, Body string
	Link, Hard string
}

// Tar is a gzipped tar of the members in the order given, without times, as Conan writes one.
func Tar(members ...Member) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for _, m := range members {
		h := &tar.Header{Name: m.Name, Mode: 0o644, Size: int64(len(m.Body)), Typeflag: tar.TypeReg, Format: tar.FormatPAX}
		switch {
		case m.Link != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, m.Link, 0
		case m.Hard != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeLink, m.Hard, 0
		}
		_ = tw.WriteHeader(h) // a bytes.Buffer never fails a write
		if h.Size > 0 {
			_, _ = tw.Write([]byte(m.Body))
		}
	}
	_ = tw.Close()
	_ = zw.Close()
	return b.Bytes()
}

func md5hex(s string) string {
	sum := md5.Sum([]byte(s)) //nolint:gosec // Conan's manifest
	return hex.EncodeToString(sum[:])
}
