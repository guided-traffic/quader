package ollama

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

// taggedStore answers the tags of manifests alone.
type taggedStore struct {
	Store
	tags  map[rows.ManifestName][]string
	reads int
}

func (s *taggedStore) FormatData(formats.ID) any { return Store(s) }

func (s *taggedStore) ManifestTags(_ context.Context, of []rows.ManifestName, _, _ int) ([]rows.ManifestTag, error) {
	s.reads++
	var out []rows.ManifestTag
	for _, m := range of {
		for _, t := range s.tags[m] {
			out = append(out, rows.ManifestTag{ManifestName: m, Tag: t})
		}
	}
	return out, nil
}

// TestR_UI_283_AModelsManifestIsNamedByTheTagsTheCallerIsListed: the file of a manifest is named by its tags in the order the port gives
// them, at most three, without those the caller is not listed; one whose every tag is kept, one without a tag, a blob and a tag have no
// words, and a page without a manifest reads nothing. Unit, microseconds.
func TestR_UI_283_AModelsManifestIsNamedByTheTagsTheCallerIsListed(t *testing.T) {
	const name = "acme/llama"
	repo := qname.Repo{Project: "platform", Key: "models"}
	m := func(n byte) rows.ManifestName {
		return rows.ManifestName{Repo: repo.String(), Name: name, Digest: [32]byte{n}}
	}
	file := func(n byte) formats.FileRef {
		return formats.FileRef{Repo: repo, Path: ManifestPath(name, "sha256:"+strings.Repeat("0", 1)+string(rune('0'+n))+strings.Repeat("0", 62))}
	}
	st := &taggedStore{tags: map[rows.ManifestName][]string{m(1): {"latest", "8b", "8b-q4", "8b-q8"}, m(2): {"draft"}}}
	others := []formats.FileRef{{Repo: repo, Path: BlobPath(name, "sha256:"+strings.Repeat("0", 64))}, {Repo: repo, Path: TagPath(name, "8b")}}
	page := append([]formats.FileRef{file(1), file(2), file(3)}, others...)
	got, err := New().FileNames(context.Background(), st, page, nil)
	if want := map[formats.FileRef]string{file(1): "latest, 8b, 8b-q4", file(2): "draft"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("names = %v, %v, want %v", got, err, want)
	}
	got, err = New().FileNames(context.Background(), st, page, func(_ context.Context, of []formats.FileRef) ([]bool, error) {
		out := make([]bool, len(of))
		for i, f := range of {
			out[i] = f.Path != TagPath(name, "8b") && f.Path != TagPath(name, "draft")
		}
		return out, nil
	})
	if want := map[formats.FileRef]string{file(1): "latest, 8b-q4, 8b-q8"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("names of a caller who is not listed two tags = %v, %v, want %v", got, err, want)
	}
	if got, err := New().FileNames(context.Background(), st, others, nil); err != nil || len(got) != 0 || st.reads != 2 {
		t.Errorf("files without a manifest = %v, %v after %d reads, want none more", got, err, st.reads)
	}
}
