package search

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// TestR_NUGET_024_AResultLinksAnEmbeddedFileOnlyWithinItsLimits: the search links the icon and the license file of the latest version
// at the flat container only when the reading of its package found the file within its limits (H-1681); otherwise the legacy address
// stays. Rows of bytes, milliseconds.
func TestR_NUGET_024_AResultLinksAnEmbeddedFileOnlyWithinItsLimits(t *testing.T) {
	const feed, legacyIcon, legacyLicense = "https://t/api/nuget/k/v3/", "https://acme.example/icon.png", "https://acme.example/license"
	leaf := feed + "flatcontainer/acme.widgets/1.0.0/"
	for _, c := range []struct {
		name, within, icon, license string
	}{
		{"both within", `,"embeddedWithinLimits":{"icon":true,"license":true}`, leaf + "icon", leaf + "license"},
		{"the license outside", `,"embeddedWithinLimits":{"icon":true,"license":false}`, leaf + "icon", legacyLicense},
		{"both outside", `,"embeddedWithinLimits":{"icon":false,"license":false}`, legacyIcon, legacyLicense},
		{"not checked", "", legacyIcon, legacyLicense},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := hit("Acme.Widgets", "1.0.0")
			h.Latest.Metadata = []byte(`{"iconUrl":"` + legacyIcon + `","licenseUrl":"` + legacyLicense + `","icon":"icon.png",` +
				`"license":{"type":"file","value":"LICENSE.txt"}` + c.within + `}`)
			b, err := Render(feed, true, 1, []rows.SearchHit{h})
			if err != nil {
				t.Fatal(err)
			}
			var d struct {
				Data []struct {
					IconURL    string `json:"iconUrl"`
					LicenseURL string `json:"licenseUrl"`
				} `json:"data"`
			}
			if err := json.Unmarshal(b, &d); err != nil || len(d.Data) != 1 {
				t.Fatalf("%v: %s", err, b)
			}
			if r := d.Data[0]; r.IconURL != c.icon || r.LicenseURL != c.license {
				t.Errorf("iconUrl %q, licenseUrl %q; want %q, %q", r.IconURL, r.LicenseURL, c.icon, c.license)
			}
		})
	}
}
