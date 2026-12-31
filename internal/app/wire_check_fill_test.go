package app

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// disabledRemote is the reader of one remote that is stored disabled in version 3, which a change that enables it is checking.
type disabledRemote struct {
	repository.Reader
	repo repository.Repository
}

func (r disabledRemote) ByID(context.Context, int64) (repository.Repository, error) {
	return r.repo, nil
}

func (r disabledRemote) ByIDAfter(context.Context, int64, int64) (repository.Repository, error) {
	return r.repo, nil
}

func (r disabledRemote) CheckFill(context.Context, int64) (int64, bool, error) { return 3, true, nil }

// refusingEngine refuses a disabled remote, as the remote engine does.
type refusingEngine struct{ formathost.MirrorEngine }

func (refusingEngine) Get(_ context.Context, g proxy.Get) (*proxy.GetResult, error) {
	if g.Remote.Repo.Disabled {
		return nil, errs.E(errs.NotFound, errs.CodeRepositoryDisabled, "The repository is disabled.")
	}
	return &proxy.GetResult{Status: http.StatusOK, Header: http.Header{}}, nil
}

// TestR_REPO_048_OnlyTheFillsOfTheCheckReadADisabledRemote: of the background runs, those a name server queues for the shadowing check
// read a remote that a change is enabling while it is stored disabled: Helm's and CRAN's index, the parse of Debian and of RPM. The
// housekeeping of Debian and the builds of the virtual repositories, which take Background, and the signature fetch are refused
// (Q-REPO-142090). Unit, fakes for the engine and the reader, milliseconds.
func TestR_REPO_048_OnlyTheFillsOfTheCheckReadADisabledRemote(t *testing.T) {
	env := baseEnv(t, nil)
	a, err := New(Options{Loaded: loadCfg(t, "worker", env), Role: "worker", Environ: env, SkipInfrastructure: true})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := repository.Build(7, 3, qname.Repo{Project: "it", Key: "off"}, repository.Remote, "npm",
		[]byte(`{"disabled":true,"remote":{"url":"https://registry.example.org/","limits":{"maxConcurrentFetches":4}}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	repo.Disabled = true
	pkgs, err := packages.NewStore(noRunner{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := formathost.New(formathost.Options{
		Runner: noRunner{}, Decider: struct{ authz.Decider }{}, Items: (*items.Store)(nil), Packages: pkgs, Engine: refusingEngine{}, Repos: disabledRemote{repo: repo},
	})
	if err != nil {
		t.Fatal(err)
	}
	mh, err := formathost.NewMirrorHost(h, refusingEngine{})
	if err != nil {
		t.Fatal(err)
	}
	a.parts.put(reflect.ValueOf(mirrorEngineArea{b: &mirrorHostBuilder{a: a, built: mh}}))
	if err := a.startDebRemote(map[formats.ID]any{debformat.ID: &debdata.Store{}}); err != nil {
		t.Fatal(err)
	}
	deb, _ := a.debRemote.get()
	rpm := a.rpmRemoteParse(&rpmdata.Store{})
	type background interface {
		Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
	}
	target, _ := url.Parse("https://registry.example.org/x")
	for _, tc := range []struct {
		run   string
		from  background
		reads bool
	}{
		{"the fill of Helm's index", helmBackground{a}, true},
		{"the fill of CRAN's index", cranBackground{a}, true},
		{"Debian's parse", deb.Fills, true},
		{"RPM's parse", rpm.Fills, true},
		{"Debian's housekeeping and virtual build", deb.Background, false},
		{"RPM's virtual build", rpm.Background, false},
		{"the signature fetch", signatureBackground{a}, false},
	} {
		up, err := tc.from.Upstream(t.Context(), 7, "job-1")
		if err != nil {
			t.Fatalf("%s: %v", tc.run, err)
		}
		_, err = up.Get(t.Context(), target, "", 0)
		if reads := err == nil; reads != tc.reads || !reads && errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s reads the disabled remote: %v (%v), want %v", tc.run, reads, err, tc.reads)
		}
	}
}
