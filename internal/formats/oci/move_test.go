package oci

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// TestR_STOR_119_AMoveKeepsWhatAnotherTagOfTheSourceNames: KeptByMove keeps of a moved tag's closure what a tag or a manifest the move
// leaves still names (storage.md Q-STOR-778). Manifests 1 (tags v1, latest) and 2 (tag v2) share the config 10 and the layer 11; 1 has
// the layer 12, 2 the layer 13; 3 is a referrer of 1 and sha256-<1>.sig an attachment tag of 1 naming 4. Moving v2 keeps the shared blobs
// only; moving latest keeps 1 with everything that hangs on it and moves the tag alone; moving v1 and latest together keeps only what 2
// shares. Microseconds, rows in memory.
func TestR_STOR_119_AMoveKeepsWhatAnotherTagOfTheSourceNames(t *testing.T) {
	st := newMemStore()
	blob := func(n byte) rows.Reference { return rows.Reference{Target: digestN(n), Kind: rows.KindBlob} }
	st.putManifest(rows.Manifest{Name: "app", Digest: digestN(1)}, blob(10), blob(11), blob(12))
	st.putManifest(rows.Manifest{Name: "app", Digest: digestN(2)}, blob(10), blob(11), blob(13))
	subject := digestN(1)
	st.putManifest(rows.Manifest{Name: "app", Digest: digestN(3), Subject: &subject}, blob(14))
	st.putManifest(rows.Manifest{Name: "app", Digest: digestN(4)}, blob(15))
	sig := "sha256-" + digestText(digestN(1))[len("sha256:"):] + attachmentSuffixSig
	for tag, d := range map[string]byte{"v1": 1, "latest": 1, "v2": 2, sig: 4} {
		st.putTag("app", tag, digestN(d))
	}
	h := listHost(t, st)
	bpath := func(n byte) string { return BlobPath("app", digestText(digestN(n))) }
	closureOf1 := []string{mpath(1), bpath(10), bpath(11), bpath(12), mpath(3), bpath(14), TagPath("app", sig), mpath(4), bpath(15)}
	kept := func(paths ...string) []string {
		t.Helper()
		var got []string
		err := h.Write(context.Background(), nil, func(tx formats.Tx, _ formats.PackageWriter) error {
			var err error
			got, err = New().KeptByMove(context.Background(), tx, h, h.Ref(), paths)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	sorted := func(p ...string) []string { slices.Sort(p); return p }

	if got, want := kept(TagPath("app", "v2"), mpath(2), bpath(10), bpath(11), bpath(13)), sorted(bpath(10), bpath(11)); !slices.Equal(got, want) {
		t.Errorf("moving v2 keeps %q, want the shared config and layer %q", got, want)
	}
	if got, want := kept(append([]string{TagPath("app", "latest")}, closureOf1...)...), sorted(closureOf1...); !slices.Equal(got, want) {
		t.Errorf("moving latest keeps %q, want all of 1 but the tag %q", got, want)
	}
	both := append([]string{TagPath("app", "v1"), TagPath("app", "latest")}, closureOf1...)
	if got, want := kept(both...), sorted(bpath(10), bpath(11)); !slices.Equal(got, want) {
		t.Errorf("moving every tag of 1 keeps %q, want only what 2 shares %q", got, want)
	}
}
