package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/anchore/syft/syft"
)

// craftedDeb is a Debian package archive of 196 bytes whose member control.tar.gz declares a negative size: -1 made the first read of
// the member panic and -60 made Next seek back onto its own header in github.com/blakesmith/ar (GO-2026-6905), the reader Syft used
// before v1.58.0.
func craftedDeb(size string) []byte {
	header := func(name, size string) string {
		return fmt.Sprintf("%-16s%-12s%-6s%-6s%-8s%-10s`\n", name, "0", "0", "0", "100644", size)
	}
	return []byte("!<arch>\n" + header("debian-binary", "4") + "2.0\n" + header("control.tar.gz", size) + strings.Repeat("\x1f", 64))
}

// R-VULN-036: Syft's deb archive cataloger, which it selects for a directory, refuses both crafted archives with its reader's error.
// The cataloger recovers a panic into an unknown too, so the test asserts the reader's own message, not only that the run ends. Unit,
// about half a second, two files of 196 bytes.
func TestR_VULN_036_SyftsArchiveReaderRefusesACraftedDebianArchive(t *testing.T) {
	dir := t.TempDir()
	for _, size := range []string{"-1", "-60"} {
		if err := os.WriteFile(filepath.Join(dir, "crafted"+size+".deb"), craftedDeb(size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	src, err := syft.GetSource(ctx, dir, syft.DefaultGetSourceConfig().WithSources("dir"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	s, err := syft.CreateSBOM(ctx, src, syft.DefaultCreateSBOMConfig())
	if err != nil {
		t.Fatalf("the analysis of the directory failed: %v", err)
	}
	if n := s.Artifacts.Packages.PackageCount(); n != 0 {
		t.Errorf("the analysis lists %d packages of the crafted archives, want none", n)
	}
	refused := map[string]bool{}
	for c, errs := range s.Artifacts.Unknowns {
		for _, e := range errs {
			if strings.Contains(e, "deb-archive-cataloger") && strings.Contains(e, "invalid header: negative size") {
				refused[filepath.Base(c.RealPath)] = true
			}
		}
	}
	for _, size := range []string{"-1", "-60"} {
		if !refused["crafted"+size+".deb"] {
			t.Errorf("the archive of size %s is not refused by the reader's header check; unknowns: %v", size, s.Artifacts.Unknowns)
		}
	}
}

// R-VULN-036: an image whose layer holds the crafted archive, as a file, in a tar and in a zip, is analysed like the same image without
// it. Syft selects its deb archive cataloger for a directory or a file and never for an image: a .deb an image merely holds is no
// installed package, and a finding of it would name a package the image does not run. Unit, about half a second, one layer of 4 KB.
func TestR_VULN_036_ACraftedDebianArchiveInAnImageIsNotReadByTheAnalysis(t *testing.T) {
	deb := craftedDeb("-1")
	files := map[string][]byte{
		"etc/os-release":                               []byte("NAME=\"Debian GNU/Linux\"\nID=debian\nVERSION_ID=\"12\"\n"),
		"var/lib/dpkg/status":                          []byte("Package: zlib1g\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1:1.2.13.dfsg-1\n\n"),
		"var/cache/apt/archives/crafted_1.0_amd64.deb": deb,
		"opt/bundle.tar":                               tarOf(t, map[string][]byte{"crafted.deb": deb}),
		"opt/bundle.zip":                               zipOf(t, "crafted.deb", deb),
	}
	s, err := analyse(context.Background(), writeLayout(t, tarOf(t, files)))
	if err != nil {
		t.Fatalf("the analysis of the image failed: %v", err)
	}
	var names []string
	for _, p := range s.Artifacts.Packages.Sorted() {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "zlib1g" {
		t.Errorf("the analysis lists %v, want the one installed package zlib1g", names)
	}
	for c, u := range s.Artifacts.Unknowns {
		if strings.Contains(c.RealPath, ".deb") || strings.Contains(c.RealPath, "bundle") {
			t.Errorf("the analysis read the crafted archive at %s: %v", c.RealPath, u)
		}
	}
	cfg, err := json.Marshal(s.Descriptor.Configuration)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cfg, []byte("dpkg-db-cataloger")) {
		t.Fatalf("the analysis names no catalogers in its configuration, so the check below proves nothing: %.300s", cfg)
	}
	if bytes.Contains(cfg, []byte("deb-archive-cataloger")) {
		t.Error("Syft selects its deb archive cataloger for an image: archives the image merely holds are listed as its packages")
	}
}

func tarOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, name := range names {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(files[name])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipOf(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err == nil {
		_, err = w.Write(content)
	}
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// writeLayout writes the OCI layout of an image of one uncompressed layer, as the scanner hands it to the analysis.
func writeLayout(t *testing.T, layer []byte) string {
	t.Helper()
	digest := func(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
	cfg := []byte(fmt.Sprintf(`{"architecture":"amd64","os":"linux","rootfs":{"type":"layers","diff_ids":[%q]}}`, digest(layer)))
	manifest := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json",`+
		`"config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},`+
		`"layers":[{"mediaType":"application/vnd.oci.image.layer.v1.tar","digest":%q,"size":%d}]}`,
		digest(cfg), len(cfg), digest(layer), len(layer)))
	index := []byte(fmt.Sprintf(`{"schemaVersion":2,"manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":%q,"size":%d}]}`,
		digest(manifest), len(manifest)))
	dir := t.TempDir()
	blobs := filepath.Join(dir, "blobs", "sha256")
	if err := os.MkdirAll(blobs, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{cfg, manifest, layer} {
		if err := os.WriteFile(filepath.Join(blobs, digest(b)[len("sha256:"):]), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, b := range map[string][]byte{"oci-layout": []byte(`{"imageLayoutVersion":"1.0.0"}`), "index.json": index} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
