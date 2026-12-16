//go:build integration

package ansiblelocal

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestR_ANS_026_ThePackageScreensShowACollection: the package list shows the collection with its description and tags, the versions are
// ordered by semantic-version precedence, and the version details carry the licenses, the metadata of the manifest and the README
// read from the archive (R-ANS-026, R-API-029); the collection document names the screens' latest version as its highest (R-ANS-004).
func TestR_ANS_026_ThePackageScreensShowACollection(t *testing.T) {
	e := newEnv(t)
	for _, v := range []string{"1.0.0", "1.10.0", "1.2.0", "2.0.0-rc.1"} {
		s := spec(v)
		s.Info = map[string]any{"tags": []string{"tools", "acme"}, "authors": []string{"Ada <ada@example.com>"}, "repository": "https://git.example/acme/tools"}
		if a := e.publish(e.tokA, specBytes(s), true); a.Status != 202 {
			t.Fatalf("publish %s: %d %s", v, a.Status, a.Body)
		}
	}
	list := e.st.Do(e.r, "GET", "/api/v1/packages?format=ansible", e.tokC, nil)
	items, _ := list.JSON(t)["items"].([]any)
	if list.Status != 200 || len(items) != 1 {
		t.Fatalf("list: %d %s", list.Status, list.Body)
	}
	first := items[0].(map[string]any)
	if first["name"] != "acme.tools" || first["description"] != "A test collection." || first["latestVersion"] != "1.10.0" {
		t.Errorf("the list shows %v", first)
	}
	t.Run("R-ANS-004 the collection document's highest version is the screens' latest version", func(t *testing.T) {
		e := e.at(t)
		// The highest release, though 2.0.0-rc.1 has the higher precedence (Q-ANS-158).
		var col struct {
			HighestVersion struct{ Version string } `json:"highest_version"`
		}
		if a := e.get(e.tokC, "v3/collections/acme/tools/"); a.Status != 200 || json.Unmarshal(a.Body, &col) != nil || col.HighestVersion.Version != "1.10.0" {
			t.Errorf("the collection: %d %s", a.Status, a.Body)
		}
	})
	if found := e.st.Do(e.r, "GET", "/api/v1/packages?format=ansible&q=test+collection", e.tokC, nil); found.Status != 200 || len(found.JSON(t)["items"].([]any)) != 1 {
		t.Errorf("search by description: %d %s", found.Status, found.Body)
	}
	if found := e.st.Do(e.r, "GET", "/api/v1/packages?format=ansible&keyword=acme", e.tokC, nil); found.Status != 200 || len(found.JSON(t)["items"].([]any)) != 1 {
		t.Errorf("search by tag: %d %s", found.Status, found.Body)
	}
	lookup := e.st.Do(e.r, "GET", "/api/v1/packages/lookup?format=ansible&name=ACME.Tools", e.tokC, nil)
	if lookup.Status != 200 {
		t.Fatalf("lookup: %d %s", lookup.Status, lookup.Body)
	}
	id, _ := lookup.JSON(t)["id"].(string)
	vers := e.st.Do(e.r, "GET", "/api/v1/packages/"+id+"/versions?sort=-version", e.tokC, nil)
	var got []string
	for _, it := range vers.JSON(t)["items"].([]any) {
		got = append(got, it.(map[string]any)["version"].(string))
	}
	if !slices.Equal(got, []string{"2.0.0-rc.1", "1.10.0", "1.2.0", "1.0.0"}) {
		t.Errorf("versions by precedence: %v\n%s", got, vers.Body)
	}
	d := e.st.Do(e.r, "GET", "/api/v1/packages/"+id+"/versions/1.10.0", e.tokC, nil)
	if d.Status != 200 {
		t.Fatalf("details: %d %s", d.Status, d.Body)
	}
	detail := d.JSON(t)
	md, _ := detail["metadata"].(map[string]any)
	if detail["hasReadme"] != true || md["requiresAnsible"] != ">=2.14.0" || md["repositoryUrl"] != "https://git.example/acme/tools" {
		t.Errorf("details %v", detail)
	}
	if licenses, _ := detail["licenses"].([]any); len(licenses) != 1 || licenses[0] != "MIT" {
		t.Errorf("licenses %v", detail["licenses"])
	}
	readme := e.st.Do(e.r, "GET", "/api/v1/packages/"+id+"/versions/1.10.0/readme", e.tokC, nil)
	if readme.Status != 200 || !strings.Contains(string(readme.Body), "Tools for the tests") {
		t.Errorf("README: %d %s", readme.Status, readme.Body)
	}

	// R-ANS-026: the README comes from the row the publish's generation stored, not from the archive: a changed row is what the screen
	// shows; a version without the row streams its archive as before.
	e.st.Exec(`UPDATE ansible_doc_files SET body = '# From the row' WHERE name = 'acme.tools' AND version = '1.10.0' AND file_name = 'README.md'`)
	if r := e.st.Do(e.r, "GET", "/api/v1/packages/"+id+"/versions/1.10.0/readme", e.tokC, nil); r.Status != 200 || !strings.Contains(string(r.Body), "From the row") {
		t.Errorf("README from the row: %d %s", r.Status, r.Body)
	}
	e.st.Exec(`DELETE FROM ansible_doc_files WHERE name = 'acme.tools' AND version = '1.2.0' AND file_name = 'README.md'`)
	if r := e.st.Do(e.r, "GET", "/api/v1/packages/"+id+"/versions/1.2.0/readme", e.tokC, nil); r.Status != 200 || !strings.Contains(string(r.Body), "Tools for the tests") {
		t.Errorf("README from the archive: %d %s", r.Status, r.Body)
	}
}
