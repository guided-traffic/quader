package ollama

import (
	"context"
	"fmt"
	"maps"
	"slices"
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
	rows  int
	// of are the manifests of the last read.
	of []rows.ManifestName
}

func (s *taggedStore) FormatData(formats.ID) any { return Store(s) }

func (s *taggedStore) ManifestTags(_ context.Context, of []rows.ManifestName, skip, perManifest, limit int) ([]rows.ManifestTag, error) {
	s.reads++
	s.of = slices.Clone(of)
	var out []rows.ManifestTag
	for _, m := range of {
		tags := s.tags[m]
		for _, t := range tags[min(skip, len(tags)):min(skip+perManifest, len(tags))] {
			out = append(out, rows.ManifestTag{ManifestName: m, Tag: t})
		}
	}
	out = out[:min(limit, len(out))]
	s.rows += len(out)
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

// TestR_UI_283_ATagBehindOnesTheCallerIsNotListedNamesTheModelsManifest: a manifest is named by the tags its caller is listed, however many
// of its tags come before them: a further read asks for the manifests whose tags were not all read and that have no three names yet, and
// for no other. What is read for one call is bounded. Unit, a few thousand names in memory, milliseconds.
func TestR_UI_283_ATagBehindOnesTheCallerIsNotListedNamesTheModelsManifest(t *testing.T) {
	const name = "acme/llama"
	repo := qname.Repo{Project: "platform", Key: "models"}
	m := func(n byte) rows.ManifestName {
		return rows.ManifestName{Repo: repo.String(), Name: name, Digest: [32]byte{n}}
	}
	file := func(n byte) formats.FileRef {
		return formats.FileRef{Repo: repo, Path: ManifestPath(name, fmt.Sprintf("sha256:%02x%s", n, strings.Repeat("0", 62)))}
	}
	numbered := func(prefix string, n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("%s%d", prefix, i)
		}
		return out
	}
	shown := func(_ context.Context, of []formats.FileRef) ([]bool, error) {
		out := make([]bool, len(of))
		for i, f := range of {
			out[i] = !strings.Contains(f.Path, "/"+dirTags+"/draft")
		}
		return out, nil
	}
	st := &taggedStore{tags: map[rows.ManifestName][]string{
		m(1): append(numbered("draft", 20), "8b"), m(2): append([]string{"7b"}, numbered("draft", 5)...), m(3): numbered("open", 30),
	}}
	got, err := New().FileNames(t.Context(), st, []formats.FileRef{file(1), file(2), file(3)}, shown)
	if want := (map[formats.FileRef]string{file(1): "8b", file(2): "7b", file(3): "open0, open1, open2"}); err != nil || !maps.Equal(got, want) {
		t.Errorf("names = %v, %v, want %v", got, err, want)
	}
	if st.reads != 2 || !slices.Equal(st.of, []rows.ManifestName{m(1)}) {
		t.Errorf("%d reads, the last of %v; want a second one of the first manifest alone", st.reads, st.of)
	}
	st = &taggedStore{tags: map[rows.ManifestName][]string{m(1): append(numbered("draft", maxPageTags), "8b")}}
	if got, err := New().FileNames(t.Context(), st, []formats.FileRef{file(1)}, shown); err != nil || len(got) != 0 || st.rows != maxPageTags {
		t.Errorf("past the bound of a call: %v, %v after %d tags", got, err, st.rows)
	}
}
