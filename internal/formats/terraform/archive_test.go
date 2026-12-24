package terraform

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// memSource serves bytes as the spool of an upload.
type memSource []byte

func (b memSource) Size() int64                    { return int64(len(b)) }
func (b memSource) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(b)), nil }
func (b memSource) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(b), nil }

// zipOf writes a zip archive with Go's writer, for the names the real zip does not write (it strips "../" and a leading "/").
func zipOf(names ...string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte("output \"x\" {\n  value = 1\n}\n"))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// tarGzOf writes a gzip-compressed tar archive with Go's writer.
func tarGzOf(entries ...tar.Header) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, h := range entries {
		body := []byte("output \"x\" {\n  value = 1\n}\n")
		if h.Typeflag == tar.TypeReg || h.Typeflag == 0 {
			h.Size = int64(len(body))
		}
		h.Mode = 0o644
		_ = tw.WriteHeader(&h)
		if h.Size > 0 {
			_, _ = tw.Write(body)
		}
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// linkRemedy ends the refusal of an upload that holds a symbolic link (Q-TF-122).
const linkRemedy = `" is a symbolic link. Terraform and OpenTofu create no link when they unpack an archive. Pack the files the links name (tar -h; zip without -y).`

// TestR_TF_004_AModuleArchive: the archives the real tar and zip made of a module that terraform validate accepts are read as their
// type, and every crafted archive is refused with 422 terraform_invalid_archive naming its rule, or 413 for a bound (R-TF-004, Q-TF-6).
func TestR_TF_004_AModuleArchive(t *testing.T) {
	ctx := context.Background()
	lim := Format{}.Descriptor().Limits
	for file, typ := range map[string]string{"module.tar.gz": ArchiveTarGz, "module.zip": ArchiveZip, "module-v2.tar.gz": ArchiveTarGz} {
		if got, _, err := readArchive(ctx, memSource(fixture(file)), lim); err != nil || got != typ {
			t.Errorf("%s: %q, %v; want %q", file, got, err, typ)
		}
	}
	for _, c := range []struct {
		name string
		body []byte
		rule string
	}{
		{"traversal (tar)", fixture("traversal.tar.gz"), "leaves the archive"},
		{"absolute name (tar)", fixture("absolute.tar.gz"), "absolute name"},
		{"symbolic link (tar)", fixture("symlink.tar.gz"), linkRemedy},
		{"hard link (tar)", fixture("hardlink.tar.gz"), "is a hard link"},
		{"symbolic link (zip)", fixture("symlink.zip"), linkRemedy},
		{"no configuration at the root (tar)", fixture("no-root-config.tar.gz"), "no configuration file at its root"},
		{"no configuration at the root (zip)", fixture("no-root-config.zip"), "no configuration file at its root"},
		{"traversal (zip)", zipOf("main.tf", "../evil.tf"), "leaves the archive"},
		{"absolute name (zip)", zipOf("main.tf", "/etc/evil.tf"), "absolute name"},
		{"a backslash (zip)", zipOf("main.tf", `sub\evil.tf`), "backslash"},
		{"a drive (zip)", zipOf("main.tf", "C:/evil.tf"), "drive"},
		{"a device (tar)", tarGzOf(tar.Header{Name: "main.tf"}, tar.Header{Name: "dev", Typeflag: tar.TypeChar}), ""},
		{"a configuration file named only by its suffix", zipOf(".tf"), "no configuration file at its root"},
		{"not an archive", []byte("module \"x\" {}\n"), "neither a zip archive"},
		{"an empty body", nil, "neither a zip archive"},
		{"a truncated gzip stream", fixture("module.tar.gz")[:40], ""},
	} {
		_, _, err := readArchive(ctx, memSource(c.body), lim)
		e, ok := errs.As(err)
		if !ok || e.Kind != errs.Unprocessable || e.Code != CodeInvalidArchive || !strings.Contains(e.Detail, c.rule) {
			t.Errorf("%s: %v, want 422 %s naming %q", c.name, err, CodeInvalidArchive, c.rule)
		}
	}
	small := untrusted.Limits{Entries: 2}
	if _, _, err := readArchive(ctx, memSource(zipOf("a.tf", "b.tf", "c.tf")), small); !untrusted.IsTooLarge(err) {
		t.Errorf("three entries against a bound of two: %v, want 413", err)
	}
	if _, _, err := readArchive(ctx, memSource(tarGzOf(tar.Header{Name: "a.tf"}, tar.Header{Name: "b.tf"}, tar.Header{Name: "c.tf"})), small); !untrusted.IsTooLarge(err) {
		t.Errorf("three tar entries against a bound of two: %v, want 413", err)
	}
}

// TestR_TF_004_EntryNames: the rules of a name, one per row.
func TestR_TF_004_EntryNames(t *testing.T) {
	for _, c := range []struct {
		raw  string
		dir  bool
		want string
		ok   bool
	}{
		{"main.tf", false, "main.tf", true},
		{"./main.tf", false, "main.tf", true},
		{"./", true, "", true},
		{"modules/sub/", true, "modules/sub", true},
		{"a//b.tf", false, "", false},
		{"a/./b.tf", false, "", false},
		{"a/../b.tf", false, "", false},
		{"..", true, "", false},
		{"/main.tf", false, "", false},
		{"a\x01.tf", false, "", false},
		{"", false, "", false},
	} {
		got, err := entryName(c.raw, c.dir)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("entryName(%q, %v) = %q, %v; want %q, ok %v", c.raw, c.dir, got, err, c.want, c.ok)
		}
	}
}
