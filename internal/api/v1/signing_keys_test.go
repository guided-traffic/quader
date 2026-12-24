package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repokeys"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeCustody stands in for the key custody; it records the calls.
type fakeCustody struct {
	keys  []repokeys.Key
	calls []string
	err   error
	got   repokeys.NewKey
}

func (f *fakeCustody) listing() repokeys.Listing {
	return repokeys.Listing{Format: "deb", Kind: "openpgp", Rotation: repokeys.CoSign, Keys: f.keys}
}

func (f *fakeCustody) List(context.Context, int64) (repokeys.Listing, error) {
	return f.listing(), f.err
}

func (f *fakeCustody) CreateNext(_ context.Context, in repokeys.NewKey) (repokeys.Key, error) {
	f.calls, f.got = append(f.calls, "create"), in
	return repokeys.Key{Kind: "openpgp", Fingerprint: strings.Repeat("A", 40), State: repokeys.StateNext, Origin: repokeys.OriginGenerated, Algorithm: 22, Bits: 256}, f.err
}

func (f *fakeCustody) Promote(context.Context, int64, string) (repokeys.Listing, error) {
	f.calls = append(f.calls, "promote")
	return f.listing(), f.err
}

func (f *fakeCustody) Retire(_ context.Context, _ int64, fp, _ string) error {
	f.calls = append(f.calls, "retire "+fp[:1])
	return f.err
}

func (f *fakeCustody) Reinstate(_ context.Context, _ int64, fp, _ string) (repokeys.Key, error) {
	f.calls = append(f.calls, "reinstate "+fp[:1])
	return repokeys.Key{Kind: "openpgp", Fingerprint: fp, State: repokeys.StatePrimary}, f.err
}

type fakeKeyRepos struct{ repository.Reader }

func (fakeKeyRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	if name.Key == "apt-local" {
		return repository.Repository{ID: "7", Name: name, Class: repository.Local, Format: "deb"}, nil
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
}

func signingKeysServer(c SigningKeyCustody) *Server {
	o := Options{SigningKeys: c}
	o.Repositories.Reader = fakeKeyRepos{}
	o.API.Config = config.API{MaxRequestBodyBytes: 1 << 20}
	return New(o)
}

func (s *Server) keysDo(h func(http.ResponseWriter, *http.Request), method, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/x", strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func TestR_API_089_TheListCarriesKindRotationAndNoPrivateKey(t *testing.T) {
	now := time.Now().UTC()
	c := &fakeCustody{keys: []repokeys.Key{{
		Kind: "openpgp", Fingerprint: strings.Repeat("A", 40), State: repokeys.StatePrimary, Origin: repokeys.OriginGenerated, Algorithm: 22,
		Bits: 256, KeyCreated: now, BoundSince: now, CreatedAt: now, PublicKey: "-----BEGIN PGP PUBLIC KEY BLOCK-----",
	}}}
	s := signingKeysServer(c)
	w := s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.ListSigningKeys(w, r, "p", "apt-local") }, "GET", "")
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var out struct {
		Kind, Rotation string
		Keys           []map[string]any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Keys) != 1 {
		t.Fatalf("body %s: %v", w.Body, err)
	}
	if out.Kind != "openpgp" || out.Rotation != "co-sign" {
		t.Errorf("kind %q, rotation %q", out.Kind, out.Rotation)
	}
	for field := range out.Keys[0] {
		if strings.Contains(strings.ToLower(field), "private") || strings.Contains(strings.ToLower(field), "secret") {
			t.Errorf("the answer has a member %q", field)
		}
	}
	if strings.Contains(w.Body.String(), "PRIVATE KEY BLOCK") {
		t.Error("the answer holds a private key block")
	}
}

func TestR_API_089_AnUnknownRepositoryOrNoCustodyReachesNoCustody(t *testing.T) {
	c := &fakeCustody{}
	s := signingKeysServer(c)
	if w := s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.PromoteSigningKey(w, r, "p", "unknown") }, "POST", ""); w.Code != 404 {
		t.Errorf("an unknown repository = %d", w.Code)
	}
	if len(c.calls) != 0 {
		t.Errorf("the custody was called: %v", c.calls)
	}
	n := New(Options{})
	if w := n.keysDo(func(w http.ResponseWriter, r *http.Request) { n.ListSigningKeys(w, r, "p", "apt-local") }, "GET", ""); w.Code != 503 {
		t.Errorf("without a custody = %d", w.Code)
	}
}

