package all

import (
	"os"
	"regexp"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_STOR_038_TheRuleEditorOffersTheReleaseLinesTheServerAccepts: the rule editor offers the two conditions over the release line
// ("not in the current major", "older patch of an older minor") for a format exactly when the server accepts them, which is when the
// format reads a version's line (formats.VersionLiner; `checkConditions` of internal/cleanup/validate.go refuses them otherwise with
// formats.NoVersionLine). `lines` of every registered format in CAPS of web/src/app/features/cleanup/cleanup-model.ts says the same; a
// format absent there is offered none. Milliseconds, the one file.
func TestR_STOR_038_TheRuleEditorOffersTheReleaseLinesTheServerAccepts(t *testing.T) {
	src, err := os.ReadFile("../../../web/src/app/features/cleanup/cleanup-model.ts")
	if err != nil {
		t.Fatal(err)
	}
	entry := regexp.MustCompile(`(?m)^\s*([a-z]+): \{ versioned: (?:true|false), lines: (true|false), prereleases: (?:true|false) \},$`)
	offered := map[string]bool{}
	for _, m := range entry.FindAllStringSubmatch(string(src), -1) {
		offered[m[1]] = m[2] == "true"
	}
	if len(offered) == 0 {
		t.Fatal("cleanup-model.ts holds no entry of CAPS in the form this test reads")
	}
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		accepted := formats.CapabilitiesOf(f).VersionLine != nil
		if offered[id] != accepted {
			t.Errorf("%s: the editor offers the release lines %v, the server accepts them %v", id, offered[id], accepted)
		}
	}
}
