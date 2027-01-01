package ansible

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// The tags of two members, as a virtual repository writes them before a role's id (formats.MemberTag).
var tagA, tagB = formats.MemberTag(3), formats.MemberTag(4)

// roleLookupOf is a lookup that holds one role whose id is the JSON value id.
func roleLookupOf(id string) []byte {
	return []byte(`{"count":1,"results":[{"id":` + id + `,"url":"/v1/roles/x/","related":{"versions":"/v1/roles/x/versions/"},"username":"acme","name":"web"}]}`)
}

// TestR_ANS_020_ARoleKeepsTheIdItsUpstreamGivesIt: a role is served under its upstream's id in the form it came, a number or the text of
// another Quader's virtual repository, one member tag for every virtual repository it came through; its facts, its versions and its archives
// are asked and kept under that id, which is also the name of its package. Unit tier, one document of a hundred bytes per id.
func TestR_ANS_020_ARoleKeepsTheIdItsUpstreamGivesIt(t *testing.T) {
	const repo = "https://quader.example/api/ansible/p/r/"
	f := New()
	a := remoteAdapter{f: f}
	rc := formats.RemoteContext{Upstream: upstreamRoot(t, "https://galaxy.example/api"), Discovery: &discovery{v3: "v3/", v1: "v1/"}}
	for raw, id := range map[string]string{
		`16`:                             "16",
		`"16"`:                           "16",
		`"` + tagA + `-16"`:              tagA + "-16",
		`"` + tagB + `-` + tagA + `-16"`: tagB + "-" + tagA + "-16",
		`"` + tagA + `-` + tagB + `-` + tagA + `-123456789012"`: tagA + "-" + tagB + "-" + tagA + "-123456789012",
	} {
		var named []string
		keep := func(pkg string) bool { named = append(named, pkg); return true }
		for what, render := range map[string]func() ([]byte, error){
			"the lookup": func() ([]byte, error) { return renderRoleLookup(roleLookupOf(raw), repo, "acme", "web", keep, false) },
			"the search": func() ([]byte, error) { return renderRoleSearch(roleLookupOf(raw), repo, nil, keep, false) },
		} {
			out, err := render()
			var page struct {
				Results []struct {
					ID      json.RawMessage
					URL     string
					Related map[string]string
				}
			}
			if err != nil || json.Unmarshal(out, &page) != nil || len(page.Results) != 1 {
				t.Errorf("%s of a role %s: %s %v", what, raw, out, err)
				continue
			}
			if r := page.Results[0]; string(r.ID) != raw || r.URL != repo+"v1/roles/"+id+"/" || r.Related["versions"] != r.URL+"versions/" {
				t.Errorf("%s of a role %s: %+v", what, raw, r)
			}
		}
		if len(named) != 2 || named[0] != "role/"+id || named[1] != "role/"+id {
			t.Errorf("the rules were asked for %v of a role %s, want its package role/%s", named, raw, id)
		}
		if facts, err := parseRoleFacts(roleLookupOf(raw)); err != nil || len(facts) != 1 || facts[0].ID != id {
			t.Errorf("the facts of a role %s: %+v %v", raw, facts, err)
		}

		pkg := RolePackage(id)
		if got, ok := f.Descriptor().Names.Normalize(strings.Replace(pkg, "role/", "Role/", 1)); !ok || got != pkg {
			t.Errorf("the name %s: %q %v", pkg, got, ok)
		}
		p, ok := f.PackageDocumentPath(pkg)
		if !ok || p.Path != "roles/"+id+"/versions.json" || f.Classify(p).Package != pkg {
			t.Fatalf("the document of %s: %q %v, its package %q", pkg, p.Path, ok, f.Classify(p).Package)
		}
		req, err := a.UpstreamRequest(context.Background(), rc, p, "page=1")
		if err != nil || req.URL.String() != "https://galaxy.example/api/v1/roles/"+id+"/versions/?page_size=50&page=1" {
			t.Errorf("the versions of %s are asked at %v, %v", pkg, req, err)
		}
		doc := []byte(`{"count":1,"results":[{"name":"1.0.0","download_url":"https://galaxy.example/api/v1/roles/archives/` + id + `/1.0.0.tar.gz"}]}`)
		maps, dropped, err := a.roleMappings([]string{"galaxy.example"}, doc, target{kind: kindRoleVersions, roleID: id})
		if err != nil || dropped != 0 || len(maps) != 1 || maps[0].Path.Path != RoleArchivePath(id, "1.0.0") ||
			!strings.HasSuffix(maps[0].Upstream, "/v1/roles/archives/"+id+"/1.0.0.tar.gz") || !a.InspectsFill(maps[0].Path) {
			t.Errorf("the archive of %s: %+v, %d dropped, %v", pkg, maps, dropped, err)
		}
	}
}

