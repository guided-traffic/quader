package ciworkflows

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The render set knows every registered format (Q-ARCH-1096): its list in web/e2e/renders/selection.ts decides which screens are a
// format's, so a format missing there would have its screens rendered on every push as if they were no format's, and the list of
// e2e-legs.sh decides which formats a push names, so a format missing there would never have its screens rendered whole on a push.
// A format without an e2e leg names its package among the paths that render its screens. Milliseconds.
func TestTheRenderSetKnowsEveryRegisteredFormat(t *testing.T) {
	t.Parallel()
	want := slices.Sorted(slices.Values(registeredFormats(t)))

	src := readRepoFile(t, "web/e2e/renders/selection.ts")
	m := regexp.MustCompile(`export const FORMATS = \[([^\]]*)\] as const;`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("web/e2e/renders/selection.ts has no list FORMATS")
	}
	var ts []string
	for _, q := range regexp.MustCompile(`'([a-z0-9]+)'`).FindAllStringSubmatch(m[1], -1) {
		ts = append(ts, q[1])
	}
	if !slices.Equal(slices.Sorted(slices.Values(ts)), want) {
		t.Errorf("FORMATS of web/e2e/renders/selection.ts is %v; the registered formats are %v", ts, want)
	}

	script := readRepoFile(t, ".github/scripts/e2e-legs.sh")
	sm := regexp.MustCompile(`(?m)^SCREEN_FORMATS="([^"]*)"$`).FindStringSubmatch(script)
	if sm == nil {
		t.Fatal(".github/scripts/e2e-legs.sh has no SCREEN_FORMATS")
	}
	if got := slices.Sorted(slices.Values(strings.Fields(sm[1]))); !slices.Equal(got, want) {
		t.Errorf("SCREEN_FORMATS of e2e-legs.sh is %v; the registered formats are %v", got, want)
	}
	for _, f := range want {
		if slices.Contains(e2eFormats, f) {
			continue
		}
		if !strings.Contains(script, "^internal/formats/"+f+"/\n") {
			t.Errorf("%s has no e2e leg and e2e-legs.sh names no path of its package in screen_format_paths: a change of it would never render its screens whole", f)
		}
	}
}
