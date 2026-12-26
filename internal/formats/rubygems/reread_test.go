package rubygems

import (
	"maps"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
)

// rereadFixture is check 39's file (Q-STOR-8750): a .gem of a few hundred bytes a remote stored without reading it.
func rereadFixture() *formattest.RereadFixture {
	return &formattest.RereadFixture{
		Path: gemtest.Path(kitSpec(kitKept)), Taken: gemtest.Gem(kitSpec(kitKept)), Unread: unreadBody,
		Rows: func(h *formattest.Host) any {
			tw := h.FormatData(ID).(*twin)
			tw.mu.Lock()
			defer tw.mu.Unlock()
			facts := map[int64]string{}
			for id, v := range maps.All(tw.versions) {
				facts[id] = v.fold + " " + v.version
			}
			return []any{tw.gems, tw.files, facts}
		},
	}
}