func TestR_API_089_CreateTakesGenerateOrAnImport(t *testing.T) {
	c := &fakeCustody{}
	s := signingKeysServer(c)
	create := func(body string) *httptest.ResponseRecorder {
		return s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.CreateNextSigningKey(w, r, "p", "apt-local") }, "POST", body)
	}
	if w := create(`{"generate": true}`); w.Code != 201 || !c.got.Generate || c.got.RepoID != 7 {
		t.Errorf("generate = %d %s, got %+v", w.Code, w.Body, c.got)
	}
	if w := create(`{"privateKey": "KEY", "passphrase": "pw"}`); w.Code != 201 || c.got.Generate || len(c.got.Armored) != 3 {
		t.Errorf("import = %d %s", w.Code, w.Body)
	}
	// The secret and the passphrase are wiped after the call: used once, never kept.
	if string(c.got.Armored) == "KEY" || string(c.got.Passphrase) == "pw" {
		t.Error("the request's key material was not wiped after the call")
	}
	for name, body := range map[string]string{"neither": `{}`, "both": `{"generate": true, "privateKey": "K"}`, "empty key": `{"privateKey": "  "}`, "unknown member": `{"generate": true, "x": 1}`} {
		if w := create(body); w.Code != 400 && w.Code != 422 {
			t.Errorf("%s = %d %s", name, w.Code, w.Body)
		}
	}
	// An error of the custody keeps its status and never echoes the body.
	c.err = errs.E(errs.Unprocessable, errs.CodeSigningKeyUnsupported, "refused")
	if w := create(`{"privateKey": "SECRET-MATERIAL"}`); w.Code != 422 || strings.Contains(w.Body.String(), "SECRET-MATERIAL") {
		t.Errorf("refusal = %d %s", w.Code, w.Body)
	}
}

