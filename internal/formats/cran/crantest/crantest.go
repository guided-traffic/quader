// Package crantest builds R package files for the format's tests (formats/cran.md R-CRAN-028): a source package, a Windows zip, a macOS
// tgz and an R 4.6 binary as R CMD build and R CMD INSTALL --build lay them out, each a few hundred bytes. It is test support: no product
// code imports it.
package crantest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/md5" //nolint:gosec // G501: a CRAN index names the MD5 of a file; the test writes it, nothing is protected by it
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
)

// Spec is a package file to build: a source package without Built, a binary with it.
type Spec struct {
	Name, Version string
	// Archive is the file's archive, TarGz when zero.
	Archive pkgfile.Archive
	// R, Platform and OSType make the Built of a binary, "R <R>; <Platform>; <date>; <OSType>"; an empty R makes a source package.
	R, Platform, OSType string
	// Note is a line of R/hello.R, so that two files of one version differ in their bytes.
	Note string
	// Src adds src/hello.c, code to compile, which a source package without NeedsCompilation has it derived from (Q-CRAN-60).
	Src bool
	// Sign, when set, adds SHA256 over every other file as R CMD build --sign writes it, and SHA256.sig, what Sign returns for it
	// (R-CRAN-027).
	Sign func(sha256 []byte) []byte
	// Hidden are files added after SHA256 was written, by their path below the top directory: R's sums name no path with a name that starts
	// with a dot (R-CRAN-027).
	Hidden []string
	// Tamper changes R/hello.R after SHA256 named it: a package whose signed sums no longer hold.
	Tamper bool
	// Fields are lines the DESCRIPTION holds after the standard ones, each ending in a line break: "Imports: Rcpp (>= 1.0.7)\n".
	Fields string
}

// Source is a source package of a name and version.
func Source(name, v string) Spec { return Spec{Name: name, Version: v} }

// Windows is a Windows binary of R's version r, with compiled code.
func Windows(name, v, r string) Spec {
	return Spec{Name: name, Version: v, Archive: pkgfile.Zip, R: r, Platform: "x86_64-w64-mingw32", OSType: "windows"}
}

// MacOS is a macOS binary for arm64 of R's version r, with compiled code.
func MacOS(name, v, r string) Spec {
	return Spec{Name: name, Version: v, Archive: pkgfile.Tgz, R: r, Platform: "aarch64-apple-darwin20", OSType: "unix"}
}

// Linux is an R 4.6 binary for x86_64 Linux as a .tar.xz, with compiled code.
func Linux(name, v, r string) Spec {
	return Spec{Name: name, Version: v, Archive: pkgfile.TarXz, R: r, Platform: "x86_64-pc-linux-gnu", OSType: "unix"}
}

// Description is the DESCRIPTION of the spec as R writes it.
func Description(s Spec) string {
	d := "Package: " + s.Name + "\nVersion: " + s.Version + "\nTitle: Says Hello\nDescription: Says hello.\n" +
		"Author: Ada Example [aut, cre]\nMaintainer: Ada Example <ada@example.com>\nLicense: MIT\n"
	if s.R != "" {
		d += "Built: R " + s.R + "; " + s.Platform + "; 2026-12-20 10:11:19 UTC; " + s.OSType + "\n"
	}
	return d + s.Fields
}

// SourceFile is the name of the spec's source package file, <pkg>_<ver>.tar.gz.
func SourceFile(s Spec) string { return s.Name + "_" + s.Version + ".tar.gz" }

// File is the file name R writes for the spec: <pkg>_<ver> with its archive's extension, and for an R 4.6 binary of another archive than
// .tgz and .zip "_R_<platform>" before it.
func File(s Spec) string {
	a := s.Archive
	if a == 0 {
		a = pkgfile.TarGz
	}
	switch {
	case s.R == "" || a == pkgfile.Zip || a == pkgfile.Tgz:
		return s.Name + "_" + s.Version + a.String()
	}
	return s.Name + "_" + s.Version + "_R_" + s.Platform + a.String()
}

