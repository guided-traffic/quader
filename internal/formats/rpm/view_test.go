package rpm

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// describe describes a stored version of a package with the fields asked for.
func describe(t *testing.T, h *formattest.Host, name, version string, want formats.ViewFields) formats.ViewData {
	t.Helper()
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), name)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(vs, func(v formats.VersionRow) bool { return v.Version == version })
	if i < 0 {
		t.Fatalf("%s %s is not stored", name, version)
	}
	out, err := New().View().Describe(context.Background(), h, []formats.ViewVersion{{ID: vs[i].ID, Repo: h.Ref(), Package: name, Version: version}}, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out[vs[i].ID]
}

// TestR_RPM_026_TheVersionPageDescribesAVersionByItsFirstBinaryPackage: a version of three architectures and a source package is
// described by its first binary package: the summary in a list; on the details the licence, the homepage, the source package, the
// requirements with their comparison and the architectures of its files. Four packages of a few hundred bytes, milliseconds.
func TestR_RPM_026_TheVersionPageDescribesAVersionByItsFirstBinaryPackage(t *testing.T) {
	h := newHost(t, 2)
	spec := rpmtest.Spec{
		Name: "hello", Version: "1.0", Release: "1.el10", Summary: "Says hello", Description: "One.\n\nTwo.", License: "MIT",
		URL: "https://example.org/hello", BuildTime: 1767225600,
		Requires: []rpmtest.Dependency{{Name: "bash", Flags: 0x08 | 0x04, Version: "4.0"}}, Provides: []rpmtest.Dependency{{Name: "greeter"}},
	}
	for _, arch := range []string{"x86_64", "aarch64", "src"} {
		s := spec
		s.Arch, s.Source = arch, arch == "src"
		folder := "el10/" + arch
		mustServe(t, h, http.MethodPut, folder+"/hello-1.0-1.el10."+arch+".rpm", rpmtest.Build(s), http.StatusCreated, "")
	}
	s := spec
	s.Arch = "x86_64"
	mustServe(t, h, http.MethodPut, "el9/x86_64/hello-1.0-1.el10.x86_64.rpm", rpmtest.Build(s), http.StatusCreated, "")

	if d := describe(t, h, "hello", "1.0-1.el10", formats.ViewSummary); d.Description != "Says hello" || d.Metadata != nil {
		t.Errorf("the summary is %+v", d)
	}
	d := describe(t, h, "hello", "1.0-1.el10", formats.ViewSummary|formats.ViewDetails)
	m := d.Metadata
	if !slices.Equal(d.Licenses, []string{"MIT"}) || m["homepage"] != "https://example.org/hello" || m["describedArch"] != "aarch64" ||
		m["sourceRpm"] != "hello-1.0-1.el10.src.rpm" || m["buildTime"] != "2026-01-01T00:00:00Z" {
		t.Errorf("the details are %+v %v", d.Licenses, m)
	}
	if got := m["requires"].([]map[string]string); len(got) != 1 || got[0]["op"] != ">=" || got[0]["version"] != "4.0" {
		t.Errorf("the requirements are %v", got)
	}
	if got := m["longDescription"].([]map[string]any); len(got) != 2 || got[1]["text"] != "Two." {
		t.Errorf("the description's paragraphs are %v", got)
	}
	if !slices.Equal(m["architectures"].([]string), []string{"aarch64", "src", "x86_64"}) {
		t.Errorf("the architectures are %v", m["architectures"])
	}
}

