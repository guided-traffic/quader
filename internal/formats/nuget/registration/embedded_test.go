package registration

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The links of the embedded files in the catalog entry (R-NUGET-024, H-1681): a file is linked only when the reading of its package
// found it within its limits. Rows of bytes, milliseconds.

const legacyIcon, legacyLicense = "https://acme.example/icon.png", "https://acme.example/license"

// embeddedMetadata names an icon and a license file with the legacy addresses beside them, and the verdict given (none for "").
func embeddedMetadata(within string) string {
	m := `{"iconUrl":"` + legacyIcon + `","licenseUrl":"` + legacyLicense + `","icon":"icon.png",` +
		`"license":{"type":"file","value":"LICENSE.txt"}`
	if within != "" {
		m += `,"embeddedWithinLimits":` + within
	}
	return m + "}"
}

func TestR_NUGET_024_TheCatalogEntryLinksAnEmbeddedFileOnlyWithinItsLimits(t *testing.T) {
	leaf := string(feed) + "flatcontainer/acme.widgets/"
	for _, c := range []struct {
		name, within, icon, license string
	}{
		{"both within", `{"icon":true,"license":true}`, leaf + "1.0.0/icon", leaf + "1.0.0/license"},
		{"the icon outside", `{"icon":false,"license":true}`, legacyIcon, leaf + "1.0.0/license"},
		{"both outside", `{"icon":false,"license":false}`, legacyIcon, legacyLicense},
		{"not checked", "", legacyIcon, legacyLicense},
	} {
		t.Run(c.name, func(t *testing.T) {
			body, err := doc(SemVer2).Index([]rows.RegistrationVersion{entryOf(t, "1.0.0", true, embeddedMetadata(c.within))})
			if err != nil {
				t.Fatal(err)
			}
			var idx struct {
				Items []struct {
					Items []struct {
						CatalogEntry struct {
							IconURL    string `json:"iconUrl"`
							LicenseURL string `json:"licenseUrl"`
						} `json:"catalogEntry"`
					} `json:"items"`
				} `json:"items"`
			}
			if err := json.Unmarshal(body, &idx); err != nil || len(idx.Items) != 1 || len(idx.Items[0].Items) != 1 {
				t.Fatalf("%v: %s", err, body)
			}
			if e := idx.Items[0].Items[0].CatalogEntry; e.IconURL != c.icon || e.LicenseURL != c.license {
				t.Errorf("iconUrl %q, licenseUrl %q; want %q, %q", e.IconURL, e.LicenseURL, c.icon, c.license)
			}
		})
	}
}
