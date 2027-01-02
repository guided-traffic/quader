package bastionmark

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/hopmark"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

const mainURL = "https://quader.example.com"

// mk is a format with one route of every kind the marking tells apart and its own error shape.
type mk struct {
	formats.Base
	handler formats.HandlerFunc
}

func (mk) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "mk", Classes: []formats.Class{formats.Local, formats.Remote, formats.Virtual}, Layout: "mk",
			ProtocolBasePath: "/api/mk/{project}/{key}/", PatternSubject: formats.SubjectPath,
		},
		ContractVersion: formats.ContractVersion,
	}
}

func (m mk) Routes() []formats.Route {
	r := func(name, method, tmpl string, kind formats.RouteKind, act formats.Action, ex string) formats.Route {
		return formats.Route{Name: name, Method: method, Template: tmpl, Examples: []string{ex}, Action: act, Kind: kind, Handler: m.handler}
	}
	return []formats.Route{
		r("mk.file.get", http.MethodGet, "/f/{file}", formats.Download, formats.ActionRead, "f/x.bin"),
		r("mk.doc.get", http.MethodGet, "/d/{package}", formats.Metadata, formats.ActionRead, "d/left-pad"),
		r("mk.computed.get", http.MethodGet, "/c/{package}", formats.Computed, formats.ActionRead, "c/left-pad"),
		r("mk.search.get", http.MethodGet, "/s/{package}", formats.Volatile, formats.ActionRead, "s/left-pad"),
		r("mk.audit.post", http.MethodPost, "/audit/{package}", formats.Volatile, formats.ActionRead, "audit/left-pad"),
		r("mk.file.put", http.MethodPut, "/f/{file}", formats.Upload, formats.ActionDeploy, "f/x.bin"),
		r("mk.tag.put", http.MethodPut, "/t/{package}", formats.Admin, formats.ActionDeploy, "t/left-pad"),
		r("mk.rev.delete", http.MethodDelete, "/d/{package}", formats.Delete, formats.ActionDelete, "d/left-pad"),
		r("mk.admin.read.put", http.MethodPut, "/a/{package}", formats.Admin, formats.ActionRead, "a/left-pad"),
		r("mk.session.get", http.MethodGet, "/u/{package}", formats.Upload, formats.ActionDeploy, "u/left-pad"),
	}
}

func (m mk) Match(method, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(m.Routes(), method, path)
}

func (mk) Classify(formats.Path) formats.PathInfo { return formats.PathInfo{Kind: formats.Content} }

func (mk) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

func (mk) WriteError(w http.ResponseWriter, _ *http.Request, err error) {
	status, code, detail := http.StatusInternalServerError, "internal", ""
	if e, ok := errs.As(err); ok {
		status, code, detail = e.Status(), e.Code, e.Detail
	}
	w.Header().Set("X-Mk-Error", code)
	w.Header().Set("X-Mk-Detail", detail)
	w.WriteHeader(status)
}

type fakeDecider struct {
	authz.Decider
	outcome authz.Outcome
}

func (*fakeDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return &authz.Index{}, nil
}

