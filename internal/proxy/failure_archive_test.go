package proxy

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"hash/crc32"
	"net/http"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible"
	"github.com/guided-traffic/quader/internal/formats/apk"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/formats/cran"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	goformat "github.com/guided-traffic/quader/internal/formats/go"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/pub"
	"github.com/guided-traffic/quader/internal/formats/terraform"
	"github.com/guided-traffic/quader/internal/formats/vsx"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// file is one entry of a test archive.
type packed struct {
	name     string
	body     []byte
	declares int64 // the size a zip's header says, where it is more than the body's
}

// tarOf is a tar archive of the files.
func tarOf(t *testing.T, files ...packed) []byte {
	t.Helper()
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(f.body)
	}
	_ = tw.Close()
	return out.Bytes()
}

// tarGz is a gzip member with one tar archive of the files.
func tarGz(t *testing.T, files ...packed) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	_, _ = zw.Write(tarOf(t, files...))
	_ = zw.Close()
	return out.Bytes()
}

// zipOf is a zip archive of the files, deflated.
func zipOf(t *testing.T, files ...packed) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range files {
		var packing bytes.Buffer
		fw, _ := flate.NewWriter(&packing, flate.BestCompression)
		_, _ = fw.Write(f.body)
		_ = fw.Close()
		w, err := zw.CreateRaw(&zip.FileHeader{
			Name: f.name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(f.body),
			CompressedSize64: uint64(packing.Len()), UncompressedSize64: uint64(max(f.declares, int64(len(f.body)))),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(packing.Bytes())
	}
	_ = zw.Close()
	return out.Bytes()
}

// condaOf is kit-1.0-0.conda: a zip of its three stored members, whose info member is a Zstandard tar of the files.
func condaOf(t *testing.T, files ...packed) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, m := range []packed{
		{name: "metadata.json", body: []byte(`{"conda_pkg_format_version":2}`)},
		{name: "info-kit-1.0-0.tar.zst", body: enc.EncodeAll(tarOf(t, files...), nil)},
		{name: "pkg-kit-1.0-0.tar.zst", body: enc.EncodeAll(tarOf(t), nil)},
	} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(m.body)
	}
	_ = zw.Close()
	return out.Bytes()
}

// R-CUR-034, R-UI-299: an archive past the ratio Quader's readers take is Quader's refusal in every remote format that reads an archive
// as it is fetched, whatever code the format's answer to its client has: the class is bound, the bound is named, and no setting raises it.
// A new format adds one row. (Hex's own keys are its own test's, internal/formats/hex.) Unit tier, well under a second, an archive of a
// few kilobytes each.
func TestR_CUR_034_AnArchivePastTheRatioIsQuadersRefusalInEveryFormat(t *testing.T) {
	zeros := make([]byte, 1<<20)
	full := packed{name: "z.bin", body: zeros}
	for _, c := range []struct {
		name, path string
		format     formats.Format
		body       []byte
		limit      int64
	}{
		{"pub", "packages/kit/versions/1.0.0.tar.gz", pub.New(), tarGz(t, full), 100},
		{"a collection", "collections/acme/tools/acme-tools-1.0.0.tar.gz", ansible.New(), tarGz(t, full), 100},
		{"a role", "roles/16/1.0.0.tar.gz", ansible.New(), tarGz(t, full), 100},
		{"conda", "noarch/kit-1.0-0.conda", conda.New(), condaOf(t, packed{name: "info/index.json", body: zeros}), 100},
		{"cran", "src/contrib/kit_1.0.tar.gz", cran.New(), tarGz(t, packed{name: "kit/z.bin", body: zeros}), 100},
		{"an extension", "api/acme/kit/1.0.0/file/acme.kit-1.0.0.vsix", vsx.New(), zipOf(t, packed{name: "extension.vsixmanifest", body: zeros}, packed{name: "extension/package.json", body: zeros}), 100},
		{"go", "example.com/kit/@v/v1.0.0.zip", goformat.New(), zipOf(t, packed{name: "example.com/kit@v1.0.0/z.bin", body: zeros[:1], declares: 100 << 20}), 1032},
		{
			"a terraform provider", "mirror/registry.example.com/acme/kit/1.0.0/terraform-provider-kit_1.0.0_linux_amd64.zip",
			terraform.Format{},
			zipOf(t, packed{name: "terraform-provider-kit_v1.0.0", body: zeros}), 100,
		},
		{"nuget", "kit/1.0.0/kit.1.0.0.nupkg", nuget.New(), zipOf(t, packed{name: "kit.nuspec", body: zeros}), 100},
		{"alpine", "v3.25/main/x86_64/kit-1.0-r0.apk", apk.New(), tarGz(t, packed{name: ".PKGINFO", body: zeros}), 100},
	} {
		t.Run(c.name, func(t *testing.T) {
			if len(c.body) > 8<<10 {
				t.Errorf("an archive of %d bytes, want a few kilobytes", len(c.body))
			}
			srv := serve(t, http.StatusOK, "application/octet-stream", string(c.body))
			ctx := WithAttemptLog(context.Background())
			if err := fetchRecorded(ctx, t, srv.URL+"/file"); err != nil {
				t.Fatal(err)
			}
			adapter := c.format.Remote().(formats.FillInspector)
			ins, err := adapter.InspectFill(ctx, formats.RemoteContext{}, formats.Path{Path: c.path}, formattest.Spool(c.body))
			if err == nil {
				t.Fatalf("the archive is taken: %+v", ins)
			}
			got := Describe(ctx, err)
			if got.Class != remotecuration.ClassBound || got.Side != remotecuration.SideQuader || got.Step != remotecuration.StepParse ||
				got.Recourse(false) != remotecuration.RetryRepeats {
				t.Errorf("class %s side %s step %s recourse %s, want bound, quader, parse, repeats: %v", got.Class, got.Side, got.Step, got.Recourse(false), err)
			}
			if b := got.Bound; b == nil || b.Key != "archive_ratio" || b.Limit != c.limit || b.RaisedBy != errs.RaisedByNobody || b.Setting != "" {
				t.Errorf("bound %+v, want archive_ratio of %d that nobody raises: %v", b, c.limit, err)
			}
		})
	}
}
