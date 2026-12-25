package nuget

import (
	"os"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
)

// TestR_NUGET_046_ThePresets: the PowerShell Gallery and Chocolatey's community repository are presets beside nuget.org, the default,
// each with the host its packages redirect to and no credential; Chocolatey's carries its terms of 3 June 2026 with the note
// chocolatey, the gallery's none, and is the one with a pace, 15 requests a minute (R-REPO-3270). The catalog registers them (its
// checkPresets and checkTerms), and the service document each URL answered on 2026-12-18 (testdata/presets, the upstream test's probe)
// passes the format's hint and reads as a v2 upstream.
func TestR_NUGET_046_ThePresets(t *testing.T) {
	want := []catalog.UpstreamPreset{
		{
			ID: "powershell-gallery", DisplayName: "PowerShell Gallery", URL: "https://www.powershellgallery.com/api/v2/",
			ExtraHosts: []catalog.PresetHost{{Pattern: "cdn.powershellgallery.com"}},
		},
		{
			ID: "chocolatey", DisplayName: "Chocolatey community", URL: "https://community.chocolatey.org/api/v2/",
			ExtraHosts:                []catalog.PresetHost{{Pattern: "packages.chocolatey.org"}},
			Terms:                     &catalog.PresetTerms{URL: "https://chocolatey.org/terms", Note: catalog.TermsNoteChocolatey, Version: "2026-06-03"},
			UpstreamRequestsPerMinute: 15,
		},
	}
	got := New().Descriptor().UpstreamPresets
	if len(got) != 3 || got[0].ID != "nuget-org" || !got[0].Default || got[0].UpstreamRequestsPerMinute != 0 || !reflect.DeepEqual(got[1:], want) {
		t.Fatalf("presets %+v", got)
	}
	if err := formats.Validate(New()); err != nil {
		t.Fatalf("the format does not validate: %v", err)
	}
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(New())) // panics on a preset or terms the catalog refuses
	e, _ := reg.Lookup(string(ID))
	if !reflect.DeepEqual(e.UpstreamPresets[1:], want) {
		t.Errorf("registered presets %+v", e.UpstreamPresets)
	}

	for _, p := range want {
		t.Run(p.ID, func(t *testing.T) {
			body, err := os.ReadFile("testdata/presets/" + p.ID + ".xml")
			if err != nil {
				t.Fatal(err)
			}
			if h, ok := (remoteAdapter{}).ProbeHint(formats.ProbeAnswer{Address: p.URL, Status: 200, ContentType: "application/xml", Body: body}); ok {
				t.Errorf("the upstream test of the preset's URL hints %+v", h)
			}
			if d, err := remote.ParseDiscovery(body); err != nil || !d.V2 {
				t.Errorf("the service document reads as %+v, %v", d, err)
			}
		})
	}
}
