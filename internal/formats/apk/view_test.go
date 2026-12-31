package apk

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
)

// viewStore is a data port that answers the rows of one version and the names of its scripts, nil while they are not known.
type viewStore struct {
	Store
	files   []rows.Package
	scripts map[int64][]string
}

func (s viewStore) ViewRows(context.Context, []int64) (map[int64][]rows.Package, error) {
	return map[int64][]rows.Package{1: s.files}, nil
}

func (s viewStore) ScriptNames(context.Context, []int64) (map[int64][]string, error) {
	return s.scripts, nil
}

func (s viewStore) FormatData(formats.ID) any { return s }

// TestR_APK_022_AVersionNamesTheFactsOfEachFileThatDiffers: what every package file of a version declares alike stands once at the top of
// its metadata; a fact that differs stands in each file that declares it and nowhere else, and of a relation the entries every file has
// stand at the top, the rest in its file (Q-APK-37451); the licences of all files are the version's. Files that are alike, and a version
// of one file, name every fact at the top. Unit, milliseconds, two rows.
func TestR_APK_022_AVersionNamesTheFactsOfEachFileThatDiffers(t *testing.T) {
	arm := rows.Package{
		Path: "v3.25/main/aarch64/agent-1.0-r0.apk", Dir: "v3.25/main/aarch64", PackageArch: "aarch64", Format: rows.FormatV2,
		Origin: "agent", URL: "https://acme.example/agent", License: "MIT", Description: "An agent", BuildTime: 1765965600, InstalledSize: 4096,
		Depends: []string{"so:libc.musl-aarch64.so.1", "busybox>=1.37", "!agent-legacy"}, Replaces: []string{"agent-legacy"},
	}
	x86 := arm
	x86.Path, x86.Dir, x86.PackageArch = "v3.25/main/x86_64/agent-1.0-r0.apk", "v3.25/main/x86_64", "x86_64"
	describe := func(files ...rows.Package) (formats.ViewData, map[string]any, []map[string]any) {
		t.Helper()
		got, err := viewAdapter{}.Describe(t.Context(), viewStore{files: files}, []formats.ViewVersion{{ID: 1}}, formats.ViewDetails, nil)
		if err != nil {
			t.Fatal(err)
		}
		m := got[1].Metadata
		fs, _ := m["files"].([]map[string]any)
		if len(fs) != len(files) {
			t.Fatalf("%d files described, want %d", len(fs), len(files))
		}
		return got[1], m, fs
	}
	facts := []string{"origin", "homepage", "maintainer", "commit", "buildTime", "installedSize", "providerPriority", "description", "license", "depends", "provides", "installIf", "replaces"}
	of := func(m map[string]any) map[string]any {
		out := map[string]any{}
		for _, k := range facts {
			if v, ok := m[k]; ok {
				out[k] = v
			}
		}
		return out
	}

	alike := map[string]any{
		"origin": "agent", "homepage": "https://acme.example/agent", "buildTime": "2025-12-17T10:00:00Z", "installedSize": int64(4096),
		"depends": arm.Depends, "replaces": arm.Replaces,
	}
	for _, files := range [][]rows.Package{{arm}, {arm, x86}} {
		d, m, fs := describe(files...)
		if got := of(m); !reflect.DeepEqual(got, alike) || !slices.Equal(d.Licenses, []string{"MIT"}) || d.Description != "An agent" {
			t.Errorf("%d files alike: %v, licences %v", len(files), got, d.Licenses)
		}
		for _, f := range fs {
			if got := of(f); len(got) != 0 {
				t.Errorf("%v of files alike names %v itself", f["path"], got)
			}
		}
	}

	x86.Origin, x86.License, x86.Description, x86.InstalledSize, x86.ProviderPriority = "agent-ng", "Apache-2.0", "Another agent", 8192, 5
	x86.Depends = []string{"so:libc.musl-x86_64.so.1", "busybox>=1.37", "!agent-legacy"}
	d, m, fs := describe(arm, x86)
	if want := map[string]any{
		"homepage": "https://acme.example/agent", "buildTime": "2025-12-17T10:00:00Z",
		"depends": []string{"busybox>=1.37", "!agent-legacy"}, "replaces": arm.Replaces,
	}; !reflect.DeepEqual(of(m), want) {
		t.Errorf("the shared facts are %v, want %v", of(m), want)
	}
	for i, want := range []map[string]any{
		{"origin": "agent", "license": "MIT", "description": "An agent", "installedSize": int64(4096), "depends": []string{"so:libc.musl-aarch64.so.1"}},
		{"origin": "agent-ng", "license": "Apache-2.0", "description": "Another agent", "installedSize": int64(8192), "providerPriority": int64(5), "depends": []string{"so:libc.musl-x86_64.so.1"}},
	} {
		if got := of(fs[i]); !reflect.DeepEqual(got, want) {
			t.Errorf("%v names %v, want %v", fs[i]["path"], got, want)
		}
	}
	if !slices.Equal(d.Licenses, []string{"MIT", "Apache-2.0"}) {
		t.Errorf("the licences are %v", d.Licenses)
	}
}
