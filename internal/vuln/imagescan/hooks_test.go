package imagescan

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
)

// R-VULN-050, R-STOR-119: a copy that links a manifest into an OCI repository wakes the scan as a push of it does; a copy of blobs alone,
// or into another format's repository, wakes nothing.
func TestR_VULN_050_ACopiedManifestWakesTheScan(t *testing.T) {
	wakes := 0
	h := items.CopyHooksOf(Hooks(items.NoHooks{}, func(context.Context, meta.Tx) error { wakes++; return nil }))
	oci := items.RepoRef{ID: 2, Format: "oci"}
	for _, tc := range []struct {
		target items.RepoRef
		paths  []string
		want   int
	}{
		{oci, []string{"app/_blobs/sha256:aa", "app/_manifests/sha256:bb", "app/_tags/1.0"}, 1},
		{oci, []string{"app/_blobs/sha256:aa"}, 0},
		{items.RepoRef{ID: 3, Format: "generic"}, []string{"x/_manifests/y"}, 0},
	} {
		wakes = 0
		ev := items.CopiedEvent{Target: tc.target}
		for _, p := range tc.paths {
			ev.Items = append(ev.Items, items.CopiedItem{Target: items.Ref{Path: p}})
		}
		if err := h.OnItemsCopied(t.Context(), nil, ev); err != nil {
			t.Fatal(err)
		}
		if wakes != tc.want {
			t.Errorf("%s %v: %d wake-ups, want %d", tc.target.Format, tc.paths, wakes, tc.want)
		}
	}
}
