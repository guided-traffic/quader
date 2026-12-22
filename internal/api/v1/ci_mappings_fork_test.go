package v1

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-CI-012 (Q-CI-9, the owner's option (c)): no option admits a fork's pipeline, so a mapping body that names the removed
// opt-in is refused as an unknown member at decode, 400 at its pointer, before any rule of the save. Microseconds.
func TestR_CI_012_AMappingThatOptsInToForkPipelinesIsRefusedAtDecode(t *testing.T) {
	var body ciMappingIn
	err := StrictUnmarshal([]byte(`{"name":"m","priority":10,"match":{"claim":"project_id","equals":"1"},`+
		`"grants":{"policies":["ci-read"]},"options":{"crossProjectSource":"read_only"}}`), &body)
	e := asProblem(t, err)
	if e.Status() != http.StatusBadRequest || len(e.Fields) != 1 || e.Fields[0].Pointer != "/options/crossProjectSource" || e.Fields[0].Rule() != errs.ReasonUnknownMember.String() {
		t.Fatalf("%d %+v", e.Status(), e.Fields)
	}
}
