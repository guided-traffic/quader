package nuget

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The .nuspec documents of the packages the clients built on 2026-12-18 (the stand-in feed's log): PSResourceGet 1.2.0's of a module
// and of a script (the 2011/08 namespace, the tags it writes), the Chocolatey CLI 2.8.0's choco pack (the 2013/05 namespace, Chocolatey's
// elements), and the shape of 7zip.install 15.14 of Chocolatey's community repository (its people replaced), which has none of
// Chocolatey's elements but its install script.
const (
	psModuleNuspec = `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://schemas.microsoft.com/packaging/2011/08/nuspec.xsd"><metadata>` +
		`<id>QdrTiny</id><projectUrl>https://example.com/qdrtiny</projectUrl><requireLicenseAcceptance>false</requireLicenseAcceptance>` +
		`<version>0.4.0</version><authors>Stand-in Author</authors><owners>Example</owners>` +
		`<description>A tiny module for reading what clients send.</description>` +
		`<tags>quader tiny PSModule PSIncludes_Function PSFunction_Get-QdrTiny PSCommand_Get-QdrTiny</tags></metadata></package>`
	psScriptNuspec = `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://schemas.microsoft.com/packaging/2011/08/nuspec.xsd"><metadata>` +
		`<id>qdr-script</id><requireLicenseAcceptance>false</requireLicenseAcceptance><version>1.0.0</version><authors>me</authors>` +
		`<description>A tiny script.</description><tags>tiny PSScript</tags></metadata></package>`
	chocoNuspec = "\xEF\xBB\xBF" + `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://schemas.microsoft.com/packaging/2013/05/nuspec.xsd"><metadata>` +
		`<id>qdrtiny</id><version>0.3.0</version><title>Qdr Tiny</title><authors>quader</authors><owners>quader</owners>` +
		`<requireLicenseAcceptance>false</requireLicenseAcceptance><projectUrl>https://example.invalid/qdrtiny</projectUrl>` +
		`<description>A tiny Chocolatey package for a stand-in feed.</description><summary>tiny</summary><tags>qdrtiny tiny admin</tags>` +
		`<projectSourceUrl>https://example.invalid/qdrtiny/src</projectSourceUrl><packageSourceUrl>https://example.invalid/qdrtiny-package</packageSourceUrl>` +
		`<docsUrl>https://example.invalid/qdrtiny/docs</docsUrl><mailingListUrl>https://example.invalid/qdrtiny/list</mailingListUrl>` +
		`<bugTrackerUrl>https://example.invalid/qdrtiny/issues</bugTrackerUrl><dependencies><dependency id="qdrdep" version="1.0.0" /></dependencies>` +
		`</metadata></package>`
	sevenZipNuspec = `<?xml version="1.0"?><package xmlns="http://schemas.microsoft.com/packaging/2010/07/nuspec.xsd"><metadata>` +
		`<id>7zip.install</id><version>15.14</version><title>7-Zip (Install)</title><authors>7-Zip authors</authors><owners>Example Maintainer</owners>` +
		`<licenseUrl>http://www.7-zip.org/license.txt</licenseUrl><projectUrl>http://www.7-zip.org/</projectUrl>` +
		`<requireLicenseAcceptance>false</requireLicenseAcceptance><description>7-Zip is a file archiver with a high compression ratio.</description>` +
		`<tags>7zip zip archiver admin</tags></metadata></package>`
)

// packageOf zips a .nuspec and further files, in their order, as the archive of a package.
func packageOf(t *testing.T, nuspecName, nuspec string, files ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range append([][2]string{{nuspecName, nuspec}}, pairs(files)...) {
		w, err := zw.Create(f[0])
		if err == nil {
			_, err = w.Write([]byte(f[1]))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pairs(names []string) [][2]string {
	out := make([][2]string, len(names))
	for i, n := range names {
		out[i] = [2]string{n, "# " + n}
	}
	return out
}

// ingested is the metadata a package stores when it is read like a push (R-NUGET-005).
func ingested(t *testing.T, lowerID string, pkg []byte) []byte {
	t.Helper()
	res, err := nupkg.Inspect(context.Background(), bytes.NewReader(pkg), int64(len(pkg)), nupkg.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	in := &incoming{result: res, meta: res.Metadata, declaredID: res.Metadata.ID, lowerID: lowerID}
	raw, err := in.metadataJSON()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestR_NUGET_048_TheKinds: a package read like a push gets its kind in a list's row and in its details: a module and a script by the
// tags PSResourceGet writes, a Chocolatey package by Chocolatey's elements or by its install script alone; Chocolatey's addresses and
// scripts are stored and sent to the version's page, its owners are stored and not sent (R-NUGET-049). Cost: four packages of a few
// hundred bytes, read in memory, milliseconds.
func TestR_NUGET_048_TheKinds(t *testing.T) {
	cases := []struct {
		name, lowerID string
		pkg           []byte
		kind          string
	}{
		{"a module", "qdrtiny", packageOf(t, "QdrTiny.nuspec", psModuleNuspec, "QdrTiny.psd1", "QdrTiny.psm1"), KindPowerShellModule},
		{"a script", "qdr-script", packageOf(t, "qdr-script.nuspec", psScriptNuspec, "qdr-script.ps1"), KindPowerShellScript},
		{"choco pack", "qdrtiny", packageOf(t, "qdrtiny.nuspec", chocoNuspec, "tools/chocolateyInstall.ps1"), KindChocolatey},
		{"a script alone", "7zip.install", packageOf(t, "7zip.install.nuspec", sevenZipNuspec, "tools/chocolateyInstall.ps1"), KindChocolatey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := ingested(t, tc.lowerID, tc.pkg)
			vs := []formats.ViewVersion{{ID: 100}}
			list, err := New().View().Describe(context.Background(), ports{seeded(t, string(raw), "1.0.0")}, vs, formats.ViewSummary, nil)
			if err != nil {
				t.Fatal(err)
			}
			det, err := New().View().Describe(context.Background(), ports{seeded(t, string(raw), "1.0.0")}, vs, formats.ViewDetails, nil)
			if err != nil {
				t.Fatal(err)
			}
			if list[100].Metadata["kind"] != tc.kind || det[100].Metadata["kind"] != tc.kind {
				t.Errorf("kind in the list %v, in the details %v, want %s", list[100].Metadata["kind"], det[100].Metadata["kind"], tc.kind)
			}
			if _, ok := det[100].Metadata["owners"]; ok {
				t.Error("the .nuspec's owners are sent to the page")
			}
		})
	}

	raw := ingested(t, "qdrtiny", cases[2].pkg)
	var stored rows.Metadata
	if err := json.Unmarshal(raw, &stored); err != nil || stored.Owners != "quader" || stored.Contents == nil {
		t.Fatalf("stored %s: %v", raw, err)
	}
	det, err := New().View().Describe(context.Background(), ports{seeded(t, string(raw), "1.0.0")}, []formats.ViewVersion{{ID: 100}}, formats.ViewDetails, nil)
	if err != nil {
		t.Fatal(err)
	}
	md := det[100].Metadata
	for k, want := range map[string]string{
		"packageSourceUrl": "https://example.invalid/qdrtiny-package", "projectSourceUrl": "https://example.invalid/qdrtiny/src",
		"docsUrl": "https://example.invalid/qdrtiny/docs", "bugTrackerUrl": "https://example.invalid/qdrtiny/issues",
		"mailingListUrl": "https://example.invalid/qdrtiny/list",
	} {
		if md[k] != want {
			t.Errorf("metadata[%q] = %v, want %s", k, md[k], want)
		}
	}
	if s, _ := md["chocolateyScripts"].([]string); !slices.Equal(s, []string{"tools/chocolateyInstall.ps1"}) {
		t.Errorf("chocolateyScripts %v", md["chocolateyScripts"])
	}
}

// TestR_NUGET_048_TheOrderOfTheKinds: a declared package type decides before anything else; Chocolatey's marks before the tags, since
// only Chocolatey runs its scripts; PSScript before PSModule, as PSResourceGet reads them; the tags in any casing; a library has none.
func TestR_NUGET_048_TheOrderOfTheKinds(t *testing.T) {
	for _, tc := range []struct {
		types, tags []string
		chocolatey  bool
		want        string
	}{
		{[]string{"dotnettool"}, []string{"PSModule"}, true, KindTool},
		{[]string{"dependency"}, []string{"PSModule"}, true, KindChocolatey},
		{[]string{"dependency"}, []string{"PSModule", "PSScript"}, false, KindPowerShellScript},
		{[]string{"dependency"}, []string{"psmodule"}, false, KindPowerShellModule},
		{[]string{"dependency"}, []string{"PSModules", "powershell"}, false, ""},
		{nil, nil, false, ""},
	} {
		if got := kindOf(tc.types, tc.tags, tc.chocolatey); got != tc.want {
			t.Errorf("kindOf(%v, %v, %v) = %q, want %q", tc.types, tc.tags, tc.chocolatey, got, tc.want)
		}
	}
	for doc, want := range map[string]bool{
		`{"docsUrl": "https://example.org/d"}`:                   true,
		`{"contents": {"chocolateyScripts": ["tools/x.ps1"]}}`:   true,
		`{"docsUrl": "", "contents": {"chocolateyScripts": []}}`: false,
		`{"docsUrl": 5, "contents": {"chocolateyScripts": "x"}}`: false,
		`[]`: false,
	} {
		if got := rows.IsChocolatey([]byte(doc)); got != want {
			t.Errorf("IsChocolatey(%s) = %v, want %v", doc, got, want)
		}
	}
}