func (d *fakeDecider) DecideOn(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision {
	return authz.Decision{Outcome: d.outcome}
}

type fakeRepos struct {
	repository.Reader
	byKey map[string]repository.Repository
}

func (r *fakeRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	if repo, ok := r.byKey[name.String()]; ok {
		return repo, nil
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no")
}

type fakeHost struct{ formats.Host }

func (fakeHost) Begin(*formats.Request) func() { return func() {} }

// shapes answers the shape a test sets, and records what it was asked.
type shapes struct {
	mu    sync.Mutex
	read  iface.Read
	err   error
	asked []string
	subs  []authz.Subject
	idx   []*authz.Index
	// pkgs are the package shapes the decision point answers (partial for any other name), pkgErr its refusal to decide, and
	// pkgAsked the packages it was asked about with the index it was asked on.
	pkgs     map[string]iface.Read
	pkgErr   error
	pkgAsked []string
	pkgIdx   []*authz.Index
}

func (s *shapes) PackageShapes(_ context.Context, idx *authz.Index, _ authz.Subject, key qname.Repo, pkgs []string) (map[string]iface.Read, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range pkgs {
		s.pkgAsked = append(s.pkgAsked, key.String()+"|"+p)
	}
	s.pkgIdx = append(s.pkgIdx, idx)
	if s.pkgErr != nil {
		return nil, s.pkgErr
	}
	out := map[string]iface.Read{}
	for _, p := range pkgs {
		out[p] = iface.ReadPartial
		if r, ok := s.pkgs[p]; ok {
			out[p] = r
		}
	}
	return out, nil
}

func (s *shapes) Shapes(_ context.Context, idx *authz.Index, sub authz.Subject, keys []qname.Repo) (map[qname.Repo]bastionmain.Shape, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		s.asked = append(s.asked, k.String())
	}
	s.subs, s.idx = append(s.subs, sub), append(s.idx, idx)
	if s.err != nil {
		return nil, s.err
	}
	out := map[qname.Repo]bastionmain.Shape{}
	for _, k := range keys {
		out[k] = bastionmain.Shape{Read: s.read}
	}
	return out, nil
}

// Request headers of the test chain: they stand in for the recognition and the authentication, which are other
// stages.
const (
	hRecognize = "X-Test-Recognize" // "forward", "forward-listed", "forward-offer" or "route"
	hCred      = "X-Test-Cred"      // "token", "token-no-expiry", "anon", "session", "bad", "registry", "registry-anon"
)

// ownMark is the loop mark of the rig's installation.
var ownMark = hopmark.Of("main")

var expiry = time.Unix(1_900_000_000, 0).UTC()

type rig struct {
	t       *testing.T
	shapes  *shapes
	decider *fakeDecider
	reached []string
	chain   http.Handler
	metrics *bastionmain.Metrics
	watch   *watched
	// effects of the handler of the mk format, set by a test
	status  int
	notes   func(ctx context.Context)
	respond func(w http.ResponseWriter)
}

// watched records what the marking tells its watch besides the bytes: the names, and how many credentials were refused.
type watched struct {
	*bastionmain.Watch
	names   []string
	refused int
}

func (w *watched) NotDistributed(_ bastionmain.Recognition, name qname.Repo) {
	w.names = append(w.names, name.String())
}

func (w *watched) CredentialRefused(bastionmain.Recognition) { w.refused++ }

func newRig(t *testing.T, fs ...formats.Format) *rig {
	t.Helper()
	r := &rig{t: t, shapes: &shapes{read: iface.ReadFull}, decider: &fakeDecider{}, status: http.StatusOK}
	m := mk{handler: func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		r.reached = append(r.reached, rq.Route.Name)
		if r.notes != nil {
			r.notes(ctx)
		}
		if r.respond != nil {
			r.respond(w)
		}
		w.WriteHeader(r.status)
		return nil
	}}
	if len(fs) == 0 {
		fs = []formats.Format{m, oci.New()}
	}
	d, err := dispatch.New(dispatch.Options{
		Host: fakeHost{}, Decider: r.decider, Formats: func() []formats.Format { return fs },
		Repos: &fakeRepos{byKey: map[string]repository.Repository{
			"web/mk-local":  {ID: "1", Name: qr("mk-local"), Class: repository.Local, Format: "mk"},
			"web/npm-all":   {ID: "2", Name: qr("npm-all"), Class: repository.Virtual, Format: "npm"},
			"web/nuget-v3":  {ID: "3", Name: qr("nuget-v3"), Class: repository.Local, Format: "nuget"},
			"data/mk-local": {ID: "4", Name: qname.Repo{Project: "data", Key: "mk-local"}, Class: repository.Local, Format: "mk"},
			"web/hf-local":  {ID: "5", Name: qr("hf-local"), Class: repository.Local, Format: "huggingface"},

			"web/docker-local":  {ID: "6", Name: qr("docker-local"), Class: repository.Local, Format: "oci"},
			"data/docker-local": {ID: "7", Name: qname.Repo{Project: "data", Key: "docker-local"}, Class: repository.Local, Format: "oci"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	if core := http.NotFoundHandler(); slices.ContainsFunc(fs, func(f formats.Format) bool { return f.Descriptor().RegistryRoot }) {
		root, err := d.RegistryHandler(dispatch.CoreRoutes{Version: core, Catalog: core, Token: core})
		if err != nil {
			t.Fatal(err)
		}
		router.Handle("/v2/{rest...}", root)
	}
	r.metrics, err = bastionmain.NewMetrics(prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	hop := new(hopmark.Self)
	hop.Set(ownMark)
	r.watch = &watched{Watch: bastionmain.NewWatch(bastionmain.WatchOptions{})}
	marker := New(Options{
		Shapes: r.shapes, Metrics: r.metrics, Watch: r.watch, Limits: rigLimits, HopMark: hop,
		// The Bastion distributes every repository of web that exists but nuget-v3, and none of data.
		Distributes: func(_ string, key qname.Repo) bool {
			return slices.Contains([]string{"web/mk-local", "web/npm-all", "web/hf-local", "web/docker-local"}, key.String())
		},
	})
	recognize := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.Header.Get(hRecognize) {
			case "":
			case "forward":
				req = req.WithContext(bastionmain.WithRecognition(req.Context(), bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion}))
			case "forward-listed": // a forward from a network its registration lists (R-BAS-017)
				req = req.WithContext(bastionmain.WithRecognition(req.Context(), bastionmain.Recognition{
					Bastion: "edge-1", Interface: iface.InterfaceVersion, FromEgress: true,
				}))
			case "forward-unlisted": // a forward from outside the networks its registration lists
				req = req.WithContext(bastionmain.WithRecognition(req.Context(), bastionmain.Recognition{
					Bastion: "edge-1", Interface: iface.InterfaceVersion, EgressListed: true,
				}))
			case "forward-offer": // a forward that offered to take a handover per blob (R-BAS-072)
				req = req.WithContext(bastionmain.WithRecognition(req.Context(), bastionmain.Recognition{
					Bastion: "edge-1", Interface: iface.InterfaceVersion, Offer: iface.HandoverOffer{MaxSize: 1 << 20}, Offered: true,
				}))
			case "forward-source": // a forward that asks for a route's source (Q-BAS-570)
				req = req.WithContext(bastionmain.WithRecognition(req.Context(), bastionmain.Recognition{
					Bastion: "edge-1", Interface: iface.InterfaceVersion, Source: iface.SourceAsk{MaxSize: 1 << 20}, Sourced: true,
				}))
			case "route":
				req = req.WithContext(bastionmain.WithRecognition(req.Context(), bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion, Route: true}))
			}
			next.ServeHTTP(w, req)
		})
	}
	r.chain = httpserver.Chain{
		Router: router, HopMarks: true,
		Authenticate: caller.Stage(func(req *http.Request) (caller.Principal, error) {
			switch req.Header.Get(hCred) {
			case "token":
				exp := expiry
				return caller.Principal{
					Kind: caller.KindUser, ID: "p-1", Name: "alice",
					Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "t-1", ExpiresAt: &exp},
				}, nil
			case "token-no-expiry":
				return caller.Principal{
					Kind: caller.KindServiceAccount, ID: "p-2", Name: "bot",
					Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "t-2"},
				}, nil
			case "session":
				return caller.Principal{
					Kind: caller.KindUser, ID: "p-1", Name: "alice",
					Credential: caller.Credential{Method: caller.MethodSession, SessionID: "s-1"},
				}, nil
			case "bad":
				return caller.Principal{}, errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid.")
			case "registry":
				// A registry token of the token t-1 (R-OCI-005): the principal and token of t-1, the registry token's own expiry
				// and its grant, which the decision point does not see.
				exp := registryExpiry
				return caller.Principal{
					Kind: caller.KindUser, ID: "p-1", Name: "alice",
					Credential: caller.Credential{Method: caller.MethodBearer, TokenID: "t-1", ExpiresAt: &exp, Registry: registryGrant()},
				}, nil
			case "registry-anon":
				p := caller.AnonymousPrincipal()
				exp := registryExpiry
				p.Credential = caller.Credential{Method: caller.MethodBearer, ExpiresAt: &exp, Registry: registryGrant()}
				return p, nil
			}
			return caller.AnonymousPrincipal(), nil
		}),
		Bastion: func(next http.Handler) http.Handler { return recognize(marker.Stage()(next)) },
	}.Handler()
	return r
}

