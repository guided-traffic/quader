//go:build integration

package nuget

import (
	"strings"
	"testing"
)

// TestR_NUGET_024_TheEmbeddedFilesThroughTheDataPort: a pushed package's icon, license and README are read out of the stored .nupkg
// through the PostgreSQL store and the object store, in the local repository and through a virtual repository that holds it as a
// member; a version that embeds no README is a 404 (Q-NUGET-135, Q-NUGET-137). A replica that allows fewer entries than the package has
// reads none of them. What the route decides beyond the data port is held by
// the unit tests and the kit (internal/formats/nuget). Bytes; about a second on the stack.
func TestR_NUGET_024_TheEmbeddedFilesThroughTheDataPort(t *testing.T) {
	e := newWriteEnv(t)
	e.st.Repository("nuget-emb-all", "virtual", "nuget", `{}`)
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
		SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'nuget-emb-all' AND m.key = 'nuget-local'`)
	e.st.Policy("emb-readers", []string{"read"}, []string{"nuget-emb-all"}, e.reader)
	r := e.replica("web-a")
	png := "\x89PNG\r\n\x1a\n-it"
	e.mustPush(r, "nuget-local", e.tokDev, nupkg(t, pkgSpec{
		id: "Acme.Embedded", version: "1.0.0",
		metadata: `<icon>icon.png</icon><readme>docs/README.md</readme><license type="file">LICENSE.txt</license>`,
		entries:  map[string]string{"icon.png": png, "docs/README.md": "# Acme.Embedded\n", "LICENSE.txt": "MIT\n"},
	}))
	e.mustPush(r, "nuget-local", e.tokDev, nupkg(t, pkgSpec{id: "Acme.Plain", version: "1.0.0"}))
	for _, repo := range []string{"nuget-local", "nuget-emb-all"} {
		for file, want := range map[string][2]string{
			"icon":    {"image/png", png},
			"license": {"text/plain; charset=utf-8", "MIT\n"},
			"readme":  {"text/markdown; charset=utf-8", "# Acme.Embedded\n"},
		} {
			a := e.st.Do(r, "GET", "/api/nuget/it/"+repo+"/v3/flatcontainer/acme.embedded/1.0.0/"+file, e.tokReader, nil)
			if a.Status != 200 || a.Header.Get("Content-Type") != want[0] || string(a.Body) != want[1] {
				t.Errorf("%s %s: %d %q %q", repo, file, a.Status, a.Header.Get("Content-Type"), a.Body)
			}
		}
		if a := e.st.Do(r, "GET", "/api/nuget/it/"+repo+"/v3/flatcontainer/acme.plain/1.0.0/readme", e.tokReader, nil); a.Status != 404 {
			t.Errorf("%s: the README of a package that embeds none: %d, want 404", repo, a.Status)
		}
	}
	tight := e.replica("web-b", "QUADER_NUGET_ARCHIVE_MAX_ENTRIES=4")
	if a := e.st.Do(tight, "GET", "/api/nuget/it/nuget-local/v3/flatcontainer/acme.embedded/1.0.0/icon", e.tokReader, nil); a.Status != 404 {
		t.Errorf("the icon of a package of five entries where four are allowed: %d, want 404", a.Status)
	}
}

// TestR_NUGET_024_AnIconOutsideItsLimitsIsNotLinked: a pushed package whose icon is larger than 1 MiB keeps the verdict of its push in
// the version's row, so the registration and the search link its license file at the flat container and leave its icon out, and the
// icon's route answers 404 (Q-NUGET-194). The icon is 1 MiB and one byte of one letter, a few kilobytes deflated; about two seconds.
func TestR_NUGET_024_AnIconOutsideItsLimitsIsNotLinked(t *testing.T) {
	e := newWriteEnv(t)
	r := e.replica("web-a")
	e.mustPush(r, "nuget-local", e.tokDev, nupkg(t, pkgSpec{
		id: "Acme.Large", version: "1.0.0",
		metadata: `<icon>icon.png</icon><license type="file">LICENSE.txt</license>`,
		entries:  map[string]string{"icon.png": "\x89PNG\r\n\x1a\n" + strings.Repeat("a", 1<<20-7), "LICENSE.txt": "MIT\n"},
	}))
	var reg struct {
		Items []struct {
			Items []struct {
				CatalogEntry struct {
					IconURL    string `json:"iconUrl"`
					LicenseURL string `json:"licenseUrl"`
				} `json:"catalogEntry"`
			} `json:"items"`
		} `json:"items"`
	}
	jsonOf(t, e.st.Do(r, "GET", "/api/nuget/it/nuget-local/v3/registration-semver2/acme.large/index.json", e.tokReader, nil), &reg)
	if len(reg.Items) != 1 || len(reg.Items[0].Items) != 1 {
		t.Fatalf("registration %+v", reg)
	}
	if c := reg.Items[0].Items[0].CatalogEntry; c.IconURL != "" || !strings.HasSuffix(c.LicenseURL, "/flatcontainer/acme.large/1.0.0/license") {
		t.Errorf("the catalog entry links the icon %q and the license %q", c.IconURL, c.LicenseURL)
	}
	var search struct {
		Data []struct {
			IconURL    string `json:"iconUrl"`
			LicenseURL string `json:"licenseUrl"`
		} `json:"data"`
	}
	jsonOf(t, e.st.Do(r, "GET", "/api/nuget/it/nuget-local/v3/search?q=acme.large", e.tokReader, nil), &search)
	if len(search.Data) != 1 || search.Data[0].IconURL != "" || !strings.HasSuffix(search.Data[0].LicenseURL, "/flatcontainer/acme.large/1.0.0/license") {
		t.Errorf("search %+v", search.Data)
	}
	if a := e.st.Do(r, "GET", "/api/nuget/it/nuget-local/v3/flatcontainer/acme.large/1.0.0/icon", e.tokReader, nil); a.Status != 404 {
		t.Errorf("the icon outside its limits: %d, want 404", a.Status)
	}
}
