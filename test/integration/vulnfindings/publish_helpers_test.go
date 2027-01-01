//go:build integration

package vulnfindings

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // dist.shasum is a SHA-1
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"strings"
	"testing"
)

// pkg describes a publish request of one npm package version.
type pkg struct {
	Name    string
	Version string
}

// tarballOf builds a package tarball: package/package.json first.
func tarballOf(t testing.TB, p pkg) []byte {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"name": p.Name, "version": p.Version})
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range []struct{ name, content string }{{"package.json", string(raw)}, {"README.md", "# " + p.Name + "\n"}} {
		if err := tw.WriteHeader(&tar.Header{Name: "package/" + f.name, Mode: 0o644, Size: int64(len(f.content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(f.content))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// body builds the request body the way libnpmpublish does.
func body(t testing.TB, p pkg) []byte {
	t.Helper()
	tgz := tarballOf(t, p)
	s512 := sha512.Sum512(tgz)
	s1 := sha1.Sum(tgz) //nolint:gosec // see the import
	integrity, shasum := "sha512-"+base64.StdEncoding.EncodeToString(s512[:]), hex.EncodeToString(s1[:])
	base := p.Name
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	file := fmt.Sprintf("%s-%s.tgz", p.Name, p.Version)
	m := map[string]any{
		"name": p.Name, "version": p.Version, "_id": p.Name + "@" + p.Version,
		"dist": map[string]any{"integrity": integrity, "shasum": shasum, "tarball": "http://x/" + p.Name + "/-/" + base + "-" + p.Version + ".tgz"},
	}
	att := map[string]any{
		file: map[string]any{"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz)},
	}
	doc := map[string]any{
		"_id": p.Name, "name": p.Name, "dist-tags": map[string]string{"latest": p.Version},
		"versions": map[string]any{p.Version: m}, "access": nil, "_attachments": att,
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// uploadWheel uploads a small wheel of the project's version as Twine does; build is its build tag with the dash before it, "" for none.
func (e *env) uploadWheel(repo, name, version, build string) {
	e.t.Helper()
	escaped := strings.ReplaceAll(name, "-", "_")
	info := escaped + "-" + version + ".dist-info/"
	var whl bytes.Buffer
	z := zip.NewWriter(&whl)
	for _, f := range [][2]string{
		{info + "METADATA", "Metadata-Version: 2.1\nName: " + name + "\nVersion: " + version + "\n"},
		{info + "WHEEL", "Wheel-Version: 1.0\nRoot-Is-Purelib: true\nTag: py3-none-any\n"},
		{escaped + "/__init__.py", "build = '" + build + "'\n"},
	} {
		w, err := z.Create(f[0])
		if err != nil {
			e.t.Fatal(err)
		}
		_, _ = w.Write([]byte(f[1]))
	}
	if err := z.Close(); err != nil {
		e.t.Fatal(err)
	}
	sum := sha256.Sum256(whl.Bytes())
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for _, kv := range [][2]string{
		{":action", "file_upload"},
		{"protocol_version", "1"},
		{"metadata_version", "2.1"},
		{"name", name},
		{"version", version},
		{"filetype", "bdist_wheel"},
		{"pyversion", "py3"},
		{"sha256_digest", hex.EncodeToString(sum[:])},
	} {
		if err := w.WriteField(kv[0], kv[1]); err != nil {
			e.t.Fatal(err)
		}
	}
	file := escaped + "-" + version + build + "-py3-none-any.whl"
	p, err := w.CreateFormFile("content", file)
	if err != nil {
		e.t.Fatal(err)
	}
	_, _ = p.Write(whl.Bytes())
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	if a := e.st.Do(e.rep, "POST", "/api/pypi/it/"+repo+"/", e.adm, form.Bytes(), "Content-Type", w.FormDataContentType()); a.Status != 200 {
		e.t.Fatalf("upload %s to %s: %d %s", file, repo, a.Status, a.Body)
	}
}

// pubPath is the request path of a publish: a scoped name is written the way npm writes it, the slash as %2f.
func pubPath(repo, name string) string {
	return "/api/npm/it/" + repo + "/" + strings.ReplaceAll(name, "/", "%2f")
}
