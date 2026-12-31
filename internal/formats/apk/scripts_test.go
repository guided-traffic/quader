package apk

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// allScripts are the seven scripts apk runs, each printing its name, in another order than a page names them, as adb/testdata/mkpkg-scripts.apk
// carries them.
func allScripts() []apktest.Script {
	var out []apktest.Script
	for _, s := range []string{"trigger", "post-upgrade", "pre-upgrade", "post-deinstall", "pre-deinstall", "post-install", "pre-install"} {
		out = append(out, apktest.Script{Name: "." + s, Body: "#!/bin/sh\necho " + s + "\n"})
	}
	return out
}

// scripted is a v2 package with every script apk knows and a trigger on two folders.
func scripted(v, arch string) []byte {
	return apktest.Build(apktest.Spec{Name: "demo", Version: v, Arch: arch, Scripts: allScripts(), Info: []string{"triggers = /usr/lib/demo /usr/share/demo/*"}})
}

// scriptWant are the scripts of both as a page shows them.
func scriptWant() []scripttext.Script {
	var out []scripttext.Script
	for _, s := range []string{"pre-install", "post-install", "pre-upgrade", "post-upgrade", "pre-deinstall", "post-deinstall", "trigger"} {
		text := "#!/bin/sh\necho " + s + "\n"
		x := scripttext.Script{Name: s, Kind: scripttext.Text, Size: int64(len(text)), Lines: 2, Text: text}
		if s == "trigger" {
			x.Name = "trigger -- /usr/lib/demo, /usr/share/demo/*"
		}
		out = append(out, x)
	}
	return out
}

// scriptsFixture is the package file of check 40 (R-APK-11560): the upload's commit hands the scripts to the host.
func scriptsFixture() *formattest.ScriptsFixture {
	const dir = "v3.25/main/x86_64"
	return &formattest.ScriptsFixture{
		Package: "demo", Version: "1.0-r0", Label: "x86_64", Want: scriptWant(),
		Seed: func(h *formattest.Host) error {
			twinOf(h).host = h
			r, err := put(h, dir+"/"+FileName("demo", "1.0-r0"), scripted("1.0-r0", "x86_64"))
			if err == nil && r.Code != http.StatusCreated {
				err = fmt.Errorf("the upload: %d %s", r.Code, r.Body.String())
			}
			return err
		},
	}
}

// runCases are what apk runs of a version (check 11, R-UI-221, R-APK-11560): its scripts by name, the trigger once whatever each file's
// watches; nothing is said until those of every file are read.
func runCases() []formattest.RunCase {
	of := func(name string, names map[int64][]string, want []formats.Run) formattest.RunCase {
		st := viewStore{files: []rows.Package{{Path: "x86_64/demo-1.0-r0.apk", Dir: "x86_64", Arch: "x86_64", PackageArch: "x86_64"}}, scripts: names}
		return formattest.RunCase{Name: name, Ports: st, Version: formats.ViewVersion{ID: 1, Package: "demo", Version: "1.0-r0"}, Want: want}
	}
	return []formattest.RunCase{
		of("a script and two files' triggers", map[int64][]string{1: {"post-install", "trigger -- /usr/lib", "trigger -- /usr/lib64"}},
			[]formats.Run{{Kind: formats.RunInstallScripts, Names: []string{"post-install", "trigger"}}}),
		of("no script", map[int64][]string{1: nil}, []formats.Run{}),
		of("scripts not read yet", nil, nil),
	}
}

// TestR_APK_11560_BothGenerationsYieldTheSameScripts: the scripts of a v3 package apk itself built are those of a v2 package with the same
// ones, texts, order and the trigger's folders included; a list of versions does not read them. In process, packages of 1 KB and 397 bytes,
// milliseconds.
func TestR_APK_11560_BothGenerationsYieldTheSameScripts(t *testing.T) {
	v3, err := os.ReadFile("adb/testdata/mkpkg-scripts.apk")
	if err != nil {
		t.Fatal(err)
	}
	for what, body := range map[string][]byte{"v2": scripted("1.0-r0", "x86_64"), "v3": v3} {
		h := newHost(t)
		twinOf(h).host = h
		mustPut(t, h, "x86_64/demo-1.0-r0.apk", body, http.StatusCreated, "")
		file, got, ok, err := h.VersionScripts(context.Background(), "demo", "1.0-r0", "")
		if err != nil || !ok || file.State != scripttext.Read || !slices.Equal(got, scriptWant()) {
			t.Errorf("%s: %+v with %+v, %t, %v; want %+v", what, file, got, ok, err, scriptWant())
		}
	}
	st := viewStore{files: []rows.Package{{Path: "x86_64/demo-1.0-r0.apk"}}, scripts: map[int64][]string{1: {"trigger"}}}
	if got, err := (viewAdapter{}).Describe(t.Context(), st, []formats.ViewVersion{{ID: 1}}, formats.ViewSummary, nil); err != nil || got[1].Runs != nil {
		t.Errorf("a list says %+v, %v", got[1].Runs, err)
	}
}

