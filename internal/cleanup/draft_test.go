package cleanup

import (
	"fmt"
	"testing"
)

// TestR_STOR_040_AnUnsavedRulesPreviewNamesItsFirstTwentyUnits: the preview of an unsaved rule keeps the first PreviewItems units it
// selected, numbered in the order they came, with their times, and says that it selected more (Q-STOR-554). Unit, milliseconds, no data.
func TestR_STOR_040_AnUnsavedRulesPreviewNamesItsFirstTwentyUnits(t *testing.T) {
	var d draftSink
	page := func(from, n int) []itemRow {
		rows := make([]itemRow, n)
		for i := range rows {
			rows[i] = itemRow{Repository: "it/npm-ci", Package: "@acme/w", Version: fmt.Sprintf("1.0.%d", from+i), VersionID: int64(from + i + 1), Size: 10, CreatedUs: 1_700_000_000_000_000, Status: ItemSelected}
		}
		return rows
	}
	d.add(page(0, 15))
	if len(d.items) != 15 || d.more {
		t.Fatalf("after one page: %d items, more %v", len(d.items), d.more)
	}
	d.add(page(15, 15))
	if len(d.items) != PreviewItems || !d.more {
		t.Fatalf("after two pages: %d items, more %v", len(d.items), d.more)
	}
	last := d.items[PreviewItems-1]
	if last.Seq != PreviewItems || last.Version != "1.0.19" || last.VersionID == nil || *last.VersionID != 20 || last.CreatedAt == nil || last.LastDownloadAt != nil {
		t.Fatalf("the twentieth item: %+v", last)
	}
}
