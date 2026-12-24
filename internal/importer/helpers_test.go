package importer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // the digest of an old registry's shasum
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func readAll(r *http.Request) ([]byte, error) { return io.ReadAll(r.Body) }

// spool puts bytes into a spool file as a download does.
func spool(t *testing.T, b []byte) *File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "spool")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
	s512, s256, s1 := sha512.Sum512(b), sha256.Sum256(b), sha1.Sum(b) //nolint:gosec // see the import
	return &File{File: f, Size: int64(len(b)), Sums: Sums{"sha512": s512[:], "sha256": s256[:], "sha1": s1[:]}}
}

// tarball builds an npm tarball whose package.json names the package.
func tarball(t *testing.T, name, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	pj := []byte(`{"name":"` + name + `","version":"` + version + `"}`)
	for _, f := range []struct {
		name string
		body []byte
	}{{"package/index.js", []byte("module.exports = 1")}, {"package/package.json", pj}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(f.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pkgOf(t *testing.T, rep *Report, name string) PackageResult {
	t.Helper()
	for _, p := range rep.Packages {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("the report has no package %s", name)
	return PackageResult{}
}

// archive builds a collection archive that the target would take: the two documents and a readme, which salt changes. name is
// "<namespace>.<name>".
func archive(name, version, salt string) []byte {
	ns, coll, _ := strings.Cut(name, ".")
	hash := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	readme := []byte("# " + name + " " + salt + "\n")
	files := fmt.Appendf(nil, `{"files":[{"name":".","ftype":"dir","chksum_type":null,"chksum_sha256":null,"format":1},`+
		`{"name":"README.md","ftype":"file","chksum_type":"sha256","chksum_sha256":%q,"format":1}],"format":1}`, hash(readme))
	manifest := fmt.Appendf(nil, `{"collection_info":{"namespace":%q,"name":%q,"version":%q,"authors":["A"],"readme":"README.md","dependencies":{}},`+
		`"file_manifest_file":{"name":"FILES.json","ftype":"file","chksum_type":"sha256","chksum_sha256":%q,"format":1},"format":1}`, ns, coll, version, hash(files))
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range []struct {
		name string
		body []byte
	}{{"MANIFEST.json", manifest}, {"FILES.json", files}, {"README.md", readme}} {
		_ = tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}) // a bytes.Buffer takes every write
		_, _ = tw.Write(f.body)
	}
	_, _ = tw.Close(), zw.Close()
	return buf.Bytes()
}

// nupkgFile builds a NuGet package that holds its .nuspec alone.
func nupkgFile(id, version string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(id + ".nuspec")
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata>`+
		`<id>%s</id><version>%s</version><authors>A</authors><description>D</description></metadata></package>`, id, version)
	_ = zw.Close()
	return buf.Bytes()
}
