package bastionmark_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/api/registry"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // every format, the registry root's among them
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The package of a response through the main installation's real path below /v2/ (bastion.md R-BAS-081): the real authentication
// stage verifies registry tokens of a real signer, the enforcement point checks their grant on the dispatcher's match
// (registry.Register, the production mount), the dispatcher serves the OCI format's own handlers, and the production host
// (formathost.Host) notes the package of each decision they make; only its item store and its remote engine are stand-ins that
// hold every blob. The marking must name exactly the image the enforcement point checked the grant on.

var (
	local = qname.Repo{Project: "web", Key: "docker-local"}
	hub   = qname.Repo{Project: "web", Key: "docker-hub"}
	dhub  = qname.Repo{Project: "web", Key: "docker-io"}
	dall  = qname.Repo{Project: "web", Key: "docker-all"}
	npmL  = qname.Repo{Project: "web", Key: "npm-local"}
)

const dhubDocument = `{"remote":{"url":"https://registry-1.docker.io"}}`

type nopRunner struct{}

func (nopRunner) InTx(context.Context, func(meta.Tx) error) error { return nil }

// allow is a decision point that allows every decision.
type allow struct{ authz.Decider }

// Begin gives the index of the test's repositories, on which the host names a response's package.
func (allow) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return index(), nil
}

var index = sync.OnceValue(func() *authz.Index {
	row := func(id int64, name qname.Repo, class repository.Class, config string) q.AuthzBuildRepositoriesRow {
		return q.AuthzBuildRepositoriesRow{
			ID: id, ProjectKey: name.Project, Key: name.Key, Format: "oci", Class: string(class), Config: []byte(config), VisibilityArtifacts: "private", VisibilityWiki: "private",
		}
	}
	return authz.BuildIndex(&authz.Snapshot{
		Repositories: []q.AuthzBuildRepositoriesRow{
			row(5, local, repository.Local, `{}`), row(6, hub, repository.Remote, `{}`), row(8, dhub, repository.Remote, dhubDocument), row(9, dall, repository.Virtual, `{}`),
		},
		VirtualMembers: []q.AuthzBuildVirtualMembersRow{
			{VirtualID: 9, MemberProject: local.Project, MemberKey: local.Key}, {VirtualID: 9, MemberProject: dhub.Project, MemberKey: dhub.Key},
		},
	}, nil, slog.New(slog.DiscardHandler))
})

func (allow) DecideOn(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision {
	return authz.Decision{Outcome: authz.Allow}
}

func (allow) MayPopulateOn(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision {
	return authz.Decision{Outcome: authz.Allow}
}

func (allow) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, _ authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	return slices.Repeat([]bool{true}, len(paths)), nil
}

type repos struct{ repository.Reader }

func (repos) ByName(ctx context.Context, name qname.Repo) (repository.Repository, error) {
	switch name {
	case local:
		return repository.Repository{ID: "5", Name: local, Class: repository.Local, Format: "oci", Lifecycle: repository.Active}, nil
	case hub:
		return repository.Repository{ID: "6", Name: hub, Class: repository.Remote, Format: "oci", Lifecycle: repository.Active}, nil
	case npmL:
		return repository.Repository{ID: "7", Name: npmL, Class: repository.Local, Format: "npm", Lifecycle: repository.Active}, nil
	case dhub:
		// A remote of Docker Hub without a namespace prefix, as the snapshot builds it: its official images have two spellings.
		r, err := repository.Build(8, 1, dhub, repository.Remote, "oci", []byte(dhubDocument), nil)
		r.ID, r.Lifecycle = "8", repository.Active
		return r, err
	case dall:
		// A virtual repository of the local one and the Docker Hub remote, linked as the snapshot links it.
		v, err := repository.Build(9, 1, dall, repository.Virtual, "oci", []byte(`{}`), nil)
		if err != nil {
			return v, err
		}
		v.ID, v.Lifecycle = "9", repository.Active
		own, _ := repos{}.ByName(ctx, local)
		remote, err := repos{}.ByName(ctx, dhub)
		return repository.Assemble(v, []repository.Repository{own, remote}, nil, 0), err
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no")
}

// servingHost is the production host with an item store and a remote engine that hold every blob: Authorize, PathsAllowed and
// WikiReadable are formathost.Host's own.
type servingHost struct{ *formathost.Host }

func (servingHost) Items() formats.ItemStore      { return blobs{} }
func (servingHost) Remote() formats.RemoteFetcher { return cached{} }
func (servingHost) Resolver() formats.Resolver    { return everyMember{} }

// everyMember plans every member of the virtual repository, which may all be read and filled.
type everyMember struct{ formats.Resolver }

func (everyMember) Plan(_ context.Context, rq *formats.Request, _ formats.Path, _ formats.PathInfo) (*formats.VirtualPlan, error) {
	p := &formats.VirtualPlan{Admitted: true}
	for _, m := range rq.Repo.Members() {
		pm := formats.PlannedMember{Member: formats.RepoRef{ID: m.NumericID(), Name: m.Name, Class: m.Class, Format: "oci"}, Tier: formats.TierLocal}
		if m.Class == repository.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, true
		}
		p.Members = append(p.Members, pm)
	}
	return p, nil
}

func (everyMember) Resolved(*formats.Request, formats.ResolutionSource) {}

type blobs struct{ formats.ItemStore }

func (blobs) Stat(_ context.Context, repo formats.RepoRef, p formats.Path) (formats.Item, bool, error) {
	if repo.Name == local && strings.Contains(p.Path, "alpine") {
		return formats.Item{}, false, nil // the local repository holds no such image, so a virtual repository asks its next member
	}
	return formats.Item{Ref: formats.ItemRef{Repo: repo, Path: p.Path}, Digests: formats.Digests{SHA256: make([]byte, 32)}}, true, nil
}

func (blobs) Serve(_ context.Context, _ *formats.Request, w http.ResponseWriter, _ formats.Item, _ formats.ServeMode) error {
	w.WriteHeader(http.StatusOK)
	_, err := io.WriteString(w, "blob")
	return err
}

type cached struct{ formats.RemoteFetcher }

func (cached) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, false, nil
}

