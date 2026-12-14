//go:build integration

package genericremote

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// offlinePath is the runtime offline switch of R-REPO-031.
const offlinePath = "/api/v1/system/proxy-offline"

// Integration, area genericremote: two files of 64 bytes over one generic remote, the replica all-1 and a second replica web-2 on the
// same database. The administrator switches the global offline mode on through all-1 (R-REPO-031): within the bound of R-ARCH-018
// (cluster.epoch_poll_interval 1 s plus 1 s) web-2 serves the file it stored and answers the other with 404 not_cached_offline, and the
// stub is not asked; a PUT without If-Match is 428, one with the ETag read before the change 412, and the switch stays on; switched off
// again through web-2, all-1 fetches the other file within the bound. The generic remote is the cheapest client of the remote engine,
// which every format shares.
func TestR_REPO_031_TheRuntimeSwitchStopsEveryReplicaWithinThePoll(t *testing.T) {
	e := newEnv(t)
	e.repo("gr-off", nil, nil)
	e.start()
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "web-2", Role: "web", DialOverride: e.dial()})
	tool, other := bytesOf("tool ", 64), bytesOf("other ", 64)
	e.stub.file("v1/tool.tar.gz", "application/gzip", tool)
	e.stub.file("v1/other.tar.gz", "application/gzip", other)
	get := func(p string) testenv.Answer {
		t.Helper()
		return e.st.Do(web, http.MethodGet, "/files/"+project+"/gr-off/"+p, e.admin, nil)
	}
	served(t, "web-2 fills its cache before the switch", get("v1/tool.tar.gz"), tool)
	// The bound of R-ARCH-018 for a note of the change area upstream_state: one poll of the change log and a second of margin.
	const bound = 2 * time.Second

	read := e.st.Do(e.r, http.MethodGet, offlinePath, e.admin, nil)
	if read.Status != http.StatusOK || read.JSON(t)["enabled"] != false || read.JSON(t)["fromConfiguration"] != false || read.Header.Get("ETag") == "" {
		t.Fatalf("GET: %d %s ETag %q, want 200 off, not from the configuration", read.Status, snippet(read.Body), read.Header.Get("ETag"))
	}
	before := read.Header.Get("ETag")
	on := map[string]any{"enabled": true, "reason": "upstream incident"}
	if a := e.st.Do(e.r, http.MethodPut, offlinePath, e.admin, on); a.Status != http.StatusPreconditionRequired {
		t.Fatalf("PUT without If-Match: %d %s, want 428", a.Status, snippet(a.Body))
	}
	set := e.st.Do(e.r, http.MethodPut, offlinePath, e.admin, on, "If-Match", before)
	if set.Status != http.StatusOK || set.JSON(t)["enabled"] != true || set.JSON(t)["reason"] != "upstream incident" ||
		set.JSON(t)["changedBy"] != "user:ops" || set.Header.Get("ETag") == before {
		t.Fatalf("PUT on: %d %s ETag %q, want 200 on by user:ops with a new ETag", set.Status, snippet(set.Body), set.Header.Get("ETag"))
	}
	time.Sleep(bound)
	asked := e.stub.requests(http.MethodGet, "v1/other.tar.gz")
	served(t, "web-2 serves what it stored while offline", get("v1/tool.tar.gz"), tool)
	if a := get("v1/other.tar.gz"); a.Status != http.StatusNotFound || a.Code(t) != "not_cached_offline" {
		t.Fatalf("web-2 %s after the switch: %d %s, want 404 not_cached_offline", bound, a.Status, snippet(a.Body))
	}
	if n := e.stub.requests(http.MethodGet, "v1/other.tar.gz") - asked; n != 0 {
		t.Fatalf("web-2 asked the stub %d times while offline", n)
	}
	off := map[string]any{"enabled": false}
	if a := e.st.Do(web, http.MethodPut, offlinePath, e.admin, off, "If-Match", before); a.Status != http.StatusPreconditionFailed {
		t.Fatalf("PUT off with the ETag read before the change: %d %s, want 412", a.Status, snippet(a.Body))
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'proxy.global_offline_changed' AND details->>'to' = 'true'`); n != 1 {
		t.Fatalf("%d events of the switch turned on, want 1", n)
	}
	if a := e.st.Do(web, http.MethodPut, offlinePath, e.admin, off, "If-Match", set.Header.Get("ETag")); a.Status != http.StatusOK || a.JSON(t)["enabled"] != false {
		t.Fatalf("PUT off with the current ETag: %d %s, want 200 off", a.Status, snippet(a.Body))
	}
	time.Sleep(bound)
	served(t, "all-1 fetches again once the switch is off", e.get("gr-off", "v1/other.tar.gz"), other)
}
