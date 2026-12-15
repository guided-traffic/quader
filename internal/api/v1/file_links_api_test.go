package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/secrets"
)

// The operations of the links to one stored file over fakes of their store, the repository and the decision point; the statements and
// the whole path through a real stage are the integration test's (test/integration/files/filelinks_test.go).

const (
	linkAlice = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10" // the creator of the link, a developer
	linkBob   = "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a11" // another developer: may deploy and manage the link
	linkID    = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e12"
	linkEnded = "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e13" // alice's link that ended with the delete of its file; listed by its ID only
	linkFile  = "releases/1.0/app.zip"
)

// linkRepos is the repository it/files-local.
type linkRepos struct{ repository.Reader }

func (linkRepos) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	if name.Key != "files-local" {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	return repository.Repository{ID: "7", Name: name, Class: repository.Local, Format: "generic"}, nil
}

// linkDecider allows deploy on every path to the principals of its set and nothing to anyone else.
type linkDecider struct {
	authz.Decider
	deployers map[string]bool
}

func (linkDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return authz.BuildIndex(&authz.Snapshot{}, nil, nil), nil
}

func (linkDecider) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d linkDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, sub authz.Subject, _ authz.Coordinate, a authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	for i := range paths {
		out[i] = a == authz.Deploy && d.deployers[sub.ID]
	}
	return out, nil
}

// linkRows is the table file_link with one live link of alice's, and by its ID one that ended with its file; its sealed secret is the
// secret itself.
type linkRows struct{ filelinks.Store }

func (linkRows) List(_ context.Context, _ int64, _, id string, _ int) ([]filelinks.Link, error) {
	l := filelinks.Link{
		ID: linkID, ItemID: 42, Path: linkFile, Hint: "qdr_lnk_7Hq2", CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		CreatedBy: "user:alice", CreatorID: linkAlice, FilePresent: true,
	}
	switch id {
	case "", l.ID:
		return []filelinks.Link{l}, nil
	case linkEnded:
		l.ID, l.Hint, l.FilePresent = linkEnded, "qdr_lnk_9Zr4", false
		return []filelinks.Link{l}, nil
	}
	return nil, nil
}

func (linkRows) Sealed(context.Context, int64, string, bool) (string, bool, error) {
	return "qdr_lnk_7Hq2secret", true, nil
}

type plainRing struct{}

func (plainRing) Seal(_ secrets.Column, _ secrets.RowKey, p []byte) (string, error) {
	return string(p), nil
}

func (plainRing) Open(_ secrets.Column, _ secrets.RowKey, s string) ([]byte, error) {
	return []byte(s), nil
}

// linkPeople is the principal cache: alice and bob, active users.
type linkPeople struct{}

func (linkPeople) ByID(_ context.Context, id string) (principal.Principal, error) {
	switch id {
	case linkAlice:
		return principal.Principal{ID: id, Kind: principal.KindUser, Name: "alice", Status: principal.StatusActive}, nil
	case linkBob:
		return principal.Principal{ID: id, Kind: principal.KindUser, Name: "bob", Status: principal.StatusActive}, nil
	}
	return principal.Principal{}, principal.ErrNotFound
}

func (linkPeople) ByName(context.Context, principal.Kind, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}

func (linkPeople) Groups(context.Context, string) ([]principal.GroupRef, error) { return nil, nil }

// linkOptions wires the operations of the links on the role api, where only the deployers given may deploy.
func linkOptions(t *testing.T, deployers ...string) func(*Options) {
	return func(o *Options) {
		svc, err := files.New(files.Options{Items: noLinkItems{}, Repos: linkRepos{}})
		if err != nil {
			t.Fatal(err)
		}
		d := linkDecider{deployers: map[string]bool{}}
		for _, id := range deployers {
			d.deployers[id] = true
		}
		o.Identity.Role = "api"
		o.Files, o.FilesDecider, o.Repositories.Reader = svc, d, linkRepos{}
		o.FileLinks, o.FileLinkCreators = filelinks.New(filelinks.Options{Store: linkRows{}, Ring: plainRing{}}), linkPeople{}
	}
}

// noLinkItems is an item store no operation of these tests reads.
type noLinkItems struct{ files.Items }

