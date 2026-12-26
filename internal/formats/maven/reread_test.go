package maven

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// rereadFixture is check 39's file (Q-STOR-8750): a POM of a few hundred bytes a remote stored without reading it.
func rereadFixture() *formattest.RereadFixture {
	return &formattest.RereadFixture{
		Path: kitFile(kitKept, "pom"), Taken: pomOf(kitGroup, kitArtifact, kitKept), Unread: []byte("<project><groupId>somebody.else"),
		Rows: func(h *formattest.Host) any {
			tw := twinOf(h)
			files, _ := tw.LiveFiles(context.Background(), nil, h.Ref().ID, kitGroup, kitArtifact, "")
			tw.mu.Lock()
			defer tw.mu.Unlock()
			return []any{files, tw.builds, tw.facts}
		},
	}
}
