package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/edge/edgetest"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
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

// linkDecider allows deploy on every path but those below withheld to the principals of its set, and the read of their artifacts to those
// not among the unread; nothing to anyone else.
type linkDecider struct {
	authz.Decider
	deployers map[string]bool
	unread    map[string]bool
	withheld  string
}

func (linkDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return authz.BuildIndex(&authz.Snapshot{}, nil, nil), nil
}

func (linkDecider) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d linkDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, sub authz.Subject, base authz.Coordinate, a authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	asked := a == authz.Deploy || a == authz.Read && base.Kind == authz.KindArtifact && !d.unread[sub.ID]
	for i, p := range paths {
		out[i] = asked && d.deployers[sub.ID] && (d.withheld == "" || !strings.HasPrefix(p, d.withheld))
	}
	return out, nil
}

// linkRows is the table file_link with one live link of alice's, and by its ID one that ended with its file; its sealed secret is the
// secret itself.
type linkRows struct{ filelinks.Store }

func (linkRows) Get(_ context.Context, _ int64, id string) (filelinks.Link, bool, error) {
	l := filelinks.Link{
		ID: linkID, ItemID: 42, Path: linkFile, Hint: "qdr_lnk_7Hq2", CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		CreatedBy: "user:alice", CreatorID: linkAlice, FilePresent: true,
	}
	switch id {
	case l.ID:
		return l, true, nil
	case linkEnded:
		l.ID, l.Hint, l.FilePresent = linkEnded, "qdr_lnk_9Zr4", false
		return l, true, nil
	}
	return filelinks.Link{}, false, nil
}

func (linkRows) Sealed(context.Context, int64, string, bool) (string, bool, error) {
	return "qdr_lnk_7Hq2secret", true, nil
}

