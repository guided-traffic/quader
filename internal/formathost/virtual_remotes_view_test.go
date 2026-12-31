package formathost

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// viewOnly implements the reads of the remote engine and nothing else: a Metadata or a Probe would not compile against it, which
// is the property of the role api (Q-ARCH-294).
type viewOnly struct{ entryStates, peeks int }

func (v *viewOnly) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, true, nil
}

func (v *viewOnly) EntryState(context.Context, int64, string) (proxy.EntryState, error) {
	v.entryStates++
	return proxy.EntryState{Stored: true}, nil
}

func (v *viewOnly) Peek(context.Context, proxy.Remote, string, string) (proxy.Peek, error) {
	v.peeks++
	return proxy.Peek{Offline: true}, nil
}

func (v *viewOnly) StoredBelow(context.Context, int64, string) (bool, error) {
	return false, nil
}

func (v *viewOnly) CachedArtifacts(context.Context, int64, string) ([]string, error) {
	return []string{"a/-/a-1.tgz"}, nil
}

type noRepos struct{ repository.Reader }

func (noRepos) List(context.Context) ([]repository.Repository, error) { return nil, nil }

func TestR_ARCH_001_VirtualRemotesOverAReadOnlyView(t *testing.T) {
	d := &fakeDecider{}
	bind := func(o VirtualRemotesOptions) (virtual.Remotes, error) {
		o.Repos, o.Decider = noRepos{}, d
		return NewVirtualRemotes(o)
	}

	t.Run("R-ARCH-001 the binding takes the engine or its read-only view, never both and never neither", func(t *testing.T) {
		if _, err := bind(VirtualRemotesOptions{}); err == nil {
			t.Error("neither was accepted")
		}
		if _, err := bind(VirtualRemotesOptions{Engine: &proxy.Engine{}, View: &viewOnly{}}); err == nil {
			t.Error("both were accepted")
		}
		if _, err := bind(VirtualRemotesOptions{View: &viewOnly{}}); err != nil {
			t.Errorf("a view alone: %v", err)
		}
	})

	t.Run("the view answers the reads and says of Metadata and Probe that another replica asks the upstream", func(t *testing.T) {
		view, f := &viewOnly{}, npm.New()
		r, err := bind(VirtualRemotesOptions{View: view, Deps: Deps{Formats: func(string) (formats.Format, bool) { return f, true }}})
		if err != nil {
			t.Fatal(err)
		}
		st, err := r.EntryState(t.Context(), 7, "a")
		if err != nil || !st.Stored || view.entryStates != 1 {
			t.Errorf("EntryState = %+v, %v (%d reads)", st, err, view.entryStates)
		}
		if paths, err := r.CachedArtifacts(t.Context(), 7, "a/"); err != nil || len(paths) != 1 {
			t.Errorf("CachedArtifacts = %v, %v", paths, err)
		}
		if _, err := r.Metadata(t.Context(), virtual.RemoteCall{}); errs.KindOf(err) != errs.Unavailable || !errs.IsUpstreamElsewhere(err) {
			t.Errorf("Metadata on a view: %v, want Unavailable", err)
		}
		repo, err := repository.Build(7, 1, qr("npm-remote"), repository.Remote, "npm", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
		if err == nil {
			repo, err = repository.WithRules(repo, remotecuration.AllExceptBlocked,
				[]rules.Rule{{Kind: remotecuration.KindSection, Pattern: "acme-*", Effect: remotecuration.Block}}, rules.Canon{})
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Probe(t.Context(), virtual.RemoteCall{Remote: repo, Path: "lodash", Package: "lodash"}); errs.KindOf(err) != errs.Unavailable || !errs.IsUpstreamElsewhere(err) {
			t.Errorf("Probe on a view: %v, want Unavailable", err)
		}
		// What the member's rules keep back is answered without an upstream (R-CUR-002).
		if res, err := r.Probe(t.Context(), virtual.RemoteCall{Remote: repo, Path: "acme-ui", Package: "acme-ui"}); err != nil || res.Outcome != virtual.NotServed {
			t.Errorf("Probe of a blocked name on a view: %+v, %v", res, err)
		}
	})
}

func (*viewOnly) StoredIndex(context.Context, int64, []string) (string, bool, error) {
	return "", false, nil
}

func (*viewOnly) DocumentStates(context.Context, proxy.Remote, []string) (map[string]proxy.DocumentState, error) {
	return nil, nil
}

func (*viewOnly) MetadataValid(int64, string, time.Time) bool { return true }
