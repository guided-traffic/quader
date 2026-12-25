package formathost

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// The wrapper that turns a formats.Query into the engine's request needs a repository with
// parsed remote settings, which only the repository snapshot builds; its test runs against the
// real snapshot in test/integration/proxy (TestR_ARCH_013_QueryThroughTheHost).

func TestR_ARCH_013_AFormatThatEmbedsTheDefaultsRefusesToBuildAQuery(t *testing.T) {
	if _, err := (formats.RemoteBase{}).UpstreamQuery(t.Context(), formats.RemoteContext{}, formats.Query{}); errs.KindOf(err) != errs.Internal {
		t.Fatalf("err = %v", err)
	}
}

func TestR_ARCH_013_AHostWithoutTheEngineRefusesAQuery(t *testing.T) {
	if _, err := (unsupportedRemote{}).Query(t.Context(), nil, formats.Query{}); errs.KindOf(err) != errs.Internal {
		t.Fatalf("err = %v", err)
	}
	if err := (unsupportedRemote{}).Gate(t.Context(), nil, formats.Path{}); errs.KindOf(err) != errs.Internal {
		t.Fatalf("a Host without the engine let an artifact pass its gate: %v", err)
	}
}

// R-OCI-022: the tags window and the referrers are pass-through queries whose paths name no package to the format's Classify; the
// package the query carries is the one their populate check decides, so a fill permission scoped by package admits them.
func TestR_OCI_022_APassThroughQueryIsDecidedOnThePackageItCarries(t *testing.T) {
	f := oci.New()
	for _, p := range []string{"acme/app/tags/list", "acme/app/referrers/sha256:" + strings.Repeat("ab", 32)} {
		q := formats.Query{Path: formats.Path{Path: p}, Package: "acme/app"}
		if pkg := f.Classify(q.Path).Package; pkg != "" {
			t.Fatalf("%s: Classify names %q; the query's package is not needed", p, pkg)
		}
		if got := queryInfo(f, q).Package; got != "acme/app" {
			t.Errorf("%s: package %q, want acme/app", p, got)
		}
	}
	if got := queryInfo(f, formats.Query{Path: formats.Path{Path: "acme/app/_taglist"}, Package: "other"}).Package; got != "acme/app" {
		t.Errorf("a path the format classifies keeps its own package, got %q", got)
	}
}

// TestR_GO_012_AQueryOfABackgroundDownloadTakesTheDownloadsPopulateCheck: a query a format makes on a client's request (Go's lookup in
// its checksum database) is decided with the caller's mode and populate check; the same query made while the work of a background
// download runs takes the work's: the mode Normal, whatever the request it was handed carries, and the system's populate check of the
// download, whose subject and reason the fill records (R-GO-012, R-REPO-065). Microseconds.
func TestR_GO_012_AQueryOfABackgroundDownloadTakesTheDownloadsPopulateCheck(t *testing.T) {
	repo := repository.Repository{Name: qname.Repo{Project: "it", Key: "go-remote"}, Class: repository.Remote, Format: "go"}
	hr := httptest.NewRequest(http.MethodGet, "/api/go/it/go-remote/golang.org/x/text/@v/v0.3.0.zip", nil)
	hr.Header.Set("Cache-Control", "only-if-cached")
	rq := &formats.Request{Request: hr, Repo: &repo, Route: &formats.Route{Name: "go.zip.get", Kind: formats.Download}, Subject: authz.Subject{Name: "alice"}}
	info, p := formats.PathInfo{Package: "golang.org/x/text", Version: "v0.3.0"}, formats.Path{Path: "sumdb/sum.golang.org/lookup/golang.org/x/text@v0.3.0"}
	r := &remote{h: &Host{}}

	mode, pop := r.queryChecks(t.Context(), rq, info, p)
	client, ok := pop.(*populate)
	if mode != proxy.OnlyIfCached || !ok || client.rq != rq || client.coord.Path != p.Path || client.coord.Package != info.Package {
		t.Fatalf("a client's query: mode %v, populate %+v; want only-if-cached and the caller's check of the path", mode, pop)
	}

	ctx := withBackground(t.Context(), &backgroundFacts{h: r.h, fill: fillBackgroundDownload})
	mode, pop = r.queryChecks(ctx, rq, info, p)
	work, ok := pop.(*mirrorPopulate)
	if mode != proxy.Normal || !ok {
		t.Fatalf("a background download's query: mode %v, populate %T; want normal and the work's check", mode, pop)
	}
	if work.subject.Name != authz.BackgroundDownloadSubject().Name || work.reason != authz.ReasonBackgroundDownload || work.coord.Kind != authz.KindWrite ||
		work.coord.Repository != repo.Name || work.coord.Path != p.Path || work.coord.Package != info.Package || work.coord.Version != info.Version {
		t.Errorf("a background download's query is decided as %+v for %s, %q; want the download's subject and reason on the path", work.coord, work.subject.Name, work.reason)
	}
}

