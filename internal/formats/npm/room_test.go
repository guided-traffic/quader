package npm

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_NPM_007_APublishPassesTheGuardsRefusalOn: on a replica without room a publish answers 503 server_busy and stores nothing, and the
// deploy of a tarball ends with the guard's refusal. Unit over the kit's host, a tarball below 1 KB, milliseconds.
func TestR_NPM_007_APublishPassesTheGuardsRefusalOn(t *testing.T) {
	rf := newRepo(t)
	full := formattest.WorkLedger{Refuse: true}
	r, err := rf.h.Serve(full.In(t.Context()), http.MethodPut, "left-pad", bytes.NewReader(pubBody(t, "left-pad", "1.0.0", "latest", nil)), false,
		func(r *http.Request) { r.Header.Set("Content-Type", "application/json") })
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusServiceUnavailable || jsonOf(t, r)["code"] != errs.CodeServerBusy || full.Refused == 0 {
		t.Errorf("a publish: %d %s after %d refused charges, want 503 %s", r.Code, r.Body.String(), full.Refused, errs.CodeServerBusy)
	}
	if r := rf.get("left-pad"); r.Code != http.StatusNotFound {
		t.Errorf("the package after it: %d, want 404", r.Code)
	}
	tgz := deployTarball(t, [2]string{"package/package.json", `{"name":"left-pad","version":"1.0.0"}`})
	if _, _, err := readDeploy(full.In(t.Context()), &memSpool{b: tgz}, defaultReplica().cfg.Publish, "latest", "left-pad/-/left-pad-1.0.0.tgz"); !untrusted.NoRoom(err) {
		t.Errorf("a deploy: %v, want the guard's refusal", err)
	}
}
