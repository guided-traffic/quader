package deb

import (
	"crypto/sha256"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// rereadFixture is check 39's file (Q-STOR-8750): a package file of a kilobyte a remote stored without reading its control data, under the
// version its stored index lists.
func rereadFixture() *formattest.RereadFixture {
	const path = "pool/main/h/hello/hello_2.0-1_amd64.deb"
	d, err := debgen.Build(debgen.Hello("hello", "1:2.0-1", "amd64"))
	if err != nil {
		panic(err)
	}
	return &formattest.RereadFixture{
		Path: path, Taken: d.Bytes, Unread: []byte("no package"),
		Seed: func(h *formattest.Host) error {
			h.FormatData(ID).(twinPort).listed(rows.Entry{
				Package: "hello", Version: "1:2.0-1", Architecture: "amd64", Path: path, SHA256: sha256.Sum256(d.Bytes),
			})
			return nil
		},
		// What the fill asks for is the description's job of the package, which writes the file's row (R-DEB-037).
		Rows: func(h *formattest.Host) any {
			tw := h.FormatData(ID).(twinPort).twinStore
			tw.mu.Lock()
			defer tw.mu.Unlock()
			return []any{slices.Compact(slices.Clone(tw.Describes)), slices.Compact(slices.Clone(tw.Recorded))}
		},
	}
}
