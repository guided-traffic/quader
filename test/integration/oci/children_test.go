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
// image, the first platform the repository holds, and of their annotations the description alone, its first 4,096 characters.
func TestR_OCI_031_AListReadsTheFirstPlatformOfAnIndex(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, seed := range []string{"arm", "none"} {
		e.annotated("multi", seed)
	}
	// The size of the annotations is what is tested.
	e.put(rows.ManifestInput{Manifest: rows.Manifest{
		Name: "multi", Digest: sum("amd"), MediaType: manifestType, Size: 10, ContentSize: 100,
		Annotations: json.RawMessage(fmt.Sprintf(`{"org.opencontainers.image.description": "\n%s", "com.example.notes": %q}`,
			strings.Repeat("d", 5000), strings.Repeat("n", 58<<10))),
		Blobs: json.RawMessage(`{"layers": []}`),
	}})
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
			t.Fatalf("the tag %d reads %d children, want the first platform with its description", tf.VersionID, len(tf.Children))
		}
		var read map[string]string
		if err := json.Unmarshal(tf.Children[0].Annotations, &read); err != nil || len(read) != 1 ||
			read["org.opencontainers.image.description"] != strings.Repeat("d", 4096) {
			t.Errorf("the tag %d reads %d bytes of %d annotations (%v), want the description's first 4,096 characters",
				tf.VersionID, len(tf.Children[0].Annotations), len(read), err)
		}
	}
}

// charger records what a read charges to its request's memory, runs then after the first charge and refuses with refuse.
type charger struct {
	asked  []int64
	then   func()
	refuse error
}

func (c *charger) ChargeWork(_ context.Context, n int64) (func(), error) {
	c.asked = append(c.asked, n)
	if then := c.then; then != nil {
		c.then = nil
		then()
	}
	return func() {}, c.refuse
}

// TestR_OCI_031_APageReadsABoundedNumberOfPlatforms: the details and the facts of a version page read no more children of an index than
// asked for, the same ones and the facts of those the repository holds, in platform order with the attestation entries last, count and size
// the index over all of them, and charge what they hold to the request's memory before they read it.
func TestR_OCI_031_APageReadsABoundedNumberOfPlatforms(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	refs := []rows.Reference{
		{Target: sum("att"), Kind: rows.KindManifest, Platform: rows.AttestationPlatform},
		{Target: sum("not held"), Kind: rows.KindManifest, Platform: "linux/arm"},
	}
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
	if got := platforms(views[0].Children); got != "linux/386 linux/amd64 linux/arm" {
		t.Errorf("the platforms read: %s", got)
	}
	want := rows.TagSize{ContentSize: 600, Children: 7, ChildrenStored: 6, ChildrenSize: 600, Platforms: 6, PlatformsStored: 5, PlatformsSize: 500}
	if views[0].Sizes != want {
		t.Errorf("the index is counted as %+v, want %+v", views[0].Sizes, want)
	}
	all, err := e.store.TagViews(ctx, ids, 100)
	if err != nil || platforms(all[0].Children) != "linux/386 linux/amd64 linux/arm linux/arm64 linux/riscv64 linux/s390x unknown/unknown" {
		t.Errorf("every child: %+v, %v", all, err)
	}

	full := &charger{refuse: errors.New("no room")}
	c := &charger{}
	if _, err := e.store.TagViews(workmem.With(ctx, c), ids, 3); err != nil || len(c.asked) != 1 || c.asked[0] < 3*256 {
		t.Errorf("a list of three children charges %v, %v", c.asked, err)
	}
	if got, err := e.store.TagViews(workmem.With(ctx, full), ids, 3); !errors.Is(err, full.refuse) || got != nil {
		t.Errorf("the list without room: %+v, %v", got, err)
	}

	c = &charger{}
	facts, err := e.store.TagFacts(workmem.With(ctx, c), ids, true, 3)
	if err != nil || len(facts) != 1 || len(facts[0].Children) != 2 || facts[0].Children[1].Digest != sum("amd64") || len(facts[0].Children[0].Blobs) == 0 {
		t.Fatalf("the facts of the tag: %+v, %v", facts, err)
	}
	held := 0
	for _, m := range append(facts[0].Children, facts[0].Image) {
		held += len(m.Annotations) + len(m.Blobs) + len(m.ConfigFacts) + len(m.ChartFiles)
	}
	if len(c.asked) != 1 || c.asked[0] < int64(held) {
		t.Errorf("a read of %d bytes charges %v", held, c.asked)
	}
	if got, err := e.store.TagFacts(workmem.With(ctx, full), ids, true, 3); !errors.Is(err, full.refuse) || got != nil {
		t.Errorf("without room: %+v, %v", got, err)
	}
	if _, err := e.store.TagFacts(workmem.With(ctx, full), ids, false, 3); err != nil {
		t.Errorf("a summary charges nothing: %v", err)
	}
}

// TestR_OCI_031_ATagThatMovesWhileItIsReadIsChargedWhole: a tag moves to a larger index after its page counted what it reads; the page
// charges what the larger one holds beyond the count.
func TestR_OCI_031_ATagThatMovesWhileItIsReadIsChargedWhole(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ref := func(arch string) rows.Reference {
		return rows.Reference{Target: sum(arch), Kind: rows.KindManifest, Platform: "linux/" + arch}
	}
	e.annotated("moved", "amd64")
	e.annotated("moved", "arm64")
	e.put(rows.ManifestInput{Manifest: rows.Manifest{Name: "moved", Digest: sum("one"), MediaType: indexType, Size: 300}, References: []rows.Reference{ref("amd64")}})
	e.put(rows.ManifestInput{Manifest: rows.Manifest{Name: "moved", Digest: sum("two"), MediaType: indexType, Size: 300}, References: []rows.Reference{ref("amd64"), ref("arm64")}})
	ids := []int64{e.tag("moved", "1", "one")}
	e.tag("moved", "2", "two")
	to := func(seed string) func() {
		digest := sum(seed)
		return func() {
			e.st.Exec(`UPDATE items SET blob_sha256 = $1 WHERE path = 'moved/_tags/1'`, digest[:])
		}
	}
	for name, read := range map[string]func(ctx context.Context) (children int, err error){
		"the list": func(ctx context.Context) (int, error) {
			got, err := e.store.TagViews(ctx, ids, 100)
			if err != nil || len(got) != 1 {
				return 0, err
			}
			return len(got[0].Children), nil
		},
		"the facts": func(ctx context.Context) (int, error) {
			got, err := e.store.TagFacts(ctx, ids, true, 100)
			if err != nil || len(got) != 1 {
				return 0, err
			}
			return len(got[0].Children), nil
		},
	} {
		to("one")()
		c := &charger{then: to("two")}
		n, err := read(workmem.With(ctx, c))
		if err != nil || n != 2 {
			t.Fatalf("%s: %d children, %v", name, n, err)
		}
		if len(c.asked) != 2 || c.asked[0] <= 0 || c.asked[1] <= 0 {
			t.Errorf("%s of a tag that moved to a larger index charges %v, want its count and the rest", name, c.asked)
		}
	}
}
