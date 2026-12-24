// Package pubtest builds the package archives of the format's tests (formats/pub.md R-PUB-004, R-PUB-027): a gzipped tar with a
// pubspec.yaml, a README.md and a library, as dart pub publish packs one, of about a kilobyte. The same Spec always gives the same bytes,
// so a test can publish an archive twice and compare SHA-256s.
package pubtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"mime/multipart"
	"sort"
	"strings"
)

// Spec describes an archive.
type Spec struct {
	Name, Version string
	// SDK is the Dart SDK constraint of environment, "^3.5.0" where empty.
	SDK string
	// Pubspec are further lines of pubspec.yaml, written after environment.
	Pubspec []string
	// Readme is the README.md, a line naming the package where empty.
	Readme string
	// Extra are further files of the package by their paths.
	Extra map[string]string
	// Links are the package's links, which follow the files in their order.
	Links []Link
}

// Link is a symbolic link of an archive, or a hard one.
type Link struct {
	Name, Target string
	Hard         bool
}

// Pubspec is the pubspec.yaml of an archive.
func Pubspec(s Spec) string {
	sdk := s.SDK
	if sdk == "" {
		sdk = "^3.5.0"
	}
	lines := []string{
		"name: " + s.Name, "description: The package " + s.Name + " of the tests.", "version: " + s.Version,
		"environment:", "  sdk: '" + sdk + "'",
	}
	return strings.Join(append(lines, s.Pubspec...), "\n") + "\n"
}

// JSON is the pubspec of a Spec without further lines as the listing writes it (formats/pub.md Q-PUB-7).
func JSON(s Spec) string {
	sdk := s.SDK
	if sdk == "" {
		sdk = "^3.5.0"
	}
	return `{"name":"` + s.Name + `","description":"The package ` + s.Name + ` of the tests.","version":"` + s.Version +
		`","environment":{"sdk":"` + sdk + `"}}`
}

// Archive is the archive of a Spec.
func Archive(s Spec) []byte {
	readme := s.Readme
	if readme == "" {
		readme = "# " + s.Name + "\n\nA package of the tests.\n"
	}
	files := map[string]string{
		"pubspec.yaml":            Pubspec(s),
		"README.md":               readme,
		"lib/" + s.Name + ".dart": "String greet(String who) => 'Hello, $who!';\n",
	}
	for p, body := range s.Extra {
		files[p] = body
	}
	return Tar(files, s.Links...)
}

// Tar is a gzipped tar of the files by their paths, in the order of the paths, and of the links after them, without times.
func Tar(files map[string]string, links ...Link) []byte {
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	for _, p := range paths {
		_ = tw.WriteHeader(&tar.Header{Name: p, Mode: 0o644, Size: int64(len(files[p])), Typeflag: tar.TypeReg, Format: tar.FormatPAX})
		_, _ = tw.Write([]byte(files[p]))
	}
	for _, l := range links {
		kind := byte(tar.TypeSymlink)
		if l.Hard {
			kind = tar.TypeLink
		}
		_ = tw.WriteHeader(&tar.Header{Name: l.Name, Linkname: l.Target, Mode: 0o777, Typeflag: kind, Format: tar.FormatPAX})
	}
	_ = tw.Close()
	_ = zw.Close()
	return b.Bytes()
}

// SHA256 is the hexadecimal SHA-256 of data, the listing's archive_sha256.
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Path is the archive's path below the hosted URL: packages/<name>/versions/<version>.tar.gz.
func Path(s Spec) string { return "packages/" + s.Name + "/versions/" + s.Version + ".tar.gz" }

// Form is the upload's body as dart pub publish sends it (lib/src/command/lish.dart): the fields of versions/new, none, and the archive as
// the part file named package.tar.gz. It returns the body and its Content-Type.
func Form(archive []byte) (body []byte, contentType string) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	w, _ := mw.CreateFormFile("file", "package.tar.gz") // a bytes.Buffer never fails a write
	_, _ = w.Write(archive)
	_ = mw.Close()
	return b.Bytes(), mw.FormDataContentType()
}
