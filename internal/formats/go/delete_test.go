package gomod

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// TestR_GO_009_TheTrashTakesTheModAndItsRestoreBringsBothBack: a zip in the trash moves its version's row to the trash with its hashes
// and takes the .mod into the same trash operation, and the restore makes the row live and serves the .mod again; a delete leaves the
// tombstone with the version's hashes and takes the .mod (R-GO-007, R-GO-009, storage.md Q-STOR-744). The in-memory host stands for the
// platform's trash; the delete through the items API is the integration area's. Milliseconds; two zips of a few hundred bytes.
func TestR_GO_009_TheTrashTakesTheModAndItsRestoreBringsBothBack(t *testing.T) {
	const mod = "git.example.com/acme/lib"
	ctx := context.Background()
	h := newHost()
	for _, v := range []string{"v1.0.0", "v1.1.0"} {
		if err := publish(mod, v)(h); err != nil {
			t.Fatal(err)
		}
	}
	st := twinOf(h)
	remove := func(reason, v string) {
		t.Helper()
		zp, _ := ZipPath(mod, v)
		rq, err := h.NewRequest(ctx, http.MethodGet, zp, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Remove(ctx, rq, reason, zp); err != nil {
			t.Fatalf("%s of %s: %v", reason, v, err)
		}
	}
	held := map[string]rows.Version{}
	for _, v := range []string{"v1.0.0", "v1.1.0"} {
		held[v], _, _ = st.Version(ctx, nil, 0, mod, v)
	}
	row := func(v, state string, modStored bool) {
		t.Helper()
		got, found, _ := st.Version(ctx, nil, 0, mod, v)
		if !found || got.State != state || got.ZipHash != held[v].ZipHash || got.ModHash != held[v].ModHash {
			t.Fatalf("the row of %s is %+v, want %s with the hashes %s %s", v, got, state, held[v].ZipHash, held[v].ModHash)
		}
		mp, _ := ModPath(mod, v)
		if _, ok := h.LiveItems(mp)[mp]; ok != modStored {
			t.Fatalf("the .mod of %s stored: %v, want %v", v, ok, modStored)
		}
	}

	remove("trash", "v1.0.0")
	row("v1.0.0", rows.StateTrashed, false)
	zp, _ := ZipPath(mod, "v1.0.0")
	if err := h.Restore(ctx, nil, zp); err != nil {
		t.Fatal(err)
	}
	row("v1.0.0", rows.StateLive, true)
	remove("delete", "v1.1.0")
	row("v1.1.0", rows.StateDeleted, false)
}
