//go:build integration

package files

import (
	"encoding/json"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_STOR_020_ItemProperties drives the properties of items, the properties at deploy and the property sets through the whole
// chain of a web replica with the real decision point (storage.md R-STOR-009, R-STOR-020, R-STOR-021, api-and-ui.md R-API-026), and
// on the same stack the deploy by checksum, with repositories of its own (R-STOR-008, deployByChecksum).
// The bounds are made small so that crossing them costs a handful of items: max_recursive_items 3, max_values_per_item 5. Every file
// is a few bytes.
func TestR_STOR_020_ItemProperties(t *testing.T) {
	e := newEnv(t)
	e.breakGlass()
	e.user("writer")
	e.user("reader")
	e.user("deployer")
	e.user("partly")
	e.user("keeper")
	val := apitest.New(t, v1.EmbeddedYAML())
	r := e.newReplica("a", replicaOpts{validate: val, storage: func(s *config.Storage) {
		s.Properties.MaxRecursiveItems, s.Properties.MaxValuesPerItem = 3, 5
	}})
	r.createRepository("gen", nil)
	e.grant(r, "props", []string{"gen"}, authz.PatternLists{}, map[string][]string{
		"user:writer": {"read", "annotate", "deploy", "overwrite"}, "user:reader": {"read"}, "user:deployer": {"read", "deploy"},
		"user:partly": {"read"}, "user:keeper": {"read", "manage"},
	})
	e.grant(r, "props-partly", []string{"gen"}, authz.PatternLists{Include: []string{"a/**"}, Exclude: []string{"a/b/three.bin"}}, map[string][]string{
		"user:partly": {"annotate"},
	})
	waitFor(t, "the policy", 10*time.Second, func() bool { return r.get("reader", "/api/v1/projects/it/repositories/gen").status == 200 })
	for _, p := range []string{"a/one.bin", "a/two.bin", "a/b/three.bin"} {
		if res := r.put("admin", "/files/it/gen/"+p, p); res.status != 201 {
			t.Fatalf("deploy %s: %d %s", p, res.status, res.body)
		}
	}
	const props = "/api/v1/projects/it/repositories/gen/properties"
	patch := func(user, query, body string) response {
		t.Helper()
		return r.do(user, "PATCH", props+query, strings.NewReader(body), "Content-Type", "application/merge-patch+json")
	}
	read := func(user, query string) map[string][]string {
		t.Helper()
		res := r.get(user, props+query)
		if res.status != 200 {
			t.Fatalf("GET %s: %d %s", query, res.status, res.body)
		}
		var v struct{ Properties map[string][]string }
		if err := json.Unmarshal(res.body, &v); err != nil {
			t.Fatal(err)
		}
		return v.Properties
	}
	events := func() int { return len(r.rec.ofType(audit.EventArtifactPropertiesChanged)) }

	t.Run("R-STOR-020 R-API-026 a merge patch sets, replaces and removes keys; a read returns them, the reserved namespaces and the keys of one file", func(t *testing.T) {
		r := r.at(t)
		before := events()
		if res := patch("writer", "?path=a/one.bin", `{"stage":"qa","targets":["linux","darwin"]}`); res.status != 204 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got, want := read("reader", "?path=a/one.bin"), map[string][]string{"stage": {"qa"}, "targets": {"darwin", "linux"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("properties = %v, want %v", got, want)
		}
		if res := patch("writer", "?path=a/one.bin", `{"stage":"prod","targets":null}`); res.status != 204 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got, want := read("reader", "?path=a/one.bin&keys=stage&keys=targets"), map[string][]string{"stage": {"prod"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("properties = %v, want %v", got, want)
		}
		var v struct{ ReservedPrefixes, FileKeys []string }
		_ = json.Unmarshal(r.get("reader", props+"?path=a/one.bin").body, &v)
		if !slices.Contains(v.ReservedPrefixes, "quader.") || !slices.Contains(v.ReservedPrefixes, "npm.") {
			t.Errorf("reservedPrefixes = %v", v.ReservedPrefixes)
		}
		// The keys that describe one file of a version and not the version, which a version's block leaves out (Q-UI-2065).
		if !slices.Contains(v.FileKeys, "terraform.os") {
			t.Errorf("fileKeys = %v", v.FileKeys)
		}
		problemOf(t, r.get("reader", props+"?path=a/one.bin&keys=stage,targets"), 422, "validation_failed")
		if got := events() - before; got != 2 {
			t.Errorf("%d artifact.properties_changed for two requests", got)
		}
	})

	t.Run("R-STOR-020 a reader is refused, a reserved key is 422, the root is no item", func(t *testing.T) {
		r := r.at(t)
		problemOf(t, patch("reader", "?path=a/one.bin", `{"x":"1"}`), 403, "forbidden")
		problemOf(t, patch("writer", "?path=a/one.bin", `{"npm.deprecated":"no"}`), 422, "reserved_property")
		problemOf(t, r.do("writer", "DELETE", props+"?path=a/one.bin&keys=quader.x", nil), 422, "reserved_property")
		violation(t, patch("writer", "?path=a/one.bin", `{"a=b":"1"}`), "key")
		problemOf(t, patch("writer", "?path=", `{"x":"1"}`), 400, "invalid_path")
		problemOf(t, patch("writer", "?path=a/none.bin", `{"x":"1"}`), 404, "not_found")
	})

	t.Run("R-STOR-020 a recursive change is bounded, and an item's values are", func(t *testing.T) {
		r := r.at(t)
		m := problemOf(t, patch("writer", "?path=a&recursive=true", `{"team":"web"}`), 422, "property_subtree_too_large")
		if m["items"] != float64(5) || m["limit"] != float64(3) {
			t.Errorf("the problem names %v items and the limit %v", m["items"], m["limit"])
		}
		if res := patch("writer", "?path=a/b&recursive=true", `{"team":"web"}`); res.status != 204 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		for _, p := range []string{"a/b", "a/b/three.bin"} {
			if got := read("reader", "?path="+p)["team"]; !slices.Equal(got, []string{"web"}) {
				t.Errorf("%s team = %v", p, got)
			}
		}
		problemOf(t, patch("writer", "?path=a/two.bin", `{"v":["1","2","3","4","5","6"]}`), 422, "property_values_exceeded")
		if got := read("reader", "?path=a/two.bin"); len(got) != 0 {
			t.Errorf("a refused change wrote %v", got)
		}
		if res := r.do("writer", "DELETE", props+"?path=a/b&keys=team&recursive=true", nil); res.status != 204 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got := read("reader", "?path=a/b/three.bin"); len(got) != 0 {
			t.Errorf("after the delete: %v", got)
		}
	})

	t.Run("R-STOR-020 the reach of a recursive change is the change's own number, up to the bound, refused as the change is", func(t *testing.T) {
		r := r.at(t)
		type answer struct {
			Path         string
			Items, Limit int64
			TooMany      bool
		}
		reach := func(query string) (got answer) {
			t.Helper()
			res := r.get("writer", props+"/reach"+query)
			if err := json.Unmarshal(res.body, &got); err != nil || res.status != 200 {
				t.Fatalf("GET reach%s: %d %s", query, res.status, res.body)
			}
			return got
		}
		if got := reach("?path=a/b"); got.Path != "a/b" || got.Items != 2 || got.Limit != 3 || got.TooMany {
			t.Errorf("a folder with one file: %+v", got)
		}
		if got := reach("?path=a/one.bin"); got.Items != 1 || got.TooMany {
			t.Errorf("a file: %+v", got)
		}
		// Five items are at a and below it: the count stops at the bound, where the change is refused.
		if got := reach("?path=a"); got.Items != 3 || got.Limit != 3 || !got.TooMany {
			t.Errorf("past the bound: %+v", got)
		}
		// Who may not make the change learns no number: a reader, and one whom a single item below the folder is refused.
		problemOf(t, r.get("reader", props+"/reach?path=a/b"), 403, "forbidden")
		refused := problemOf(t, r.get("partly", props+"/reach?path=a/b"), 403, "forbidden")
		if text, _ := json.Marshal(refused); strings.Contains(string(text), "three.bin") {
			t.Errorf("the refusal names the item below: %s", text)
		}
		problemOf(t, patch("partly", "?path=a/b&recursive=true", `{"team":"web"}`), 403, "forbidden")
		problemOf(t, r.get("writer", props+"/reach?path="), 400, "invalid_path")
		problemOf(t, r.get("writer", props+"/reach?path=a/none"), 404, "not_found")
	})

	t.Run("R-STOR-009 a deploy carries properties by its header and its matrix parameters, with annotate", func(t *testing.T) {
		r := r.at(t)
		res := r.put("writer", "/files/it/gen;build.number=17;targets=linux,darwin/c/x.bin", "x",
			"Quader-Properties", `ci.run="8812", name=%"caf%c3%a9"`)
		if res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		want := map[string][]string{"build.number": {"17"}, "ci.run": {"8812"}, "name": {"café"}, "targets": {"darwin", "linux"}}
		if got := read("reader", "?path=c/x.bin"); !reflect.DeepEqual(got, want) {
			t.Errorf("properties = %v, want %v", got, want)
		}
		deployed := r.rec.ofType(audit.EventArtifactDeployed)
		var d struct{ Properties map[string][]string }
		_ = json.Unmarshal(deployed[len(deployed)-1].Details, &d)
		if len(d.Properties) != 4 {
			t.Errorf("artifact.deployed names %v", d.Properties)
		}
		// An overwrite keeps what it does not name.
		if res := r.put("writer", "/files/it/gen/c/x.bin", "y", "Quader-Properties", `ci.run="8813"`); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got := read("reader", "?path=c/x.bin"); !slices.Equal(got["ci.run"], []string{"8813"}) || !slices.Equal(got["build.number"], []string{"17"}) {
			t.Errorf("after the overwrite: %v", got)
		}
		problemOf(t, r.put("deployer", "/files/it/gen/c/y.bin", "y", "Quader-Properties", `a="1"`), 403, "forbidden")
		problemOf(t, r.get("admin", "/files/it/gen/c/y.bin"), 404, "not_found")
		problemOf(t, r.put("writer", "/files/it/gen/c/z.bin", "z", "Quader-Properties", `quader.x="1"`), 422, "reserved_property")
		problemOf(t, r.put("writer", "/files/it/gen/c/z.bin", "z", "Quader-Properties", `A="1"`), 400, "invalid_header")
		// A ; in a file name is a name, and a key with ; is no key on a read.
		if res := r.put("writer", "/files/it/gen/c/a;b=c.txt", "n"); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		if got := read("reader", "?path="+url.QueryEscape("c/a;b=c.txt")); len(got) != 0 {
			t.Errorf("a file name with ; carries %v", got)
		}
		problemOf(t, r.get("reader", "/files/it/gen;a=b/c/x.bin"), 404, "not_found")
	})

	t.Run("R-STOR-020 through a virtual repository the serving member's properties are read and never written", func(t *testing.T) {
		r := r.at(t)
		e := e.at(t)
		r.createRepository("npm-local", map[string]any{"format": "npm"})
		r.createRepository("npm-virtual", map[string]any{"format": "npm", "class": "virtual", "virtual": map[string]any{"members": []string{"npm-local"}}})
		e.exec(`INSERT INTO items (repo_id, path, parent_path, kind) SELECT id, 'acme', '', 'folder' FROM repositories WHERE key = 'npm-local'`)
		const local, virt = "/api/v1/projects/it/repositories/npm-local/properties", "/api/v1/projects/it/repositories/npm-virtual/properties"
		if res := r.do("admin", "PATCH", local+"?path=acme", strings.NewReader(`{"team":"web"}`), "Content-Type", "application/merge-patch+json"); res.status != 204 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		problemOf(t, r.do("admin", "PATCH", local+"?path=acme", strings.NewReader(`{"npm.x":"1"}`), "Content-Type", "application/merge-patch+json"), 422, "reserved_property")
		var v struct {
			Properties   map[string][]string
			ResolvedFrom string
		}
		waitFor(t, "the virtual repository's members", 10*time.Second, func() bool {
			res := r.get("admin", virt+"?path=acme")
			return res.status == 200 && json.Unmarshal(res.body, &v) == nil && v.ResolvedFrom == "npm-local"
		})
		if !slices.Equal(v.Properties["team"], []string{"web"}) {
			t.Errorf("through the virtual repository: %v", v.Properties)
		}
		res := r.do("admin", "PATCH", virt+"?path=acme", strings.NewReader(`{"team":"x"}`), "Content-Type", "application/merge-patch+json")
		problemOf(t, res, 422, "not_applicable")
		problemOf(t, r.get("admin", virt+"/reach?path=acme"), 422, "not_applicable")
	})

	t.Run("R-STOR-021 property sets: create, assign, refuse a delete while assigned, delete", func(t *testing.T) {
		r := r.at(t)
		const sets = "/api/v1/property-sets"
		body := map[string]any{
			"name": "build", "description": "What the CI records.",
			"properties": []map[string]any{
				{"property": "build.number", "valueType": "any", "defaultValue": nil, "allowedValues": []string{}},
				{"property": "qa.status", "valueType": "single", "defaultValue": "pending", "allowedValues": []string{"pending", "passed"}},
			},
			"repositories": []string{"it/gen", "it/npm-local"},
		}
		res := r.postJSON("admin", sets, body)
		if res.status != 201 || res.hdr("ETag") != `"1"` {
			t.Fatalf("%d %s %s", res.status, res.hdr("ETag"), res.body)
		}
		problemOf(t, r.postJSON("admin", sets, body), 409, "already_exists")
		problemOf(t, r.postJSON("reader", sets, body), 403, "forbidden")
		violation(t, r.postJSON("admin", sets, map[string]any{
			"name":       "bad",
			"properties": []map[string]any{{"property": "npm.x", "valueType": "any", "defaultValue": nil, "allowedValues": []string{}}},
		}), "reserved")
		res = r.postJSON("admin", sets, map[string]any{"name": "bad", "properties": []map[string]any{}, "repositories": []string{"it/nope", "it/npm-virtual"}})
		violation(t, res, "unknown")
		violation(t, res, "virtual")
		// A repository's own answer, to a reader and to who assigns, names no other repository of the set (SR-135): the reader here
		// reads gen and not npm-local, which shares it.
		ownSets := func(what string, res response) {
			t.Helper()
			var list struct{ Items []map[string]any }
			if err := json.Unmarshal(res.body, &list); err != nil || res.status != 200 || len(list.Items) != 1 || list.Items[0]["name"] != "build" {
				t.Fatalf("%s: %d %s", what, res.status, res.body)
			}
			if got := slices.Sorted(maps.Keys(list.Items[0])); !slices.Equal(got, []string{"description", "name", "properties"}) {
				t.Errorf("%s answers the members %v", what, got)
			}
		}
		ownSets("GET", r.get("reader", "/api/v1/projects/it/repositories/gen/property-sets"))
		// Whoever manages the repository sees every set to choose from, one no repository has as well, and no set's repositories.
		if res := r.postJSON("admin", sets, map[string]any{"name": "spare", "properties": []map[string]any{}}); res.status != 201 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		var offered struct{ Items []map[string]any }
		res = r.get("keeper", "/api/v1/projects/it/repositories/gen/property-sets/available")
		if err := json.Unmarshal(res.body, &offered); err != nil || res.status != 200 || len(offered.Items) != 2 ||
			offered.Items[0]["name"] != "build" || offered.Items[1]["name"] != "spare" {
			t.Fatalf("what a manager chooses from: %d %s", res.status, res.body)
		}
		if got := slices.Sorted(maps.Keys(offered.Items[0])); !slices.Equal(got, []string{"description", "name", "properties"}) {
			t.Errorf("an offered set answers the members %v", got)
		}
		problemOf(t, r.get("keeper", sets), 403, "forbidden")
		problemOf(t, r.get("writer", "/api/v1/projects/it/repositories/gen/property-sets/available"), 403, "forbidden")
		if res := r.get("admin", "/api/v1/projects/it/repositories/npm-virtual/property-sets/available"); res.status != 200 || string(res.body) != "{\"items\":[]}\n" {
			t.Errorf("a virtual repository: %d %q", res.status, res.body)
		}
		m := problemOf(t, r.do("admin", "DELETE", sets+"/build", nil), 409, "property_set_in_use")
		if !reflect.DeepEqual(m["repositories"], []any{"it/gen", "it/npm-local"}) {
			t.Errorf("the problem names %v", m["repositories"])
		}
		put := func(user, repo string, names []string) response {
			b, _ := json.Marshal(map[string]any{"sets": names})
			return r.do(user, "PUT", "/api/v1/projects/it/repositories/"+repo+"/property-sets", strings.NewReader(string(b)), "Content-Type", "application/json")
		}
		problemOf(t, put("reader", "gen", nil), 403, "forbidden")
		violation(t, put("admin", "gen", []string{"nope"}), "unknown")
		ownSets("PUT", put("admin", "gen", []string{"build"})) // changes nothing: no revision
		for _, repo := range []string{"gen", "npm-local"} {
			if res := put("admin", repo, []string{}); res.status != 200 {
				t.Fatalf("%s: %d %s", repo, res.status, res.body)
			}
		}
		got := r.get("admin", sets+"/build")
		if got.hdr("ETag") != `"3"` {
			t.Errorf("an assignment through the repository raises the set's revision: %s", got.hdr("ETag"))
		}
		problemOf(t, r.do("admin", "DELETE", sets+"/build", nil, "If-Match", `"1"`), 412, "precondition_failed")
		if res := r.do("admin", "DELETE", sets+"/build", nil, "If-Match", `"3"`); res.status != 204 {
			t.Fatalf("%d %s", res.status, res.body)
		}
		for _, ev := range []string{audit.EventPropertySetCreated, audit.EventPropertySetRepositoriesChanged, audit.EventPropertySetDeleted} {
			if len(r.rec.ofType(ev)) == 0 {
				t.Errorf("no %s", ev)
			}
		}
	})

	deployByChecksum(t, e, r)
}
