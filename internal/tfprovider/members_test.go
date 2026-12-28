package tfprovider

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// TestR_TFP_006_AMemberOnALaterPageIsFound: the member list of a project is read to its last page, once, so a member beyond the first
// page is no member the plan would add again, and a page that fails leaves no half list behind. Unit tier, milliseconds.
func TestR_TFP_006_AMemberOnALaterPageIsFound(t *testing.T) {
	var cursors []string
	page := func(body string) func(http.ResponseWriter, *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) {
			cursors = append(cursors, r.URL.Query().Get("cursor"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}
	}
	first := page(`{"items":[{"kind":"group","name":"leads","principal":"group:leads","project":"web","role":"owner"}],"nextCursor":"c2"}`)
	last := page(`{"items":[{"kind":"user","name":"zoe","principal":"user:zoe","project":"web","role":"reader"}],"nextCursor":null}`)
	refused := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }
	s := newServer(t, first, refused, first, last)
	a, _ := newTestAPI(t, s, 0)
	var diags diag.Diagnostics
	if m := a.member(t.Context(), "web", "group:leads", &diags); m.is || !diags.HasError() {
		t.Fatalf("a list whose second page was refused answered a member: %v", diags)
	}
	diags = nil
	m := a.member(t.Context(), "web", "user:zoe", &diags)
	if !m.is || !m.project || m.Role != "reader" || diags.HasError() {
		t.Fatalf("user:zoe of the second page: %+v %v", m, diags)
	}
	if m := a.member(t.Context(), "web", "group:leads", &diags); !m.is || len(s.requests()) != 4 {
		t.Errorf("the first page's member %v after %d requests, want 4", m.is, len(s.requests()))
	}
	if len(cursors) != 3 || cursors[2] != "c2" {
		t.Errorf("the pages were asked with the cursors %q", cursors)
	}
}
