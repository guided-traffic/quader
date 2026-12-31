package formathost

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// askedEngine is a remote engine that keeps the request of the last call and answers it as a miss.
type askedEngine struct{ last proxy.Request }

func (e *askedEngine) Cached(_ context.Context, rq proxy.Request) (items.Item, bool, error) {
	e.last = rq
	return items.Item{}, false, nil
}

func (e *askedEngine) EntryState(context.Context, int64, string) (proxy.EntryState, error) {
	return proxy.EntryState{}, nil
}

func (e *askedEngine) Peek(context.Context, proxy.Remote, string, string) (proxy.Peek, error) {
	return proxy.Peek{}, nil
}

func (e *askedEngine) StoredBelow(context.Context, int64, string) (bool, error) {
	return false, nil
}

func (e *askedEngine) CachedArtifacts(context.Context, int64, string) ([]string, error) {
	return nil, nil
}

func (e *askedEngine) Metadata(_ context.Context, rq proxy.Request) (*proxy.Document, error) {
	e.last = rq
	return &proxy.Document{}, nil
}

func (e *askedEngine) Probe(context.Context, proxy.Remote, string, proxy.Adapter) (proxy.ProbeResult, error) {
	return proxy.ProbeResult{}, nil
}

// TestR_REPO_041_ARemoteMemberOfAVirtualBindsTheDigestsItsFormatBinds: the request the virtual engine's binding hands the remote
// engine for a remote member makes the announced digests binding where the format makes them binding for the remote itself,
// whatever the member's integrity.checksumPolicy says (R-REPO-041): every path of a format that addresses artifacts by digest (npm);
// a Debian pool file follows the policy, so the binding is the format's and not a constant. Which paths a format binds is
// TestR_DEB_021_ADigestInThePathBindsTheFillWhateverThePolicy's. Unit tier, microseconds, no data.
func TestR_REPO_041_ARemoteMemberOfAVirtualBindsTheDigestsItsFormatBinds(t *testing.T) {
	byFormat := map[string]formats.Format{"npm": npm.New(), "deb": deb.New()}
	eng := &askedEngine{}
	r, err := NewVirtualRemotes(VirtualRemotesOptions{
		Engine: eng, Repos: noRepos{}, Decider: &fakeDecider{},
		Deps: Deps{Formats: func(id string) (formats.Format, bool) { f, ok := byFormat[id]; return f, ok }},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The policy that binds nothing by itself: only the format can make the digests binding.
	remote := func(format string) repository.Repository {
		doc := `{"remote":{"url":"https://upstream.example.org/","integrity":{"checksumPolicy":"pass-through"}}}`
		repo, err := repository.Build(7, 1, qr(format+"-remote"), repository.Remote, format, []byte(doc), nil)
		if err != nil {
			t.Fatal(err)
		}
		return repo
	}
	for _, c := range []struct {
		name, format, path string
		// artifact: Cached hands the engine the request (a document's stored state is read without one).
		artifact, want bool
	}{
		{"an npm tarball", "npm", "@acme/ui/-/ui-2.4.0.tgz", true, true},
		{"an npm document", "npm", "@acme/ui", false, true},
		{"a Debian pool file", "deb", "pool/main/h/hello/hello_2.10-3_amd64.deb", true, false},
	} {
		t.Run("R-REPO-041 "+c.name, func(t *testing.T) {
			rc := virtual.RemoteCall{Remote: remote(c.format), Path: c.path}
			if _, err := r.Metadata(t.Context(), rc); err != nil {
				t.Fatal(err)
			}
			if eng.last.AlwaysVerify != c.want {
				t.Errorf("Metadata: AlwaysVerify %v, want %v", eng.last.AlwaysVerify, c.want)
			}
			eng.last = proxy.Request{}
			if _, err := r.Cached(t.Context(), rc); err != nil {
				t.Fatal(err)
			}
			if !c.artifact {
				return
			}
			if eng.last.Path != c.path {
				t.Fatalf("Cached handed the engine %q, want the request for %q", eng.last.Path, c.path)
			}
			if eng.last.AlwaysVerify != c.want {
				t.Errorf("Cached: AlwaysVerify %v, want %v", eng.last.AlwaysVerify, c.want)
			}
		})
	}
}

func (*askedEngine) StoredIndex(context.Context, int64, []string) (string, bool, error) {
	return "", false, nil
}

func (*askedEngine) DocumentStates(context.Context, proxy.Remote, []string) (map[string]proxy.DocumentState, error) {
	return nil, nil
}

func (*askedEngine) MetadataValid(int64, string, time.Time) bool { return true }
