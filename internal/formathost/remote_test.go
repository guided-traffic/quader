package formathost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

func TestRemoteRequestMode(t *testing.T) {
	req := func(h ...string) *formats.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for i := 0; i+1 < len(h); i += 2 {
			r.Header.Add(h[i], h[i+1])
		}
		return &formats.Request{Request: r}
	}
	t.Run("R-REPO-032 the cache view and Cache-Control: only-if-cached never contact the upstream", func(t *testing.T) {
		for name, tc := range map[string]struct {
			rq   *formats.Request
			want proxy.Mode
		}{
			"plain":        {req(), proxy.Normal},
			"only":         {req("Cache-Control", "only-if-cached"), proxy.OnlyIfCached},
			"among others": {req("Cache-Control", "max-age=0, Only-If-Cached"), proxy.OnlyIfCached},
			"no-cache":     {req("Cache-Control", "no-cache"), proxy.Normal},
		} {
			if got := modeOf(tc.rq); got != tc.want {
				t.Errorf("%s: %v, want %v", name, got, tc.want)
			}
		}
		view := req()
		view.CacheView = true
		if modeOf(view) != proxy.CacheView {
			t.Error("the cache view is not CacheView")
		}
	})
	t.Run("R-ARCH-009 the format's member of the repository document is handed to its adapter", func(t *testing.T) {
		got := formatSettings([]byte(`{"npm":{"a":1},"remote":{}}`), "npm")
		if string(got) != `{"a":1}` {
			t.Fatalf("%s", got)
		}
		if formatSettings([]byte(`not json`), "npm") != nil || formatSettings([]byte(`{}`), "npm") != nil {
			t.Fatal("a missing member must be nil")
		}
	})
	t.Run("R-NPM-026 the engine's currencies map to the contract's", func(t *testing.T) {
		if currency(proxy.Current) != formats.Current || currency(proxy.Revalidated) != formats.Revalidated || currency(proxy.Unknown) != formats.Unknown {
			t.Fatal("currency mapping")
		}
	})
}

// TestR_VULN_015_TheEnginesRequestNamesTheVersionOfARemotesArchive: what the remote engine asks the vulnerability gate of a miss about is
// the version the address of a Composer archive names, in the form of its catalogue (R-VULN-015, Q-EP-78360); an address that holds a hash
// in the version's place names its package alone. Unit tier, microseconds, paths only.
func TestR_VULN_015_TheEnginesRequestNamesTheVersionOfARemotesArchive(t *testing.T) {
	repo, err := repository.Build(7, 1, qr("composer-remote"), repository.Remote, "composer", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	r := &remote{h: &Host{o: Options{Deps: Deps{Formats: func(string) (formats.Format, bool) { return composer.New(), true }}}}}
	rq := &formats.Request{Request: httptest.NewRequest(http.MethodGet, "/", nil), Repo: &repo, Route: &formats.Route{}}
	sum := strings.Repeat("ab", 20)
	for path, want := range map[string]string{
		"dist/acme/hello/1.2.0/" + sum + ".zip":             "1.2.0",
		"dist/acme/hello/v2.1.0/" + sum + ".zip":            "2.1.0",
		"dist/acme/hello~dev/h-" + sum + "/" + sum + ".zip": "",
	} {
		preq, err := r.request(t.Context(), rq, formats.Path{Path: path}, "", proxy.Artifact)
		if err != nil {
			t.Fatal(err)
		}
		if preq.Package != "acme/hello" || preq.Version != want {
			t.Errorf("%s: the engine is asked for %s %q, want acme/hello %q", path, preq.Package, preq.Version, want)
		}
	}
}

func TestVirtualRemotesPopulate(t *testing.T) {
	t.Run("R-AUTHZ-008 the populate check of a call answers the MayFill the virtual engine decided", func(t *testing.T) {
		p := &callPopulate{rc: virtual.RemoteCall{MayFill: true, Subject: authz.Subject{Endpoint: "customers", CacheFill: false}}}
		if !p.May(t.Context()) {
			t.Fatal("MayFill true was refused")
		}
		if name, fills := p.Endpoint(); name != "customers" || fills {
			t.Fatalf("%q %v", name, fills)
		}
		p.rc.MayFill = false
		if p.May(t.Context()) {
			t.Fatal("MayFill false was allowed")
		}
		if err := p.Deny(t.Context()); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("%v", err)
		}
	})
	t.Run("R-AUTHZ-008 the index fill of the shadowing check is the system's, with its own reason and who asked", func(t *testing.T) {
		alice := authz.Subject{Kind: "user", ID: "7", Name: "alice"}.AskedBy("trace-1")
		for _, c := range []struct {
			sub    authz.Subject
			by     authz.AskedBy
			reason string
		}{
			{mirrorSubject, alice, authz.ReasonShadowCheck},
			{authz.Subject{Kind: "user", Name: "mirror"}, authz.AskedBy{}, authz.ReasonAllowGrant},
		} {
			d := &recordingDecider{}
			p := &callPopulate{d: d, rc: virtual.RemoteCall{Subject: c.sub, AskedBy: c.by}}
			if err := p.Record(t.Context(), nil); err != nil || d.d.Reason != c.reason || d.d.AskedBy != c.by || d.sub.Name != c.sub.Name {
				t.Errorf("%+v: recorded %+v, %v; want the reason %s", c.sub, d, err, c.reason)
			}
		}
	})
	t.Run("R-ARCH-009 the binding needs the engine, the reader and the decision point", func(t *testing.T) {
		if _, err := NewVirtualRemotes(VirtualRemotesOptions{}); err == nil {
			t.Fatal("an empty binding was accepted")
		}
	})
}

