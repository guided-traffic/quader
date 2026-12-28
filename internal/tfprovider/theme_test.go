package tfprovider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// themeAnswer answers the installation's theme as GET and PUT /api/v1/system/theme do.
func themeAnswer(theme string, declared bool) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		d := "false"
		if declared {
			d = "true"
		}
		_, _ = io.WriteString(w, `{"theme":"`+theme+`","declared":`+d+`}`)
	}
}

// TestR_UI_294_TheProviderSetsTheInstallationsTheme: quader_default_theme puts the theme with the provider's marker header and keeps
// the answer; its read is the GET; a theme the Helm values declare fails with the values' diagnostic and nothing is kept.
func TestR_UI_294_TheProviderSetsTheInstallationsTheme(t *testing.T) {
	ctx := context.Background()
	t.Run("put and read", func(t *testing.T) {
		s := newServer(t, themeAnswer("cold", false), themeAnswer("cold", false))
		a, _ := newTestAPI(t, s, 0)
		var diags diag.Diagnostics
		if got, ok := a.putTheme(ctx, "cold", &diags); !ok || got.theme != "cold" {
			t.Fatalf("put: %+v %v %v", got, ok, diags)
		}
		if got, ok := a.theme(ctx, &diags); !ok || got.theme != "cold" {
			t.Fatalf("read: %+v %v %v", got, ok, diags)
		}
		got := s.requests()
		if len(got) != 2 || got[0].method != http.MethodPut || got[0].path != "/api/v1/system/theme" || got[0].body != `{"theme":"cold"}` ||
			got[0].managedBy == "" || got[1].method != http.MethodGet {
			t.Errorf("requests %+v", got)
		}
	})
	t.Run("declared in the Helm values", func(t *testing.T) {
		s := newServer(t, problem(http.StatusConflict, "managed_by_config", `,"detail":"The installation's theme is declared in the configuration."`))
		a, _ := newTestAPI(t, s, 3)
		var diags diag.Diagnostics
		if _, ok := a.putTheme(ctx, "warm", &diags); ok || len(diags) != 1 {
			t.Fatalf("%v", diags)
		}
		if d := diags[0]; d.Summary() != "Declared in the installation's Helm values" || !strings.Contains(d.Detail(), "set the installation's theme to warm") {
			t.Errorf("%q %q", d.Summary(), d.Detail())
		}
		if n := len(s.requests()); n != 1 {
			t.Errorf("%d requests, want 1: a 409 is not retried", n)
		}
	})
}
