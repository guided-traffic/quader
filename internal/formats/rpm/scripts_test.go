package rpm

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// scripted is a package with two scriptlets, one of them a program alone, and a trigger, stored in another order than a page names them.
func scripted(arch string) rpmtest.Spec {
	return rpmtest.Spec{
		Name: "hello", Version: "1.0", Release: "1.el10", Arch: arch, Source: arch == "src",
		Triggers:   []rpmtest.Trigger{{Name: "%triggerin", Program: "/bin/sh", Body: "echo zlib\n", Watches: []rpmtest.Dependency{{Name: "zlib", Flags: 0x02, Version: "1.3"}}}},
		Scriptlets: []rpmtest.Scriptlet{{Name: "%postun", Program: []string{"/sbin/ldconfig"}}, {Name: "%pre", Program: []string{"/bin/sh"}, Body: "echo ready\n"}},
	}
}

// scriptsFixture is the package file of check 40 (R-RPM-8530): the upload's commit hands the scripts to the host.
func scriptsFixture() *formattest.ScriptsFixture {
	return &formattest.ScriptsFixture{
		Package: "hello", Version: "1.0-1.el10", Label: "x86_64",
		Seed: uploaded("el10/hello-1.0-1.el10.x86_64.rpm", rpmtest.Build(scripted("x86_64"))),
		Want: []scripttext.Script{
			{Name: "%pre", Interpreter: "/bin/sh", Kind: scripttext.Text, Size: 11, Lines: 1, Text: "echo ready\n"},
			{Name: "%postun", Interpreter: "/sbin/ldconfig", Kind: scripttext.Text},
			{Name: "%triggerin -- zlib < 1.3", Interpreter: "/bin/sh", Kind: scripttext.Text, Size: 10, Lines: 1, Text: "echo zlib\n"},
		},
	}
}

// runsStore is the store over the names of one version's scripts.
type runsStore struct {
	Store
	names map[int64][]string
}

func (s runsStore) Describe(context.Context, []int64) ([]rows.Package, error) { return nil, nil }

func (s runsStore) ScriptNames(context.Context, []int64) (map[int64][]string, error) {
	return s.names, nil
}

// triggers are the names of n triggers, each of a package of its own.
func triggers(n int) []string {
	out := make([]string, 0, n)
	for i := range n {
		out = append(out, fmt.Sprintf("%%triggerin -- lib%d", i))
	}
	return out
}

// runCases are what rpm runs of a version (check 11, R-UI-221, R-RPM-8530): its scripts by name, a trigger once whatever versions it
// watches, the kinds alone where there are more names than runs says; nothing is said until those of every file are read.
func runCases() []formattest.RunCase {
	of := func(name string, names map[int64][]string, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{names: names}}, Version: formats.ViewVersion{ID: 1, Package: "hello", Version: "1.0-1.el10"}, Want: want,
		}
	}
	return []formattest.RunCase{
		of("a scriptlet and triggers", map[int64][]string{1: {"%post", "%triggerin -- glibc < 2.40, zlib", "%triggerin -- glibc >= 2.40, zlib"}},
			[]formats.Run{{Kind: formats.RunScriptlets, Names: []string{"%post", "%triggerin -- glibc, zlib"}}}),
		of("more names than are said", map[int64][]string{1: append([]string{"%post"}, triggers(maxRunNames)...)},
			[]formats.Run{{Kind: formats.RunScriptlets, Names: []string{"%post", "%triggerin"}}}),
		of("as many names as are said", map[int64][]string{1: triggers(maxRunNames)}, []formats.Run{{Kind: formats.RunScriptlets, Names: triggers(maxRunNames)}}),
		of("no script", map[int64][]string{1: nil}, []formats.Run{}),
		of("scripts not read yet", nil, nil),
	}
}

