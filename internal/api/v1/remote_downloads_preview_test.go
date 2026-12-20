package v1

import (
	"testing"

	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
)

// TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells: the preview of a sub-section names the level's count of packages where the
// upstream tells one (a namespace of a Galaxy), none where it does not (a scope of the npm registry), and never versions or bytes, which
// no upstream tells of a sub-section (R-CUR-010). Unit, microseconds, no data.
func TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells(t *testing.T) {
	for _, tc := range []struct {
		name  string
		total int
		want  any
	}{
		{"a level whose count the upstream tells", 3, 3},
		{"a level whose count the upstream does not tell", -1, nil},
	} {
		t.Run("R-CUR-010 "+tc.name, func(t *testing.T) {
			out := sectionPreview(map[string]any{"versions": 2, "bytes": int64(9)}, discover.LevelPage{Total: tc.total})
			if out["packages"] != tc.want || out["versions"] != nil || out["bytes"] != nil || out["note"] != previewNoteSectionUncounted {
				t.Fatalf("the preview: %v", out)
			}
		})
	}
}

// TestR_CUR_010_WhatCountsAsAPreReleaseIsTheFormatsOwnRule: a download leaves out by default what the format's view adapter calls a
// pre-release (Q-CUR-304), for every format alike, whether or not its catalogue flags one; a string that is no version (an OCI tag such
// as latest), a variant and a version of a format without pre-releases are never left out. Unit, microseconds, version strings.
func TestR_CUR_010_WhatCountsAsAPreReleaseIsTheFormatsOwnRule(t *testing.T) {
	for _, tc := range []struct {
		format string
		pre    []string
		taken  []string
	}{
		{"npm", []string{"22.0.0-rc.1"}, []string{"22.0.0"}},
		{"nuget", []string{"1.0.0-beta"}, []string{"1.0.0"}},
		{"pypi", []string{"2.0rc1", "2.0.dev1"}, []string{"2.0", "2.0.post1"}},
		{"maven", []string{"6.0.0-M1", "1.0-SNAPSHOT"}, []string{"6.0.0"}},
		{"cargo", []string{"1.0.0-alpha.1"}, []string{"1.0.0"}},
		{"composer", []string{"1.0.0-RC1", "dev-main"}, []string{"1.0.0"}},
		{"helm", []string{"1.0.0-rc.1"}, []string{"1.0.0"}},
		{"go", []string{"v1.0.0-rc.1"}, []string{"v1.0.0"}},
		{"oci", []string{"3.20-rc1"}, []string{"3.20", "3.20-alpine", "latest", "main", "5a337316c145c553847662d19cbb92f94d336a6b"}},
		{"deb", nil, []string{"1.0~rc1-1", "2.4.1-2"}},
		{"huggingface", nil, []string{"main"}},
		{"ollama", nil, []string{"latest", "1.0-rc1"}},
	} {
		t.Run("R-CUR-010 "+tc.format, func(t *testing.T) {
			o, ok := versionOrder(tc.format)
			if !ok {
				t.Fatalf("%s has no order of versions", tc.format)
			}
			pick := queue.Picker{Order: o}
			for _, v := range tc.pre {
				if take, _ := pick.Take(v); take {
					t.Errorf("%s is taken, want it left out as a pre-release", v)
				}
			}
			for _, v := range tc.taken {
				if take, _ := pick.Take(v); !take {
					t.Errorf("%s is left out, want it taken", v)
				}
			}
			if pick.Prereleases != len(tc.pre) {
				t.Errorf("%d pre-releases counted, want %d", pick.Prereleases, len(tc.pre))
			}
		})
	}
}
