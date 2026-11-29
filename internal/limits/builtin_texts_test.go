package limits

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestR_UI_178_TheScreensKnowTheShippedTextsOfTheBuiltinProfiles: the screens say a built-in profile's name and description in the
// reader's language while the stored text is the shipped one (api-and-ui.md R-UI-178), so their copy of the shipped texts
// (web/src/app/features/limits/builtin-profiles.ts) is the migrations' (00081, 00147), profile for profile. Reads three files;
// milliseconds.
func TestR_UI_178_TheScreensKnowTheShippedTextsOfTheBuiltinProfiles(t *testing.T) {
	read := func(parts ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	type texts struct{ name, description string }
	shipped := map[string]texts{}
	row := regexp.MustCompile(`\(gen_random_uuid\(\), '([a-z-]+)', '([^']*)', '([^']*)', true`)
	for _, m := range []string{"00081_limits.sql", "00147_bastion_configuration.sql"} {
		for _, r := range row.FindAllStringSubmatch(read("internal", "meta", "postgres", "migrations", m), -1) {
			shipped[r[1]] = texts{r[2], r[3]}
		}
	}
	screens := map[string]texts{}
	entry := regexp.MustCompile(`'?([a-z-]+)'?: \{\s*name: '([^']*)',\s*description: '([^']*)',`)
	for _, r := range entry.FindAllStringSubmatch(read("web", "src", "app", "features", "limits", "builtin-profiles.ts"), -1) {
		screens[r[1]] = texts{r[2], r[3]}
	}
	if len(shipped) != 7 {
		t.Fatalf("the migrations ship %d built-in profiles, want 7: %v", len(shipped), shipped)
	}
	for key, want := range shipped {
		if got, ok := screens[key]; !ok || got != want {
			t.Errorf("%s: the screens know %+v, the migrations ship %+v", key, got, want)
		}
	}
	if len(screens) != len(shipped) {
		t.Errorf("the screens know %d built-in profiles, the migrations ship %d", len(screens), len(shipped))
	}
}