func TestR_API_089_PromoteAnswersTheListRetireAndReinstateReachTheCustody(t *testing.T) {
	fp := func(ch string) string { return strings.Repeat(ch, 40) }
	c := &fakeCustody{keys: []repokeys.Key{{Kind: "openpgp", Fingerprint: fp("B"), State: repokeys.StatePrimary}}}
	s := signingKeysServer(c)
	w := s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.PromoteSigningKey(w, r, "p", "apt-local") }, "POST", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"keys":[`) || !strings.Contains(w.Body.String(), `"state":"primary"`) {
		t.Errorf("promote = %d %s", w.Code, w.Body)
	}
	if w := s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.RetireSigningKey(w, r, "p", "apt-local", fp("C")) }, "DELETE", ""); w.Code != 204 {
		t.Errorf("retire = %d %s", w.Code, w.Body)
	}
	w = s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.ReinstateSigningKey(w, r, "p", "apt-local", fp("D")) }, "POST", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), fp("D")) {
		t.Errorf("reinstate = %d %s", w.Code, w.Body)
	}
	if got := strings.Join(c.calls, ","); got != "promote,retire C,reinstate D" {
		t.Errorf("calls %q", got)
	}
	c.err = errs.E(errs.Conflict, errs.CodeSigningKeyState, "no next key")
	w = s.keysDo(func(w http.ResponseWriter, r *http.Request) { s.PromoteSigningKey(w, r, "p", "apt-local") }, "POST", "")
	if w.Code != 409 || !strings.Contains(w.Body.String(), "signing_key_state") {
		t.Errorf("no next key = %d %s", w.Code, w.Body)
	}
}

// namedKeys is a custody whose every answer is a key three people acted on.
type namedKeys struct {
	*fakeCustody
	key repokeys.Key
}

func (n namedKeys) CreateNext(context.Context, repokeys.NewKey) (repokeys.Key, error) {
	return n.key, nil
}

func (n namedKeys) Reinstate(context.Context, int64, string, string) (repokeys.Key, error) {
	return n.key, nil
}

// namesFor are the callers an answer names an administrator to, or not: an internal caller at the main installation's own door alone.
var namesFor = []struct {
	name  string
	ctx   func(context.Context) context.Context
	names bool
}{
	{"a caller without a credential", func(ctx context.Context) context.Context {
		return httpcaller.WithPrincipal(ctx, httpcaller.Principal{Kind: httpcaller.KindAnonymous, Anonymous: true})
	}, false},
	{"an external user", func(ctx context.Context) context.Context {
		return httpcaller.WithPrincipal(ctx, httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u-2", Name: "pia", External: true})
	}, false},
	{"an internal user through a Bastion", func(ctx context.Context) context.Context {
		ctx = httpcaller.WithPrincipal(ctx, httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u-1", Name: "alice"})
		return bastionmain.WithRecognition(ctx, bastionmain.Recognition{Bastion: "partners", BastionID: "b-1"})
	}, false},
	{"an internal user", func(ctx context.Context) context.Context {
		return httpcaller.WithPrincipal(ctx, httpcaller.Principal{Kind: httpcaller.KindUser, ID: "u-1", Name: "alice"})
	}, true},
}

// TestR_API_089_AKeyNamesWhoRotatedItToInternalCallersOnly: the list and the answers of create, promote and reinstate name who created,
// promoted and retired a key to an internal caller at the main installation's own door; for every other caller the three are null and
// the states and times stay. Fakes, microseconds.
func TestR_API_089_AKeyNamesWhoRotatedItToInternalCallersOnly(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	key := repokeys.Key{
		Kind: "openpgp", Fingerprint: strings.Repeat("A", 40), State: repokeys.StateRetired, CreatedAt: at, CreatedBy: "user:olga",
		PromotedAt: &at, PromotedBy: "user:noor", RetiredAt: &at, RetiredBy: "sa:rotation",
	}
	s := signingKeysServer(namedKeys{&fakeCustody{keys: []repokeys.Key{key}}, key})
	for op, c := range map[string]struct {
		body string
		do   func(http.ResponseWriter, *http.Request)
	}{
		"list":    {"", func(w http.ResponseWriter, r *http.Request) { s.ListSigningKeys(w, r, "p", "apt-local") }},
		"create":  {`{"generate": true}`, func(w http.ResponseWriter, r *http.Request) { s.CreateNextSigningKey(w, r, "p", "apt-local") }},
		"promote": {"", func(w http.ResponseWriter, r *http.Request) { s.PromoteSigningKey(w, r, "p", "apt-local") }},
		"reinstate": {"", func(w http.ResponseWriter, r *http.Request) {
			s.ReinstateSigningKey(w, r, "p", "apt-local", key.Fingerprint)
		}},
	} {
		for _, caller := range namesFor {
			t.Run("R-API-089 "+op+" for "+caller.name, func(t *testing.T) {
				w := s.keysDo(func(w http.ResponseWriter, r *http.Request) { c.do(w, r.WithContext(caller.ctx(r.Context()))) }, "POST", c.body)
				var doc map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil || w.Code/100 != 2 {
					t.Fatalf("%d %s: %v", w.Code, w.Body, err)
				}
				if keys, ok := doc["keys"].([]any); ok {
					doc = keys[0].(map[string]any)
				}
				want := map[string]any{"createdBy": nil, "promotedBy": nil, "retiredBy": nil}
				if caller.names {
					want = map[string]any{"createdBy": "user:olga", "promotedBy": "user:noor", "retiredBy": "sa:rotation"}
				}
				for member, name := range want {
					if got, present := doc[member]; !present || got != name {
						t.Errorf("%s = %v (present: %v), want %v", member, got, present, name)
					}
				}
				for _, member := range []string{"createdAt", "promotedAt", "retiredAt"} {
					if doc[member] != "2026-12-01T09:00:00Z" {
						t.Errorf("%s = %v, want the time for every caller", member, doc[member])
					}
				}
				if doc["state"] != "retired" {
					t.Errorf("state = %v", doc["state"])
				}
			})
		}
	}
}
