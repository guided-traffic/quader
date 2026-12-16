package search

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

const searchFeed = "https://t/api/nuget/k/v3/"

// pageOf is the version's page in Quader the tests' results link.
func pageOf(lowerID, lowerVersion string) string {
	return "https://t/ui/projects/p/packages/nuget/" + lowerID + "@" + lowerVersion
}

// resultLinks renders one hit of Acme.Widgets 1.0.0 with the latest version's metadata and answers its iconUrl and licenseUrl.
func resultLinks(t *testing.T, metadata string) (icon, license string) {
	t.Helper()
	h := hit("Acme.Widgets", "1.0.0")
	h.Latest.Metadata = []byte(metadata)
	b, err := Render(searchFeed, pageOf, true, 1, []rows.SearchHit{h})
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
	return d.Data[0].IconURL, d.Data[0].LicenseURL
}

// TestR_NUGET_024_AResultLinksAnEmbeddedFileOnlyWithinItsLimits: the search links the icon and the license file of the latest version
// at the flat container only when the reading of its package found the file within its limits (Q-NUGET-194); otherwise the icon keeps its
// legacy address and the licence file is linked at the version's page in Quader (Q-NUGET-199). Rows of bytes, milliseconds.
func TestR_NUGET_024_AResultLinksAnEmbeddedFileOnlyWithinItsLimits(t *testing.T) {
	const legacyIcon, legacyLicense = "https://acme.example/icon.png", "https://acme.example/license"
	leaf, page := searchFeed+"flatcontainer/acme.widgets/1.0.0/", pageOf("acme.widgets", "1.0.0")
	for _, c := range []struct {
		name, within, icon, license string
	}{
		{"both within", `,"embeddedWithinLimits":{"icon":true,"license":true}`, leaf + "icon", leaf + "license"},
		{"the license outside", `,"embeddedWithinLimits":{"icon":true,"license":false}`, leaf + "icon", page},
		{"both outside", `,"embeddedWithinLimits":{"icon":false,"license":false}`, legacyIcon, page},
		{"not checked", "", legacyIcon, page},
	} {
		t.Run(c.name, func(t *testing.T) {
			icon, license := resultLinks(t, `{"iconUrl":"`+legacyIcon+`","licenseUrl":"`+legacyLicense+`","icon":"icon.png",`+
				`"license":{"type":"file","value":"LICENSE.txt"}`+c.within+`}`)
			if icon != c.icon || license != c.license {
				t.Errorf("iconUrl %q, licenseUrl %q; want %q, %q", icon, license, c.icon, c.license)
			}
		})
	}
}

// TestR_NUGET_024_AResultNeverLinksNuGetsDeprecationNotice: the rows of Q-NUGET-196's table through a search result, as the catalog
// entry sends them (Q-NUGET-199). Rows of bytes, microseconds.
func TestR_NUGET_024_AResultNeverLinksNuGetsDeprecationNotice(t *testing.T) {
	const notice, spdx, other = rows.LicenseDeprecationNotice, "https://licenses.nuget.org/MIT", "https://acme.example/license"
	page := pageOf("acme.widgets", "1.0.0")
	file := `"license":{"type":"file","value":"LICENSE.txt"},"embeddedWithinLimits":{"icon":false,"license":false}`
	expression := `"license":{"type":"expression","value":"MIT"}`
	for _, c := range []struct {
		name, license, address, want string
	}{
		{"a file beside the notice", file, notice, page},
		{"a file beside another address", file, other, page},
		{"an expression beside the notice", expression, notice, ""},
		{"an expression beside another address", expression, spdx, spdx},
		{"no licence beside the notice", "", notice, ""},
		{"no licence beside another address", "", other, other},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := `{"licenseUrl":"` + c.address + `"`
			if c.license != "" {
				m += "," + c.license
			}
			if _, license := resultLinks(t, m+"}"); license != c.want {
				t.Errorf("licenseUrl %q, want %q", license, c.want)
			}
		})
	}
}