// TestR_RPM_8530_NoneIsSaidOnlyOfAHeaderWithoutScripts: a source package without a script is read with none as it is stored and keeps no
// version waiting; a file marked as a source package that holds scripts is named beside the binary package with them, and the version says
// that it runs them. In process, three packages of a few hundred bytes, milliseconds.
func TestR_RPM_8530_NoneIsSaidOnlyOfAHeaderWithoutScripts(t *testing.T) {
	h := newHost(t, 1)
	twinOf(h).itemScripts = h.ItemScripts
	runs := func(version string) []formats.Run { return describe(t, h, "hello", version, formats.ViewDetails).Runs }
	put := func(p string, s rpmtest.Spec) {
		t.Helper()
		mustServe(t, h, http.MethodPut, p, rpmtest.Build(s), http.StatusCreated, "")
	}

	plain := rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Arch: "src", Source: true}
	put("src/hello-1.0-1.el10.src.rpm", plain)
	file, scripts, ok, err := h.VersionScripts(context.Background(), "hello", "1.0-1.el10", "")
	if err != nil || !ok || file.State != scripttext.Read || file.Label != "src" || len(scripts) != 0 {
		t.Errorf("the source package is %+v with %+v, %t, %v; want it read with no script", file, scripts, ok, err)
	}
	if got := runs("1.0-1.el10"); got == nil || len(got) != 0 {
		t.Errorf("a version of a source package alone runs %+v, want none", got)
	}

	binary, marked := plain, scripted("src")
	binary.Arch, binary.Source, binary.Version, marked.Version = "x86_64", false, "2.0", "2.0"
	put("el10/hello-2.0-1.el10.x86_64.rpm", binary)
	put("src/hello-2.0-1.el10.src.rpm", marked)
	file, scripts, ok, err = h.VersionScripts(context.Background(), "hello", "2.0-1.el10", "src/hello-2.0-1.el10.src.rpm")
	if err != nil || !ok || file.State != scripttext.Read || file.Label != "src" || len(scripts) != 3 {
		t.Errorf("the file marked as a source package is %+v with %+v, %t, %v; want it named with its three scripts", file, scripts, ok, err)
	}
	if _, _, ok, err := h.VersionScripts(context.Background(), "hello", "2.0-1.el10", "el10/hello-2.0-1.el10.x86_64.rpm"); err != nil || !ok {
		t.Errorf("the binary package is not named beside it: %v", err)
	}
	want := []formats.Run{{Kind: formats.RunScriptlets, Names: []string{"%pre", "%postun", "%triggerin -- zlib"}}}
	if got := runs("2.0-1.el10"); !reflect.DeepEqual(got, want) {
		t.Errorf("the version runs %+v, want %+v", got, want)
	}
}

// TestR_RPM_8530_ASourcePackageIsNeverTheFirstFile: the scripts answered without a file, as a version's page and a Bastion ask for them, are
// those of a package a machine installs, though a source package that is named beside it has the label that sorts first. In process, two
// packages of a few hundred bytes, milliseconds.
func TestR_RPM_8530_ASourcePackageIsNeverTheFirstFile(t *testing.T) {
	h := newHost(t, 1)
	twinOf(h).itemScripts = h.ItemScripts
	for p, s := range map[string]rpmtest.Spec{"src/hello-1.0-1.el10.src.rpm": scripted("src"), "el10/hello-1.0-1.el10.x86_64.rpm": scripted("x86_64")} {
		mustServe(t, h, http.MethodPut, p, rpmtest.Build(s), http.StatusCreated, "")
	}
	file, _, ok, err := h.VersionScripts(context.Background(), "hello", "1.0-1.el10", "")
	if err != nil || !ok || file.Label != "x86_64" {
		t.Errorf("the first file is %+v, %t, %v; want the package a machine installs", file, ok, err)
	}
}