func (cached) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.Digests, w http.ResponseWriter) error {
	w.WriteHeader(http.StatusOK)
	_, err := io.WriteString(w, "blob")
	return err
}

// fullShapes is the decision point's shape of the token behind every registry token: it reads every repository in full.
type fullShapes struct{}

func (fullShapes) Shapes(_ context.Context, _ *authz.Index, _ authz.Subject, keys []qname.Repo) (map[qname.Repo]bastionmain.Shape, error) {
	out := map[qname.Repo]bastionmain.Shape{}
	for _, k := range keys {
		out[k] = bastionmain.Shape{Read: iface.ReadFull}
	}
	return out, nil
}

func (fullShapes) PackageShapes(_ context.Context, _ *authz.Index, _ authz.Subject, _ qname.Repo, pkgs []string) (map[string]iface.Read, error) {
	out := map[string]iface.Read{}
	for _, p := range pkgs {
		out[p] = iface.ReadFull
	}
	return out, nil
}

type tokens struct {
	pat  string
	info token.Info
}

func (tokens) Validate(context.Context, string) (token.Info, error) {
	return token.Info{}, token.ErrUnknown
}

func (f tokens) CheckSecretHash(_ context.Context, h [32]byte, typ token.Type, _ token.Request) (token.Info, error) {
	if h != token.Hash(f.pat) || typ != f.info.Type {
		return token.Info{}, token.ErrUnknown
	}
	return f.info, nil
}

type principals struct{}

func (principals) ByID(context.Context, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}

func (principals) ByName(context.Context, principal.Kind, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}
func (principals) Groups(context.Context, string) ([]principal.GroupRef, error) { return nil, nil }

var alice = principal.Principal{ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Kind: principal.KindUser, Name: "alice", Status: principal.StatusActive}

// endpoint is the default endpoint of the test with a Bastion's requests recognized; hBound puts a request on a host whose root
// is bound to web/docker-local.
type endpoint struct {
	h    http.Handler
	d    *dispatch.Dispatcher
	mint func(registrytoken.Grant) string
}

const hBound = "X-Test-Bound"

