package v1

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
	"github.com/guided-traffic/quader/internal/bastion/settings"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The main installation's interface for a Bastion serving every format (bastion.md R-BAS-052, R-BAS-057): the tests carry the
// decisions' IDs, since the requirements are proven once the Bastion's side uses the table and the check.

// stillFeed is a feed at one position that never moves.
type stillFeed struct{}

func (stillFeed) Position(context.Context) (string, error) {
	return iface.Cursor{At: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)}.String(), nil
}

func (stillFeed) Read(context.Context, string, int) (iface.FeedAnswer, error) {
	return iface.FeedAnswer{Entries: []iface.FeedEntry{}}, nil
}

// TestR_BAS_057_TheHandshakeCarriesTheFormatTable: the handshake lists every registered format with routes once, with the
// facts it declares - OCI the registry root, its four replay headers and the bound prefix /v2/, the ClamAV definitions 503,
// every other format nothing and 429, the lists empty rather than null - and leaves out generic, which has no family of its
// own at a Bastion; the table passes the rules the Bastion reads it with. The answer validates against the document; its
// boundRepository is the binding the dispatcher reads for the request's host, absent for an unbound host (R-BAS-057).
func TestR_BAS_057_TheHandshakeCarriesTheFormatTable(t *testing.T) {
	table := BastionFormatTable(formats.List())
	if err := table.Validate(); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		e := table.Lookup(id)
		_, listed := func() (iface.HandshakeFormat, bool) {
			for _, x := range table {
				if x.ID == id {
					return x, true
				}
			}
			return iface.HandshakeFormat{}, false
		}()
		if listed != (len(f.Routes()) > 0 && !f.Descriptor().ServedAtFiles()) {
			t.Errorf("%s: listed %v with %d routes", id, listed, len(f.Routes()))
			continue
		}
		seen[id] = listed
		d := f.Descriptor()
		if listed && (e.RegistryRoot != d.RegistryRoot || e.RateLimitedStatus != d.Bastion.RateLimited() || e.ReplayHeaders == nil || e.BoundPrefixes == nil ||
			time.Duration(e.RetryAfterMaxSeconds)*time.Second != d.Bastion.RetryAfterMax) {
			t.Errorf("%s: %+v", id, e)
		}
	}
	for _, id := range []string{"npm", "nuget", "oci", "deb", "ansible", "clamav"} {
		if !seen[id] {
			t.Errorf("%s is not in the table", id)
		}
	}
	if seen["generic"] {
		t.Error("generic, which /files/ serves, has an entry")
	}
	ociEntry := table.Lookup("oci")
	if !ociEntry.RegistryRoot || len(ociEntry.ReplayHeaders) != 4 || len(ociEntry.BoundPrefixes) != 1 || ociEntry.BoundPrefixes[0] != "/v2/" || ociEntry.RateLimitedStatus != 429 {
		t.Errorf("oci: %+v", ociEntry)
	}
	if table.Lookup("clamav").RateLimitedStatus != http.StatusServiceUnavailable {
		t.Errorf("clamav: %+v", table.Lookup("clamav"))
	}
	if root, ok := table.RegistryRoot(); !ok || root.ID != "oci" {
		t.Errorf("registry root %+v %v", root, ok)
	}
	for _, id := range []string{"nuget", "ansible", "conan"} {
		if e := table.Lookup(id); e.RetryAfterMaxSeconds != 30 {
			t.Errorf("%s tells its clients at most %d s, want 30 (R-NUGET-002, R-CONAN-010, R-BAS-058): %+v", id, e.RetryAfterMaxSeconds, e)
		}
	}
	raw, _ := iface.Marshal(table)
	if !strings.Contains(string(raw), `{"id":"npm","registryRoot":false,"replayHeaders":["Npm-Notice"],"rateLimitedStatus":429,"retryAfterMaxSeconds":0,"boundPrefixes":[],"errorShape":"npm","readWithBody":[{"method":"POST","path":"/api/npm/{project}/{repo}/-/npm/v1/security/advisories/bulk"}`) {
		t.Errorf("npm on the wire: %s", raw)
	}
	// The error shapes and the read routes that take a body (R-BAS-095): each format's declaration, the token service's POST
	// for the registry root.
	for id, shape := range map[string]iface.ErrorShape{
		"npm": iface.ErrorShapeNPM, "nuget": iface.ErrorShapeText, "oci": iface.ErrorShapeDistribution, "ansible": iface.ErrorShapeGalaxy,
		"deb": iface.ErrorShapeProblem, "clamav": iface.ErrorShapeProblem, "hex": iface.ErrorShapeErlangTerm,
	} {
		if got := table.Lookup(id).ErrorShape; got != shape {
			t.Errorf("%s declares the error shape %q, want %q", id, got, shape)
		}
	}
	if !ociEntry.ReadsWithBody(http.MethodPost, "/v2/_token") || ociEntry.ReadsWithBody(http.MethodPost, "/v2/web/docker/app/blobs/uploads/") ||
		!table.Lookup("npm").ReadsWithBody(http.MethodPost, "/api/npm/web/npm-all/-/npm/v1/security/audits/quick") {
		t.Errorf("the read routes with a body: oci %+v npm %+v", ociEntry.ReadWithBody, table.Lookup("npm").ReadWithBody)
	}
	// The documents that are fetched with their signature (R-BAS-023, Q-BAS-45060): RPM's and Debian's, no other format's.
	for _, f := range table {
		if want := f.ID == "rpm" || f.ID == "deb"; f.PairedDocuments == nil || (len(f.PairedDocuments) == 1) != want {
			t.Errorf("%s pairs %v", f.ID, f.PairedDocuments)
		}
	}
	// The constant answers a Bastion gives itself (R-BAS-019, Q-BAS-151980): every route that declares one, with its own values.
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		want := 0
		for _, rt := range f.Routes() {
			if rt.Constant == nil {
				continue
			}
			want++
			c, ok := table.Lookup(id).ConstantRoute(http.MethodGet, "/api/"+id+"/web/any/"+rt.Examples[0])
			if !ok || c.ContentType != rt.Constant.ContentType || c.Body != rt.Constant.Body || c.Page != rt.Constant.Page {
				t.Errorf("%s: the constant route %s is %+v %v in the table", id, rt.Name, c, ok)
			}
		}
		if got := table.Lookup(id).ConstantRoutes; len(got) != want || seen[id] && got == nil {
			t.Errorf("%s: %d constant routes in the table, want %d and never null", id, len(got), want)
		}
	}
	if iface.MaxConstantBody != formats.MaxConstantBody {
		t.Errorf("the interface bounds a constant body by %d bytes, the formats by %d", iface.MaxConstantBody, formats.MaxConstantBody)
	}
	// The Bastion's tests read the table of maintest: it is the table of the registered formats.
	if !reflect.DeepEqual(table, maintest.Formats()) {
		t.Errorf("maintest.Formats() differs from the table of the registered formats:\n%+v\n%+v", maintest.Formats(), table)
	}

	val := newValidator(t)
	handshake := func(t *testing.T, svc BastionServices) iface.Handshake {
		t.Helper()
		s := newSetup(t, func(o *Options) { o.Bastion = svc }, nil)
		r := httptest.NewRequest(http.MethodGet, iface.PathHandshake, nil)
		r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{
			Bastion: "partners", BastionID: "0192f1c4-0000-7000-8000-0000000000b1", TokenID: bastionTokenID,
			TokenExpiresAt: time.Date(2027, 11, 2, 0, 0, 0, 0, time.UTC), Route: true, Interface: iface.InterfaceVersion,
		}))
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if _, err := val.Check(r, w.Code, w.Header(), w.Body.Bytes()); err != nil {
			t.Fatalf("the answer does not match the document: %v\n%s", err, w.Body)
		}
		var h iface.Handshake
		if err := iface.DecodeStrict(w.Body, &h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	base := BastionServices{
		Feed: stillFeed{}, AnonymousReads: func(context.Context, string) bool { return false }, Formats: table,
		Configuration: func(context.Context, bastionmain.Recognition) (iface.Configuration, error) {
			return newConfiguration(t, 1, iface.Switches{}), nil
		},
	}
	t.Run("an unbound host", func(t *testing.T) {
		svc := base
		svc.BoundRepository = func(*http.Request) (qname.Repo, string, bool, error) { return qname.Repo{}, "", false, nil }
		h := handshake(t, svc)
		if len(h.Formats) != len(table) || h.BoundRepository != "" || h.BoundFormat != "" {
			t.Fatalf("%+v", h)
		}
	})
	t.Run("a host bound to an OCI remote names the repository and its format", func(t *testing.T) {
		svc := base
		svc.BoundRepository = func(*http.Request) (qname.Repo, string, bool, error) {
			return qname.Repo{Project: "web", Key: "docker-hub"}, "oci", true, nil
		}
		if h := handshake(t, svc); h.BoundRepository != "web/docker-hub" || h.BoundFormat != "oci" {
			t.Fatalf("%+v", h)
		}
	})
	t.Run("a replica without the table answers an empty one, never null", func(t *testing.T) {
		svc := base
		svc.Formats = nil
		if h := handshake(t, svc); h.Formats == nil || len(h.Formats) != 0 {
			t.Fatalf("%+v", h.Formats)
		}
	})
	t.Run("a failed lookup of the binding is the handshake's error", func(t *testing.T) {
		svc := base
		svc.BoundRepository = func(*http.Request) (qname.Repo, string, bool, error) {
			return qname.Repo{}, "", false, errors.New("lookup failed")
		}
		s := newSetup(t, func(o *Options) { o.Bastion = svc }, nil)
		r := httptest.NewRequest(http.MethodGet, iface.PathHandshake, nil)
		r = r.WithContext(bastionmain.WithRecognition(r.Context(), bastionmain.Recognition{Bastion: "partners", Route: true, Interface: iface.InterfaceVersion}))
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, r)
		if w.Code < 500 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	})
}

