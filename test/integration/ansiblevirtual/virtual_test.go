//go:build integration

package ansiblevirtual

import (
	"net/http"
	"strings"
	"testing"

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
