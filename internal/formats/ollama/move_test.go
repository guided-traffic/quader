package ollama

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_STOR_119_AMoveOfAnOllamaTagKeepsWhatAnotherTagNames: KeptByMove keeps of a moved tag's closure what a tag or a manifest the move
// leaves still names (storage.md Q-STOR-778). The tags 1 and latest name one model; the tag 2 names a second model that shares the first's
// template. Moving 2 keeps the shared template only; moving latest keeps the model and everything it names, so the tag moves alone.
// Microseconds, three models of a few dozen bytes in memory.
func TestR_STOR_119_AMoveOfAnOllamaTagKeepsWhatAnotherTagNames(t *testing.T) {
	fx := newFixture(t)
	const name = "team/llama"
	for _, tag := range []string{"1", "latest"} {
		if err := pushModel(name, tag, "x")(fx.h); err != nil {
			t.Fatal(err)
		}
	}
	cfg, layers := model("x")
	one := manifestOf(cfg, layers)
	cfg2, layers2 := model("y")
	layers2[1] = layers[1]
	putBlobs(fx.h, name, cfg2, layers2[0])
	two := manifestOf(cfg2, layers2)
	if r, err := pushManifest(fx.h, name, "2", TypeModel, two); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("push 2: %v %v", r, err)
	}
	kept := func(paths ...string) []string {
		t.Helper()
		var got []string
		err := fx.h.Write(context.Background(), nil, func(tx formats.Tx, _ formats.PackageWriter) error {
			var err error
			got, err = New().KeptByMove(context.Background(), tx, fx.h, fx.h.Ref(), paths)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	closure := func(tag string, m []byte, c blob, ls []blob) []string {
		out := []string{TagPath(name, tag), ManifestPath(name, digest(m)), BlobPath(name, c.digest())}
		for _, l := range ls {
			out = append(out, BlobPath(name, l.digest()))
		}
		return out
	}

	if got, want := kept(closure("2", two, cfg2, layers2)...), []string{BlobPath(name, layers[1].digest())}; !slices.Equal(got, want) {
		t.Errorf("moving 2 keeps %q, want the shared template %q", got, want)
	}
	of1 := closure("latest", one, cfg, layers)
	want := slices.Clone(of1[1:])
	slices.Sort(want)
	if got := kept(of1...); !slices.Equal(got, want) {
		t.Errorf("moving latest keeps %q, want the model the tag 1 names %q", got, want)
	}
}