// TestR_BAS_095_TheBuiltInFormatTableIsTheHandshakesOfThisRelease: the format table a Bastion replica of this release starts with when
// it holds no stored one (settings.BuiltinFormats, Q-BAS-577) is the table this release's handshake sends, npm's audits and Hugging
// Face's paths-info among its read routes with a body. `go generate ./internal/bastion/settings` writes it again after a format changed.
func TestR_BAS_095_TheBuiltInFormatTableIsTheHandshakesOfThisRelease(t *testing.T) {
	want := BastionFormatTable(formats.List())
	if got := settings.BuiltinFormats(); !reflect.DeepEqual(got, want) {
		t.Fatalf("internal/bastion/settings/builtin_formats.json is not this release's table: run go generate ./internal/bastion/settings\n got %+v\nwant %+v", got, want)
	}
	for id, path := range map[string]string{
		"npm":         "/api/npm/web/npm-all/-/npm/v1/security/advisories/bulk",
		"huggingface": "/api/huggingface/ml/hf-all/api/models/org/name/paths-info/main",
	} {
		if !want.Lookup(id).ReadsWithBody(http.MethodPost, path) {
			t.Errorf("%s: POST %s is no read route with a body", id, path)
		}
	}
}

// TestR_BAS_014_EveryReadRouteOfEveryFormatIsAForward: the classification both sides refuse a forward with (internal/bastion/forwardable)
// refuses no read of a registered format: every example path of every route that reads, with GET and HEAD or the method it takes a body
// with, below /api/<format>/, for the registry root below /v2/ too, and for a bound host at the host's root. A route that writes, and
// a login, is refused with every method that is no GET or HEAD. No client runs; the examples are the ones the contract requires of every route.
func TestR_BAS_014_EveryReadRouteOfEveryFormatIsAForward(t *testing.T) {
	table := BastionFormatTable(formats.List())
	reads, writes := map[string]int{}, 0
	for _, f := range formats.List() {
		d := f.Descriptor()
		id := string(d.ID)
		for _, rt := range f.Routes() {
			methods := []string{rt.Method}
			if rt.Method == http.MethodGet {
				methods = append(methods, http.MethodHead)
			}
			// A Bastion offers no command-line login (R-BAS-003).
			login := strings.HasPrefix(rt.Name, "npm.login") || rt.Name == "npm.logout"
			reading := !login && rt.Kind != formats.Upload && rt.Kind != formats.Delete && rt.Kind != formats.Admin && rt.Action == formats.ActionRead
			for _, ex := range rt.Examples {
				for _, method := range methods {
					want := forwardable.Reason("")
					if !reading && method != http.MethodGet && method != http.MethodHead {
						want = forwardable.ReasonMethod
						writes++
					} else {
						reads[id]++
					}
					for _, at := range placesOf(d, ex) {
						if got := maintest.Unforwardable(method, at.path, http.Header{}, table, at.bound, id); got != want {
							t.Errorf("%s %s %s (%s, bound %q): refused for %q, want %q", id, method, at.path, rt.Name, at.bound, got, want)
						}
					}
				}
			}
		}
		if len(f.Routes()) > 0 && reads[id] == 0 {
			t.Errorf("%s has no read among its examples", id)
		}
	}
	if len(reads) < 20 || writes < 20 {
		t.Fatalf("%d formats, %d writes: the route tables look empty", len(reads), writes)
	}
}

