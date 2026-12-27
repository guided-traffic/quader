package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_UI_293_TheFirstPaintTakesTheReadersThemeElseTheInstallations: the page of a signed-in reader is painted in the theme they
// chose; a reader without a choice, a request without a valid session and a failed read are painted in the installation's theme.
func TestR_UI_293_TheFirstPaintTakesTheReadersThemeElseTheInstallations(t *testing.T) {
	stored := map[string]string{"u1": "cold"}
	own := func(_ context.Context, id string) (string, error) { return stored[id], nil }
	installation := func(context.Context) string { return "warm" }
	theme := uiThemeOf(fakeSessions{valid: "good"}, unthrottled, own, installation)
	req := func(cookie string) string {
		r := httptest.NewRequest("GET", "/ui/en/", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: cookie})
		}
		return theme(r)
	}
	if got := req("good"); got != "cold" {
		t.Errorf("the reader's own theme: %q", got)
	}
	for name, cookie := range map[string]string{"no session": "", "a forged cookie": "forged"} {
		if got := req(cookie); got != "warm" {
			t.Errorf("%s: %q, want the installation's theme", name, got)
		}
	}
	delete(stored, "u1")
	if got := req("good"); got != "warm" {
		t.Errorf("a reader without a choice: %q", got)
	}
	failing := uiThemeOf(fakeSessions{valid: "good"}, unthrottled, func(context.Context, string) (string, error) { return "cold", errors.New("down") }, installation)
	r := httptest.NewRequest("GET", "/ui/en/", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "good"})
	if got := failing(r); got != "warm" {
		t.Errorf("a failed read: %q", got)
	}
}

// TestR_BAS_128_TheBastionsReceiveTheInstallationsLanguage: the configuration's display names the language ui.default_locale declares,
// English without one.
func TestR_BAS_128_TheBastionsReceiveTheInstallationsLanguage(t *testing.T) {
	for declared, want := range map[string]string{"": "en", "de": "de"} {
		a := &App{cfg: &config.Config{}}
		a.cfg.UI.DefaultLocale = declared
		if d, err := a.bastionDisplay(t.Context()); err != nil || d.DefaultLocale != want {
			t.Errorf("ui.default_locale %q: %+v %v, want %s", declared, d, err, want)
		}
	}
}

// TestR_UI_294_TheInstallationsThemeWithoutTheSystemState: a replica without the system state paints its pages in the theme the
// configuration declares, else in the factory theme.
func TestR_UI_294_TheInstallationsThemeWithoutTheSystemState(t *testing.T) {
	a := &App{cfg: &config.Config{}}
	if got := a.installationTheme(t.Context()); got != config.FactoryTheme {
		t.Errorf("nothing declared: %q", got)
	}
	a.cfg.UI.DefaultTheme = "cold"
	if got := a.installationTheme(t.Context()); got != "cold" {
		t.Errorf("declared cold: %q", got)
	}
}