// TestR_APK_11560_NoScriptRefusesAPackage: a script past the bound of a text, one that is a program and one that is a link are named with
// what they are and the package is stored; a file of the old tar type "7" is a regular one; a package without a script has none, one that
// holds a script twice is stored with its scripts unread. In process, six packages, one of 128 KiB before compression, milliseconds.
func TestR_APK_11560_NoScriptRefusesAPackage(t *testing.T) {
	text := scripttext.Script{Name: "post-install", Kind: scripttext.Text, Size: 5, Lines: 1, Text: "true\n"}
	for i, c := range []struct {
		what    string
		scripts []apktest.Script
		state   string
		want    []scripttext.Script
	}{
		{"none", nil, scripttext.Read, nil},
		{"an entry apk does not run", []apktest.Script{{Name: ".melange.yaml", Body: "a: b\n"}, {Name: ".post-install", Body: "true\n"}}, scripttext.Read, []scripttext.Script{text}},
		{
			"no text", []apktest.Script{
				{Name: ".pre-install", Body: strings.Repeat("#", scripttext.Max+1)}, {Name: ".post-install", Body: "\x7fELF\x00"}, {Name: ".pre-deinstall", Body: "/bin/true", Link: true},
			}, scripttext.Read, []scripttext.Script{
				{Name: "pre-install", Kind: scripttext.TooLarge, Size: scripttext.Max + 1}, {Name: "post-install", Kind: scripttext.Binary, Size: 5}, {Name: "pre-deinstall", Kind: scripttext.NotFile},
			},
		},
		{"a file of type 7", []apktest.Script{{Name: ".post-install", Body: "true\n", Contiguous: true}}, scripttext.Read, []scripttext.Script{text}},
		{"twice", []apktest.Script{{Name: ".post-install", Body: "true\n"}, {Name: ".post-install", Body: "false\n"}}, scripttext.Unread, nil},
	} {
		h := newHost(t)
		tw := twinOf(h)
		tw.host = h
		v := fmt.Sprintf("1.%d-r0", i)
		mustPut(t, h, "x86_64/demo-"+v+".apk", apktest.Build(apktest.Spec{Name: "demo", Version: v, Arch: "x86_64", Scripts: c.scripts}), http.StatusCreated, "")
		file, got, ok, err := h.VersionScripts(context.Background(), "demo", v, "")
		if err != nil || !ok || file.State != c.state || !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v with %+v, %t, %v; want %s with %+v", c.what, file, got, ok, err, c.state, c.want)
		}
	}
}

// TestR_APK_11560_AFileIsNamedByItsDirectorysArchitecture: a package for every architecture (noarch) stands in one directory per
// architecture and is told apart by it, and by its folder where two release branches hold the version. Unit, microseconds.
func TestR_APK_11560_AFileIsNamedByItsDirectorysArchitecture(t *testing.T) {
	row := func(dir, arch string) rows.Package {
		return rows.Package{Path: dir + "/" + arch + "/a-1.apk", Dir: dir + "/" + arch, Arch: arch, PackageArch: noarch}
	}
	st := viewStore{files: []rows.Package{row("v3.24/main", "x86_64"), row("v3.25/main", "x86_64"), row("v3.25/main", "aarch64")}}
	got, err := New().ScriptFiles(t.Context(), st, formats.ViewVersion{ID: 1})
	want := map[string]string{
		"v3.24/main/x86_64/a-1.apk": "x86_64 (/v3.24/main/x86_64)", "v3.25/main/x86_64/a-1.apk": "x86_64 (/v3.25/main/x86_64)", "v3.25/main/aarch64/a-1.apk": "aarch64",
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("the files are named %v, %v; want %v", got, err, want)
	}
}

// TestR_APK_11560_AMarkedPackageKeepsItsScripts: a package a remote stores though an upload would refuse its entry (R-APK-015) has a row
// that names only the file; its scripts are said as another package's are. In process, one package of 1 KB,
// milliseconds.
func TestR_APK_11560_AMarkedPackageKeepsItsScripts(t *testing.T) {
	in, err := readPackage(bytes.NewReader(scripted("1.0-r0", "x86_64")), New().Descriptor().Limits, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := in.named("code"); !got.scriptsRead || !reflect.DeepEqual(got.scripts, scriptWant()) {
		t.Errorf("the marked package holds %+v, %t", got.scripts, got.scriptsRead)
	}
}
