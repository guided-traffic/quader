package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// carriedScripts is a reader of scripts that every format's packages carry.
type carriedScripts struct{ PackageScriptReader }

func (carriedScripts) Carries(string) bool { return true }

// TestR_UI_221_APackageFilesPathIsBounded: the scripts of a package file are asked for by a path of at most 1,024 characters, counted as
// characters; a longer one is refused at `file`. Unit, milliseconds, two paths.
func TestR_UI_221_APackageFilesPathIsBounded(t *testing.T) {
	s, _, _, _ := askedServer(t, twoNames(), askedSource{})
	s.o.PackageScripts = carriedScripts{}
	ask := func(file string) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/x", nil)
		s.GetPackageVersionScripts(w, r, view.ID("npm", "left-pad"), "1.0.0", gen.GetPackageVersionScriptsParams{File: &file})
		var p struct {
			Errors []struct{ Pointer string }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatalf("%v: %s", err, w.Body)
		}
		if len(p.Errors) != 1 {
			return w.Code, ""
		}
		return w.Code, p.Errors[0].Pointer
	}
	if code, field := ask(strings.Repeat("ä", 1025)); code != http.StatusUnprocessableEntity || field != "file" {
		t.Errorf("1,025 characters: %d at %q, want 422 at file", code, field)
	}
	if code, _ := ask(strings.Repeat("ä", 1024)); code == http.StatusUnprocessableEntity {
		t.Errorf("1,024 characters: %d, want the path taken", code)
	}
}
