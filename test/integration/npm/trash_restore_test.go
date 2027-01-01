//go:build integration

package npm

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
)

// TestR_STOR_023_ARestoredNpmVersionIsListedAgain: a version deleted into the trash can and restored by its deletion's id is listed by
// the package document again, its tarball is served, and the tombstone its deletion wrote is lifted (R-NPM-008), over HTTP against the
// whole application, without the npm client; a provenance bundle whose tarball was purged brings no version back. Integration, area npm,
// three publishes of a few hundred bytes; about one second beside the replica's start.
func TestR_STOR_023_ARestoredNpmVersionIsListedAgain(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.4.0"})
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.5.0"})
	listed := func() map[string]any {
		t.Helper()
		doc := e.get(a, "npm-local", "widget", e.tokA)
		var body struct {
			Versions map[string]any `json:"versions"`
		}
		if doc.Status != 200 || json.Unmarshal(doc.Body, &body) != nil {
			t.Fatalf("the package document: %d %s", doc.Status, doc.Body)
		}
		return body.Versions
	}

	if ans := e.st.Do(a, "DELETE", "/files/it/npm-local/widget/-/widget-1.4.0.tgz", e.tokA, nil); ans.Status != 204 {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	if _, ok := listed()["1.4.0"]; ok || e.tombstones("npm-local", "widget") != 1 {
		t.Fatalf("after the delete: listed %v, %d tombstones", listed(), e.tombstones("npm-local", "widget"))
	}
	ans := e.st.Do(a, "GET", "/api/v1/trash-can/operations?repository=it/npm-local", e.tokA, nil)
	var ops struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if ans.Status != 200 || json.Unmarshal(ans.Body, &ops) != nil || len(ops.Items) != 1 {
		t.Fatalf("the trash can's deletions: %d %s", ans.Status, ans.Body)
	}
	if ans := e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokC, map[string]any{"operationId": ops.Items[0].ID}); ans.Status != 403 {
		t.Errorf("a reader's restore answered %d %s", ans.Status, ans.Body)
	}
	ans = e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": ops.Items[0].ID})
	var res struct {
		Restored, Skipped int
	}
	if ans.Status != 200 || json.Unmarshal(ans.Body, &res) != nil || res.Restored == 0 || res.Skipped != 0 {
		t.Fatalf("restore: %d %s", ans.Status, ans.Body)
	}
	if _, ok := listed()["1.4.0"]; !ok {
		t.Errorf("the package document lists %v after the restore", listed())
	}
	if n := e.tombstones("npm-local", "widget"); n != 0 {
		t.Errorf("%d tombstones after the restore", n)
	}
	if got := e.get(a, "npm-local", "widget/-/widget-1.4.0.tgz", e.tokA); got.Status != 200 {
		t.Errorf("the restored tarball answers %d", got.Status)
	}
	if n := e.versions("npm-local", "widget"); n != 2 {
		t.Errorf("%d live versions, want 2", n)
	}

	// The bundle deleted by hand, then the version, whose tarball is purged: the bundle alone brings no version back (Q-NPM-136).
	const file = "/files/it/npm-local/widget/-/widget-1.6.0"
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.6.0", Sigstore: []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle+json;version=0.3"}`)})
	for _, p := range []string{file + ".sigstore", file + ".tgz"} {
		if ans := e.st.Do(a, "DELETE", p, e.tokA, nil); ans.Status != 204 {
			t.Fatalf("delete %s: %d %s", p, ans.Status, ans.Body)
		}
	}
	const entry = "repository=it/npm-local&path=widget/-/widget-1.6.0"
	if ans := e.st.Do(a, "DELETE", "/api/v1/trash-can/items?"+entry+".tgz", e.tokA, nil); ans.Status/100 != 2 {
		t.Fatalf("purge the tarball: %d %s", ans.Status, ans.Body)
	}
	op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = 'widget/-/widget-1.6.0.sigstore' AND trashed_at IS NOT NULL`)
	ans = e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": op})
	if ans.Status != 200 || json.Unmarshal(ans.Body, &res) != nil || res.Restored != 1 || res.Skipped != 0 {
		t.Errorf("the restore of a bundle alone: %d %s", ans.Status, ans.Body)
	}
	if n := e.versions("npm-local", "widget"); n != 2 {
		t.Errorf("%d live versions after the bundle's restore, want 2", n)
	}
}