// place is one address a route's example has: its path from the host root and the repository its host is bound to, "" for none.
type place struct{ path, bound string }

// placesOf are the addresses of an example path of the format d.
func placesOf(d formats.Descriptor, example string) []place {
	if slices.Contains(d.BoundPrefixes(), "/"+example) {
		return []place{{"/" + example, "web/repo"}}
	}
	if d.ServedAtFiles() {
		return []place{{"/files/web/repo/" + example, ""}}
	}
	out := []place{{"/api/" + string(d.ID) + "/web/repo/" + example, ""}}
	if d.RegistryRoot {
		out = append(out, place{"/v2/web/repo/" + example, ""}, place{"/v2/" + example, "web/repo"})
	}
	return out
}

// patStore knows one personal access token of one user, by its string and by the SHA-256 a registry token binds.
type patStore struct {
	raw  string
	info token.Info
}

func (s patStore) Validate(_ context.Context, raw string) (token.Info, error) {
	if raw != s.raw {
		return token.Info{}, token.ErrUnknown
	}
	return s.info, nil
}

func (s patStore) CheckSecretHash(_ context.Context, hash [32]byte, typ token.Type, _ token.Request) (token.Info, error) {
	if hash != sha256.Sum256([]byte(s.raw)) || typ != s.info.Type {
		return token.Info{}, token.ErrUnknown
	}
	return s.info, nil
}

