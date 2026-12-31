// Package condatest builds conda package files for the format's tests, its integration tests and its e2e set (formats/conda.md
// R-CONDA-004, R-CONDA-025): a .conda of a few hundred bytes, written as conda-package-handling writes one (a zip of metadata.json,
// pkg-<stem>.tar.zst and info-<stem>.tar.zst, each stored), with info/index.json, info/run_exports.json and info/about.json, and
// info/paths.json where a client installs it. Nothing of the product imports it.
package condatest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Spec is what a built package declares.
type Spec struct {
	Name, Version, Build string
	BuildNumber          int64
	// Subdir is the subdir index.json names; "" is noarch.
	Subdir string
	// Noarch is index.json's noarch, "" for none; a package in noarch without one is generic.
	Noarch string
	// Depends are index.json's depends.
	Depends []string
	// About is info/about.json; "" stands for a summary naming the package.
	About string
	// Data is the content of the package's file share/<name>/data.txt; "" stands for a line naming the package.
	Data string
	// Files are further files of the package, its link scripts, each content by its path.
	Files map[string]string
	// Paths writes info/paths.json, which lists the package's files as conda-build does: rattler (pixi) links no package without it, conda links
	// none of its files [V-run, formats/conda.md R-CONDA-025].
	Paths bool
}

// Package is the .conda of name, version and build in subdir (500 to 900 bytes).
func Package(name, version, build, subdir string) []byte {
	return Build(Spec{Name: name, Version: version, Build: build, Subdir: subdir})
}

// FileName is the file name of s's .conda.
func FileName(s Spec) string { return s.Name + "-" + s.Version + "-" + s.Build + ".conda" }

// Build writes the .conda of s. It is deterministic: the same spec gives the same bytes.
func Build(s Spec) []byte {
	if s.Subdir == "" {
		s.Subdir = "noarch"
	}
	if s.Subdir == "noarch" && s.Noarch == "" {
		s.Noarch = "generic"
	}
	if s.Data == "" {
		s.Data = s.Name + " " + s.Version + " " + s.Build + "\n"
	}
	if s.About == "" {
		s.About = `{"summary":"` + s.Name + ` for the tests."}`
	}
	ix := map[string]any{
		"name": s.Name, "version": s.Version, "build": s.Build, "build_number": s.BuildNumber, "subdir": s.Subdir,
		"depends": append([]string{}, s.Depends...), "license": "MIT", "timestamp": 1765900800000,
	}
	if s.Noarch != "" {
		ix["noarch"] = s.Noarch
	}
	index, _ := json.Marshal(ix)
	stem := s.Name + "-" + s.Version + "-" + s.Build
	payload := []file{{"share/" + s.Name + "/data.txt", []byte(s.Data)}}
	for _, p := range slices.Sorted(maps.Keys(s.Files)) {
		payload = append(payload, file{p, []byte(s.Files[p])})
	}
	infos := []file{
		{"info/index.json", index},
		{"info/run_exports.json", []byte(`{"weak":["` + s.Name + ` >=` + s.Version + `"]}`)},
		{"info/about.json", []byte(s.About)},
	}
	if s.Paths {
		infos = append(infos, file{"info/paths.json", pathsJSON(payload)})
	}
	info := tarZst(infos...)
	pkg := tarZst(payload...)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range []file{
		{"metadata.json", []byte(`{"conda_pkg_format_version": 2}`)},
		{"pkg-" + stem + ".tar.zst", pkg},
		{"info-" + stem + ".tar.zst", info},
	} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Store, Modified: epoch})
		if err != nil {
			panic(err)
		}
		_, _ = w.Write(m.body)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// pathsJSON is info/paths.json of a package of the files, in conda-build's form (paths_version 1).
func pathsJSON(files []file) []byte {
	var paths []map[string]any
	for _, f := range files {
		sum := sha256.Sum256(f.body)
		paths = append(paths, map[string]any{
			"_path": f.name, "path_type": "hardlink", "sha256": hex.EncodeToString(sum[:]), "size_in_bytes": len(f.body),
		})
	}
	doc, _ := json.Marshal(map[string]any{"paths": paths, "paths_version": 1})
	return doc
}

// epoch is the time of every entry, so that a spec gives the same bytes on every run.
var epoch = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

type file struct {
	name string
	body []byte
}

func tarZst(files ...file) []byte {
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf, zstd.WithEncoderConcurrency(1))
	if err != nil {
		panic(err)
	}
	tw := tar.NewWriter(zw)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg, ModTime: epoch}
		if err := tw.WriteHeader(h); err != nil {
			panic(err)
		}
		_, _ = tw.Write(f.body)
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
