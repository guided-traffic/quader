package terraform

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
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
	mem.documents[LocationPath(moduleUpstreamPkg, moduleGitHub)] = locationDoc("github.com/acme/terraform-aws-network?ref=" + moduleCommit)
	ins, err := (remoteAdapter{}).InspectFill(context.Background(), fillContext(remote), path, formattest.Spool(archive))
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

// TestR_TF_022_TheViewsOfAPublishAndOfASubdirectorysModule: a publish keeps the views of its archive, the submodule's and the example's
// README of module-nested, which bsdtar made; the details name them under metadata.moduleDocs, wiki content, without their text, and
// ModuleView reads one with its text; the root's inputs and outputs stand in metadata.moduleDocs.interface and a view's are read with it
// (Q-TF-90). A remote's module of a subdirectory takes its README and its views from the subdirectory its stored
// download answer names, not the repository's root (H-3632 closed, Q-TF-89); one whose stored answer is gone when the archive is checked
// is stored without them rather than with the repository's. Unit, milliseconds, archives under 1 KiB.
func TestR_TF_022_TheViewsOfAPublishAndOfASubdirectorysModule(t *testing.T) {
	ctx := context.Background()
	o := hostOptions()
	mem := o.Data.(*memStore)
	h := formattest.NewHost(Format{}, o)
	if r, err := put(h, "upload/modules/acme/network/aws/1.0.0", fixture("module-nested.tar.gz")); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("publish: %v %d %s", err, r.Code, r.Body.String())
	}
	var row rows.Version
	for _, v := range mem.versions {
		row = v
	}
	vs := []formats.ViewVersion{{ID: 7, Repo: formats.RepoRef{ID: row.RepoID}, Package: row.Name, Version: row.Version}}
	d, err := viewAdapter{}.Describe(ctx, h, vs, formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(d[7].Metadata["moduleDocs"])
	if want := `{"views":[{"path":"examples/basic","kind":"example","name":"basic","readme":true},` +
		`{"path":"modules/vpc","kind":"module","name":"vpc","readme":true}],` +
		`"interface":{"inputs":[{"name":"cidr","type":"string","nullable":true}],"outputs":[{"name":"vpc_id"}]}}`; string(got) != want || !slices.Contains(d[7].WikiMetadata, "moduleDocs") {
		t.Errorf("metadata.moduleDocs: %s (wiki %v), want %s", got, d[7].WikiMetadata, want)
	}
	if mv, found, err := mem.ModuleView(ctx, row.RepoID, row.Name, row.Version, "modules/vpc"); err != nil || !found ||
		mv.Readme != (rows.Readme{File: "README.md", Text: "# vpc\n\nThe submodule of the VPC.\n"}) || mv.Interface == nil ||
		len(mv.Interface.Inputs) != 1 || len(mv.Interface.Outputs) != 1 || mv.Interface.Outputs[0].Name != "id" {
		t.Errorf("the view modules/vpc: %+v %v %v", mv, found, err)
	}

	top := "terraform-aws-network-" + moduleCommit + "/"
	archive, err := stripped(tarGzRaw(
		tar.Header{Name: top, Typeflag: tar.TypeDir, Mode: 0o775},
		tar.Header{Name: top + "README.md", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "main.tf", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "modules/vpc/README.md", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "modules/vpc/main.tf", Typeflag: tar.TypeReg, Mode: 0o664},
		tar.Header{Name: top + "modules/vpc/examples/basic/README.md", Typeflag: tar.TypeReg, Mode: 0o664},
	))
	if err != nil {
		t.Fatal(err)
	}
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
	for _, c := range []struct {
		name     string
		location string
		readme   rows.Readme
		views    []rows.ModuleView
	}{
		{
			"a subdirectory's module", "git::https://github.com/acme/terraform-aws-network.git//modules/vpc?ref=" + moduleCommit,
			rows.Readme{File: "README.md", Text: "# " + top + "modules/vpc/README.md\n"},
			[]rows.ModuleView{{Path: "examples/basic", Readme: rows.Readme{File: "README.md"}}},
		},
		{"no stored download answer", "", rows.Readme{}, nil},
	} {
		o := hostOptions()
		mem := o.Data.(*memStore)
		remote := moduleRemoteHost(moduleUpstream(), func(ho *formattest.HostOptions) { ho.Data = mem })
		if c.location != "" {
			mem.documents[LocationPath(moduleUpstreamPkg, moduleGitHub)] = locationDoc(c.location)
		}
		ins, err := (remoteAdapter{}).InspectFill(ctx, fillContext(remote), path, formattest.Spool(archive))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if _, err := remote.Fill(ctx, path, "application/gzip", archive, ins); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		has, rd := readmeOf(t, remote, mem, moduleGitHub)
		views := mem.versions[memKey(remote.Ref().ID, moduleUpstreamPkg, moduleGitHub)].Views
		for i := range views {
			views[i].Readme.Text, views[i].Interface = "", nil
		}
		if has != (c.readme.File != "") || rd != c.readme || !slices.Equal(views, c.views) {
			t.Errorf("%s: has %v, %+v, views %+v; want %+v, %+v", c.name, has, rd, views, c.readme, c.views)
		}
	}
}
