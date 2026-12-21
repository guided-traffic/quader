//go:build integration

package vsxremote

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/vsxstub"
)

// Integration, area vsxremote: the gallery's identifiers (R-VSX-009). An editor that installed an extension from open-vsx.org names it
// by Open VSX's UUID in its update check: the remote asks the upstream once and keeps its answer, and the answer names the extension by
// the UUID the editor asked with. Quader's own UUID is resolved from the rows without the upstream.
func TestR_VSX_009_AForeignUUIDIsResolvedOnceAndKept(t *testing.T) {
	e := newEnv(t)
	spec := vsxtest.Spec{Namespace: "Acme", Name: "Hello", Version: "1.0.0"}
	e.stub.Add("hub", vsxstub.Version{Spec: spec, Published: published})
	const foreign = "0b8d2c64-7b6c-4a41-9c3e-5a0f1e2d3c4b"
	const unknown = "0b8d2c64-7b6c-4a41-9c3e-000000000000"
	e.stub.UUID("hub", "Acme.Hello", strings.ToUpper(foreign))
	byID := func(id string) string {
		return `{"filters":[{"criteria":[{"filterType":4,"value":"` + id + `"},{"filterType":8,"value":"Microsoft.VisualStudio.Code"}],` +
			`"pageNumber":1,"pageSize":1}],"flags":950}`
	}
	uuidAsked := func() int { return e.stub.Counts().OfKind(vsxstub.KindUUID, http.MethodGet) }

	for round := range 2 {
		got, _ := e.query(byID(strings.ToUpper(foreign)))
		if n := got.named(); !slices.Equal(n, []string{"Acme.Hello 1.0.0@universal"}) || got.Results[0].Extensions[0].ExtensionID != strings.ToUpper(foreign) {
			t.Fatalf("round %d: %v %+v", round, n, got.Results[0].Extensions)
		}
		if none, _ := e.query(byID(unknown)); len(none.Results[0].Extensions) != 0 {
			t.Errorf("round %d: a UUID the upstream does not know names %v", round, none.named())
		}
	}
	if n := uuidAsked(); n != 2 {
		t.Errorf("the upstream was asked %d times for UUIDs, want once for each of the two", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND path = $2`, e.repoID(remote),
		"api/v2/-/query/-/uuid/"+foreign); n != 1 {
		t.Errorf("the answer for the UUID is kept %d times", n)
	}
	own := names.ExtensionUUID(names.ID{Namespace: "acme", Name: "hello"})
	if got, _ := e.query(byID(own)); len(got.Results[0].Extensions) != 1 || got.Results[0].Extensions[0].ExtensionID != own {
		t.Errorf("Quader's UUID names %v", got.named())
	}
	if n := uuidAsked(); n != 2 {
		t.Errorf("Quader's UUID asked the upstream: %d requests for UUIDs", n)
	}
}