// Build writes the spec's package file. It panics on an error of the standard library's writers, which a test cannot meet.
func Build(s Spec) []byte {
	members := [][2]string{
		{"DESCRIPTION", Description(s)},
		{"NAMESPACE", "export(hello)\n"},
		{"R/hello.R", "hello <- function() \"Hello\"\n# " + s.Note + "\n"},
	}
	if s.Src {
		members = append(members, [2]string{"src/hello.c", "int hello(void) { return 1; }\n"})
	}
	if s.Sign != nil {
		var b strings.Builder
		for _, m := range members {
			fmt.Fprintf(&b, "%x %d %s\n", sha256.Sum256([]byte(m[1])), len(m[1]), m[0])
		}
		members = append(members, [2]string{"SHA256", b.String()}, [2]string{"SHA256.sig", string(s.Sign([]byte(b.String())))})
	}
	for _, h := range s.Hidden {
		members = append(members, [2]string{h, "hidden\n"})
	}
	if s.Tamper {
		members[2][1] = strings.Replace(members[2][1], "Hello", "Hullo", 1)
	}
	for i := range members {
		members[i][0] = s.Name + "/" + members[i][0]
	}
	switch s.Archive {
	case pkgfile.Zip:
		return zipOf(members)
	case pkgfile.TarXz:
		var buf bytes.Buffer
		xw, err := xz.WriterConfig{DictCap: 1 << 16}.NewWriter(&buf)
		must(err)
		_, err = xw.Write(tarOf(s.Name, members))
		must(err)
		must(xw.Close())
		return buf.Bytes()
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, err := zw.Write(tarOf(s.Name, members))
	must(err)
	must(zw.Close())
	return buf.Bytes()
}

// Entry is the entry of a built file in an upstream's index as CRAN's write_PACKAGES writes it (formats/cran.md R-CRAN-005): Package,
// Version, Imports where imports names some, License, MD5sum of body, NeedsCompilation for a source package, Built and File for a binary,
// then the extra lines as written ("Path: 4.7.0/Recommended"). Two entries are joined by a blank line.
func Entry(s Spec, body []byte, imports string, extra ...string) string {
	e := "Package: " + s.Name + "\nVersion: " + s.Version + "\n"
	if imports != "" {
		e += "Imports: " + imports + "\n"
	}
	e += fmt.Sprintf("License: MIT\nMD5sum: %x\n", md5.Sum(body)) //nolint:gosec // see the import
	if s.R == "" {
		e += "NeedsCompilation: no\n"
	} else {
		e += "Built: R " + s.R + "; " + s.Platform + "; 2026-12-20 10:11:19 UTC; " + s.OSType + "\nFile: " + File(s) + "\n"
	}
	for _, x := range extra {
		e += x + "\n"
	}
	return e
}

// Index joins entries into an index, PACKAGES.
func Index(entries ...string) []byte { return []byte(strings.Join(entries, "\n")) }

// Gzip compresses b as PACKAGES.gz is.
func Gzip(b []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write(b)
	must(err)
	must(zw.Close())
	return buf.Bytes()
}

// ArchiveRDS writes src/contrib/Meta/archive.rds of the archived files of a name, each "<pkg>/<file>" of size bytes stored at the time
// given, by the format's writer (R-CRAN-009).
func ArchiveRDS(name string, size int, at time.Time, files ...string) []byte {
	t := rds.Seconds(at)
	p := rds.ArchivedPackage{Name: name}
	for _, f := range files {
		p.Files = append(p.Files, rds.ArchivedFile{Path: name + "/" + f, Size: float64(size), Mode: 0o644, MTime: t, CTime: t, ATime: t})
	}
	v, err := rds.Archive{p}.Value()
	must(err)
	var buf bytes.Buffer
	must(rds.Write(&buf, v))
	return buf.Bytes()
}

func tarOf(top string, members [][2]string) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	at := time.Unix(1766225479, 0)
	must(tw.WriteHeader(&tar.Header{Name: top + "/", Mode: 0o755, ModTime: at, Typeflag: tar.TypeDir}))
	for _, m := range members {
		must(tw.WriteHeader(&tar.Header{Name: m[0], Mode: 0o644, ModTime: at, Typeflag: tar.TypeReg, Size: int64(len(m[1]))}))
		_, err := tw.Write([]byte(m[1]))
		must(err)
	}
	must(tw.Close())
	return buf.Bytes()
}

func zipOf(members [][2]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range members {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: m[0], Method: zip.Deflate})
		must(err)
		_, err = w.Write([]byte(m[1]))
		must(err)
	}
	must(zw.Close())
	return buf.Bytes()
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
