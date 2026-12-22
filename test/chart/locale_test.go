//go:build chart

package chart_test

import "testing"

// TestR_UI_001_TheInstallationsLanguageReachesTheConfigurationFile: config.ui.default_locale is empty by default, is rendered as given,
// and the values schema refuses a language the web interface does not have. The Bastion's chart has no such key: a Bastion receives the
// main installation's language with its configuration (R-BAS-128).
func TestR_UI_001_TheInstallationsLanguageReachesTheConfigurationFile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		sets []string
		want string
	}{{nil, ""}, {[]string{"config.ui.default_locale=de"}, "de"}} {
		_, docs := render(t, required(), c.sets...)
		if got, ok := at(configOf(t, docs), "ui", "default_locale").(string); !ok || got != c.want {
			t.Errorf("%v: ui.default_locale = %q (%t), want %q", c.sets, got, ok, c.want)
		}
	}
	renderFails(t, required(), []string{"config.ui.default_locale=fr"}, "default_locale")
	bstFails(t, bstRequired(), []string{"config.ui.default_locale=de"}, "default_locale")
}
