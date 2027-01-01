package tfprovider

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

// releaseCheckJSON is the answer of GET and PUT /api/v1/system/release-check with what the last check found.
func releaseCheckJSON(enabled string) string {
	return `{"enabled":` + enabled + `,"declared":false,"state":"update_available","running":{"version":"v1.2.0","builtAt":null,"revision":""},` +
		`"newest":{"version":"v1.2.3","releasedAt":null,"notesUrl":""},"checkedAt":null,"reason":null,"httpStatus":null}`
}

// TestR_OPS_1080_TheProviderSetsTheReleaseCheck: quader_release_check puts the switch and keeps the answer, its read shows a change made
// outside as drift, and what the check found is in no attribute, so a new version plans nothing. A switch the Helm values declare fails at
// the argument enabled with the server's sentence.
func TestR_OPS_1080_TheProviderSetsTheReleaseCheck(t *testing.T) {
	t.Run("put, read and drift", func(t *testing.T) {
		o := newObject(t, &object{next: []string{releaseCheckJSON("false")}})
		r := newRun(t, o, "quader_release_check")
		off := map[string]any{"enabled": false}
		if s := r.apply(r.plan(off)); s != "" {
			t.Fatal(s)
		}
		const put = `PUT /api/v1/system/release-check {"enabled":false}`
		if got, _ := o.writes(); len(got) != 1 || got[0] != put {
			t.Errorf("the create sent %q, want %q", got, put)
		}
		if got := attribute(t, r.state, "id"); got != releaseCheckID {
			t.Errorf("the ID is %s, want %s", got, releaseCheckID)
		}
		r.settled(off)
		o.doc = strings.Replace(releaseCheckJSON("false"), "1.2.3", "1.3.0", 1)
		r.refresh()
		r.settled(off)
		o.doc = releaseCheckJSON("true")
		r.refresh()
		if p := r.plan(off); !p.changes {
			t.Error("a switch turned on outside plans no change")
		}
	})
	t.Run("declared in the Helm values", func(t *testing.T) {
		const sentence = "The check for newer versions is declared in the configuration."
		s := newServer(t, problem(http.StatusConflict, "managed_by_config", `,"detail":"`+sentence+`"`))
		a, _ := newTestAPI(t, s, 3)
		var diags diag.Diagnostics
		if _, ok := a.putReleaseCheck(context.Background(), false, &diags); ok || len(diags) != 1 {
			t.Fatalf("%v", diags)
		}
		d, ok := diags[0].(diag.DiagnosticWithPath)
		if !ok || !d.Path().Equal(path.Root("enabled")) {
			t.Errorf("the error is not at the argument enabled: %#v", diags[0])
		}
		if s := diags[0]; s.Summary() != "Declared in the installation's Helm values" || !strings.Contains(s.Detail(), sentence) ||
			!strings.Contains(s.Detail(), "turn the check for newer versions off") {
			t.Errorf("%q %q", s.Summary(), s.Detail())
		}
		if n := len(s.requests()); n != 1 {
			t.Errorf("%d requests, want 1: a 409 is not retried", n)
		}
	})
}