// TestR_API_088_OnlyASessionMakesAndRevealsALink: making a link and showing it again are a person's acts in a signed-in session
// (Q-STOR-644, Q-STOR-646): a personal access token, a service account's token and a CI token each pass the shared step's deploy and get
// 403 session_required, before anything is read. A second deploy holder in a session reads and may revoke the link, but its reveal is
// 403 forbidden; the creator's reveal shows the link, and of a link that ended with its file answers 404 (Q-API-577). A read of one link
// has no member for the link itself (Q-API-576).
func TestR_API_088_OnlyASessionMakesAndRevealsALink(t *testing.T) {
	links := "/api/v1/projects/it/repositories/files-local/links"
	person := func(id, name string, cred httpcaller.Credential) httpcaller.Principal {
		return httpcaller.Principal{Kind: httpcaller.KindUser, ID: id, Name: name, Credential: cred}
	}
	sessionOf := func(id, name string) httpcaller.Principal {
		return person(id, name, httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e99"})
	}
	tokens := map[string]httpcaller.Principal{
		"a personal access token": person(linkAlice, "alice", httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "t1", TokenType: httpcaller.TokenPAT}),
		"a service account's token": {
			Kind: httpcaller.KindServiceAccount, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a30", Name: "deployer",
			Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "t2", TokenType: httpcaller.TokenSAT},
		},
		"a CI token": {
			Kind: httpcaller.KindCI, ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a40", Name: "gitlab/deploy",
			Credential: httpcaller.Credential{Method: httpcaller.MethodBearer, TokenID: "t3", TokenType: httpcaller.TokenCIT},
		},
	}
	for name, p := range tokens {
		s := newSetup(t, linkOptions(t, linkAlice), func(*http.Request) (httpcaller.Principal, error) { return p, nil })
		for _, call := range []struct{ what, path string }{
			{"creates", links + "?path=" + linkFile},
			{"reveals", links + "/" + linkID + "/reveal"},
		} {
			w := httptest.NewRecorder()
			s.handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, call.path, nil))
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"`+errs.CodeSessionRequired+`"`) {
				t.Errorf("%s %s: %d %s, want 403 %s", name, call.what, w.Code, w.Body.String(), errs.CodeSessionRequired)
			}
		}
	}

	s := New(Options{})
	linkOptions(t, linkAlice, linkBob)(&s.o)
	call := func(p httpcaller.Principal, method string, ids ...string) (*httptest.ResponseRecorder, map[string]any) {
		t.Helper()
		target := linkID
		if len(ids) > 0 {
			target = ids[0]
		}
		r := httptest.NewRequest(method, links+"/"+target, nil)
		ctx := httpserver.WithResolved(httpcaller.WithPrincipal(r.Context(), p), httpserver.RequestInfo{BaseURL: "https://quader.example.com"})
		r = r.WithContext(ctx)
		w := httptest.NewRecorder()
		var id openapi_types.UUID
		if err := id.UnmarshalText([]byte(target)); err != nil {
			t.Fatal(err)
		}
		if method == http.MethodGet {
			s.GetFileLink(w, r, "it", "files-local", id)
		} else {
			s.RevealFileLink(w, r, "it", "files-local", id)
		}
		var v map[string]any
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
		}
		return w, v
	}
	bob, alice := sessionOf(linkBob, "bob"), sessionOf(linkAlice, "alice")
	noLink := func(v map[string]any) bool {
		_, url := v["url"]
		_, address := v["address"]
		return !url && !address
	}
	if w, v := call(bob, http.MethodGet); w.Code != http.StatusOK || !noLink(v) || strings.Contains(w.Body.String(), "secret") ||
		v["state"] != string(gen.FileLinkStateActive) || v["createdByCaller"] != false {
		t.Errorf("another deploy holder's read: %d %s", w.Code, w.Body.String())
	}
	if w, v := call(alice, http.MethodGet); w.Code != http.StatusOK || !noLink(v) || v["createdByCaller"] != true {
		t.Errorf("the creator's read: %d %s", w.Code, w.Body.String())
	}
	if w, _ := call(bob, http.MethodPost); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "Only the person who created a link") ||
		strings.Contains(w.Body.String(), "secret") {
		t.Errorf("another deploy holder's reveal: %d %s, want 403", w.Code, w.Body.String())
	}
	if w, v := call(alice, http.MethodPost); w.Code != http.StatusOK || v["url"] != "https://quader.example.com/files/-/qdr_lnk_7Hq2secret/app.zip" ||
		v["address"] != "/files/-/qdr_lnk_7Hq2secret/app.zip" || v["state"] != string(gen.FileLinkStateActive) {
		t.Errorf("the creator's reveal: %d %s", w.Code, w.Body.String())
	}
	if w, _ := call(alice, http.MethodPost, linkEnded); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("the creator's reveal of a link that ended with its file: %d %s, want 404", w.Code, w.Body.String())
	}
}