func (r *rig) do(method, path string, hdr ...string) *httptest.ResponseRecorder {
	r.t.Helper()
	return r.doBody(method, path, nil, hdr...)
}

func (r *rig) doBody(method, path string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
	r.t.Helper()
	req := httptest.NewRequest(method, path, body)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	r.chain.ServeHTTP(rec, req)
	return rec
}

func markingOf(t *testing.T, rec *httptest.ResponseRecorder) iface.Marking {
	t.Helper()
	m, ok, err := iface.ParseMarking(rec.Header())
	if err != nil || !ok {
		t.Fatalf("no readable marking (ok %v, err %v): %v", ok, err, rec.Header())
	}
	return m
}

func hasMarking(h http.Header) []string {
	var out []string
	for k := range h {
		if strings.HasPrefix(http.CanonicalHeaderKey(k), iface.HeaderPrefix) {
			out = append(out, k)
		}
	}
	return out
}

// TestR_BAS_013_ClassOfTheResponse: the class follows from the route kind, the status and the shape alone.
func TestR_BAS_013_ClassOfTheResponse(t *testing.T) {
	const forward = "forward"
	cases := []struct {
		name   string
		path   string
		method string
		status int
		read   iface.Read
		notes  func(context.Context)
		want   iface.Class
	}{
		{"a download served is an artifact for a full reader", "/api/mk/web/mk-local/f/x.bin", "GET", 200, iface.ReadFull, nil, iface.ClassArtifact},
		{"a download served is an artifact for a partial reader", "/api/mk/web/mk-local/f/x.bin", "GET", 200, iface.ReadPartial, nil, iface.ClassArtifact},
		{"a download validated is an artifact", "/api/mk/web/mk-local/f/x.bin", "GET", 304, iface.ReadFull, nil, iface.ClassArtifact},
		{"a HEAD of a download is an artifact", "/api/mk/web/mk-local/f/x.bin", "HEAD", 200, iface.ReadFull, nil, iface.ClassArtifact},
		{"a range of a download is pass", "/api/mk/web/mk-local/f/x.bin", "GET", 206, iface.ReadFull, nil, iface.ClassPass},
		{"a redirect is pass", "/api/mk/web/mk-local/f/x.bin", "GET", 302, iface.ReadFull, nil, iface.ClassPass},
		{"a document for a full reader is shared", "/api/mk/web/mk-local/d/left-pad", "GET", 200, iface.ReadFull, nil, iface.ClassShared},
		{"a document validated for a full reader is shared", "/api/mk/web/mk-local/d/left-pad", "GET", 304, iface.ReadFull, nil, iface.ClassShared},
		{"a document for a partial reader is private", "/api/mk/web/mk-local/d/left-pad", "GET", 200, iface.ReadPartial, nil, iface.ClassPrivate},
		{"a computed route follows the document rule", "/api/mk/web/mk-local/c/left-pad", "GET", 200, iface.ReadFull, nil, iface.ClassShared},
		{"a volatile route is pass", "/api/mk/web/mk-local/s/left-pad", "GET", 200, iface.ReadFull, nil, iface.ClassPass},
		{"a server error is pass", "/api/mk/web/mk-local/d/left-pad", "GET", 502, iface.ReadFull, nil, iface.ClassPass},
		{"a document without a shape is pass", "/api/mk/web/mk-local/d/left-pad", "GET", 200, "", nil, iface.ClassPass},
		{
			"a 404 of a missing item for a full reader is absent", "/api/mk/web/mk-local/d/left-pad", "GET", 404, iface.ReadFull,
			func(ctx context.Context) { bastionmain.NoteMissing(ctx) }, iface.ClassAbsent,
		},
		{
			"a 404 of a missing download for a full reader is absent", "/api/mk/web/mk-local/f/x.bin", "GET", 404, iface.ReadFull,
			func(ctx context.Context) { bastionmain.NoteMissing(ctx) }, iface.ClassAbsent,
		},
		{"a 404 that no lookup found missing is pass", "/api/mk/web/mk-local/d/left-pad", "GET", 404, iface.ReadFull, nil, iface.ClassPass},
		{
			"a 404 of a missing item for a partial reader is pass", "/api/mk/web/mk-local/d/left-pad", "GET", 404, iface.ReadPartial,
			func(ctx context.Context) { bastionmain.NoteMissing(ctx) }, iface.ClassPass,
		},
		{
			"a 404 after a refusal or a serve-time check is pass", "/api/mk/web/mk-local/d/left-pad", "GET", 404, iface.ReadFull,
			func(ctx context.Context) { bastionmain.NoteMissing(ctx); bastionmain.NoteUnknown(ctx) }, iface.ClassPass,
		},
		{
			"a 404 of a volatile route is pass", "/api/mk/web/mk-local/s/left-pad", "GET", 404, iface.ReadFull,
			func(ctx context.Context) { bastionmain.NoteMissing(ctx) }, iface.ClassPass,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.shapes.read, r.status, r.notes = tc.read, tc.status, tc.notes
			rec := r.do(tc.method, tc.path, hRecognize, forward, hCred, "token")
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d", rec.Code, tc.status)
			}
			mark := markingOf(t, rec)
			if mark.Class != tc.want {
				t.Fatalf("class %s, want %s (%v)", mark.Class, tc.want, rec.Header())
			}
			if mark.Repository != "web/mk-local" || mark.Read != tc.read || mark.Interface != iface.InterfaceVersion {
				t.Fatalf("marking %+v", mark)
			}
		})
	}
	t.Run("a shape that cannot be computed leaves the response pass without a Read header", func(t *testing.T) {
		r := newRig(t)
		r.shapes.err = errors.New("stale")
		rec := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, forward, hCred, "token")
		if mark := markingOf(t, rec); mark.Class != iface.ClassPass || rec.Header().Get(iface.HeaderRead) != "" {
			t.Fatalf("%v", rec.Header())
		}
	})
	t.Run("the shape is asked for the subject and the repository of the decision, once", func(t *testing.T) {
		r := newRig(t)
		r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, forward, hCred, "token")
		if len(r.shapes.asked) != 1 || r.shapes.asked[0] != "web/mk-local" {
			t.Fatalf("asked %v", r.shapes.asked)
		}
	})
}

