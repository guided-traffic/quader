package registration

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The links of the embedded files in the catalog entry (R-NUGET-024, Q-NUGET-194): a file is linked at the flat container only when the
// reading of its package found it within its limits; a licence file it does not link is linked at the version's page in Quader, and
// NuGet's deprecation notice is never sent (Q-NUGET-199). Rows of bytes, milliseconds.

const legacyIcon, legacyLicense = "https://acme.example/icon.png", "https://acme.example/license"

// pageOf is the version's page in Quader the tests' documents link.
func pageOf(lowerID, lowerVersion string) string {
	return "https://quader.example.com/ui/projects/p/packages/nuget/" + lowerID + "@" + lowerVersion
}

// embeddedMetadata names an icon and a license file with the legacy addresses beside them, and the verdict given (none for "").
func embeddedMetadata(within string) string {
	m := `{"iconUrl":"` + legacyIcon + `","licenseUrl":"` + legacyLicense + `","icon":"icon.png",` +
		`"license":{"type":"file","value":"LICENSE.txt"}`
	if within != "" {
		m += `,"embeddedWithinLimits":` + within
	}
	return m + "}"
}

// catalogEntry renders the index of one version 1.0.0 with metadata and answers its catalog entry's iconUrl and licenseUrl.
func catalogEntry(t *testing.T, metadata string) (icon, license string) {
	t.Helper()
	d := doc(SemVer2)
	d.Pages = pageOf
	body, err := d.Index([]rows.RegistrationVersion{entryOf(t, "1.0.0", true, metadata)})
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
	e := idx.Items[0].Items[0].CatalogEntry
	return e.IconURL, e.LicenseURL
}

func TestR_NUGET_024_TheCatalogEntryLinksAnEmbeddedFileOnlyWithinItsLimits(t *testing.T) {
	leaf, page := string(feed)+"flatcontainer/acme.widgets/", pageOf("acme.widgets", "1.0.0")
	for _, c := range []struct {
		name, within, icon, license string
	}{
		{"both within", `{"icon":true,"license":true}`, leaf + "1.0.0/icon", leaf + "1.0.0/license"},
		{"the icon outside", `{"icon":false,"license":true}`, legacyIcon, leaf + "1.0.0/license"},
		{"both outside", `{"icon":false,"license":false}`, legacyIcon, page},
		{"not checked", "", legacyIcon, page},
	} {
		t.Run(c.name, func(t *testing.T) {
			if icon, license := catalogEntry(t, embeddedMetadata(c.within)); icon != c.icon || license != c.license {
				t.Errorf("iconUrl %q, licenseUrl %q; want %q, %q", icon, license, c.icon, c.license)
			}
		})
	}
}

// TestR_NUGET_024_TheCatalogEntryNeverLinksNuGetsDeprecationNotice: the rows of Q-NUGET-196's table through the catalog entry. A licence
// file the feed does not link (outside its limits, here) is linked at the version's page in Quader, whatever the pack wrote beside it;
// an expression keeps the address a pack writes and loses the notice; a package without a licence element keeps an address and loses
// the notice (Q-NUGET-199). Rows of bytes, microseconds.
func TestR_NUGET_024_TheCatalogEntryNeverLinksNuGetsDeprecationNotice(t *testing.T) {
	const notice, spdx = rows.LicenseDeprecationNotice, "https://licenses.nuget.org/MIT"
	page := pageOf("acme.widgets", "1.0.0")
	file := `"license":{"type":"file","value":"LICENSE.txt"},"embeddedWithinLimits":{"icon":false,"license":false}`
	expression := `"license":{"type":"expression","value":"MIT"}`
	for _, c := range []struct {
		name, license, address, want string
	}{
		{"a file beside the notice", file, notice, page},
		{"a file beside another address", file, legacyLicense, page},
		{"an expression beside the notice", expression, notice, ""},
		{"an expression beside another address", expression, spdx, spdx},
		{"no licence beside the notice", "", notice, ""},
		{"no licence beside another address", "", legacyLicense, legacyLicense},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := `{"licenseUrl":"` + c.address + `"`
			if c.license != "" {
				m += "," + c.license
			}
			if _, license := catalogEntry(t, m+"}"); license != c.want {
				t.Errorf("licenseUrl %q, want %q", license, c.want)
			}
		})
	}
}