func newEndpoint(t *testing.T) *endpoint {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pk, err := packages.NewStore(nopRunner{})
	must(err)
	core, err := formathost.New(formathost.Options{Runner: nopRunner{}, Decider: allow{}, Items: (*items.Store)(nil), Packages: pk})
	must(err)
	d, err := dispatch.New(dispatch.Options{Host: servingHost{core}, Decider: allow{}, Repos: repos{}})
	must(err)
	oci := d.RegistryFormat()
	if oci == nil {
		t.Fatal("no format declares the registry root")
	}
	enf, err := registry.NewEnforcer(registry.EnforcerOptions{Matcher: d, WriteError: oci.WriteError, Repos: repos{}})
	must(err)
	router := httpserver.NewClientRouter()
	stub := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	must(registry.Register(registry.RegisterOptions{Router: router, Enforcer: enf, Dispatcher: d, Format: oci, Version: stub, Catalog: stub, Token: stub}))
	d.Register(router)

	ring := filepath.Join(t.TempDir(), "k1.key")
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	must(os.WriteFile(ring, []byte(base64.StdEncoding.EncodeToString(key)), 0o600))
	keys, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{ring}, ActiveKeyID: "k1"})
	must(err)
	signer, err := registrytoken.NewSigner(keys, "0192f0a1-6b1e-7c3d-8e4f-5a6b7c8d9e0f", 5*time.Minute)
	must(err)
	pat, err := token.Generate(token.TypePAT)
	must(err)
	stage := auth.New(auth.Options{
		Tokens: tokens{pat: pat, info: token.Info{ID: "t1", Type: token.TypePAT, Scope: token.Scope{Inherit: true}, Owner: alice}}, Principals: principals{}, Registry: signer,
	})
	rules := auth.EndpointRules{Name: "default", Anonymous: true, TokenTypes: []token.Type{token.TypePAT}}
	marker := bastionmark.New(bastionmark.Options{Shapes: fullShapes{}})
	h := httpserver.Chain{
		Router: router,
		Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
			res, err := stage.Authenticate(r, rules)
			if err != nil {
				return caller.Principal{}, err
			}
			if res.Anonymous {
				return caller.AnonymousPrincipal(), nil
			}
			p := caller.Principal{Kind: caller.KindUser, ID: res.Principal.ID, Name: res.Principal.Name, Credential: caller.Credential{
				Method: caller.AuthMethod(res.Credential.Method), TokenID: res.Credential.TokenID, ExpiresAt: res.Credential.ExpiresAt,
			}}
			if g := res.Credential.Registry; g != nil {
				// The composition root's conversion of the grant (internal/app, registryGrant).
				p.Credential.Registry = &caller.RegistryGrant{Catalog: g.Catalog, Digest: g.Digest}
				for _, e := range g.Entries {
					p.Credential.Registry.Entries = append(p.Credential.Registry.Entries, caller.RegistryEntry{
						Repo: e.Repo, Name: e.Name, Pull: e.Actions.Has(registrytoken.Pull), Push: e.Actions.Has(registrytoken.Push), Delete: e.Actions.Has(registrytoken.Delete),
					})
				}
			}
			return p, nil
		}),
		Bastion: func(next http.Handler) http.Handler {
			next = marker.Stage()(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				info := httpserver.InfoFrom(r.Context())
				info.BaseURL = "https://quader.test"
				if r.Header.Get(hBound) != "" {
					info.RootRepository = local
				}
				ctx := httpserver.WithResolved(r.Context(), info)
				ctx = bastionmain.WithRecognition(ctx, bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion})
				next.ServeHTTP(w, r.WithContext(ctx))
			})
		},
	}.Handler()
	return &endpoint{h: h, d: d, mint: func(g registrytoken.Grant) string {
		now := time.Now().Truncate(time.Second)
		raw, err := signer.Issue(registrytoken.Claims{
			PrincipalKind: string(alice.Kind), PrincipalID: alice.ID, Endpoint: "default", IssuedAt: now, ExpiresAt: now.Add(time.Minute),
			Binding: registrytoken.Binding{TokenID: "t1", TokenType: "pat", SecretSHA256: token.Hash(pat)}, Grant: g,
		})
		must(err)
		return raw
	}}
}

// get sends a request with the credential through the endpoint and returns the response and the image the enforcement point's match
// names for that request.
func (e *endpoint) get(t *testing.T, path, credential string, bound bool) (*httptest.ResponseRecorder, string) {
	t.Helper()
	build := func() *http.Request {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
		if credential != "" {
			r.Header.Set("Authorization", "Bearer "+credential)
		}
		if bound {
			r.Header.Set(hBound, "1")
			r = r.WithContext(httpserver.WithResolved(r.Context(), httpserver.RequestInfo{RootRepository: local}))
		}
		return r
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, build())
	target, _ := e.d.RegistryTarget(build())
	return rec, target.Image
}