// TestR_BAS_013_AnAnswerToTheOwnLoopMarkIsPass: a document and a missing item answered to a request that carries the installation's
// own loop mark are pass, since a remote asks its upstream nothing for it; another installation's mark changes no class, and an
// artifact stays one. Milliseconds, no data.
func TestR_BAS_013_AnAnswerToTheOwnLoopMarkIsPass(t *testing.T) {
	missing := func(ctx context.Context) { bastionmain.NoteMissing(ctx) }
	own, foreign := hopmark.Join([]hopmark.Mark{hopmark.Of("other"), ownMark}), hopmark.Join([]hopmark.Mark{hopmark.Of("other")})
	for _, tc := range []struct {
		name, path, via string
		status          int
		read            iface.Read
		notes           func(context.Context)
		want            iface.Class
	}{
		{"a document with the own mark", "d/left-pad", own, 200, iface.ReadFull, nil, iface.ClassPass},
		{"a document validated with the own mark", "d/left-pad", own, 304, iface.ReadFull, nil, iface.ClassPass},
		{"a filtered document with the own mark", "d/left-pad", own, 200, iface.ReadPartial, nil, iface.ClassPass},
		{"a missing item with the own mark", "d/left-pad", own, 404, iface.ReadFull, missing, iface.ClassPass},
		{"an artifact with the own mark", "f/x.bin", own, 200, iface.ReadFull, nil, iface.ClassArtifact},
		{"a document with another installation's mark", "d/left-pad", foreign, 200, iface.ReadFull, nil, iface.ClassShared},
		{"a missing item with another installation's mark", "d/left-pad", foreign, 404, iface.ReadFull, missing, iface.ClassAbsent},
	} {
		t.Run("R-BAS-013 "+tc.name, func(t *testing.T) {
			r := newRig(t)
			r.shapes.read, r.status, r.notes = tc.read, tc.status, tc.notes
			rec := r.do("GET", "/api/mk/web/mk-local/"+tc.path, hRecognize, "forward", hCred, "token", hopmark.Header, tc.via)
			if mark := markingOf(t, rec); rec.Code != tc.status || mark.Class != tc.want || mark.Read != tc.read {
				t.Fatalf("%d %+v, want %d %s", rec.Code, mark, tc.status, tc.want)
			}
		})
	}
}

// TestR_BAS_013_AStoredFileOnADocumentsRouteIsMarkedATransfer: where the host noted a stored file served as a download, the answer of a
// document's route says so beside its class, on a 200 and on a 304, for a HEAD, and on an answer the loop mark makes pass; a document
// says nothing, and neither do an artifact, a handover, a volatile route and a refusal. Milliseconds, no data.
func TestR_BAS_013_AStoredFileOnADocumentsRouteIsMarkedATransfer(t *testing.T) {
	const handed = "v1.0"
	file := func(ctx context.Context) { bastionmain.NoteDownload(ctx) }
	handover := func(ctx context.Context) { bastionmain.NoteDownload(ctx); bastionmain.NoteHandover(ctx, handed) }
	for _, tc := range []struct {
		name, method, path, via string
		status                  int
		read                    iface.Read
		notes                   func(context.Context)
		class                   iface.Class
		want                    bool
	}{
		{"a file for a full reader", "GET", "d/left-pad", "", 200, iface.ReadFull, file, iface.ClassShared, true},
		{"a file for a partial reader", "GET", "d/left-pad", "", 200, iface.ReadPartial, file, iface.ClassPrivate, true},
		{"a file on a computed route", "GET", "c/left-pad", "", 200, iface.ReadFull, file, iface.ClassShared, true},
		{"a file validated for a full reader", "GET", "d/left-pad", "", 304, iface.ReadFull, file, iface.ClassShared, true},
		{"a file validated for a partial reader", "GET", "d/left-pad", "", 304, iface.ReadPartial, file, iface.ClassPrivate, true},
		{"a HEAD of a file", "HEAD", "d/left-pad", "", 200, iface.ReadFull, file, iface.ClassShared, true},
		{"a file with the own loop mark", "GET", "d/left-pad", hopmark.Join([]hopmark.Mark{ownMark}), 200, iface.ReadFull, file, iface.ClassPass, true},
		{"a file for a caller without a shape", "GET", "d/left-pad", "", 200, "", file, iface.ClassPass, true},
		{"a document", "GET", "d/left-pad", "", 200, iface.ReadFull, nil, iface.ClassShared, false},
		{"an artifact", "GET", "f/x.bin", "", 200, iface.ReadFull, file, iface.ClassArtifact, false},
		{"a handover", "GET", "d/left-pad", "", 200, iface.ReadFull, handover, iface.ClassHandover, false},
		{"a file on a volatile route", "GET", "s/left-pad", "", 200, iface.ReadFull, file, iface.ClassPass, false},
		{"a refused file", "GET", "d/left-pad", "", 429, iface.ReadFull, file, iface.ClassPass, false},
	} {
		t.Run("R-BAS-013 "+tc.name, func(t *testing.T) {
			r := newRig(t)
			r.shapes.read, r.status, r.notes = tc.read, tc.status, tc.notes
			hdr := []string{hRecognize, "forward-offer", hCred, "token"}
			if tc.via != "" {
				hdr = append(hdr, hopmark.Header, tc.via)
			}
			rec := r.do(tc.method, "/api/mk/web/mk-local/"+tc.path, hdr...)
			if mark := markingOf(t, rec); rec.Code != tc.status || mark.Class != tc.class || mark.Transfer != tc.want {
				t.Fatalf("%d %+v, want %d %s, a transfer %v", rec.Code, mark, tc.status, tc.class, tc.want)
			}
		})
	}
}

