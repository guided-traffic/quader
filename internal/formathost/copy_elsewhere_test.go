package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// fetchingFormat is a format whose copy fetches through its own route; matched counts the routes asked for.
type fetchingFormat struct {
	namedFormat
	matched *int
}

func (fetchingFormat) CopyFetches(_ context.Context, _ formats.DataPorts, _ formats.RepoRef, paths []string) ([]formats.CopyFetch, error) {
	out := make([]formats.CopyFetch, len(paths))
	for i, p := range paths {
		out[i].Path = p
	}
	return out, nil
}

func (fetchingFormat) CopyFetchFailed(path string) error {
	return errs.E(errs.Conflict, errs.CodeConflict, "The copy lacks "+path+".")
}

func (f fetchingFormat) Match(string, string) (*formats.Route, formats.Params, error) {
	*f.matched++
	return nil, nil, nil
}

// TestR_ARCH_001_TheSeamOfAHostWithoutAnEngineSaysThatAnotherReplicaAsks: over a host without a remote engine, the role api's, a copy's
// fetch calls no route and its shadowing check passes on that nobody was asked, both as errs.ErrUpstreamElsewhere and not as a refusal of
// the format or of the check; a host with an engine says that it asks. Unit tier, no upstream, microseconds.
func TestR_ARCH_001_TheSeamOfAHostWithoutAnEngineSaysThatAnotherReplicaAsks(t *testing.T) {
	matched := 0
	find := func(string) (formats.Format, bool) { return fetchingFormat{matched: &matched}, true }
	eng := &fakeEngine{shadowed: virtual.ShadowOutcome{Unasked: true}}
	resolver, err := NewResolver(eng, nil, find, nil)
	if err != nil {
		t.Fatal(err)
	}
	seam := func(engine RemoteEngine) *FilesSeam {
		h, err := New(Options{
			Runner: nopRunner{}, Decider: &fakeDecider{}, Items: (*items.Store)(nil), Packages: mustPackages(t), Engine: engine, Resolver: resolver,
		})
		if err != nil {
			t.Fatal(err)
		}
		return NewFilesSeam(func() (formats.Host, error) { return h, nil }, Deps{Formats: find})
	}
	s := seam(nil)
	if asks, err := s.AsksUpstream(); asks || err != nil {
		t.Errorf("a host without an engine asks: %v, %v", asks, err)
	}
	source := repository.Repository{ID: "1", Name: qr("named-remote"), Class: repository.Remote, Format: "named"}
	if _, err := s.CopyFetch(context.Background(), source, nil, authz.Subject{}, files.CopyWant{Path: "a/1"}); !errs.IsUpstreamElsewhere(err) || matched != 0 {
		t.Errorf("the fetch: %v after %d routes", err, matched)
	}
	target := repository.Repository{ID: "2", Name: qr("named-local"), Class: repository.Local, Format: "named"}
	if _, err := s.CopyShadowCheck(context.Background(), target, nil, authz.Subject{}, "a", "a/1", repository.OwnName); !errs.IsUpstreamElsewhere(err) {
		t.Errorf("the check: %v", err)
	}
	if eng.caller.Publish != "a/1" {
		t.Errorf("the check was handed the path %q, want the one the write stores", eng.caller.Publish)
	}
	// A copy names its source to the check where that is a remote repository (Q-REPO-233980); a local one's versions have no known upstream.
	for class, want := range map[repository.Class]bool{repository.Remote: true, repository.Local: false} {
		from := vt.RemoteRepo(7, "named-source")
		from.Class = class
		if _, err := s.CopyOutShadowCheck(context.Background(), from, target, nil, authz.Subject{}, "a", "a/2", repository.FetchedName); !errs.IsUpstreamElsewhere(err) {
			t.Errorf("the check of a copy out of a %s repository: %v", class, err)
		}
		if c := eng.caller; c.Publish != "a/2" || eng.origin != repository.FetchedName || (c.CopiedFrom != 0) != want || c.CopiedFrom != 0 && c.CopiedFrom != from.NumericID() {
			t.Errorf("a copy out of a %s repository was handed on as from %d, %q", class, c.CopiedFrom, c.Publish)
		}
	}
	if asks, err := seam(plainEngine{}).AsksUpstream(); !asks || err != nil {
		t.Errorf("a host with an engine asks: %v, %v", asks, err)
	}
}