type refuser struct {
	names    map[string]bool
	asked    []string
	prepared int // the calls of RemoteRefusals, each of which may read the claims
	viaNil   bool
	failure  error
}

func (r *refuser) RemoteRefused(_ context.Context, _ repository.Repository, name string, via *repository.Repository) (bool, error) {
	r.asked = append(r.asked, name)
	r.viaNil = via == nil
	return r.names[name], r.failure
}

func (r *refuser) RemoteRefusals(_ context.Context, _ repository.Repository, via *repository.Repository) (func(name string) bool, error) {
	r.prepared++
	r.viaNil = via == nil
	return func(name string) bool { r.asked = append(r.asked, name); return r.names[name] }, r.failure
}

func TestR_REPO_023_ARemoteRepositoryRefusesANameAGlobalClaimCoversEvenWhenAddressedDirectly(t *testing.T) {
	d := &fakeDecider{}
	h := newTestHost(t, d)
	ref := &refuser{names: map[string]bool{"@acme/ui": true}}
	h.o.Refusal = ref
	remoteRq := func() *formats.Request {
		rq := testRequest(formats.Metadata)
		rq.Repo.Class = repository.Remote
		return rq
	}
	read := []formats.Action{formats.ActionRead}
	if err := h.Authorize(t.Context(), remoteRq(), formats.Target{Package: "@acme/ui", Actions: read}); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("a claimed name: %v", err)
	}
	if !ref.viaNil {
		t.Error("a request addressed to the remote repository has no virtual repository in front of it")
	}
	if err := h.Authorize(t.Context(), remoteRq(), formats.Target{Package: "lodash", Actions: read}); err != nil {
		t.Fatalf("an unclaimed name: %v", err)
	}
	// A repository of another class, a request without a package and a write are not subject to it.
	local := testRequest(formats.Metadata)
	ref.asked = nil
	if err := h.Authorize(t.Context(), local, formats.Target{Package: "@acme/ui", Actions: read}); err != nil {
		t.Fatalf("a local repository: %v", err)
	}
	if err := h.Authorize(t.Context(), remoteRq(), formats.Target{Actions: read}); err != nil {
		t.Fatalf("no package: %v", err)
	}
	if len(ref.asked) != 0 {
		t.Errorf("asked %v", ref.asked)
	}
	// A failure to decide is a failure to serve, not an admission.
	ref.failure = errs.E(errs.Unavailable, errs.CodeUnavailable, "claims not loaded")
	if err := h.Authorize(t.Context(), remoteRq(), formats.Target{Package: "lodash", Actions: read}); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("err = %v", err)
	}
}

// routedFormat places the paths below "sym/" in no package and derives a routing name for them, the name of the folder; every other path
// belongs to the package of its first segment, or, at the root, to none.
type routedFormat struct{ portFormat }

func (routedFormat) Classify(p formats.Path) formats.PathInfo {
	first, rest, nested := strings.Cut(p.Path, "/")
	switch {
	case !nested:
		return formats.PathInfo{Kind: formats.PathMetadata}
	case first == "sym":
		name, _, _ := strings.Cut(rest, "/")
		return formats.PathInfo{Kind: formats.Content, RoutingName: name}
	}
	return formats.PathInfo{Kind: formats.Content, Package: first}
}