// TestR_BAS_013_TheSameKeyInTwoProjectsIsMarkedWithItsProject: the marking and the shape question name the qualified
// name of the addressed repository, so a Bastion keeps the answers of web/mk-local and data/mk-local apart
// (Q-REPO-212).
func TestR_BAS_013_TheSameKeyInTwoProjectsIsMarkedWithItsProject(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"web/mk-local", "data/mk-local"} {
		rec := r.do("GET", "/api/mk/"+name+"/d/left-pad", hRecognize, "forward", hCred, "token")
		if mark := markingOf(t, rec); mark.Repository != name {
			t.Errorf("%s: marking names %q", name, mark.Repository)
		}
	}
	if len(r.shapes.asked) != 2 || r.shapes.asked[0] != "web/mk-local" || r.shapes.asked[1] != "data/mk-local" {
		t.Fatalf("asked %v", r.shapes.asked)
	}
	// A project that does not hold the key is a missing repository, marked with the name that was addressed.
	rec := r.do("GET", "/api/mk/other/mk-local/d/left-pad", hRecognize, "forward", hCred, "token")
	if rec.Code != 404 {
		t.Fatalf("a repository of a project that holds none: %d", rec.Code)
	}
}

// TestR_BAS_013_Refusals: a refusal, a hidden item and a serve-time refusal are never absent.
func TestR_BAS_013_Refusals(t *testing.T) {
	t.Run("a refusal of the decision point is pass, with the repository and no shape", func(t *testing.T) {
		r := newRig(t)
		r.decider.outcome = authz.DenyHidden
		rec := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward", hCred, "token")
		mark := markingOf(t, rec)
		if rec.Code != 404 || mark.Class != iface.ClassPass || mark.Repository != "web/mk-local" || rec.Header().Get(iface.HeaderRead) != "" {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
	})
	t.Run("a hidden item and a missing one have the same 404 and only the second can be absent", func(t *testing.T) {
		r := newRig(t)
		r.status = 404
		hidden := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward", hCred, "token")
		r.notes = bastionmain.NoteMissing
		missing := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward", hCred, "token")
		if hidden.Code != missing.Code || hidden.Body.String() != missing.Body.String() {
			t.Fatal("the bodies differ")
		}
		if markingOf(t, hidden).Class != iface.ClassPass || markingOf(t, missing).Class != iface.ClassAbsent {
			t.Fatalf("%v / %v", hidden.Header(), missing.Header())
		}
	})
	t.Run("no route is the format's 404, pass, with no repository shape", func(t *testing.T) {
		r := newRig(t)
		rec := r.do("GET", "/api/mk/web/mk-local/nothing/here", hRecognize, "forward", hCred, "token")
		if rec.Code != 404 || rec.Header().Get("X-Mk-Error") != "not_found" || markingOf(t, rec).Class != iface.ClassPass {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
	})
}

// TestR_BAS_013_SubjectHeader: who the response says the caller is.
func TestR_BAS_013_SubjectHeader(t *testing.T) {
	cases := []struct {
		name string
		cred string
		want string
		code int
	}{
		{"a token with an expiry", "token", "token=t-1; principal=p-1; expires=1900000000", 200},
		{"a token that does not expire", "token-no-expiry", "token=t-2; principal=p-2", 200},
		{"no credential", "anon", "anonymous", 200},
		{"a session cookie is no credential for a Bastion", "session", "invalid", 200},
		{"a rejected credential", "bad", "invalid", 401},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			rec := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward", hCred, tc.cred)
			if rec.Code != tc.code || rec.Header().Get(iface.HeaderSubject) != tc.want {
				t.Fatalf("%d, subject %q, want %d %q", rec.Code, rec.Header().Get(iface.HeaderSubject), tc.code, tc.want)
			}
			if tc.code == 401 {
				if mark := markingOf(t, rec); mark.Class != iface.ClassPass || rec.Header().Get(iface.HeaderRepository) != "" {
					t.Fatalf("%v", rec.Header())
				}
			}
		})
	}
	t.Run("an anonymous caller refused is invalid on the 401", func(t *testing.T) {
		r := newRig(t)
		r.status = 401
		rec := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward")
		if rec.Header().Get(iface.HeaderSubject) != "invalid" {
			t.Fatalf("%v", rec.Header())
		}
	})
}