// noPrincipals knows no principal: no groups, not external.
type noPrincipals struct{}

func (noPrincipals) ByID(context.Context, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}

func (noPrincipals) ByName(context.Context, principal.Kind, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}

func (noPrincipals) Groups(context.Context, string) ([]principal.GroupRef, error) { return nil, nil }

// TestR_BAS_052_TheCheckPresentsARegistryTokenBelowTheRegistryRoot: the check hands a registry token to the real
// authentication stage on /v2/bastion-check, the one kind of path where the stage verifies it (its MAC, expiry, endpoint and
// the token behind it), and every other credential on /api/bastion-check as before. A registry token's subject is the token
// it was issued for with the registry token's own expiry, and its shape on a repository the token behind it reads in full
// is partial (R-BAS-052); the Quader token presented itself stays full. A registry token signed with another key is invalid.
func TestR_BAS_052_TheCheckPresentsARegistryTokenBelowTheRegistryRoot(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	signer, other := registrySigner(t, 1), registrySigner(t, 2)
	pat, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	patExpiry := now.Add(30 * 24 * time.Hour)
	store := patStore{raw: pat, info: token.Info{
		ID: callerTokenID, Type: token.TypePAT, ExpiresAt: &patExpiry,
		Owner: principal.Principal{ID: checkedPrincipalID, Kind: principal.KindUser, Name: "alice", Status: principal.StatusActive},
	}}
	stage := auth.New(auth.Options{Tokens: store, Registry: signer, Principals: noPrincipals{}, Now: func() time.Time { return now }})
	rules := auth.EndpointRules{Name: "default", TokenTypes: []token.Type{token.TypePAT}}
	var paths []string
	cs := newCheckSetup(t, func(r *http.Request) (httpcaller.Principal, error) {
		paths = append(paths, r.URL.Path)
		res, err := stage.Authenticate(r, rules)
		if err != nil {
			return httpcaller.Principal{}, err
		}
		p := httpcaller.Principal{
			Kind: httpcaller.KindUser, ID: res.Principal.ID, Name: res.Principal.Name,
			Credential: httpcaller.Credential{Method: httpcaller.AuthMethod(res.Credential.Method), TokenID: res.Credential.TokenID, ExpiresAt: res.Credential.ExpiresAt},
		}
		if res.Credential.Registry != nil {
			p.Credential.Registry = &httpcaller.RegistryGrant{}
		}
		return p, nil
	})
	issue := func(s *registrytoken.Signer) string {
		raw, err := s.Issue(registrytoken.Claims{
			PrincipalKind: "user", PrincipalID: checkedPrincipalID, Endpoint: "default", IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute),
			Binding: registrytoken.Binding{TokenID: callerTokenID, TokenType: string(token.TypePAT), SecretSHA256: sha256.Sum256([]byte(pat))},
			Grant:   registrytoken.Grant{Entries: []registrytoken.Entry{{Repo: qname.Repo{Project: "it", Key: "npm-all"}, Name: "library/nginx", Actions: registrytoken.Pull}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	body := func(credential, repo string) string {
		return `{"credential":"` + credential + `","clientAddress":"203.0.113.7","repository":"` + repo + `"}`
	}

	ans := decodeCheck(t, cs.post(iface.PathCheck, body(issue(signer), "it/npm-all")))
	if paths[len(paths)-1] != "/v2/bastion-check" {
		t.Errorf("the registry token was presented on %s", paths[len(paths)-1])
	}
	if s := ans.Subject; s.Kind != iface.SubjectToken || s.TokenID != callerTokenID || s.PrincipalID != checkedPrincipalID || s.ExpiresAt == nil || !s.ExpiresAt.Equal(now.Add(5*time.Minute)) {
		t.Errorf("subject %+v: the token behind the registry token, with the registry token's expiry", s)
	}
	for k, want := range map[string]iface.RepositoryRead{
		"it/npm-all": {Read: iface.ReadPartial}, "it/npm-local": {Read: iface.ReadPartial}, "it/npm-partner": {Read: iface.ReadNone, Status: 404},
	} {
		if got := decodeCheck(t, cs.post(iface.PathCheck, body(issue(signer), k))).Repository; got == nil || *got != want {
			t.Errorf("registry token on %s: %+v, want %+v", k, got, want)
		}
	}

	ans = decodeCheck(t, cs.post(iface.PathCheck, body(pat, "it/npm-all")))
	if paths[len(paths)-1] != "/api/bastion-check" || ans.Subject.ExpiresAt == nil || !ans.Subject.ExpiresAt.Equal(patExpiry) || ans.Repository == nil || ans.Repository.Read != iface.ReadFull {
		t.Errorf("the Quader token itself on %s: %+v", paths[len(paths)-1], ans)
	}

	if ans := decodeCheck(t, cs.post(iface.PathCheck, body(issue(other), "it/npm-all"))); ans.Subject.Kind != iface.SubjectInvalid || ans.Repository != nil {
		t.Errorf("a registry token of another key: %+v", ans)
	}
}

// registrySigner is a token service's signer over a key ring of one key whose bytes are seed.
func registrySigner(t *testing.T, seed byte) *registrytoken.Signer {
	t.Helper()
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = seed
	}
	p := filepath.Join(t.TempDir(), "k1.key")
	if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{p}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := registrytoken.NewSigner(ring, "0192f0a1-6b1e-7c3d-8e4f-5a6b7c8d9e0f", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
