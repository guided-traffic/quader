//go:build integration

package oci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// annotated records a manifest with one annotation under the name.
func (e *env) annotated(name, seed string) {
	e.t.Helper()
	e.put(rows.ManifestInput{Manifest: rows.Manifest{
		Name: name, Digest: sum(seed), MediaType: manifestType, Size: 10, ContentSize: 100,
		Annotations: json.RawMessage(fmt.Sprintf(`{"org.opencontainers.image.description": %q}`, seed)),
		Blobs:       json.RawMessage(`{"layers": []}`),
	}})
}

// TestR_OCI_031_AListReadsTheFirstPlatformOfAnIndex: a summary reads of each tag its own manifest and the one child that stands for the
// image, the first platform the repository holds.
func TestR_OCI_031_AListReadsTheFirstPlatformOfAnIndex(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, seed := range []string{"amd", "arm", "none"} {
		e.annotated("multi", seed)
	}
	e.put(rows.ManifestInput{
		Manifest: rows.Manifest{Name: "multi", Digest: sum("idx"), MediaType: indexType, Size: 300},
		References: []rows.Reference{
			{Target: sum("none"), Kind: rows.KindManifest},
			{Target: sum("arm"), Kind: rows.KindManifest, Platform: "linux/arm64"},
			{Target: sum("amd"), Kind: rows.KindManifest, Platform: "linux/amd64"},
		},
	})
	ids := []int64{e.tag("multi", "1", "idx"), e.tag("multi", "2", "idx")}
	got, err := e.store.TagFacts(ctx, ids, false, 100)
	if err != nil || len(got) != 2 {
		t.Fatalf("the facts of two tags: %+v, %v", got, err)
	}
	for _, tf := range got {
		if len(tf.Children) != 1 || tf.Children[0].Digest != sum("amd") || len(tf.Children[0].Annotations) == 0 || tf.Children[0].Blobs != nil {
			t.Errorf("the tag %d reads %d children, want the first platform with its annotations: %+v", tf.VersionID, len(tf.Children), tf.Children)
		}
	}
}

// charger records what a read charges to its request's memory and refuses with refuse.
type charger struct {
	asked  []int64
	refuse error
}

func (c *charger) ChargeWork(_ context.Context, n int64) (func(), error) {
	c.asked = append(c.asked, n)
	return func() {}, c.refuse
}

// TestR_OCI_031_APageReadsABoundedNumberOfPlatforms: the details and the facts of a version page read no more children of an index than
// asked for, in platform order with the attestation entries last, count and size the index over all of them, and charge what the facts hold
// to the request's memory before they read it.
func TestR_OCI_031_APageReadsABoundedNumberOfPlatforms(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	refs := []rows.Reference{{Target: sum("att"), Kind: rows.KindManifest, Platform: rows.AttestationPlatform}}
	e.annotated("many", "att")
	for _, arch := range []string{"s390x", "arm64", "386", "riscv64", "amd64"} {
		e.annotated("many", arch)
		refs = append(refs, rows.Reference{Target: sum(arch), Kind: rows.KindManifest, Platform: "linux/" + arch})
	}
	e.put(rows.ManifestInput{Manifest: rows.Manifest{Name: "many", Digest: sum("idx"), MediaType: indexType, Size: 300}, References: refs})
	ids := []int64{e.tag("many", "1", "idx")}

	views, err := e.store.TagViews(ctx, ids, 3)
	if err != nil || len(views) != 1 {
		t.Fatalf("the view of the tag: %+v, %v", views, err)
	}
	platforms := func(of []rows.Child) string {
		var out []string
		for _, c := range of {
			out = append(out, c.Platform)
		}
		return strings.Join(out, " ")
	}
	if got := platforms(views[0].Children); got != "linux/386 linux/amd64 linux/arm64" {
		t.Errorf("the platforms read: %s", got)
	}
	want := rows.TagSize{ContentSize: 600, Children: 6, ChildrenStored: 6, ChildrenSize: 600, Platforms: 5, PlatformsStored: 5, PlatformsSize: 500}
	if views[0].Sizes != want {
		t.Errorf("the index is counted as %+v, want %+v", views[0].Sizes, want)
	}
	all, err := e.store.TagViews(ctx, ids, 100)
	if err != nil || platforms(all[0].Children) != "linux/386 linux/amd64 linux/arm64 linux/riscv64 linux/s390x unknown/unknown" {
		t.Errorf("every child: %+v, %v", all, err)
	}

	c := &charger{}
	facts, err := e.store.TagFacts(workmem.With(ctx, c), ids, true, 3)
	if err != nil || len(facts) != 1 || len(facts[0].Children) != 3 || facts[0].Children[2].Digest != sum("arm64") || len(facts[0].Children[0].Blobs) == 0 {
		t.Fatalf("the facts of the tag: %+v, %v", facts, err)
	}
	held := 0
	for _, m := range append(facts[0].Children, facts[0].Image) {
		held += len(m.Annotations) + len(m.Blobs) + len(m.ConfigFacts) + len(m.ChartFiles)
	}
	if len(c.asked) != 1 || c.asked[0] < int64(held) {
		t.Errorf("a read of %d bytes charges %v", held, c.asked)
	}
	full := &charger{refuse: errors.New("no room")}
	if got, err := e.store.TagFacts(workmem.With(ctx, full), ids, true, 3); !errors.Is(err, full.refuse) || got != nil {
		t.Errorf("without room: %+v, %v", got, err)
	}
	if _, err := e.store.TagFacts(workmem.With(ctx, full), ids, false, 3); err != nil {
		t.Errorf("a summary charges nothing: %v", err)
	}
}