// TestR_BAS_013_AHandlers401LeavesAnAcceptedTokenStanding: a handler's 401 to a token the authentication stage accepted is a
// statement about the request (a login route that wants another form of it), not about the token, so the marking names the token as on
// every other status. A 401 to no accepted token stays invalid: the stage refused the credential, there was none, or it is a session,
// which a Bastion cannot use (R-BAS-013, Q-BAS-604).
func TestR_BAS_013_AHandlers401LeavesAnAcceptedTokenStanding(t *testing.T) {
	for _, challenge := range []string{`Bearer realm="quader"`, `Bearer realm="quader", error="invalid_token"`, `Basic realm="quader"`, ""} {
		for cred, want := range map[string]string{
			"token": "token=t-1; principal=p-1; expires=1900000000", "token-no-expiry": "token=t-2; principal=p-2",
			"registry": "token=t-1; principal=p-1; expires=1800000300", "anon": "invalid", "bad": "invalid", "session": "invalid",
		} {
			r := newRig(t)
			r.status = http.StatusUnauthorized
			r.respond = func(w http.ResponseWriter) {
				if challenge != "" {
					w.Header().Set("WWW-Authenticate", challenge)
				}
			}
			rec := r.do("GET", "/api/mk/web/mk-local/s/left-pad", hRecognize, "forward", hCred, cred)
			if got := rec.Header().Get(iface.HeaderSubject); rec.Code != http.StatusUnauthorized || got != want {
				t.Errorf("%s, challenge %q: %d subject %q, want %q", cred, challenge, rec.Code, got, want)
			}
			if mk := markingOf(t, rec); mk.Class != iface.ClassPass {
				t.Errorf("%s, challenge %q: class %q", cred, challenge, mk.Class)
			}
		}
	}
}

// rigLimits names the subject's limits at the Bastion's place of the principal p-2 alone (R-BAS-096), as the composition root
// resolves them from the index.
func rigLimits(_ context.Context, p caller.Principal, _ string) *iface.SubjectLimits {
	if p.ID != "p-2" {
		return nil
	}
	return &iface.SubjectLimits{Key: "user:p-2", Rules: []string{"0193a0c6-0000-7000-8000-000000000001", "0193a0c6-0000-7000-8000-000000000002"}}
}

// TestR_BAS_096_TheMarkingNamesTheSubjectsLimits: a forward of a token subject whose limits the main installation resolves carries
// Quader-Bastion-Limits with its key and rules beside Quader-Bastion-Subject; one whose limits it does not resolve, and an anonymous
// caller, carry none.
func TestR_BAS_096_TheMarkingNamesTheSubjectsLimits(t *testing.T) {
	for cred, want := range map[string]string{
		"token-no-expiry": "key=user%3Ap-2; rules=0193a0c6-0000-7000-8000-000000000001,0193a0c6-0000-7000-8000-000000000002",
		"token":           "",
		"anon":            "",
	} {
		rec := newRig(t).do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward", hCred, cred)
		if got := rec.Header().Get(iface.HeaderLimits); got != want {
			t.Errorf("%s: %s %q, want %q", cred, iface.HeaderLimits, got, want)
		}
		if want != "" {
			if mk := markingOf(t, rec); mk.Subject.Limits == nil || len(mk.Subject.Limits.Rules) != 2 || mk.Subject.Limits.Rules[1] != "0193a0c6-0000-7000-8000-000000000002" {
				t.Errorf("%s: the marking reads %+v", cred, mk.Subject)
			}
		}
	}
}

// TestR_BAS_013_HeadersOnlyOnBastionRequests: no response to a request without a valid Bastion token carries a
// Quader-Bastion- header, over the route table of the formats.
func TestR_BAS_013_HeadersOnlyOnBastionRequests(t *testing.T) {
	fs := []formats.Format{npm.New(), nuget.New()}
	cases := 0
	// The decision refuses every request, so no handler runs and every route answers in its format's shape.
	for _, outcome := range []authz.Outcome{authz.DenyHidden, authz.DenyVisible, authz.DenyUnauthenticated} {
		r := newRig(t, fs...)
		r.decider.outcome = outcome
		for _, f := range fs {
			id := string(f.Descriptor().ID)
			key := map[string]string{"npm": "npm-all", "nuget": "nuget-v3"}[id]
			for _, rt := range f.Routes() {
				for _, ex := range rt.Examples {
					// Every request carries the headers a Bastion would send and a token that no stage recognized.
					rec := r.doBody(rt.Method, "/api/"+id+"/web/"+key+"/"+ex, strings.NewReader(""),
						iface.HeaderAuthorization, "Bearer qdr_bst_nothing", iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion), hCred, "token")
					if got := hasMarking(rec.Header()); len(got) > 0 {
						t.Fatalf("%s %s %s (decision %d): %d carries %v", rt.Method, id, ex, outcome, rec.Code, got)
					}
					cases++
				}
			}
		}
	}
	if cases == 0 {
		t.Fatal("no route was exercised")
	}
	t.Run("a header a handler or a stage below set is stripped from the response of an ordinary caller", func(t *testing.T) {
		r := newRig(t)
		r.respond = func(w http.ResponseWriter) {
			w.Header().Set(iface.HeaderClass, "artifact")
			w.Header().Set(iface.HeaderRead, "full")
			w.Header().Set("quader-bastion-subject", "anonymous")
		}
		rec := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hCred, "token")
		if got := hasMarking(rec.Header()); len(got) > 0 || rec.Code != 200 {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
	})
	t.Run("the strip holds when the handler writes the body without a status line, and when it flushes", func(t *testing.T) {
		for _, flush := range []bool{false, true} {
			h := httpserver.Chain{Router: httpserver.NewClientRouter(), Bastion: New(Options{}).Stage()}
			_ = h
			inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set(iface.HeaderClass, "artifact")
				if flush {
					w.(http.Flusher).Flush()
				} else {
					_, _ = w.Write([]byte("x"))
				}
			})
			rec := httptest.NewRecorder()
			New(Options{}).Stage()(inner).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
			if len(hasMarking(rec.Result().Header)) > 0 {
				t.Fatalf("flush %v: %v", flush, rec.Result().Header)
			}
		}
	})
}

