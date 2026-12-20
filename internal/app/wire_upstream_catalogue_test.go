package app

import "testing"

// TestR_CUR_007_APreReleaseIsFlaggedByTheFormatsOwnRule holds the rule the tab Upstream marks a pre-release by (Q-ARCH-1426): the
// registered format's view adapter, as an upstream's list spells the versions. The seven formats whose catalogue flagged none itself;
// microseconds, version strings only.
func TestR_CUR_007_APreReleaseIsFlaggedByTheFormatsOwnRule(t *testing.T) {
	for _, tc := range []struct {
		format   string
		pre, not []string
	}{
		{"maven", []string{"6.0.0-M1", "2.0-beta-2", "1.0-rc1", "4.3-SNAPSHOT"}, []string{"6.0.0", "1.0.1"}},
		{"pypi", []string{"2.0rc1", "2.0.dev1", "1.0a2"}, []string{"2.0", "2.0.post1"}},
		{"cargo", []string{"1.0.0-alpha.1"}, []string{"1.0.0", "1.0.0+build.5"}},
		{"composer", []string{"1.0.0-RC1", "2.1.0-beta2", "dev-main"}, []string{"1.0.0", "v2.1.0"}},
		{"helm", []string{"1.0.0-rc.1"}, []string{"1.0.0"}},
		{"go", []string{"v1.0.0-rc.1", "v0.0.0-20240102150405-abcdefabcdef"}, []string{"v1.0.0", "v2.3.4+incompatible"}},
		{"terraform", []string{"2.0.0-rc.1"}, []string{"2.0.0"}},
		{"deb", nil, []string{"1.0~rc1-1"}},
		{"unknown-format", nil, []string{"1.0.0-rc.1"}},
	} {
		for _, v := range tc.pre {
			if !formatPrerelease(tc.format, v) {
				t.Errorf("%s %s is no pre-release, want one", tc.format, v)
			}
		}
		for _, v := range tc.not {
			if formatPrerelease(tc.format, v) {
				t.Errorf("%s %s is a pre-release, want none", tc.format, v)
			}
		}
	}
}