// TestR_BAS_081_TheImageTheHandlersAuthorizeIsTheEnforcementPointsImage: a blob read with a registry token granted pull on the image
// is marked with the image as its package, full for the token, and that name is the image the enforcement point's match names, on
// an unbound host, on a host bound to the repository and in the cache view of a remote repository; an official image of a Docker Hub
// remote typed in either spelling is marked with its canonical name, which the token's grant holds (Q-OCI-279), so a Bastion
// keeps one package answer for it, also through a virtual repository whose local member decides the name as typed; a token granted another image of the repository is refused by the enforcement point and the
// refusal names no package. npm's registry root and an endpoint npm
// defines and Quader does not serve carry no package.
func TestR_BAS_081_TheImageTheHandlersAuthorizeIsTheEnforcementPointsImage(t *testing.T) {
	e := newEndpoint(t)
	blob := "/blobs/sha256:" + strings.Repeat("ab", 32)
	for _, c := range []struct {
		name, path, image, pkg string
		grant                  qname.Repo
		bound                  bool
	}{
		{"an unbound host", "/v2/web/docker-local/app" + blob, "app", "app", local, false},
		{"a nested image name", "/v2/web/docker-local/team/app" + blob, "team/app", "team/app", local, false},
		{"a host bound to the repository", "/v2" + "/app" + blob, "app", "app", local, true},
		{"the cache view of a remote repository", "/v2/web/docker-hub~cache/library/alpine" + blob, "library/alpine", "library/alpine", hub, false},
		{"an official image of Docker Hub typed short", "/v2/web/docker-io/alpine" + blob, "alpine", "library/alpine", dhub, false},
		{"an official image of Docker Hub typed in full", "/v2/web/docker-io/library/alpine" + blob, "library/alpine", "library/alpine", dhub, false},
		{"an official image through a virtual repository typed short", "/v2/web/docker-all/alpine" + blob, "alpine", "library/alpine", dall, false},
		{"an official image through a virtual repository typed in full", "/v2/web/docker-all/library/alpine" + blob, "library/alpine", "library/alpine", dall, false},
		{"another image through a virtual repository", "/v2/web/docker-all/team/app" + blob, "team/app", "team/app", dall, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			// The token service writes the image's canonical name into the grant (registry.Grantor).
			granted := e.mint(registrytoken.Grant{Entries: []registrytoken.Entry{{Repo: c.grant, Name: c.pkg, Actions: registrytoken.Pull}}})
			rec, image := e.get(t, c.path, granted, c.bound)
			mk, ok, err := iface.ParseMarking(rec.Header())
			if rec.Code != http.StatusOK || !ok || err != nil {
				t.Fatalf("%d %v %v %v %s", rec.Code, ok, err, rec.Header(), rec.Body)
			}
			if image != c.image || mk.Package != c.pkg || mk.PackageRead != iface.ReadFull || mk.Read != iface.ReadPartial || mk.Class != iface.ClassArtifact {
				t.Fatalf("the enforcement point's image %q, the marking %+v", image, mk)
			}
			if mk.Repository != c.grant.String() {
				t.Fatalf("repository %q", mk.Repository)
			}
			other := e.mint(registrytoken.Grant{Entries: []registrytoken.Entry{{Repo: c.grant, Name: "other", Actions: registrytoken.Pull}}})
			rec, _ = e.get(t, c.path, other, c.bound)
			if rec.Code != http.StatusUnauthorized || rec.Header().Get(iface.HeaderPackage) != "" || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "insufficient_scope") {
				t.Fatalf("a token granted another image: %d %v", rec.Code, rec.Header())
			}
		})
	}
	t.Run("npm's registry root and an endpoint npm defines and Quader does not serve name no package", func(t *testing.T) {
		for path, status := range map[string]int{"/api/npm/web/npm-local/": http.StatusOK, "/api/npm/web/npm-local/-/all": http.StatusNotFound} {
			rec, _ := e.get(t, path, "", false)
			mk, ok, err := iface.ParseMarking(rec.Header())
			if rec.Code != status || !ok || err != nil || mk.Package != "" || rec.Header().Get(iface.HeaderPackageRead) != "" {
				t.Fatalf("%s: %d %+v %v", path, rec.Code, mk, err)
			}
		}
	})
}