// queryEngine counts the queries that reach the remote engine.
type queryEngine struct {
	RemoteEngine
	asked int
}

func (e *queryEngine) Query(context.Context, proxy.QueryRequest) (*proxy.QueryResponse, error) {
	e.asked++
	return &proxy.QueryResponse{}, nil
}

// TestR_CUR_002_AQueryNamesNoPackageTheRemoteKeepsFromItsUpstream: a query that carries a package the remote's rules do not deliver, or on
// a remote addressed directly one a global claim covers, never reaches the engine and answers ErrOffline, as for a remote that may not ask
// its upstream; a member's request asks no claim, which the virtual repository's pin rules decide (R-REPO-023), and background work and the
// catalogue's reads are exempt. Microseconds, no payload.
func TestR_CUR_002_AQueryNamesNoPackageTheRemoteKeepsFromItsUpstream(t *testing.T) {
	hub, err := repository.Build(7, 1, qr("hub"), repository.Remote, "oci", []byte(`{"remote":{"url":"https://registry.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	ruled := func(mode rc.Mode, list ...rules.Rule) repository.Repository {
		r, err := repository.WithRules(hub, mode, list, rules.Canon{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	block := ruled(rc.AllExceptBlocked, rules.Rule{Kind: rc.KindSection, Pattern: "acme/**", Effect: rc.Block})
	background := withBackground(t.Context(), &backgroundFacts{h: &Host{}, fill: fillBackgroundDownload})
	for _, c := range []struct {
		name    string
		ctx     context.Context
		repo    repository.Repository
		pkg     string
		member  bool
		claimed bool
		broken  bool
		want    error
	}{
		{name: "a package a rule blocks", repo: block, pkg: "acme/app", want: formats.ErrOffline},
		{name: "a package a rule blocks, of a member", repo: block, pkg: "acme/app", member: true, want: formats.ErrOffline},
		{name: "a package beside the blocked ones", repo: block, pkg: "library/app"},
		{name: "a package no rule allows", repo: ruled(rc.OnlyAllowed), pkg: "library/app", want: formats.ErrOffline},
		{name: "a package a rule allows", repo: ruled(rc.OnlyAllowed, rules.Rule{Kind: rc.KindPackage, Name: "library/app", Effect: rc.Allow}), pkg: "library/app"},
		{name: "a claimed package of a remote addressed directly", repo: hub, pkg: "acme/app", claimed: true, want: formats.ErrOffline},
		{name: "a claimed package of a member", repo: hub, pkg: "acme/app", member: true, claimed: true},
		{name: "a claim that cannot be read", repo: hub, pkg: "acme/app", broken: true, want: errs.E(errs.Unavailable, errs.CodeUnavailable, "")},
		{name: "a blocked and claimed package in background work", ctx: background, repo: block, pkg: "acme/app", claimed: true},
		{name: "a blocked and claimed package in the catalogue", ctx: context.WithValue(t.Context(), catalogueFlow{}, true), repo: block, pkg: "acme/app", claimed: true},
		{name: "a query of no package", repo: ruled(rc.OnlyAllowed)},
	} {
		t.Run(c.name, func(t *testing.T) {
			ref := &refuser{names: map[string]bool{"acme/app": c.claimed}}
			if c.broken {
				ref.failure = errs.E(errs.Unavailable, errs.CodeUnavailable, "claims not loaded")
			}
			eng := &queryEngine{}
			h := &Host{o: Options{Decider: &fakeDecider{}}}
			h.o.Formats, h.o.Refusal, h.o.Bindings = func(string) (formats.Format, bool) { return oci.New(), true }, ref, NewBindings()
			rq := testRequest(formats.Volatile)
			rq.Repo = &c.repo
			if c.member {
				virt := vt.VirtualRepo(8, "all", 60, nil, c.repo)
				rq.Repo = &virt
				var err error
				if rq, err = rq.Member(&c.repo); err != nil {
					t.Fatal(err)
				}
			}
			ctx := c.ctx
			if ctx == nil {
				ctx = t.Context()
			}
			_, err := (&remote{h: h, e: eng}).Query(ctx, rq, formats.Query{Path: formats.Path{Path: "x/tags/list"}, Package: c.pkg})
			if errs.KindOf(c.want) == errs.Unavailable {
				if errs.KindOf(err) != errs.Unavailable {
					t.Errorf("err = %v, want the failure to decide", err)
				}
			} else if !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if asked := eng.asked > 0; asked != (c.want == nil) {
				t.Errorf("the engine was asked: %v", asked)
			}
		})
	}
}