// TestR_ANS_020_ARoleHasOneSpellingOfItsId: an id that is no number the Galaxy gives and no text a virtual repository writes names no role,
// in a document, in a package's name and in a path, and every place that finds a role's id in a text finds what the grammar takes, so that
// the patterns, the rules and the grants meet one name of a role. Unit tier, microseconds.
func TestR_ANS_020_ARoleHasOneSpellingOfItsId(t *testing.T) {
	f := New()
	document := f.PackageDocumentRewrite()[0]
	stored := regexp.MustCompile(document.Pattern) // the database's pattern, which Go reads the same way
	for _, id := range []string{
		"", "0", "016", "1234567890123", "x", "-16", "--16", "16-", "16-16", "abcd-16", tagA, tagA + "-", tagA + "--16", tagA + "-016", tagA + "-0",
		strings.ToUpper(tagA) + "-16", tagA + "0-16", tagA + "-16-" + tagB, tagA + "_16", strings.Repeat(tagA+"-", 4) + "16", tagA + "-16\n", tagA + "-16/..",
	} {
		raw, _ := json.Marshal(id) //nolint:errcheck // a string
		if got := roleIDIn(raw); got != "" || roleIDOK(id) {
			t.Errorf("the id %q names the role %q", id, got)
		}
		// A name is folded before it is read, as every package's name of the format.
		if got, ok := f.Descriptor().Names.Normalize("role/" + id); ok && id == strings.ToLower(id) {
			t.Errorf("the name role/%s is taken as %q", id, got)
		}
		if p, ok := f.PackageDocumentPath("role/" + id); ok {
			t.Errorf("the name role/%s has the document %q", id, p.Path)
		}
		if info := f.Classify(formats.Path{Path: "roles/" + id + "/versions.json"}); info.Package != "" {
			t.Errorf("the path of %q names the package %q", id, info.Package)
		}
	}
	for _, raw := range []string{"", "null", "true", "16.0", "1e1", "-16", "0", "[16]", `{"id":16}`, `"16`} {
		if got := roleIDIn(json.RawMessage(raw)); got != "" {
			t.Errorf("the value %s names the role %q", raw, got)
		}
	}
	for _, id := range []string{"16", "123456789012", tagA + "-16", tagB + "-" + tagA + "-16", strings.Repeat(tagA+"-", 3) + "123456789012"} {
		if !roleIDOK(id) || len(id) > maxRoleID {
			t.Errorf("the id %q is refused", id)
		}
		if got := stored.ReplaceAllString(RolePackage(id), strings.ReplaceAll(document.Replacement, `\1`, "${1}")); got != "roles/"+id+"/versions.json" {
			t.Errorf("the document of %s: %q", RolePackage(id), got)
		}
		if got := string(rewriteRoleRoutes([]byte("v1/roles/"+id+"/versions/"), tagB)); got != "v1/roles/"+tagB+"-"+id+"/versions/" {
			t.Errorf("the route of %s at a virtual repository: %s", id, got)
		}
	}
}
