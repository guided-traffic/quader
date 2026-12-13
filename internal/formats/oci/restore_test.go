package oci

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_OCI_033_ARestoreFromTheTrashJournalsTheManifestsItBringsBack: the trash journals a manifest's deletion (storage.md Q-STOR-760), so
// the restore of the image records oci.manifest.restored for each manifest it brings back, with the principal, and nothing for a blob
// alone (the replay's handler is formatdata/oci's). Unit tier on the twin, no bytes.
func TestR_OCI_033_ARestoreFromTheTrashJournalsTheManifestsItBringsBack(t *testing.T) {
	st := graph()
	h := listHost(t, st)
	const actor = "5b2a0c0e-0000-4000-8000-000000000001"
	err := h.Write(context.Background(), nil, func(tx formats.Tx, w formats.PackageWriter) error {
		return New().OnItemsRestored(context.Background(), tx, formats.ItemsEvent{
			Repo: h.Ref(), Reason: "restore", Actor: actor, Packages: w, Data: st,
			Items: []formats.RemovedItem{
				{Item: formats.ItemRef{Repo: h.Ref(), Path: mpath(7)}},
				{Item: formats.ItemRef{Repo: h.Ref(), Path: TagPath("app", "latest")}},
				{Item: formats.ItemRef{Repo: h.Ref(), Path: BlobPath("app", digestText(digestN(20)))}},
			},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	got := st.l().restored
	if len(got) != 1 || got[0].Digest != digestN(7) || got[0].Name != "app" || got[0].Actor != actor {
		t.Fatalf("restored %+v, want the manifest 7 of app by the actor", got)
	}
}
