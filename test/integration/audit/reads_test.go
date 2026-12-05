//go:build integration

package audit

import (
	"net/url"
	"testing"
	"time"

	itstack "github.com/guided-traffic/quader/test/integration/stack"
)

// TestR_OPS_017_AReadOfTheTrailIsAnEventOncePerQueryAndWindow: a read of the trail writes audit.read with the reader and the query,
// once per principal and query in the window (Q-OPS-474), across the replicas: the same list read again, its next page, the same read
// on another replica or the timeline of the same query (the screen's one look, follow-up of 2026-12-05) write nothing new, and a new
// filter or one event opened writes one more.
func TestR_OPS_017_AReadOfTheTrailIsAnEventOncePerQueryAndWindow(t *testing.T) {
	f := newAPIFx(t, itstack.Options{})
	want(t, f.cl.Do(f.admin.Name, "POST", policiesPath, policy("p")), 201, "")
	reads := func() int64 { return f.e.Number("SELECT count(*) FROM audit_event WHERE action = 'audit.read'") }
	from, to := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	query := "?action=authz.*&from=" + url.QueryEscape(from) + "&to=" + url.QueryEscape(to)
	list := rowsPath + query
	me := f.auditor.Name

	want(t, f.a.Do(me, "GET", list, nil), 200, "")
	want(t, f.a.Do(me, "GET", list, nil), 200, "")
	want(t, f.a.Do(me, "GET", list+"&limit=1", nil), 200, "")
	want(t, f.b.Do(me, "GET", list, nil), 200, "")
	want(t, f.b.Do(me, "GET", timelinePath+query, nil), 200, "")
	if n := reads(); n != 1 {
		t.Fatalf("%d audit.read events after one query read four times on two replicas and its timeline, want 1", n)
	}
	ev := f.find(t, "action=audit.read", 1)[0] // a read of its own: a new filter
	fl, _ := detail(ev, "filters").(map[string]any)
	if detail(ev, "read") != "rows" || fl["action"] != "authz.*" || detail(ev, "from") == nil || ev["actor"].(map[string]any)["name"] != "audrey" {
		t.Fatalf("%v", ev)
	}

	want(t, f.c.Do(me, "GET", list+"&outcome=success", nil), 200, "")
	if n := reads(); n != 3 {
		t.Fatalf("%d audit.read events after two new filters, want 3", n)
	}
	id := ev["id"].(string)
	want(t, f.a.Do(me, "GET", events+"/"+id, nil), 200, "")
	want(t, f.b.Do(me, "GET", events+"/"+id, nil), 200, "")
	want(t, f.a.Do(me, "GET", rowsPath+"/"+id+"/events", nil), 404, "not_found") // no row: nothing was read
	if n := reads(); n != 4 {
		t.Fatalf("%d audit.read events after one event read on two replicas and a missing row, want 4", n)
	}
	// The other reader's read is its own.
	want(t, f.a.Do(f.admin.Name, "GET", list, nil), 200, "")
	if n := reads(); n != 5 {
		t.Fatalf("%d audit.read events after another reader's read, want 5", n)
	}
}
