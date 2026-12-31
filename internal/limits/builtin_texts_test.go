package limits

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// TestR_UI_178_TheScreensKnowTheShippedTextsOfTheBuiltinProfiles: the screens say a built-in profile's name and description in the
// reader's language while the stored text is the shipped one (api-and-ui.md R-UI-178), so their copy of the shipped texts
// (web/src/app/features/limits/builtin-limits.ts) is the migrations' (00081, 00147), profile for profile. Reads three files;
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
	for _, r := range entry.FindAllStringSubmatch(read("web", "src", "app", "features", "limits", "builtin-limits.ts"), -1) {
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

// TestR_UI_179_TheScreensKnowTheShippedNotesOfTheBuiltinRules: the same of the notes the built-in rules are stored with, which the
// migrations 00081 and 00147 write and a new Bastion's rules get (internal/bastionmain/configuration.go). Reads four files;
// milliseconds.
func TestR_UI_179_TheScreensKnowTheShippedNotesOfTheBuiltinRules(t *testing.T) {
	read := func(parts ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	notes := func(re, text string) []string {
		found := map[string]bool{}
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(text, -1) {
			found[m[1]] = true
		}
		return slices.Sorted(maps.Keys(found))
	}
	rule := `\('(?:administrator|user|technical_token|ci|anonymous)', '[a-z-]+', '([^']*)'\)`
	bastion := notes(rule, read("internal", "meta", "postgres", "migrations", "00147_bastion_configuration.sql"))
	shipped := slices.Compact(slices.Sorted(slices.Values(append(notes(rule, read("internal", "meta", "postgres", "migrations", "00081_limits.sql")), bastion...))))
	if len(shipped) != 6 {
		t.Fatalf("the migrations ship %d notes of built-in rules, want 6: %q", len(shipped), shipped)
	}
	if got := notes(`limits\.Every[A-Za-z]+: "([^"]*)"`, read("internal", "bastionmain", "configuration.go")); !slices.Equal(got, bastion) {
		t.Errorf("a new Bastion's rules get the notes %q, the migration wrote %q", got, bastion)
	}
	if got := notes(`'([^']*)': \(\) => \$localize`, read("web", "src", "app", "features", "limits", "builtin-limits.ts")); !slices.Equal(got, shipped) {
		t.Errorf("the screens know the notes %q, the migrations ship %q", got, shipped)
	}
}
