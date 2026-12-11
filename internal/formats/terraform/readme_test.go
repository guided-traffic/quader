package terraform

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// readmeOf is what the package screens read of a stored module version: whether it has a README with its details, and its text with
// the README (R-TF-022).
func readmeOf(t *testing.T, h *formattest.Host, mem *memStore, ver string) (bool, rows.Readme) {
	t.Helper()
	var row rows.Version
	for _, v := range mem.versions {
		if v.Name == moduleUpstreamPkg && v.Version == ver {
			row = v
		}
	}
	if row.Name == "" {
		t.Fatalf("no row of %s", ver)
	}
	vs := []formats.ViewVersion{{ID: 7, Repo: formats.RepoRef{ID: row.RepoID}, Package: row.Name, Version: ver}}
	details, err := viewAdapter{}.Describe(context.Background(), h, vs, formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	if details[7].Readme != "" {
		t.Errorf("%s: the details carry the README's text", ver)
	}
	full, err := viewAdapter{}.Describe(context.Background(), h, vs, formats.ViewDetails|formats.ViewReadme, nil)
	if err != nil {
		t.Fatal(err)
	}
	return details[7].HasReadme, rows.Readme{File: full[7].ReadmeFile, Text: full[7].Readme}
}

// damagedReadmeZip is a module zip whose README.md fails its CRC: the names and sizes pass the publish's checks, the README's bytes do
// not read.
func damagedReadmeZip() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range []struct{ name, body string }{{"main.tf", "output \"x\" {\n  value = 1\n}\n"}, {"README.md", "# a damaged README\n"}} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Store})
		if err != nil {
			panic(err)
		}
		_, _ = w.Write([]byte(f.body))
	}
	_ = zw.Close()
	return bytes.Replace(buf.Bytes(), []byte("# a damaged"), []byte("# A damaged"), 1)
}

// TestR_TF_022_APublishAndAFillStoreTheModulesReadme: a module's publish keeps the README at the archive's root with the version, of a
// tar.gz and of a zip archive that bsdtar and Info-ZIP made, the root's and not a submodule's; the details say that it has one and the
// README read returns it, file name and text. An archive without a README, and a zip whose README cannot be read, are published without
// one. A remote's GitHub archive is stored without its top directory, and the README that was directly below it is the module's
// (R-TF-022, R-TF-004, R-TF-017). Unit, milliseconds, archives of under 2 KB.
func TestR_TF_022_APublishAndAFillStoreTheModulesReadme(t *testing.T) {
	o := hostOptions()
	mem := o.Data.(*memStore)
	h := formattest.NewHost(Format{}, o)
	for ver, archive := range map[string][]byte{
		"1.0.0": fixture("module-nested.tar.gz"), "1.1.0": fixture("module-nested.zip"), "1.2.0": fixture("module-v2.tar.gz"),
		"1.3.0": damagedReadmeZip(),
	} {
		if r, err := put(h, "upload/modules/acme/network/aws/"+ver, archive); err != nil || r.Code != http.StatusCreated {
			t.Fatalf("publish %s: %v %d %s", ver, err, r.Code, r.Body.String())
		}
	}
	for _, ver := range []string{"1.0.0", "1.1.0"} {
		has, rd := readmeOf(t, h, mem, ver)
		if !has || rd.File != "README.md" || len(rd.Text) != 410 || !strings.HasPrefix(rd.Text, "# network\n\nThe network of an AWS account") {
			t.Errorf("%s: has %v, %s of %d bytes: %.40q", ver, has, rd.File, len(rd.Text), rd.Text)
		}
	}
	for _, ver := range []string{"1.2.0", "1.3.0"} {
		if has, rd := readmeOf(t, h, mem, ver); has || rd != (rows.Readme{}) {
			t.Errorf("%s: has %v, %+v; want none", ver, has, rd)
		}
	}

	o = hostOptions()
	mem = o.Data.(*memStore)
	remote := moduleRemoteHost(moduleUpstream(), func(ho *formattest.HostOptions) { ho.Data = mem })
	top := "terraform-aws-network-" + moduleCommit + "/"
	archive, err := stripped(tarGzRaw(
		tar.Header{Name: top, Typeflag: tar.TypeDir, Mode: 0o775},
		tar.Header{Name: top + "modules/vpc/README.md", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "main.tf", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "README.md", Typeflag: tar.TypeReg, Mode: 0o664},
	))
	if err != nil {
		t.Fatal(err)
	}
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	ins, err := (remoteAdapter{}).InspectFill(context.Background(), formats.RemoteContext{}, path, formattest.Spool(archive))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Fill(context.Background(), path, "application/gzip", archive, ins); err != nil {
		t.Fatal(err)
	}
	// tarGzRaw writes each file's name as its body: the README read is the one directly below GitHub's top directory.
	if has, rd := readmeOf(t, remote, mem, moduleGitHub); !has || rd.File != "README.md" || rd.Text != "# "+top+"README.md\n" {
		t.Errorf("a remote's module: has %v, %+v", has, rd)
	}
}