// allowingDecider allows every path of a listing.
type allowingDecider struct{ fakeDecider }

func (*allowingDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, _ authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	return slices.Repeat([]bool{true}, len(paths)), nil
}

// TestR_REPO_023_ARemoteRefusesAFileOfNoPackageByItsRoutingName: a file that belongs to no package is refused by the routing name its format
// derives (R-REPO-003), by Authorize and by the listing form alike, and each name is asked once per listing; a path without a routing name,
// a write and a repository of another class ask nothing.
func TestR_REPO_023_ARemoteRefusesAFileOfNoPackageByItsRoutingName(t *testing.T) {
	d := &allowingDecider{}
	h := newTestHost(t, d)
	h.o.Formats = func(string) (formats.Format, bool) { return routedFormat{}, true }
	ref := &refuser{names: map[string]bool{"acme.widgets": true}}
	h.o.Refusal = ref
	rq := testRequest(formats.Download)
	rq.Repo.Class = repository.Remote
	read := []formats.Action{formats.ActionRead}

	if err := h.Authorize(t.Context(), rq, formats.Target{Path: "sym/acme.widgets/1", Actions: read}); errs.KindOf(err) != errs.NotFound {
		t.Errorf("a claimed routing name: %v", err)
	}
	if d.got.Package != "" {
		t.Errorf("the decision point was asked for the package %q: a routing name is no package", d.got.Package)
	}
	if err := h.Authorize(t.Context(), rq, formats.Target{Path: "sym/lodash/1", Actions: read}); err != nil {
		t.Errorf("an unclaimed routing name: %v", err)
	}
	ref.asked = nil
	got, err := h.PathsAllowed(t.Context(), rq, formats.ActionRead, []string{"sym/acme.widgets/1", "sym/acme.widgets/2", "sym/lodash/1", "index.json", "acme.widgets/1"})
	if err != nil || !slices.Equal(got, []bool{false, false, true, true, false}) {
		t.Errorf("the listing form = %v, %v", got, err)
	}
	if !slices.Equal(ref.asked, []string{"acme.widgets", "lodash"}) {
		t.Errorf("the listing asked for %q", ref.asked)
	}

	ref.asked = nil
	if err := h.Authorize(t.Context(), rq, formats.Target{Path: "index.json", Actions: read}); err != nil {
		t.Errorf("a path without a routing name: %v", err)
	}
	if err := h.Authorize(t.Context(), rq, formats.Target{Path: "sym/acme.widgets/1", Actions: []formats.Action{formats.ActionDelete}}); err != nil {
		t.Errorf("a removal: %v", err)
	}
	if err := h.Authorize(t.Context(), testRequest(formats.Download), formats.Target{Path: "sym/acme.widgets/1", Actions: read}); err != nil {
		t.Errorf("a local repository: %v", err)
	}
	if len(ref.asked) != 0 {
		t.Errorf("asked %q", ref.asked)
	}
}

// keepingBack allows every path of a listing but one.
type keepingBack struct {
	fakeDecider
	path string
}

func (d *keepingBack) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, _ authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	for i, p := range paths {
		out[i] = p != d.path
	}
	return out, nil
}

