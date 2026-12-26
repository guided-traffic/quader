//go:build integration

package ansiblelocal

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_ANS_060_ACollectionIsDeprecatedThroughTheManagementAPIAndServed: the management operation deprecates a whole collection of a
// local repository (R-API-085, R-ANS-060). The collection document serves deprecated: true at once, every version of it is marked in the
// screens' lists with the message the publisher gave, the filter deprecated finds it, a repeat changes nothing, a version is refused with
// the reason, a reader may not, and the DELETE clears it; Galaxy's PATCH of the collection document does the same on the protocol's
// route (Q-ANS-161) and names a task that is completed at once (Q-ANS-5393). The operation and the screens' reads go to a replica of the role api (Q-ARCH-1070). Cost: one tiny publish, a second replica and about sixteen requests, about two seconds.
func TestR_ANS_060_ACollectionIsDeprecatedThroughTheManagementAPIAndServed(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0")
	e.mustPublish("1.1.0")
	// The management operation and the screens' reads go to a replica of the role api, which serves no package protocol (R-ARCH-001).
	m := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	// The publishes wrote who depends on what (api-and-ui.md R-API-086): acme.tools uses community.general, which the list filtered by
	// dependsOn shows on the replica of the role api (no version of community.general is held, so none has a page with "Used by").
	if ans := e.st.Do(m, "GET", "/api/v1/packages?format=ansible&dependsOn=community.general", e.tokC, nil); ans.Status != 200 ||
		!strings.Contains(string(ans.Body), `"name":"acme.tools"`) {
		t.Errorf("the users of community.general: %d %s", ans.Status, ans.Body)
	}
	const op = "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme.tools/deprecation"
	if ans := e.st.Do(m, "PUT", op, e.tokC, map[string]any{"message": "x"}); ans.Status != 403 {
		t.Errorf("a reader: %d %s", ans.Status, ans.Body)
	}
	if ans := e.st.Do(m, "PUT", op, e.tokB, map[string]any{"version": "1.0.0"}); ans.Status != 422 || !strings.Contains(string(ans.Body), "whole collection") {
		t.Errorf("a version: %d %s", ans.Status, ans.Body)
	}
	before := e.eventCount("package.metadata_changed")
	for range 2 {
		if ans := e.st.Do(m, "PUT", op, e.tokB, map[string]any{"message": "Use acme.kit."}); ans.Status != 200 ||
			!strings.Contains(string(ans.Body), `"scope":"package"`) {
			t.Fatalf("%d %s", ans.Status, ans.Body)
		}
	}
	if e.eventCount("package.metadata_changed") != before+1 {
		t.Error("the event is not there once")
	}
	doc := e.get(e.tokC, "v3/collections/acme/tools/")
	if !strings.Contains(string(doc.Body), `"deprecated":true`) {
		t.Errorf("the collection document: %d %s", doc.Status, doc.Body)
	}
	id := e.packageID()
	if vs := e.st.Do(m, "GET", "/api/v1/packages/"+id+"/versions", e.tokC, nil); strings.Count(string(vs.Body), `"deprecation":{"message":"Use acme.kit.","scope":"package"}`) != 2 {
		t.Errorf("every version is marked: %s", vs.Body)
	}
	if l := e.st.Do(m, "GET", "/api/v1/packages?format=ansible&deprecated=true", e.tokC, nil); !strings.Contains(string(l.Body), `"name":"acme.tools"`) {
		t.Errorf("the filter: %s", l.Body)
	}
	if ans := e.st.Do(m, "DELETE", op, e.tokB, nil); ans.Status != 204 {
		t.Fatalf("clear: %d %s", ans.Status, ans.Body)
	}
	if doc := e.get(e.tokC, "v3/collections/acme/tools/"); !strings.Contains(string(doc.Body), `"deprecated":false`) {
		t.Errorf("the clear is not served: %s", doc.Body)
	}
	if l := e.st.Do(m, "GET", "/api/v1/packages?format=ansible&deprecated=true", e.tokC, nil); strings.Contains(string(l.Body), "acme.tools") {
		t.Errorf("the filter after the clear: %s", l.Body)
	}

	// Galaxy's PATCH of the collection document (Q-ANS-161), as galaxy_ng's clients send it: the same operation on the protocol's route.
	const collectionDoc = base + "v3/collections/acme/tools/"
	if ans := e.st.Do(e.r, "PATCH", collectionDoc, e.tokC, map[string]any{"deprecated": true}); ans.Status != 403 {
		t.Errorf("Galaxy's PATCH by a reader: %d %s", ans.Status, ans.Body)
	}
	if ans := e.st.Do(e.r, "PATCH", collectionDoc, e.tokB, map[string]any{"deprecated": true}); ans.Status != 202 {
		t.Fatalf("Galaxy's PATCH: %d %s", ans.Status, ans.Body)
	} else if _, task, ok := strings.Cut(string(ans.Body), base+"v3/collections/acme/tools/tasks/"); !ok {
		t.Fatalf("Galaxy's PATCH names no task: %s", ans.Body)
	} else if done := e.get(e.tokC, "v3/collections/acme/tools/tasks/"+strings.TrimRight(task, "\"}\n")); done.Status != 200 ||
		!strings.Contains(string(done.Body), `"state":"completed"`) {
		t.Fatalf("the task of Galaxy's PATCH: %d %s", done.Status, done.Body)
	}
	if l := e.st.Do(m, "GET", "/api/v1/packages?format=ansible&deprecated=true", e.tokC, nil); !strings.Contains(string(l.Body), `"name":"acme.tools"`) {
		t.Errorf("the filter after Galaxy's PATCH: %s", l.Body)
	}
	if ans := e.st.Do(e.r, "PATCH", collectionDoc, e.tokB, map[string]any{"deprecated": false}); ans.Status != 202 {
		t.Errorf("Galaxy's PATCH false: %d %s", ans.Status, ans.Body)
	}
	if doc := e.get(e.tokC, "v3/collections/acme/tools/"); !strings.Contains(string(doc.Body), `"deprecated":false`) {
		t.Errorf("the document after Galaxy's PATCH false: %s", doc.Body)
	}
}
