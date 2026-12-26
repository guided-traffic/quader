package pypi

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// rereadFixture is check 39's file (Q-STOR-8750): a wheel of a few hundred bytes a remote stored without reading its metadata.
func rereadFixture() *formattest.RereadFixture {
	return &formattest.RereadFixture{
		Path: FilePath("acme-tools", "acme_tools-2.0.0-py3-none-any.whl"), Taken: wheelOf("acme.tools", "2.0.0", "a"), Unread: []byte("not a zip"),
		Rows: func(h *formattest.Host) any {
			tw := twinOf(h)
			files, _ := tw.ProjectFiles(context.Background(), nil, h.Ref().ID, "acme-tools")
			// The fetches are the provenance's: the second read asks for none (R-PYPI-029).
			return []any{files, fmt.Sprintf("%+v", tw.factsCalls()), len(tw.fetches)}
		},
	}
}
