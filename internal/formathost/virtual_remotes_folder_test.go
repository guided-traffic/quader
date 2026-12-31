package formathost

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// storedEntries is the stored state of remote repositories: the paths of their cache entries by repository id. It records the prefixes
// StoredBelow was asked for, and has no upstream to ask.
type storedEntries struct {
	paths map[int64][]string
	below []string
}

func (s *storedEntries) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, false, nil
}

func (s *storedEntries) EntryState(_ context.Context, id int64, path string) (proxy.EntryState, error) {
	return proxy.EntryState{Stored: slices.Contains(s.paths[id], path)}, nil
}

func (s *storedEntries) StoredBelow(_ context.Context, id int64, prefix string) (bool, error) {
	s.below = append(s.below, prefix)
	return slices.ContainsFunc(s.paths[id], func(p string) bool { return strings.HasPrefix(p, prefix) }), nil
}

func (s *storedEntries) Peek(context.Context, proxy.Remote, string, string) (proxy.Peek, error) {
	return proxy.Peek{}, nil
}

func (s *storedEntries) CachedArtifacts(context.Context, int64, string) ([]string, error) {
	return nil, nil
}

// listedRepos lists the repositories it holds.
type listedRepos struct {
	repository.Reader
	all []repository.Repository
}

func (l listedRepos) List(context.Context) ([]repository.Repository, error) { return l.all, nil }

// TestR_REPO_048_AStoredTagOfAnOllamaRemoteIsItsStoredDocument: the stored state the shadowing check reads of a remote member's package
// document (steps 1 and 2) counts, for Ollama, whose document "<name>/_tags" is the folder of its tags, a tag the remote stores, so a
// model the upstream no longer answers by any tag, or never answered by `latest`, is served while the remote holds one of its tags; no
// upstream is asked (Q-OLL-63). A document stored at its own path (npm's) is read as before and nothing below it is asked for. Unit tier,
// microseconds, no data.
func TestR_REPO_048_AStoredTagOfAnOllamaRemoteIsItsStoredDocument(t *testing.T) {
	byFormat := map[string]formats.Format{"ollama": ollama.New(), "npm": npm.New()}
	remote := func(id int64, format string) repository.Repository {
		repo, err := repository.Build(id, 1, qr(format+"-remote"), repository.Remote, format, []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		return repo
	}
	oll, js := remote(7, "ollama"), remote(8, "npm")
	st := &storedEntries{paths: map[int64][]string{
		repoRef(oll).ID: {"library/qwen/_tags/8b", "library/qwen/_manifests/sha256:" + strings.Repeat("a", 64)},
		repoRef(js).ID:  {"left-pad/-/left-pad-1.0.0.tgz"},
	}}
	r, err := NewVirtualRemotes(VirtualRemotesOptions{
		Engine: &storedEngine{storedEntries: st}, Repos: listedRepos{all: []repository.Repository{oll, js}}, Decider: &fakeDecider{},
		Deps: Deps{Formats: func(id string) (formats.Format, bool) { f, ok := byFormat[id]; return f, ok }},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		repo  repository.Repository
		path  string
		want  bool
		below []string
	}{
		{"a model the remote stores a tag of", oll, "library/qwen/_tags", true, []string{"library/qwen/_tags/"}},
		{"a model the remote stores no tag of", oll, "library/llama3.2/_tags", false, []string{"library/llama3.2/_tags/"}},
		{"a tag, which is no folder", oll, "library/qwen/_tags/1b", false, nil},
		{"an npm document, stored at its own path", js, "left-pad", false, nil},
	} {
		t.Run("R-REPO-048 "+c.name, func(t *testing.T) {
			st.below = nil
			got, err := r.EntryState(t.Context(), repoRef(c.repo).ID, c.path)
			if err != nil || got.Stored != c.want {
				t.Errorf("EntryState(%s) = %+v, %v; want stored %v", c.path, got, err, c.want)
			}
			if !slices.Equal(st.below, c.below) {
				t.Errorf("asked below %v, want %v", st.below, c.below)
			}
		})
	}
}

// storedEngine is the stored state as the remote engine; a Metadata or a Probe, which would ask the upstream, fails the test's
// expectation by panicking.
type storedEngine struct{ *storedEntries }

func (storedEngine) Metadata(context.Context, proxy.Request) (*proxy.Document, error) {
	panic("the stored state asked the upstream for a document")
}

func (storedEngine) Probe(context.Context, proxy.Remote, string, proxy.Adapter) (proxy.ProbeResult, error) {
	panic("the stored state probed the upstream")
}

func (*storedEntries) StoredIndex(context.Context, int64, []string) (string, bool, error) {
	return "", false, nil
}

func (*storedEntries) DocumentStates(context.Context, proxy.Remote, []string) (map[string]proxy.DocumentState, error) {
	return nil, nil
}

func (*storedEntries) MetadataValid(int64, string, time.Time) bool { return true }
