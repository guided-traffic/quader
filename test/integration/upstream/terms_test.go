//go:build integration

package upstream

import (
	"fmt"
	"time"

	"github.com/guided-traffic/quader/test/integration/stack"
)

// theRemoteNamesWhoConfirmed: the remote web/conda-anaconda keeps the latest confirmation of its provider's terms (R-REPO-062,
// Q-REPO-121420) for as long as it exists, whatever became of the audit log. created is the answer of its confirmed create, leaver an
// Owner of web whose account the test deletes.
func (f *fixture) theRemoteNamesWhoConfirmed(created stack.Response, leaver stack.Person) {
	t := f.t
	t.Helper()
	path := "/api/v1/projects/web/repositories/conda-anaconda"
	read := func() (map[string]any, map[string]any) {
		t.Helper()
		r := f.do(f.admin, "GET", path, nil)
		wantStatus(t, r, 200, "")
		doc := r.JSON(t)
		c, _ := doc["termsConfirmation"].(map[string]any)
		return doc, c
	}
	same := func(what string, want map[string]any) {
		t.Helper()
		if _, got := read(); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: the confirmation is %v, want %v", what, got, want)
		}
	}
	// The retention of the audit log takes the events' partition; here it takes the events.
	f.e.Exec("DELETE FROM audit_event WHERE action = 'repository.upstream_terms.accepted'")
	doc, first := read()
	at, err := time.Parse(time.RFC3339, fmt.Sprint(first["confirmedAt"]))
	if err != nil || time.Since(at).Abs() > time.Hour || first["preset"] != "anaconda-main" || first["version"] != "2025-07-15" ||
		first["url"] != "https://www.anaconda.com/legal/terms/terms-of-service" || first["confirmedBy"] != "user:"+f.admin.Name {
		t.Fatalf("without the audit log the remote says %v (%v)", first, err)
	}
	if got := created.JSON(t)["termsConfirmation"]; fmt.Sprint(got) != fmt.Sprint(first) {
		t.Errorf("the create answered %v, the read %v", got, first)
	}

	// A client cannot write it, and a write that asks for no terms leaves it.
	forged := map[string]any{"preset": "x", "version": "2030-01-01", "url": "https://example.com/", "confirmedAt": "2030-01-01T00:00:00Z", "confirmedBy": "user:x"}
	doc["termsConfirmation"], doc["description"] = forged, "a full document"
	wantStatus(t, f.do(f.admin, "PUT", path, doc, "If-Match", "*"), 200, "")
	same("a PUT that carries another", first)
	wantStatus(t, f.do(f.admin, "PATCH", path, map[string]any{"termsConfirmation": forged, "description": "a patch"}, "If-Match", "*", "Content-Type", "application/merge-patch+json"), 200, "")
	same("a PATCH that carries another", first)
	wantStatus(t, f.do(f.admin, "PATCH", path, map[string]any{"disabled": true}, "If-Match", "*", "Content-Type", "application/merge-patch+json"), 200, "")
	wantTermsRequired(t, f.do(leaver, "PATCH", path, map[string]any{"disabled": false}, "If-Match", "*", "Content-Type", "application/merge-patch+json"))
	same("a refused write", first)

	// The next confirmation replaces it, and a deleted account takes its name alone.
	on := f.do(leaver, "PATCH", path+"?termsAccepted=2025-07-15", map[string]any{"disabled": false}, "If-Match", "*", "Content-Type", "application/merge-patch+json")
	wantStatus(t, on, 200, "")
	_, second := read()
	if second["confirmedBy"] != "user:"+leaver.Name || second["confirmedAt"] == first["confirmedAt"] {
		t.Fatalf("after the second confirmation the remote says %v", second)
	}
	if got := on.JSON(t)["termsConfirmation"]; fmt.Sprint(got) != fmt.Sprint(second) {
		t.Errorf("the save answered %v, the read %v", got, second)
	}
	f.e.Exec("DELETE FROM principal WHERE kind = 'user' AND name = $1", leaver.Name)
	second["confirmedBy"] = nil
	same("the account of who confirmed is deleted", second)

	wantStatus(t, f.do(f.admin, "POST", path+"/move", map[string]any{"project": "ops"}), 200, "")
	path = "/api/v1/projects/ops/repositories/conda-anaconda"
	same("the remote moved to another project", second)
}
