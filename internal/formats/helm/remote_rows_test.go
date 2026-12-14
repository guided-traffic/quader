package helm

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_STOR_045_ARemovedIndexTakesItsEntries: the cache cleanup that removes a remote's stored upstream index takes every row of it in
// its transaction (storage.md R-STOR-045, Q-STOR-787), raises the revision so that Quader's index of the remote is rendered from the
// versions the remote stored alone, and announces each chart once to the merges (R-REPO-020). A path that is not the index, a chart
// archive the cleanup never removes as a document included, drops nothing. Unit, an index of about 1 KB.
func TestR_STOR_045_ARemovedIndexTakesItsEntries(t *testing.T) {
	ctx := context.Background()
	h := remoteHost(&formattest.MemRemote{})
	tw := twinOf(h)
	doc := upstreamIndex(upstreamEntry{kitChart, kitRefused, chartOf(kitChart, kitRefused, "a")},
		upstreamEntry{kitChart, kitKept, chartOf(kitChart, kitKept, "b")}, upstreamEntry{kitOther, "0.1.0", chartOf(kitOther, "0.1.0", "c")})
	fill(t, h, doc, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC), time.Time{})
	rd, ok := h.Format().Remote().(formats.DocumentRowsDropper)
	if !ok {
		t.Fatal("the remote adapter has no DocumentRowsDropper")
	}
	drop := func(paths ...string) {
		t.Helper()
		docs := make([]formats.RemovedDocument, len(paths))
		for i, p := range paths {
			docs[i] = formats.RemovedDocument{Path: formats.Path{Path: p}}
		}
		err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return rd.DropDocumentRows(ctx, tx, formats.RemovedDocuments{Repo: h.Ref(), Documents: docs, Packages: w, Data: h.FormatData(ID)})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	before := len(h.Notifications())
	drop("charts/" + kitChart + "/" + kitChart + "-" + kitKept + ".tgz")
	if len(tw.entries) != 3 || tw.revision != 1 || len(h.Notifications()) != before {
		t.Fatalf("a path that is no index left %d rows at revision %d, want 3 at 1 and no notification", len(tw.entries), tw.revision)
	}
	drop(fileIndex)
	if len(tw.entries) != 0 || tw.revision != 2 {
		t.Fatalf("the removed index left %d rows at revision %d, want none at 2", len(tw.entries), tw.revision)
	}
	got := map[any]bool{}
	for _, n := range h.Notifications()[before:] {
		if n.Area == catalog.MetadataChangedArea {
			got[n.Payload] = true
		}
	}
	if len(got) != 2 || !got[catalog.PackageChanged(h.Ref().ID, kitChart)] || !got[catalog.PackageChanged(h.Ref().ID, kitOther)] {
		t.Fatalf("announced %v, want each of the two charts", got)
	}
	drop(fileIndex)
	if tw.revision != 2 {
		t.Fatalf("a second removal of an index without rows raised the revision to %d", tw.revision)
	}
}
