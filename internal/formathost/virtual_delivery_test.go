package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/generic"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// fullEngine is a remote engine that stores every path, and counts the questions about its stored state.
type fullEngine struct {
	askedEngine
	asked int
}

func (e *fullEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	e.asked++
	return items.Item{}, true, nil
}

func (e *fullEngine) EntryState(context.Context, int64, string) (proxy.EntryState, error) {
	e.asked++
	return proxy.EntryState{Stored: true}, nil
}

// blocking is a remote repository of the format whose rules refuse what r names.
func blocking(t *testing.T, format string, r rules.Rule, c rules.Canon) repository.Repository {
	t.Helper()
	repo, err := repository.Build(7, 1, qr(format+"-remote"), repository.Remote, format, []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Effect = remotecuration.Block
	if repo, err = repository.WithRules(repo, remotecuration.AllExceptBlocked, []rules.Rule{r}, c); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestR_REPO_019_TheMembersRulesAnswerBeforeItsCacheIsRead: the explanation's question whether a remote member stores a path is
// answered with the refusal of the member's delivery rules, and its stored state is not read; what the rules deliver is asked as
// before. Unit tier, no data, microseconds.
func TestR_REPO_019_TheMembersRulesAnswerBeforeItsCacheIsRead(t *testing.T) {
	byFormat := map[string]formats.Format{"npm": npm.New(), "generic": generic.Format{}}
	version := blocking(t, "npm", rules.Rule{Kind: remotecuration.KindVersion, Name: "@acme/ui", Version: "2.4.0"}, rules.Canon{})
	whole := blocking(t, "npm", rules.Rule{Kind: remotecuration.KindSection, Pattern: "@acme/*"}, rules.Canon{})
	path := blocking(t, "generic", rules.Rule{Kind: remotecuration.KindSection, Pattern: "nightly/*"}, rules.Canon{Paths: true})
	for _, c := range []struct {
		what, path string
		repo       repository.Repository
		refused    bool
	}{
		{"the tarball of a blocked version", "@acme/ui/-/ui-2.4.0.tgz", version, true},
		{"another version of the package", "@acme/ui/-/ui-2.5.0.tgz", version, false},
		{"the document of a package with one blocked version", "@acme/ui", version, false},
		{"the document of a blocked package", "@acme/ui", whole, true},
		{"a file of a blocked folder", "nightly/tool.tar.gz", path, true},
		{"a file of another folder", "stable/tool.tar.gz", path, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			eng := &fullEngine{}
			r, err := NewVirtualRemotes(VirtualRemotesOptions{
				Engine: eng, Repos: noRepos{}, Decider: &fakeDecider{},
				Deps: Deps{Formats: func(id string) (formats.Format, bool) { f, ok := byFormat[id]; return f, ok }},
			})
			if err != nil {
				t.Fatal(err)
			}
			stored, err := r.Cached(t.Context(), virtual.RemoteCall{Remote: c.repo, Path: c.path})
			if c.refused {
				if !errs.IsRuleRefusal(err) || stored || eng.asked != 0 {
					t.Fatalf("stored %v, err %v after %d reads, want the rules' refusal after none", stored, err, eng.asked)
				}
				return
			}
			if err != nil || !stored || eng.asked != 1 {
				t.Fatalf("stored %v, err %v after %d reads, want a stored path after one", stored, err, eng.asked)
			}
		})
	}
}

// TestR_CUR_004_ARefusedFileAnswersTheSameStoredOrNot: the cache tier of a virtual repository's walk answers the refusal of the
// member's delivery rules without reading the member's cache, so a caller who may not fill it learns nothing of what it holds; a file
// the rules deliver is looked up as before. Unit tier, no data, microseconds.
func TestR_CUR_004_ARefusedFileAnswersTheSameStoredOrNot(t *testing.T) {
	b := newBridge(t)
	p := formats.Path{Path: "left-pad/-/1.0.0.tgz"}
	member := vt.RemoteRepo(2, "member-remote")
	member.Format = "virtfmt"
	member, err := repository.WithRules(member, remotecuration.AllExceptBlocked, []rules.Rule{
		{Kind: remotecuration.KindVersion, Name: "left-pad", Version: "1.0.0", Effect: remotecuration.Block},
	}, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	mem := virtual.Member{Repo: member, ID: 2}
	for _, stored := range []bool{true, false} {
		b.host.remote.missing, b.host.remote.cachedFor = !stored, ""
		tr := tiers{rq: b.rq, p: p, f: b.format}
		d := virtual.Descriptor{Format: "virtfmt", Path: p.Path, Package: "left-pad", Version: "1.0.0"}
		if hit, ok, err := tr.RemoteCached(t.Context(), mem, d); hit != nil || ok || !errs.IsRuleRefusal(err) || b.host.remote.cachedFor != "" {
			t.Errorf("stored %v: ok %v err %v, cache read for %q; want the rules' refusal and no read", stored, ok, err, b.host.remote.cachedFor)
		}
		tr.p.Path = "left-pad/-/1.1.0.tgz"
		if _, ok, err := tr.RemoteCached(t.Context(), mem, d); ok != stored || err != nil {
			t.Errorf("stored %v: a delivered file answers ok %v err %v", stored, ok, err)
		}
	}
}
