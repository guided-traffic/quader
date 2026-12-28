package apk

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

const testDir = "v3.25/main/x86_64"

func newHost(t *testing.T) *formattest.Host {
	t.Helper()
	return formattest.NewHost(New(), hostOptions())
}

// mustPut sends an upload and holds its status and, for a refusal, its code.
func mustPut(t *testing.T, h *formattest.Host, p string, body []byte, status int, code string) *formattest.Response {
	t.Helper()
	r, err := put(h, p, body)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != status {
		t.Fatalf("PUT %s = %d %s; want %d", p, r.Code, r.Body.String(), status)
	}
	if code != "" {
		var pr struct{ Code string }
		if err := json.Unmarshal(r.Body.Bytes(), &pr); err != nil || pr.Code != code {
			t.Fatalf("PUT %s answers %s; want the code %s", p, r.Body.String(), code)
		}
	}
	return r
}

// TestR_ARCH_028_WhatAPackageSaysOfItselfIsStorable: the descriptive facts of a package lose what the database refuses where the package is
// read, so the row, the properties and the page hold one text, and a relation that is no text refuses the package by its name, since a
// changed one would name another package. Unit, packages of 600 bytes, microseconds.
func TestR_ARCH_028_WhatAPackageSaysOfItselfIsStorable(t *testing.T) {
	read := func(lines ...string) (*incoming, error) {
		pkg := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Origin: "f\xe9", Info: lines})
		return readPackage(bytes.NewReader(pkg), New().Descriptor().Limits, nil)
	}
	in, err := read("maintainer = Ren\xe9 <r@example.com>", "commit = a\x00b", "depend = musl")
	if err != nil || in.info.Maintainer != "Ren\uFFFD <r@example.com>" || in.info.Commit != "a\uFFFDb" || in.info.Origin != "f\uFFFD" {
		t.Fatalf("%+v, %v", in, err)
	}
	for _, line := range []string{"depend = caf\xe9", "depend = musl>=1.\xe9", "provides = so:\xe9", "install_if = \xe9", "replaces = \xe9"} {
		_, err := read(line)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeAPKPackageInvalid || !strings.Contains(e.Detail, `\xe9`) {
			t.Errorf("%q: %v", line, err)
		}
	}
}

// TestR_APK_013_AnUploadStoresThePackage holds the publish of R-APK-013 to its answer, its row and its properties, and a second upload of
// the same bytes to 200 without a change. Milliseconds; a package of about 575 bytes.
func TestR_APK_013_AnUploadStoresThePackage(t *testing.T) {
	h := newHost(t)
	pkg := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Origin: "foo", Depends: []string{"so:libc.musl-x86_64.so.1"}})
	p := testDir + "/libfoo-1.0-r0.apk"
	r := mustPut(t, h, p, pkg, http.StatusCreated, "")
	var a Answer
	if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if a.Path != p || a.Name != "libfoo" || a.Version != "1.0-r0" || a.Arch != "x86_64" || a.Format != rows.FormatV2 ||
		len(a.Checksum) != 30 || len(a.SHA256) != 64 {
		t.Errorf("the answer is %+v", a)
	}
	tw := twinOf(h)
	if len(tw.rows) != 1 || len(tw.published) != 1 {
		t.Fatalf("the twin holds %d rows and %d events; want one each", len(tw.rows), len(tw.published))
	}
	var row rows.Package
	for _, row = range tw.rows {
	}
	if row.Path != p || row.Dir != testDir || row.Arch != "x86_64" || row.PackageArch != "x86_64" || row.Origin != "foo" ||
		len(row.Depends) != 1 || row.Depends[0] != "so:libc.musl-x86_64.so.1" || row.State != rows.StateLive || len(row.DataHash) != 32 {
		t.Errorf("the row is %+v", row)
	}
	want := map[string]string{"apk.name": "libfoo", "apk.version": "1.0-r0", "apk.arch": "x86_64", "apk.path": "v3.25/main", "apk.origin": "foo"}
	if got := h.ItemProperties(row.ItemID); !maps.Equal(got, want) {
		t.Errorf("the properties are %v; want %v", got, want)
	}
	mustPut(t, h, p, pkg, http.StatusOK, "")
	if len(tw.rows) != 1 || len(tw.published) != 1 {
		t.Errorf("a repeat wrote: %d rows, %d events", len(tw.rows), len(tw.published))
	}
	if r := must(get(h, p)); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), pkg) || r.Header().Get("Content-Type") != MediaType {
		t.Errorf("GET %s = %d %q", p, r.Code, r.Header().Get("Content-Type"))
	}
}

