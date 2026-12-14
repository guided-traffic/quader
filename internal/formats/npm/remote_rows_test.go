package npm

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/npm/npmtest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// TestR_STOR_045_ARemovedPackageDocumentTakesItsRecords: the package documents the cache cleanup removes take their records with them
// (storage.md R-STOR-045, Q-STOR-787): a package whose versions the repository holds no tarball of loses its record; one that holds a
// cached tarball keeps the facts of that version alone (Q-STOR-788). The keys, the attestations, a tarball's path and another variant
// recorded nothing and drop nothing. Unit tier against the twin, two fills of a few hundred bytes.
func TestR_STOR_045_ARemovedPackageDocumentTakesItsRecords(t *testing.T) {
	ctx := context.Background()
	repo := formats.RepoRef{ID: 9, Name: qr("npm-remote"), Class: formats.Remote, Format: ID}
	drop := func(t *testing.T, f *Format, twin *npmtest.Store, w *fakeWriter, docs ...formats.RemovedDocument) {
		t.Helper()
		rd, ok := f.Remote().(formats.DocumentRowsDropper)
		if !ok {
			t.Fatal("the remote adapter has no DocumentRowsDropper")
		}
		if err := rd.DropDocumentRows(ctx, nil, formats.RemovedDocuments{Repo: repo, Documents: docs, Packages: w, Data: twin}); err != nil {
			t.Fatal(err)
		}
	}
	body := upstreamBody("react", "2026-10-30T11:00:00.000Z", "18.0.0", "19.0.0")

	t.Run("R-STOR-045 paths that recorded nothing drop nothing", func(t *testing.T) {
		f, twin := New(), npmtest.New()
		fill(t, f, twin, body, formats.FillEvent{FetchedAt: time.Now()})
		w := &fakeWriter{}
		drop(t, f, twin, w,
			formats.RemovedDocument{Path: formats.Path{Path: "react"}, Variant: "abbreviated"},
			formats.RemovedDocument{Path: formats.Path{Path: "react/-/react-18.0.0.tgz"}, Variant: documentVariant},
			formats.RemovedDocument{Path: formats.Path{Path: KeysPath}, Variant: documentVariant},
			formats.RemovedDocument{Path: formats.Path{Path: AttestationsPrefix + "react@18.0.0"}, Variant: documentVariant})
		if v, ok := twin.Remote(repo.ID, "react"); !ok || !slices.Equal(v, []string{"18.0.0", "19.0.0"}) {
			t.Fatalf("record = %v, %v; want both versions kept", v, ok)
		}
		if len(twin.Dropped) != 0 || len(w.notes) != 0 {
			t.Fatalf("dropped %v, notified %v", twin.Dropped, w.notes)
		}
	})
	t.Run("R-STOR-045 a package without a cached tarball loses its record", func(t *testing.T) {
		f, twin := New(), npmtest.New()
		fill(t, f, twin, body, formats.FillEvent{FetchedAt: time.Now()})
		w := &fakeWriter{}
		drop(t, f, twin, w, formats.RemovedDocument{Path: formats.Path{Path: "react"}, Variant: documentVariant})
		if v, ok := twin.Remote(repo.ID, "react"); ok {
			t.Fatalf("record kept with %v", v)
		}
		if !slices.Equal(w.notes, []string{catalog.MetadataChangedArea + ":" + catalog.PackageChanged(repo.ID, "react")}) {
			t.Fatalf("notified %v", w.notes)
		}
	})
	t.Run("R-STOR-045 a cached tarball keeps its version's facts and nothing else", func(t *testing.T) {
		f, twin := New(), npmtest.New()
		fill(t, f, twin, body, formats.FillEvent{FetchedAt: time.Now()})
		twin.SetStored("react", "18.0.0", rows.StoredVersion{RepoID: repo.ID})
		drop(t, f, twin, &fakeWriter{}, formats.RemovedDocument{Path: formats.Path{Path: "react"}, Variant: documentVariant})
		if v, ok := twin.Remote(repo.ID, "react"); !ok || !slices.Equal(v, []string{"18.0.0"}) {
			t.Fatalf("record = %v, %v; want the cached version alone", v, ok)
		}
	})
}
