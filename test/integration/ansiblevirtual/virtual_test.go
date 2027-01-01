//go:build integration

package ansiblevirtual

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/test/ansiblestub"
)

func TestR_ANS_024_AFirstPublishOfANameARemoteMemberServesIsRefusedWithoutManage(t *testing.T) {
	e := newEnv(t, options{})
	a, _ := e.publish(rVirtual, e.plain, spec("other", "stuff", "77.0.0"))
	if a.Status != http.StatusForbidden || errorCode(a) != "shadows_remote_package" {
		t.Fatalf("without manage: %d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM ansible_collection_versions WHERE name = 'other.stuff'`); n != 0 {
		t.Errorf("%d rows after the refusal", n)
	}
	if a, _ := e.publish(rVirtual, e.writer, spec("other", "stuff", "77.0.0")); a.Status != http.StatusAccepted {
		t.Errorf("with manage: %d %s", a.Status, a.Body)
	}
	// A name no remote member serves needs no manage.
	if a, _ := e.publish(rVirtual, e.plain, spec("mine", "fresh", "1.0.0")); a.Status != http.StatusAccepted {
		t.Errorf("a new name: %d %s", a.Status, a.Body)
	}
}

// TestR_ANS_023_AMergeThatCannotAskTheRemoteMemberServesThePartialListAndIsCompleteWhenTheStubIsBack (Q-ANS-44, the owner's option
// (b)): with the stub down, the local member's versions are served, marked partial and not cached; a collection no member answers for
// is the engine's failure. Integration over the stack.
func TestR_ANS_023_AMergeThatCannotAskTheRemoteMemberServesThePartialListAndIsCompleteWhenTheStubIsBack(t *testing.T) {
	e := newEnv(t, options{})
	if a, _ := e.publish(rLocal, e.writer, spec("acme", "tools", "9.0.0")); a.Status != http.StatusAccepted {
		t.Fatalf("publish: %d %s", a.Status, a.Body)
	}
	if err := e.stub.SetMode(ansiblestub.Mode{Down: ansiblestub.DownUnavailable}); err != nil {
		t.Fatal(err)
	}
	// The local member answers and the remote one cannot be asked (nothing of acme.tools is cached): the list is partial.
	list, a := e.versions(rVirtual, "acme", "tools", e.reader)
	if a.Status != http.StatusOK || list.Meta.Count != 1 {
		t.Fatalf("with the stub down: %d %s", a.Status, a.Body)
	}
	if cs := a.Header.Get("Cache-Status"); !strings.Contains(cs, "detail=partial") {
		t.Errorf("Cache-Status = %q", cs)
	}
	// A collection only the remote member could hold: no member answered, and the failure is the engine's own.
	if _, a := e.versions(rVirtual, "other", "stuff", e.reader); a.Status != http.StatusServiceUnavailable || errorCode(a) != "upstream_unavailable" {
		t.Errorf("no member answered: %d %s", a.Status, a.Body)
	}
	if err := e.stub.SetMode(ansiblestub.Mode{}); err != nil {
		t.Fatal(err)
	}
	list, a = e.versions(rVirtual, "acme", "tools", e.reader)
	if a.Status != http.StatusOK || list.Meta.Count != len(e.stubVersions("acme", "tools"))+1 {
		t.Errorf("after the stub is back: %d %s", a.Status, a.Body)
	}
}

// TestR_ANS_022_ARoleLookupPassesOverAMemberThatDoesNotAllowTheRole: the remote member delivers role/16 alone, so a lookup of another role
// through the virtual repository finds none and does not reach the member's upstream, and one of the allowed role is the member's answer.
// Integration, about 0.2 s beside the stack: two of the stub's roles, a few hundred bytes.
func TestR_ANS_022_ARoleLookupPassesOverAMemberThatDoesNotAllowTheRole(t *testing.T) {
	e := newEnv(t, options{allowed: []string{"role/16"}})
	for _, tc := range []struct {
		query string
		count float64
	}{{"owner__username=acme&name=rolex", 0}, {"owner__username=geerlingguy&name=pip", 1}} {
		a := e.get(rVirtual, "v1/roles/?"+tc.query, e.reader)
		if a.Status != http.StatusOK || a.JSON(t)["count"] != tc.count {
			t.Errorf("%s: %d %s, want %v role", tc.query, a.Status, a.Body, tc.count)
		}
		if n := e.stub.Counts().Requests(http.MethodGet, "/api/v1/roles/"); n != int(tc.count) {
			t.Errorf("%s: the stub saw %d lookups, want %v", tc.query, n, tc.count)
		}
	}
}

// TestR_ANS_022_ARoleOfAnotherQuadersVirtualRepositoryIsServedThroughAMember: the member's upstream answers as a virtual repository of
// another Quader does, so the role's id has the upstream's tag, and this repository puts its member's before it. The versions and the archive
// are found under that id, and the upstream is asked under its own. Integration, about 0.5 s beside the stack: one archive of a few hundred
// bytes.
func TestR_ANS_022_ARoleOfAnotherQuadersVirtualRepositoryIsServedThroughAMember(t *testing.T) {
	e := newEnv(t, options{})
	const upstreams = "0123456789abcdef-16"
	if err := e.stub.SetMode(ansiblestub.Mode{MemberTag: "0123456789abcdef"}); err != nil {
		t.Fatal(err)
	}
	id := formats.MemberTag(e.st.Number(`SELECT id FROM repositories WHERE key = $1`, rGalaxy)) + "-" + upstreams
	var doc struct {
		Results []struct {
			ID          any // a role's is a text here, a version's a number
			URL         string
			Name        string
			DownloadURL string `json:"download_url"`
		}
	}
	read := func(path string) {
		t.Helper()
		doc.Results = nil
		a := e.get(rVirtual, path, e.reader)
		if err := json.Unmarshal(a.Body, &doc); a.Status != http.StatusOK || err != nil || len(doc.Results) == 0 {
			t.Fatalf("%s: %d %s %v", path, a.Status, a.Body, err)
		}
	}
	read("v1/roles/?owner__username=geerlingguy&name=pip")
	if r := doc.Results[0]; r.ID != id || !strings.HasSuffix(r.URL, apiPath(rVirtual, "v1/roles/"+id+"/")) {
		t.Fatalf("lookup: %+v, want the id %s", r, id)
	}
	read("v1/roles/" + id + "/versions/?page_size=50")
	archive := apiPath(rVirtual, "v1/roles/archives/"+id+"/1.0.0.tar.gz")
	if r := doc.Results[0]; r.Name != "1.0.0" || !strings.HasSuffix(r.DownloadURL, archive) {
		t.Fatalf("versions: %+v, want the archive at %s", r, archive)
	}
	if a := e.get(rVirtual, "v1/roles/archives/"+id+"/1.0.0.tar.gz", e.reader); a.Status != http.StatusOK || len(a.Body) == 0 {
		t.Errorf("archive: %d, %d bytes", a.Status, len(a.Body))
	}
	if n := e.stub.Counts().Requests(http.MethodGet, "/api/v1/roles/archives/"+upstreams+"/1.0.0.tar.gz"); n != 1 {
		t.Errorf("the upstream saw %d requests for the archive under its own id, want 1", n)
	}
}
