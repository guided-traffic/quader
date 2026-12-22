package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CUR_007_APreReleaseIsFlaggedByTheFormatsOwnRule holds the rule both engines read of a registered format (Q-ARCH-1426,
// Q-ARCH-1508): its view adapter's answer, as an upstream's list spells the versions, and a flag of the upstream's data only where the
// format declares one (Open VSX's preRelease); the flag of any other format counts for nothing. Microseconds, version strings only.
func TestR_CUR_007_APreReleaseIsFlaggedByTheFormatsOwnRule(t *testing.T) {
	for _, tc := range []struct {
		format string
		// pre and not are the versions the number calls a pre-release and the ones it does not; declared says that a flag of the
		// data makes one of them a pre-release.
		pre, not []string
		declared bool
	}{
		{"maven", []string{"6.0.0-M1", "2.0-beta-2", "1.0-rc1", "4.3-SNAPSHOT"}, []string{"6.0.0", "1.0.1"}, false},
		{"pypi", []string{"2.0rc1", "2.0.dev1", "1.0a2"}, []string{"2.0", "2.0.post1"}, false},
		{"cargo", []string{"1.0.0-alpha.1"}, []string{"1.0.0", "1.0.0+build.5"}, false},
		{"composer", []string{"1.0.0-RC1", "2.1.0-beta2", "dev-main"}, []string{"1.0.0", "v2.1.0"}, false},
		{"helm", []string{"1.0.0-rc.1"}, []string{"1.0.0"}, false},
		{"go", []string{"v1.0.0-rc.1", "v0.0.0-20240102150405-abcdefabcdef"}, []string{"v1.0.0", "v2.3.4+incompatible"}, false},
		{"terraform", []string{"2.0.0-rc.1"}, []string{"2.0.0"}, false},
		{"npm", []string{"2.0.0-rc.1"}, []string{"1.0.0"}, false},
		{"vsx", []string{"2.0.0-rc.1"}, []string{"1.5.1"}, true},
		{"deb", nil, []string{"1.0~rc1-1"}, false},
		{"unknown-format", nil, []string{"1.0.0-rc.1"}, false},
	} {
		rule := formats.PrereleaseRuleOf(tc.format)
		for _, v := range tc.pre {
			if !rule.Of(v, false) {
				t.Errorf("%s %s is no pre-release, want one", tc.format, v)
			}
		}
		for _, v := range tc.not {
			if rule.Of(v, false) {
				t.Errorf("%s %s is a pre-release, want none", tc.format, v)
			}
			if rule.Of(v, true) != tc.declared {
				t.Errorf("%s %s flagged by its data: a pre-release %v, want %v", tc.format, v, !tc.declared, tc.declared)
			}
		}
	}
}