// TestR_ARCH_019_APathsDecisionReadsTheClaimsBeforeItReturns: the claims are read before PathsDecision returns and never by the function it
// returns, which decides a path as PathsAllowed does; a removal and a repository of another class read none. Unit, no data.
func TestR_ARCH_019_APathsDecisionReadsTheClaimsBeforeItReturns(t *testing.T) {
	h := newTestHost(t, &keepingBack{path: "lodash/hidden"})
	h.o.Formats = func(string) (formats.Format, bool) { return routedFormat{}, true }
	ref := &refuser{names: map[string]bool{"acme": true}}
	h.o.Refusal = ref
	rq := testRequest(formats.Metadata)
	rq.Repo.Class = repository.Remote

	decide, err := h.PathsDecision(t.Context(), rq, formats.ActionRead)
	if err != nil || ref.prepared != 1 {
		t.Fatalf("the claims were read %d times before PathsDecision returned, want 1 (%v)", ref.prepared, err)
	}
	paths := []string{"acme/1", "lodash/hidden", "lodash/1", "index.json"}
	for range 2 {
		got, err := decide(paths)
		if err != nil || !slices.Equal(got, []bool{false, false, true, true}) {
			t.Errorf("decided %v, %v", got, err)
		}
	}
	if ref.prepared != 1 {
		t.Errorf("the function read the claims: %d reads", ref.prepared)
	}
	if want, err := h.PathsAllowed(t.Context(), rq, formats.ActionRead, paths); err != nil || !slices.Equal(want, []bool{false, false, true, true}) {
		t.Errorf("PathsAllowed = %v, %v; want what PathsDecision decided", want, err)
	}

	ref.prepared = 0
	for what, c := range map[string]struct {
		rq *formats.Request
		a  formats.Action
	}{"a removal": {rq, formats.ActionDelete}, "a local repository": {testRequest(formats.Metadata), formats.ActionRead}} {
		if got, err := h.PathsAllowed(t.Context(), c.rq, c.a, paths); err != nil || !slices.Equal(got, []bool{true, false, true, true}) || ref.prepared != 0 {
			t.Errorf("%s: %v, %v, the claims read %d times; want no claim asked", what, got, err, ref.prepared)
		}
	}
	// A failure to read the claims is a failure to serve, not an admission.
	ref.failure = errs.E(errs.Unavailable, errs.CodeUnavailable, "claims not loaded")
	if _, err := h.PathsDecision(t.Context(), rq, formats.ActionRead); errs.KindOf(err) != errs.Unavailable {
		t.Errorf("err = %v", err)
	}
}

type typedRemote struct{ formats.RemoteAdapter }

// declaresNothing is a remote adapter that embeds the defaults of the contract.
type declaresNothing struct{ formats.RemoteAdapter }

func (declaresNothing) ExpectsType(p formats.Path, mediaType string) bool {
	return formats.RemoteBase{}.ExpectsType(p, mediaType)
}

func (typedRemote) ExpectsType(p formats.Path, mediaType string) bool {
	return p.Path == "doc" && mediaType == "text/html"
}

func TestR_REPO_042_TheExpectedTypesOfTheFormatReachTheEngine(t *testing.T) {
	a := &adapter{ra: typedRemote{}}
	if !a.ExpectsType("doc", "text/html") || a.ExpectsType("other", "text/html") {
		t.Fatal("the adapter does not forward the format's declaration")
	}
	if (&adapter{ra: declaresNothing{}}).ExpectsType("doc", "text/html") {
		t.Fatal("a format that declares nothing expects nothing")
	}
}

// TestR_REPO_043_ADocumentRecordsTheRowsOfItsOwnPackageOnly: a package's document records the rows of its package's paths, a
// document of no package (NuGet's vulnerability index) those of paths of no package, and neither records a row of the other's
// (Q-NUGET-190).
func TestR_REPO_043_ADocumentRecordsTheRowsOfItsOwnPackageOnly(t *testing.T) {
	a := &adapter{f: testformat.New()}
	for _, c := range []struct {
		pkg, path string
		want      bool
	}{
		{"left-pad", "left-pad/-/left-pad-1.0.0.tgz", true},
		{"left-pad", "right-pad/-/right-pad-1.0.0.tgz", false},
		{"", "-/search", true},
		{"", "left-pad/-/left-pad-1.0.0.tgz", false},
		{"left-pad", "-/search", false},
	} {
		if got := a.OwnPath(c.pkg, c.path); got != c.want {
			t.Errorf("OwnPath(%q, %q) = %v, want %v", c.pkg, c.path, got, c.want)
		}
	}
}

// TestR_OPS_015_ABodyTheRemoteEngineDidNotStoreIsAuditedAndCountsOnNoItem: the host turns a body the remote engine gave its client from
// the transfer into the item store's download event; a stored one counts on its item, one the engine did not store only reaches the
// audit trail (Q-REPO-605). Milliseconds, no I/O.
func TestR_OPS_015_ABodyTheRemoteEngineDidNotStoreIsAuditedAndCountsOnNoItem(t *testing.T) {
	h := &Host{}
	rq := &formats.Request{Subject: authz.Subject{Endpoint: "customers"}}
	for _, stored := range []bool{true, false} {
		it := items.Item{Path: "pkg/a.tgz", Size: 5}
		ev := h.deliveredEvent(t.Context(), rq, proxy.Delivered{Item: it, Stored: stored})
		if ev.CountStats != stored || ev.Item.Path != it.Path || ev.Item.Size != it.Size || ev.Endpoint != "customers" {
			t.Fatalf("stored %v: %+v, want the item, the endpoint and a count only of a stored body", stored, ev)
		}
	}
}