func must(r *formattest.Response, err error) *formattest.Response {
	if err != nil {
		panic(err)
	}
	return r
}

// TestR_APK_013_RefusedUploadsStoreNothing holds the refusals of R-APK-013 and Q-APK-10: a file name that is not the package's, another
// architecture, a datahash that does not match, a file that is no package, other bytes of a stored name and version, and one in the
// trash. Milliseconds; packages of about 575 bytes.
func TestR_APK_013_RefusedUploadsStoreNothing(t *testing.T) {
	h := newHost(t)
	foo := apktest.Package("libfoo", "1.0-r0", "x86_64")
	for _, c := range []struct {
		name, path string
		body       []byte
		status     int
		code       string
	}{
		{"another name", testDir + "/libbar-1.0-r0.apk", foo, http.StatusUnprocessableEntity, errs.CodeAPKNameMismatch},
		{"another version", testDir + "/libfoo-1.0-r1.apk", foo, http.StatusUnprocessableEntity, errs.CodeAPKNameMismatch},
		{"a file name without a version", testDir + "/libfoo.apk", foo, http.StatusUnprocessableEntity, errs.CodeAPKNameMismatch},
		{"another architecture", "v3.25/main/aarch64/libfoo-1.0-r0.apk", foo, http.StatusUnprocessableEntity, errs.CodeAPKArchMismatch},
		{
			"a datahash that does not match", testDir + "/libfoo-1.0-r0.apk",
			apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", DataHash: "00" + string(bytes.Repeat([]byte("ab"), 31))}),
			http.StatusUnprocessableEntity, errs.CodeAPKPackageInvalid,
		},
		{"no package", testDir + "/libfoo-1.0-r0.apk", []byte("not a package at all"), http.StatusUnprocessableEntity, errs.CodeAPKPackageInvalid},
	} {
		t.Run(c.name, func(t *testing.T) { mustPut(t, h, c.path, c.body, c.status, c.code) })
	}
	if n := len(h.LiveItems("")); n != 0 || len(twinOf(h).rows) != 0 {
		t.Fatalf("refused uploads stored %d items and %d rows", n, len(twinOf(h).rows))
	}
	p := testDir + "/libfoo-1.0-r0.apk"
	mustPut(t, h, p, foo, http.StatusCreated, "")
	other := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Data: "other bytes\n"})
	mustPut(t, h, p, other, http.StatusConflict, errs.CodeAPKPackageExists)
	ctx := context.Background()
	if err := h.Remove(ctx, nil, "trash", p); err != nil {
		t.Fatal(err)
	}
	mustPut(t, h, p, other, http.StatusConflict, errs.CodeAPKPackageExists)
}

// TestR_APK_013_ADirectoryIsAnotherFile holds a name and version to one version of the package however many directories hold a file of
// it (Q-APK-26), a noarch package to any architecture directory, and a v3 package to its own format. Milliseconds; OpenWrt's committed
// 464xlat-13.apk (4,751 bytes) and packages of about 575 bytes.
func TestR_APK_013_ADirectoryIsAnotherFile(t *testing.T) {
	h := newHost(t)
	mustPut(t, h, testDir+"/libfoo-1.0-r0.apk", apktest.Package("libfoo", "1.0-r0", "x86_64"), http.StatusCreated, "")
	mustPut(t, h, "v3.25/main/aarch64/libfoo-1.0-r0.apk", apktest.Package("libfoo", "1.0-r0", "aarch64"), http.StatusCreated, "")
	mustPut(t, h, "edge/main/x86_64/libfoo-1.0-r0.apk", apktest.Package("libfoo", "1.0-r0", "x86_64"), http.StatusCreated, "")
	if _, v, ok := h.VersionRows("libfoo", "1.0-r0"); !ok || v.LeadItem == 0 {
		t.Fatalf("libfoo 1.0-r0 has no version row: %+v", v)
	}
	if n := len(h.StoredVersions()); n != 1 {
		t.Errorf("three files of one version are %d versions", n)
	}
	mustPut(t, h, testDir+"/docs-1-r0.apk", apktest.Package("docs", "1-r0", "noarch"), http.StatusCreated, "")
	mustPut(t, h, "v3.25/main/aarch64/docs-1-r0.apk", apktest.Package("docs", "1-r0", "noarch"), http.StatusCreated, "")
	v3, err := os.ReadFile("adb/testdata/464xlat-13.apk")
	if err != nil {
		t.Fatal(err)
	}
	r := mustPut(t, h, "openwrt/25.12/x86_64/464xlat-13.apk", v3, http.StatusCreated, "")
	var a Answer
	if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil || a.Format != rows.FormatV3 || a.Size != int64(len(v3)) {
		t.Errorf("the answer of a v3 package is %+v (%v)", a, err)
	}
}