// TestR_AUTHZ_018_ARestoreAndAPermanentRemovalAskThePackagesOwners: a restore leaves the versions of a package the caller is no owner of in
// the trash can with package_owned_by_other_owner and brings the caller's own back from the same folder; a permanent removal of such a
// package answers 403 and removes nothing. The owner and a holder of manage restore, and the restore adds no owner; the owner removes for
// good. Integration, area npm, over HTTP without the npm client, two publishes of a few hundred bytes; about one second beside the
// replica's start.
func TestR_AUTHZ_018_ARestoreAndAPermanentRemovalAskThePackagesOwners(t *testing.T) {
	e := newEnv(t)
	dora := e.st.User("dora")
	e.st.Policy("npm-managers", []string{"read", "deploy", "delete", "manage"}, []string{"npm-local"}, dora)
	lead, ben, manager := e.tokA, e.tokB, e.st.Token(dora, scope.Default())
	r := e.replica("web-a")
	const theirs, own, owned = "@acme/widget", "@acme/gadget", "package_owned_by_other_owner"
	e.mustPublish(r, "npm-local", lead, pkg{Name: theirs, Version: "1.4.0"})
	e.mustPublish(r, "npm-local", ben, pkg{Name: own, Version: "2.0.0"})
	remove := func(name, token string) {
		t.Helper()
		if a := e.st.Do(r, "DELETE", "/files/it/npm-local/"+name, token, nil); a.Status != 204 {
			t.Fatalf("the deletion of %s: %d %s", name, a.Status, a.Body)
		}
	}
	// restore answers how many files came back and the codes of those that stayed.
	restore := func(token string, body map[string]any) (int, []string) {
		t.Helper()
		a := e.st.Do(r, "POST", "/api/v1/trash-can/restorations", token, body)
		var res struct {
			Restored, Skipped int
			Messages          []struct{ Code string }
		}
		if a.Status != 200 || json.Unmarshal(a.Body, &res) != nil || res.Skipped != len(res.Messages) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		var codes []string
		for _, m := range res.Messages {
			codes = append(codes, m.Code)
		}
		return res.Restored, codes
	}
	live := func(want string) {
		t.Helper()
		if got := fmt.Sprintf("%d of theirs, %d own", e.versions("npm-local", theirs), e.versions("npm-local", own)); got != want {
			t.Fatalf("live are %s, want %s", got, want)
		}
	}
	deletion := func(name string) map[string]any {
		return map[string]any{"operationId": e.st.Text(`SELECT trash_operation::text FROM items WHERE path LIKE $1 AND trashed_at IS NOT NULL`, name+"/%")}
	}
	folder := map[string]any{"source": map[string]string{"repository": "it/npm-local", "path": "@acme"}}

	remove(theirs, lead)
	remove(own, ben)
	if n, codes := restore(ben, deletion(theirs)); n != 0 || !slices.Equal(codes, []string{owned}) {
		t.Errorf("a restore by who is no owner brings back %d and says %q", n, codes)
	}
	live("0 of theirs, 0 own")
	for _, query := range []string{"repository=it/npm-local&path=@acme/widget", "repository=it/npm-local&path=@acme"} {
		if a := e.st.Do(r, "DELETE", "/api/v1/trash-can/items?"+query, ben, nil); a.Status != 403 || !contains(string(a.Body), owned) {
			t.Errorf("a permanent removal of %s by who is no owner: %d %s", query, a.Status, a.Body)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE '@acme/%' AND kind = 'file' AND trashed_at IS NOT NULL`); n != 2 {
		t.Fatalf("%d files lie in the trash can after the refused removals, want both", n)
	}
	if n, codes := restore(ben, folder); n != 1 || !slices.Equal(codes, []string{owned}) {
		t.Errorf("a restore of a folder of two owners brings back %d and says %q, want the caller's own alone", n, codes)
	}
	live("0 of theirs, 1 own")
	for _, token := range []string{lead, manager} {
		if n, codes := restore(token, deletion(theirs)); n != 1 || codes != nil {
			t.Errorf("a restore by the owner or a holder of manage brings back %d and says %q", n, codes)
		}
		live("1 of theirs, 1 own")
		remove(theirs, lead)
	}
	if n := e.st.Number(`SELECT count(*) FROM package_owner WHERE package_name = $1`, theirs); n != 1 {
		t.Errorf("the package has %d owners after the restores, want the one who published it", n)
	}
	if a := e.st.Do(r, "DELETE", "/api/v1/trash-can/items?repository=it/npm-local&path=@acme/widget", lead, nil); a.Status != 204 {
		t.Errorf("the owner's permanent removal: %d %s", a.Status, a.Body)
	}
}