func (linkRows) Revoke(context.Context, int64, string, string, func(string) audit.Event) (bool, error) {
	return true, nil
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

// TestR_API_088_ALinkIsShownAndOpensOnlyWithReadOfItsFile: a creator who may deploy to the file and no longer read it (Q-STOR-70150) has
// his link listed as creatorWithoutAccess, is not shown it again (404, without the link), and revokes it. Unit tier, no body.
func TestR_API_088_ALinkIsShownAndOpensOnlyWithReadOfItsFile(t *testing.T) {
	s := New(Options{})
	linkOptions(t, linkAlice)(&s.o)
	s.o.FilesDecider = linkDecider{deployers: map[string]bool{linkAlice: true}, unread: map[string]bool{linkAlice: true}}
	var id openapi_types.UUID
	if err := id.UnmarshalText([]byte(linkID)); err != nil {
		t.Fatal(err)
	}
	call := func(serve func(http.ResponseWriter, *http.Request, string, string, openapi_types.UUID)) *httptest.ResponseRecorder {
		p := httpcaller.Principal{
			Kind: httpcaller.KindUser, ID: linkAlice, Name: "alice",
			Credential: httpcaller.Credential{Method: httpcaller.MethodSession, SessionID: "0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e99"},
		}
		w := httptest.NewRecorder()
		serve(w, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(httpcaller.WithPrincipal(t.Context(), p)), "it", "files-local", id)
		return w
	}
	if w := call(s.GetFileLink); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"state":"creatorWithoutAccess"`) {
		t.Errorf("the read: %d %s, want the state creatorWithoutAccess", w.Code, w.Body.String())
	}
	if w := call(s.RevealFileLink); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("the reveal: %d %s, want 404", w.Code, w.Body.String())
	}
	if w := call(s.RevokeFileLink); w.Code != http.StatusNoContent {
		t.Errorf("the revoke: %d %s, want 204", w.Code, w.Body.String())
	}
}

// linkTable is the table file_link in the order of the lists; reads counts the rows its lists answered.
type linkTable struct {
	filelinks.Store
	rows  []filelinks.Link
	reads int
}

func (t *linkTable) List(_ context.Context, _ int64, path string, after *filelinks.Position, limit int) ([]filelinks.Link, error) {
	var out []filelinks.Link
	passed := after == nil
	for _, l := range t.rows {
		if passed && (path == "" || l.Path == path) && len(out) < limit {
			out = append(out, l)
		}
		passed = passed || l.Position() == *after
	}
	t.reads += len(out)
	return out, nil
}

func (t *linkTable) Count(_ context.Context, _ int64, path string) (int64, error) {
	var n int64
	for _, l := range t.rows {
		if l.Path == path {
			n++
		}
	}
	return n, nil
}

// TestR_API_088_TheLinksAreReadPageByPage: a file's links come a page at a time with the number of all of them on every page, and the last
// page has no cursor; a caller who may not deploy to the file is shown no link and the number 0. The repository's links carry no number:
// a request reads on over the links of paths the caller may not deploy to until its page is full, and one that read its budget answers
// what it found, here nothing, and the position it reached, from where the next one goes on. A cursor of one list opens no other.
func TestR_API_088_TheLinksAreReadPageByPage(t *testing.T) {
	const links = "/api/v1/projects/it/repositories/files-local/links"
	row := func(n int, path string, revoked bool) filelinks.Link {
		l := filelinks.Link{
			ID: fmt.Sprintf("0193a7c4-5e21-7c3a-9b1e-%012d", n), Path: path, Hint: "qdr_lnk_7Hq2", CreatorID: linkAlice, FilePresent: true,
			CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).Add(-time.Duration(n) * time.Second),
		}
		if revoked {
			at := l.CreatedAt.Add(time.Hour)
			l.RevokedAt, l.RevokedReason = &at, filelinks.ReasonRevoked
		}
		return l
	}
	table := &linkTable{}
	s := New(Options{API: Services{Paging: edgetest.Paging(apiCfg())}})
	linkOptions(t, linkAlice)(&s.o)
	s.o.FileLinks = filelinks.New(filelinks.Options{Store: table, Ring: plainRing{}})
	s.o.FilesDecider = linkDecider{deployers: map[string]bool{linkAlice: true}, withheld: "secret/"}
	type page struct {
		Items      []gen.FileLink `json:"items"`
		NextCursor *string        `json:"nextCursor"`
		Total      *int64         `json:"total"`
	}
	list := func(path, query string) (page, *httptest.ResponseRecorder) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, links+"?"+query, nil)
		r.Pattern = "GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links"
		p := httpcaller.Principal{Kind: httpcaller.KindUser, ID: linkAlice, Name: "alice"}
		r = r.WithContext(httpserver.WithResolved(httpcaller.WithPrincipal(r.Context(), p), httpserver.RequestInfo{BaseURL: "https://quader.example.com"}))
		params := gen.ListFileLinksParams{}
		if path != "" {
			params.Path = &path
		}
		w := httptest.NewRecorder()
		s.ListFileLinks(w, r, "it", "files-local", params)
		var out page
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out, w
	}
	// walk reads a list to its end and answers the sizes of its pages and its links' numbers.
	walk := func(path, query string, total *int64) (sizes, numbers []int) {
		t.Helper()
		for cursor := ""; len(sizes) < 9; {
			q := query
			if cursor != "" {
				q += "&cursor=" + url.QueryEscape(cursor)
			}
			got, w := list(path, q)
			if w.Code != http.StatusOK || (got.Total == nil) != (total == nil) || total != nil && *got.Total != *total {
				t.Fatalf("%s: %d %s", q, w.Code, w.Body.String())
			}
			if hasLink := w.Header().Get("Link") != ""; hasLink != (got.NextCursor != nil) {
				t.Errorf("%s: Link %q beside the cursor %v", q, w.Header().Get("Link"), got.NextCursor)
			}
			sizes = append(sizes, len(got.Items))
			for _, l := range got.Items {
				n, _ := strconv.Atoi(l.Id.String()[24:])
				numbers = append(numbers, n)
			}
			if got.NextCursor == nil {
				break
			}
			cursor = *got.NextCursor
		}
		return sizes, numbers
	}

	five := int64(5)
	table.rows = []filelinks.Link{
		row(2, linkFile, false), row(4, linkFile, false), row(5, "secret/key.bin", false), row(6, linkFile, false), row(1, linkFile, true), row(3, linkFile, true),
	}
	if sizes, numbers := walk(linkFile, "path="+linkFile+"&limit=2", &five); !slices.Equal(sizes, []int{2, 2, 1}) || !slices.Equal(numbers, []int{2, 4, 6, 1, 3}) {
		t.Errorf("the file's links: pages of %v, links %v", sizes, numbers)
	}
	none := int64(0)
	if sizes, _ := walk("secret/key.bin", "path=secret/key.bin", &none); !slices.Equal(sizes, []int{0}) {
		t.Errorf("the links of a file the caller may not deploy to: pages of %v", sizes)
	}
	if sizes, numbers := walk("", "limit=2", nil); !slices.Equal(sizes, []int{2, 2, 1}) || !slices.Equal(numbers, []int{2, 4, 6, 1, 3}) {
		t.Errorf("the repository's links: pages of %v, links %v", sizes, numbers)
	}
	first, _ := list("", "limit=2")
	if _, w := list(linkFile, "path="+linkFile+"&cursor="+url.QueryEscape(*first.NextCursor)); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), errs.CodeInvalidCursor) {
		t.Errorf("the repository's cursor on the file's list: %d %s", w.Code, w.Body.String())
	}

	// One link the caller may manage behind more than a request reads.
	table.rows = nil
	for n := range linkReadBudget + 10 {
		table.rows = append(table.rows, row(n, "secret/key.bin", false))
	}
	table.rows = append(table.rows, row(linkReadBudget+10, linkFile, false))
	table.reads = 0
	if got, w := list("", "limit=2"); w.Code != http.StatusOK || len(got.Items) != 0 || got.NextCursor == nil || table.reads != linkReadBudget {
		t.Errorf("a page whose budget ended: %d %s after %d rows, want an empty page with a cursor after %d", w.Code, w.Body.String(), table.reads, linkReadBudget)
	}
	if sizes, numbers := walk("", "limit=2", nil); !slices.Equal(sizes, []int{0, 1}) || !slices.Equal(numbers, []int{linkReadBudget + 10}) {
		t.Errorf("the repository's links behind the budget: pages of %v, links %v", sizes, numbers)
	}
}