// TestR_APK_014_ADeletedVersionMayComeBack holds the removal of R-APK-014: the trash keeps a version while one of its files is there and
// a restore lists it again; a file deleted for good takes its version, and the name and version may be published again with other
// bytes (Q-APK-10). Milliseconds; packages of about 575 bytes.
func TestR_APK_014_ADeletedVersionMayComeBack(t *testing.T) {
	ctx := context.Background()
	h := newHost(t)
	a, b := testDir+"/libfoo-1.0-r0.apk", "v3.25/main/aarch64/libfoo-1.0-r0.apk"
	mustPut(t, h, a, apktest.Package("libfoo", "1.0-r0", "x86_64"), http.StatusCreated, "")
	mustPut(t, h, b, apktest.Package("libfoo", "1.0-r0", "aarch64"), http.StatusCreated, "")
	if err := h.Remove(ctx, nil, "trash", a); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := h.VersionRows("libfoo", "1.0-r0"); !ok {
		t.Fatal("the version went with one of its two files")
	}
	if err := h.Remove(ctx, nil, "trash", b); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := h.VersionRows("libfoo", "1.0-r0"); ok {
		t.Fatal("the version stayed live without a live file")
	}
	if err := h.Restore(ctx, nil, a, b); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := h.VersionRows("libfoo", "1.0-r0"); !ok {
		t.Fatal("the restore did not bring the version back")
	}
	for _, r := range twinOf(h).rows {
		if r.State != rows.StateLive {
			t.Errorf("%s is %s after the restore", r.Path, r.State)
		}
	}
	if err := h.Remove(ctx, nil, "delete", a, b); err != nil {
		t.Fatal(err)
	}
	if n := len(twinOf(h).rows); n != 0 {
		t.Fatalf("%d rows stayed after the delete", n)
	}
	mustPut(t, h, a, apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Data: "rebuilt\n"}), http.StatusCreated, "")
}

// TestR_APK_013_TheDeployThroughFiles holds RawDeploy to the publish (R-APK-013): a package's path stores it, any other path is 400
// invalid_path. Milliseconds; a package of about 575 bytes.
func TestR_APK_013_TheDeployThroughFiles(t *testing.T) {
	ctx := context.Background()
	h := newHost(t)
	f := New()
	pkg := apktest.Package("libfoo", "1.0-r0", "x86_64")
	p := testDir + "/libfoo-1.0-r0.apk"
	rq, err := h.NewRequest(ctx, http.MethodPut, p, bytes.NewReader(pkg))
	if err != nil {
		t.Fatal(err)
	}
	rq.ContentLength = int64(len(pkg))
	d, err := f.RawDeploy(ctx, rq, formats.Digests{})
	if err != nil || d.Path != p || !d.Created {
		t.Fatalf("RawDeploy = %+v %v", d, err)
	}
	// The files handler hands every path to RawDeploy; the request is made for a package's path and given the other one.
	for _, bad := range []string{testDir + "/APKINDEX.tar.gz", "libfoo-1.0-r0.apk", "-/keys/x.rsa.pub", testDir} {
		rq, err := h.NewRequest(ctx, http.MethodPut, p, bytes.NewReader(pkg))
		if err != nil {
			t.Fatal(err)
		}
		rq.Path = formats.Path{Path: bad, Folder: bad == testDir}
		if _, err := f.RawDeploy(ctx, rq, formats.Digests{}); !isCode(err, errs.CodeInvalidPath) {
			t.Errorf("RawDeploy of %s = %v; want 400 invalid_path", bad, err)
		}
	}
}

func isCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}
