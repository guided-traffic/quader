package pypistub

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

// The projects of the e2e set pypi (formats/pypi.md R-PYPI-025) that cmd/pypistub serves: one wheel each, with its core metadata, generated
// in code, so a test reads the bytes and digests the cluster's stub serves from [Corpus] in its own process.
const (
	// ProjectUV is the project uv installs through the virtual repository over the remote (its .metadata before the wheel).
	ProjectUV = "quader-e2e-uv"
	// ProjectPip is the project pip installs with --require-hashes from the remote.
	ProjectPip = "quader-e2e-pip"
	// CorpusVersion is the version of every project of the corpus.
	CorpusVersion = "1.0.0"
)

// fixedTime is the time of every entry of a generated archive: the same bytes in every process.
var fixedTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Corpus is the projects of the e2e set by name, one wheel of [CorpusVersion] each, the same in every process.
func Corpus() map[string][]File {
	out := map[string][]File{}
	for _, p := range []string{ProjectUV, ProjectPip} {
		out[p] = []File{Wheel(p, CorpusVersion, "SOURCE = \"pypistub\"\n")}
	}
	return out
}

// Module is the import name of a project: its name with "-" and "." as "_".
func Module(project string) string { return strings.NewReplacer("-", "_", ".", "_").Replace(project) }

// coreMetadata is a project's METADATA and PKG-INFO.
func coreMetadata(project, version string) []byte {
	return fmt.Appendf(nil, "Metadata-Version: 2.1\nName: %s\nVersion: %s\nSummary: A test package of the PyPI e2e set\n", project, version)
}

// Wheel builds a pure-Python wheel of a project: <module>/__init__.py holding body, and the dist-info's METADATA, WHEEL and RECORD, every
// entry at the same fixed time. The file's core metadata is its METADATA.
func Wheel(project, version, body string) File {
	mod := Module(project)
	info := mod + "-" + version + ".dist-info/"
	meta := coreMetadata(project, version)
	entries := []struct {
		name string
		body []byte
	}{
		{mod + "/__init__.py", []byte(body)},
		{info + "METADATA", meta},
		{info + "WHEEL", []byte("Wheel-Version: 1.0\nGenerator: pypistub\nRoot-Is-Purelib: true\nTag: py3-none-any\n")},
	}
	var record bytes.Buffer
	for _, e := range entries {
		sum := sha256.Sum256(e.body)
		fmt.Fprintf(&record, "%s,sha256=%s,%d\n", e.name, base64.RawURLEncoding.EncodeToString(sum[:]), len(e.body))
	}
	fmt.Fprintf(&record, "%sRECORD,,\n", info)
	entries = append(entries, struct {
		name string
		body []byte
	}{info + "RECORD", record.Bytes()})
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: fixedTime})
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(e.body); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return File{Name: mod + "-" + version + "-py3-none-any.whl", Body: buf.Bytes(), CoreMetadata: meta}
}

// Sdist builds a project's source distribution: <module>-<version>/PKG-INFO, pyproject.toml and <module>/__init__.py holding body, every
// entry at the same fixed time.
func Sdist(project, version, body string) File {
	mod := Module(project)
	root := mod + "-" + version + "/"
	entries := []struct {
		name string
		body []byte
	}{
		{root + "PKG-INFO", coreMetadata(project, version)},
		{root + "pyproject.toml", fmt.Appendf(nil, "[project]\nname = %q\nversion = %q\n", project, version)},
		{root + mod + "/__init__.py", []byte(body)},
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), ModTime: fixedTime, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}
		if err := tw.WriteHeader(h); err != nil {
			panic(err)
		}
		if _, err := tw.Write(e.body); err != nil {
			panic(err)
		}
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := gz.Close(); err != nil {
		panic(err)
	}
	return File{Name: mod + "-" + version + ".tar.gz", Body: buf.Bytes()}
}