// TestR_BAS_013_InterfaceRoutes: an interface route has no addressed repository and no caller but the Bastion.
func TestR_BAS_013_InterfaceRoutes(t *testing.T) {
	r := newRig(t)
	rec := r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "route", hCred, "token")
	if got := hasMarking(rec.Header()); len(got) != 2 || rec.Header().Get(iface.HeaderClass) != "pass" || rec.Header().Get(iface.HeaderInterface) != strconv.Itoa(iface.InterfaceVersion) {
		t.Fatalf("%v", rec.Header())
	}
}

// TestR_BAS_013_ForwardedRequestsAreCountedByClass: quader_bastion_forwarded_requests_total.
func TestR_BAS_013_ForwardedRequestsAreCountedByClass(t *testing.T) {
	r := newRig(t)
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "token")
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "token")
	r.do("GET", "/api/mk/web/mk-local/d/left-pad", hRecognize, "forward", hCred, "token")
	r.do("PUT", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "token") // the backstop's refusal is pass
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hCred, "token")                        // an ordinary caller is not counted
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward-listed", hCred, "token")
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward-unlisted", hCred, "token")
	for class, want := range map[string]float64{"artifact": 2, "shared": 1, "pass": 1} {
		if got := counter(t, r.metrics, class, bastionmain.EgressNone); got != want {
			t.Errorf("%s: %v, want %v", class, got, want)
		}
	}
	// R-BAS-017: where the registration lists networks, a forward from one of them counts as listed, one from elsewhere as unlisted;
	// where it lists none, as none.
	for _, egress := range []string{bastionmain.EgressListed, bastionmain.EgressUnlisted} {
		if got := counter(t, r.metrics, "artifact", egress); got != 1 {
			t.Errorf("artifact, %s: %v, want 1", egress, got)
		}
	}
}

// TestR_BAS_090_TheBytesOfRecognizedForwardsAreCountedByRegistrationAndClass: quader_bastion_forwarded_bytes_total counts the
// body bytes of every recognized forward by the caller's class, and nothing of an interface route or an ordinary request.
func TestR_BAS_090_TheBytesOfRecognizedForwardsAreCountedByRegistrationAndClass(t *testing.T) {
	r := newRig(t)
	size := 1000
	r.respond = func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(make([]byte, size))
	}
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "token")
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "bad")
	size = 300
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "anon")
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "route", hCred, "token")
	r.do("GET", "/api/mk/web/mk-local/f/x.bin", hCred, "token") // an ordinary caller is not counted
	read := func(class string) float64 {
		var out dto.Metric
		if err := r.metrics.ForwardedBytes.WithLabelValues("edge-1", class).Write(&out); err != nil {
			t.Fatal(err)
		}
		return out.GetCounter().GetValue()
	}
	// The refused credential's answer is the format's problem body, whatever its length: it counts under authenticated too.
	if got := read(bastionmain.CallerAuthenticated); got < 1000 || got >= 2000 {
		t.Errorf("authenticated: %v bytes, want the 1000 of the token's answer and the refusal's problem body, not the interface route's 1000", got)
	}
	if got := read(bastionmain.CallerAnonymous); got != 300 {
		t.Errorf("anonymous: %v bytes, want 300", got)
	}
	// R-BAS-9350: the watch of the signs adds up the same bytes, whatever the class.
	if got, want := r.watch.BytesOf(bastionmain.Recognition{}).Load(), read(bastionmain.CallerAuthenticated)+300; float64(got) != want {
		t.Errorf("the watch has %d bytes, want %v", got, want)
	}
	r2 := newRig(t)
	r2.respond = r.respond
	r2.do("GET", "/api/mk/web/mk-local/f/x.bin", hRecognize, "route", hCred, "token")
	r2.do("GET", "/api/mk/web/mk-local/f/x.bin", hCred, "token")
	for _, class := range []string{bastionmain.CallerAuthenticated, bastionmain.CallerAnonymous} {
		var out dto.Metric
		if err := r2.metrics.ForwardedBytes.WithLabelValues("edge-1", class).Write(&out); err != nil {
			t.Fatal(err)
		}
		if out.GetCounter().GetValue() != 0 {
			t.Errorf("an interface route or an ordinary request counted %v bytes as %s", out.GetCounter().GetValue(), class)
		}
	}
}