// TestR_RPM_026_AViewReadsOneFrameAVersionAndCutsALongList: a list of two versions of three files reads the primary frames of two and no
// other one, the details those of one with it; the metadata of a long list has its total and its kinds, that of a short one its total
// alone. Four packages, one with 300 provides, milliseconds.
func TestR_RPM_026_AViewReadsOneFrameAVersionAndCutsALongList(t *testing.T) {
	h := newHost(t, 2)
	kernel := rpmtest.Spec{
		Name: "kernel", Version: "6.1", Release: "1", Arch: "x86_64", Summary: "Boots",
		Requires: []rpmtest.Dependency{{Name: "bash"}},
	}
	for i := range 300 {
		kernel.Provides = append(kernel.Provides, rpmtest.Dependency{Name: fmt.Sprintf("kernel(symbol%d)", i)})
	}
	kernel.Provides = append(kernel.Provides, rpmtest.Dependency{Name: "kernel", Flags: 0x08, Version: "6.1-1"})
	mustServe(t, h, http.MethodPut, "el10/a/kernel-6.1-1.x86_64.rpm", rpmtest.Build(kernel), http.StatusCreated, "")
	mustServe(t, h, http.MethodPut, "el10/b/kernel-6.1-1.x86_64.rpm", rpmtest.Build(kernel), http.StatusCreated, "")
	kernel.Version = "6.2"
	mustServe(t, h, http.MethodPut, "el10/a/kernel-6.2-1.x86_64.rpm", rpmtest.Build(kernel), http.StatusCreated, "")

	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "kernel")
	if err != nil {
		t.Fatal(err)
	}
	var both []formats.ViewVersion
	for _, v := range vs {
		both = append(both, formats.ViewVersion{ID: v.ID, Repo: h.Ref(), Package: "kernel", Version: v.Version})
	}
	tw := twinOf(h)
	tw.frames = nil
	list, err := New().View().Describe(context.Background(), h, both, formats.ViewSummary, nil)
	if err != nil || len(list) != 2 || list[vs[0].ID].Description != "Boots" || !slices.Equal(tw.frames, []string{"2 files, other false"}) {
		t.Errorf("a list of two versions is %+v, %v, and read %v", list, err, tw.frames)
	}
	tw.frames = nil
	m := describe(t, h, "kernel", "6.1-1", formats.ViewSummary|formats.ViewDetails).Metadata
	if !slices.Equal(tw.frames, []string{"1 files, other true"}) {
		t.Errorf("the details read %v", tw.frames)
	}
	provides, _ := m["provides"].([]map[string]string)
	if len(provides) != 11 || provides[0]["name"] != "kernel(symbol0)" || m["providesTotal"] != 301 ||
		!reflect.DeepEqual(m["providesKinds"], []map[string]any{{"name": "kernel", "count": 300, "shown": 10}}) {
		t.Errorf("the provides are %v of %v, kinds %v", provides, m["providesTotal"], m["providesKinds"])
	}
	if _, cut := m["requiresKinds"]; cut || m["requiresTotal"] != 1 {
		t.Errorf("the requirements are %v of %v, kinds %v", m["requires"], m["requiresTotal"], m["requiresKinds"])
	}
}

// TestR_RPM_026_ACachedVersionIsDescribedAsAnUploadedOne: a remote's version is described from the entries the job wrote of its files, and
// one whose files have none yet is described by nothing. One package of a few hundred bytes, milliseconds.
func TestR_RPM_026_ACachedVersionIsDescribedAsAnUploadedOne(t *testing.T) {
	o := hostOptions()
	o.Class = formats.Remote
	h := formattest.NewHost(New(), o)
	body := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Arch: "x86_64", Summary: "Says hello", License: "MIT"})
	fetched(t, h, "Packages/hello-1.0-1.el10.x86_64.rpm", body)
	want := formats.ViewSummary | formats.ViewDetails
	if d := describe(t, h, "hello", "1.0-1.el10", want); d.Description != "" || d.Metadata != nil {
		t.Errorf("before its header was read the version is described as %+v", d)
	}
	pkg, err := rpmfile.Read(context.Background(), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	e, err := repodata.RenderDescribed(pkg, repodata.Facts{})
	if err != nil {
		t.Fatal(err)
	}
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), "hello")
	if err != nil || len(vs) != 1 {
		t.Fatalf("the remote holds %+v, %v", vs, err)
	}
	tw := twinOf(h)
	tw.rows[1], tw.order = rows.Package{VersionID: int64(vs[0].ID), Arch: pkg.Arch, Primary: e.Primary, Other: e.Other, State: rows.StateLive}, []int64{1}
	d := describe(t, h, "hello", "1.0-1.el10", want)
	if d.Description != "Says hello" || !slices.Equal(d.Licenses, []string{"MIT"}) || d.Metadata["describedArch"] != "x86_64" {
		t.Errorf("the cached version is described as %+v", d)
	}
}
