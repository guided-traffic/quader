package all

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_UI_086_EveryFormatThatRefusesKeysSaysWhyInTheReadersLanguage: the form shows why a format refuses a key in the reader's
// language (api-and-ui.md R-UI-086, Q-UI-2371). `refusedKeyText` of web/src/app/features/repositories/repository-model.ts has a case
// per format whose catalog facts name refused keys, with the unit repo.key.refused.<format> and its German target; without one the
// form shows the server's English reason on a German screen. A case for a format that refuses no key fails too. Milliseconds, the two
// files only.
func TestR_UI_086_EveryFormatThatRefusesKeysSaysWhyInTheReadersLanguage(t *testing.T) {
	src, err := os.ReadFile("../../../web/src/app/features/repositories/repository-model.ts")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	start := strings.Index(body, "export function refusedKeyText(")
	if start < 0 {
		t.Fatal("repository-model.ts has no function refusedKeyText")
	}
	body = body[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	entry := regexp.MustCompile("case '([^']+)':\\s*return \\$localize`:@@(repo\\.key\\.refused\\.[^:]+):")
	cases := map[string]string{} // format -> unit id
	for _, m := range entry.FindAllStringSubmatch(body, -1) {
		cases[m[1]] = m[2]
	}
	german := germanUnits(t)
	refusing := map[string]bool{}
	for _, f := range formats.List() {
		if len(formats.CatalogEntry(f).RefusedKeys) == 0 {
			continue
		}
		name := string(f.Descriptor().ID)
		refusing[name] = true
		id, ok := cases[name]
		switch {
		case !ok:
			t.Errorf("%s refuses keys, and refusedKeyText has no case for it: the form would show the server's English reason", name)
			continue
		case id != "repo.key.refused."+name:
			t.Errorf("the case %s of refusedKeyText names the unit %s", name, id)
		}
		if strings.TrimSpace(german[id]) == "" {
			t.Errorf("messages.de.xlf has no German sentence for %s (%s)", name, id)
		}
	}
	for name := range cases {
		if !refusing[name] {
			t.Errorf("refusedKeyText has a case for %s, which refuses no key", name)
		}
	}
}