// TestR_BAS_095_TheBackstopRefusesAForwardedWrite: a Bastion refuses every write itself, and the recognition refuses a forward of one;
// a write that passed both all the same is refused by the marking after routing and before any decision, handler or body read, in the
// format's shape with the detail that names no address.
func TestR_BAS_095_TheBackstopRefusesAForwardedWrite(t *testing.T) {
	t.Run("every write route of the fake format is refused with read_only and no address", func(t *testing.T) {
		r := newRig(t)
		for _, tc := range []struct{ method, path string }{
			{"PUT", "/api/mk/web/mk-local/f/x.bin"},
			{"PUT", "/api/mk/web/mk-local/t/left-pad"},
			{"DELETE", "/api/mk/web/mk-local/d/left-pad"},
			{"PUT", "/api/mk/web/mk-local/a/left-pad"}, // an Admin route, whatever its action
		} {
			rec := r.do(tc.method, tc.path, hRecognize, "forward", hCred, "token")
			if rec.Code != 403 || rec.Header().Get("X-Mk-Error") != iface.CodeReadOnly || rec.Header().Get("X-Mk-Detail") != errs.ReadOnlyDetail {
				t.Errorf("%s %s: %d %v", tc.method, tc.path, rec.Code, rec.Header())
			}
			if markingOf(t, rec).Class != iface.ClassPass {
				t.Errorf("%s: %v", tc.path, rec.Header())
			}
		}
		if len(r.reached) != 0 {
			t.Fatalf("a handler ran: %v", r.reached)
		}
	})
	t.Run("no route is the format's own 404", func(t *testing.T) {
		r := newRig(t)
		rec := r.do("PUT", "/api/mk/web/mk-local/no/such/route", hRecognize, "forward", hCred, "token")
		if rec.Code != 404 || rec.Header().Get("X-Mk-Error") != "not_found" {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
	})
	t.Run("the write is refused before the decision point is asked", func(t *testing.T) {
		r := newRig(t)
		r.decider.outcome = authz.DenyVisible
		if rec := r.do("PUT", "/api/mk/web/mk-local/f/x.bin", hRecognize, "forward", hCred, "token"); rec.Header().Get("X-Mk-Error") != iface.CodeReadOnly {
			t.Fatalf("%v", rec.Header())
		}
	})
	t.Run("a read route that takes a body is served", func(t *testing.T) {
		r := newRig(t)
		r.status = 200
		rec := r.do("POST", "/api/mk/web/mk-local/audit/left-pad", hRecognize, "forward", hCred, "token")
		if rec.Code != 200 || len(r.reached) != 1 {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
		if markingOf(t, rec).Class != iface.ClassPass {
			t.Fatalf("%v", rec.Header())
		}
	})
	t.Run("an ordinary caller's write is not touched", func(t *testing.T) {
		r := newRig(t)
		rec := r.do("PUT", "/api/mk/web/mk-local/f/x.bin", hCred, "token")
		if rec.Code != 200 || len(r.reached) != 1 {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
	})
	t.Run("the body of the request is not read", func(t *testing.T) {
		r := newRig(t)
		rec := r.doBody("PUT", "/api/mk/web/mk-local/f/x.bin", failingReader{t}, hRecognize, "forward", hCred, "token")
		if rec.Code != 403 {
			t.Fatalf("%d", rec.Code)
		}
	})
	t.Run("the detail names no party and no address (R-BAS-099 row 1)", func(t *testing.T) {
		m := New(Options{})
		err := m.readOnly(bastionmain.RouteMatch{Format: "npm", Repo: qr("npm-all")})
		if e, ok := errs.As(err); !ok || e.Code != iface.CodeReadOnly || e.Status() != 403 || e.Detail != errs.ReadOnlyDetail ||
			strings.Contains(e.Detail, "main installation") || strings.Contains(e.Detail, "Bastion") || strings.Contains(e.Detail, "npm-all") {
			t.Fatalf("%v", err)
		}
	})
}

type failingReader struct{ t *testing.T }

func (f failingReader) Read([]byte) (int, error) {
	f.t.Error("the body was read")
	return 0, io.EOF
}

// TestR_BAS_095_TheBackstopInRealFormats: the backstop's refusal is in the error shape of npm and of NuGet, every route of both of
// a method other than GET and HEAD that writes is refused, and every one that reads with a body is not.
func TestR_BAS_095_TheBackstopInRealFormats(t *testing.T) {
	fs := []formats.Format{npm.New(), nuget.New()}
	keys := map[string]string{"npm": "npm-all", "nuget": "nuget-v3"}
	t.Run("npm publish prints the error in npm's shape without an address", func(t *testing.T) {
		r := newRig(t, fs...)
		rec := r.do("PUT", "/api/npm/web/npm-all/lodash", hRecognize, "forward", hCred, "token")
		body := rec.Body.String()
		if rec.Code != 403 || rec.Header().Get("Content-Type") != "application/json" ||
			!strings.Contains(body, `"code":"read_only"`) || !strings.Contains(body, errs.ReadOnlyDetail) || strings.Contains(body, mainURL) {
			t.Fatalf("%d %v\n%s", rec.Code, rec.Header(), body)
		}
	})
	t.Run("dotnet nuget push is refused in NuGet's line", func(t *testing.T) {
		r := newRig(t, fs...)
		rec := r.do("PUT", "/api/nuget/web/nuget-v3/v3/package", hRecognize, "forward", hCred, "token")
		if rec.Code != 403 || rec.Body.String() != "read_only: "+errs.ReadOnlyDetail {
			t.Fatalf("%d %v\n%s", rec.Code, rec.Header(), rec.Body.String())
		}
	})
	t.Run("every route that writes, of both formats, is refused, and none that reads with a body", func(t *testing.T) {
		r := newRig(t, fs...)
		refused, bodies := 0, 0
		for _, f := range fs {
			id := string(f.Descriptor().ID)
			for _, rt := range f.Routes() {
				if rt.Method == http.MethodGet || rt.Method == http.MethodHead {
					continue
				}
				writes := rt.Kind == formats.Upload || rt.Kind == formats.Delete || rt.Kind == formats.Admin || rt.Action != formats.ActionRead
				for _, ex := range rt.Examples {
					rec := r.do(rt.Method, "/api/"+id+"/web/"+keys[id]+"/"+ex, hRecognize, "forward", hCred, "token")
					readOnly := rec.Code == 403 && strings.Contains(rec.Body.String(), "read_only")
					switch {
					case writes && readOnly:
						refused++
					case !writes && !readOnly:
						bodies++
					default:
						t.Errorf("%s %s %s (writes %v): %d %v", rt.Method, id, ex, writes, rec.Code, rec.Header())
					}
				}
			}
		}
		if refused < 10 || bodies < 3 {
			t.Fatalf("refused %d, with body %d: the route tables look empty", refused, bodies)
		}
	})
}

func counter(t *testing.T, m *bastionmain.Metrics, class, egress string) float64 {
	t.Helper()
	var out dto.Metric
	if err := m.Forwarded.WithLabelValues("edge-1", class, egress).Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.GetCounter().GetValue()
}

func (r *fakeRepos) ListProject(context.Context, string) ([]repository.Repository, error) {
	return nil, nil
}
