package v1

import (
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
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