// TestR_RPM_8530_AFilesLabel: the package files of a version are told apart by their architecture, by their folder too where two have one;
// a file whose header is not described has the architecture of its name, and a source package is left out only where it is read with no
// script beside another file. Unit, microseconds.
func TestR_RPM_8530_AFilesLabel(t *testing.T) {
	for _, c := range []struct {
		files []rows.ScriptFile
		want  map[string]string
	}{
		{nil, map[string]string{}},
		{
			[]rows.ScriptFile{{Path: "a/h-1-1.x86_64.rpm", Arch: "x86_64"}, {Path: "a/h-1-1.aarch64.rpm"}, {Path: "a/h-1-1.src.rpm", NoScripts: true}, {Path: "s/h.rpm", Arch: "src", Source: true, NoScripts: true}},
			map[string]string{"a/h-1-1.x86_64.rpm": "x86_64", "a/h-1-1.aarch64.rpm": "aarch64"},
		},
		{
			[]rows.ScriptFile{{Path: "h-1-1.noarch.rpm", Arch: "noarch"}, {Path: "el9/x/h-1-1.noarch.rpm"}, {Path: "h.rpm"}},
			map[string]string{"h-1-1.noarch.rpm": "noarch (/)", "el9/x/h-1-1.noarch.rpm": "noarch (/el9/x)", "h.rpm": "h.rpm"},
		},
		{
			[]rows.ScriptFile{{Path: "a/h-1-1.x86_64.rpm", Arch: "x86_64", NoScripts: true}, {Path: "s/h.rpm", Arch: "src", Source: true}},
			map[string]string{"a/h-1-1.x86_64.rpm": "x86_64", "s/h.rpm": "src"}, // a source package that holds a script
		},
		{
			[]rows.ScriptFile{{Path: "a/h-1-1.x86_64.rpm", Arch: "x86_64"}, {Path: "s/h-1-1.src.rpm"}},
			map[string]string{"a/h-1-1.x86_64.rpm": "x86_64", "s/h-1-1.src.rpm": "src"}, // one whose scripts are not read
		},
		{
			[]rows.ScriptFile{{Path: "a/h-1-1.x86_64.rpm", Arch: "x86_64"}, {Path: "s/h-1-1.nosrc.rpm"}},
			map[string]string{"a/h-1-1.x86_64.rpm": "x86_64", "s/h-1-1.nosrc.rpm": "src"}, // one without all of its sources
		},
		{[]rows.ScriptFile{{Path: "h-1-1.src.rpm", NoScripts: true}}, map[string]string{"h-1-1.src.rpm": "src"}},
	} {
		in := fmt.Sprint(c.files)
		if got := scriptLabels(c.files); !maps.Equal(got, c.want) || fmt.Sprint(c.files) != in {
			t.Errorf("the labels of %s are %v, want %v", in, got, c.want)
		}
	}
}

// TestR_RPM_8530_TheDetailsSayWhatAVersionRuns: the scripts stand beside the description on the details and are not read for a list. In
// process, one package of a few hundred bytes, milliseconds.
func TestR_RPM_8530_TheDetailsSayWhatAVersionRuns(t *testing.T) {
	h := newHost(t, 1)
	s := scripted("x86_64")
	s.Summary = "Says hello"
	mustServe(t, h, http.MethodPut, "el10/hello-1.0-1.el10.x86_64.rpm", rpmtest.Build(s), http.StatusCreated, "")
	for _, p := range twinOf(h).rows {
		twinOf(h).scripts = map[int64][]string{p.VersionID: {"%pre"}}
	}
	want := []formats.Run{{Kind: formats.RunScriptlets, Names: []string{"%pre"}}}
	if d := describe(t, h, "hello", "1.0-1.el10", formats.ViewSummary|formats.ViewDetails); d.Description != "Says hello" || !reflect.DeepEqual(d.Runs, want) {
		t.Errorf("the details are %+v, want %+v", d, want)
	}
	if d := describe(t, h, "hello", "1.0-1.el10", formats.ViewSummary); d.Runs != nil {
		t.Errorf("a list says %+v", d.Runs)
	}
}
