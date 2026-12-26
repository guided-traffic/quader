package pub

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
)

// rereadFixture is check 39's file (Q-STOR-8750): an archive of a few hundred bytes a remote stored without reading its pubspec.yaml, with
// the upstream's listing stored before it.
func rereadFixture() *formattest.RereadFixture {
	deep := []string{"deep: " + strings.Repeat("[", pubspec.MaxDepth) + strings.Repeat("]", pubspec.MaxDepth)}
	return &formattest.RereadFixture{
		Path: archivePath(kitPackage, kitKept), Taken: kitArchive(kitKept),
		Unread: pubtest.Archive(pubtest.Spec{Name: kitPackage, Version: kitKept, Pubspec: deep}),
		Seed:   storedKitListing(kitRemote(kitKept)),
		Rows: func(h *formattest.Host) any {
			tw := h.FormatData(ID).(*twin)
			tw.mu.Lock()
			defer tw.mu.Unlock()
			return []any{tw.packages, tw.versions}
		},
	}
}
