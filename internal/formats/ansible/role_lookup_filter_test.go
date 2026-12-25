package ansible

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// TestR_ANS_020_TheRoleLookupKeepsWhatTheRoleSearchKeeps: the role lookup of a remote repository (GET v1/roles/?owner__username=…&name=…)
// decides each role as the role search of the same repository does (Q-ANS-36): a role whose package a delivery rule refuses whole, one a
// rule's name pattern refuses, and one the caller's row-level grant does not cover are left out of both, with the count lowered to the
// roles kept; a role nothing refuses stays in both.
func TestR_ANS_020_TheRoleLookupKeepsWhatTheRoleSearchKeeps(t *testing.T) {
	const hits = `{"count":2,"next":null,"previous":null,"next_link":null,"previous_link":null,"results":[` +
		`{"id":16,"url":"/api/v1/roles/16/","name":"tools","username":"acme","related":{"versions":"/api/v1/roles/16/versions/"}},` +
		`{"id":27,"url":"/api/v1/roles/27/","name":"tools","username":"acme","related":{"versions":"/api/v1/roles/27/versions/"}}]}`
	upstream := func() *formattest.MemRemote {
		return &formattest.MemRemote{
			Docs: map[string][]byte{
				RootDocument:       []byte(`{"available_versions":{"v3":"v3/","v1":"v1/"}}`),
				RoleLookupDocument: []byte(hits),
			},
			Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{ContentType: "application/json", Body: []byte(hits)}, nil
			},
		}
	}
	block := func(r rules.Rule) *formattest.DeliveryRules {
		r.Effect = rc.Block
		return &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{r}}
	}
	cases := []struct {
		name     string
		delivery *formattest.DeliveryRules
		allow    func(formats.Target) error
	}{
		{"a delivery rule refuses the role whole", block(rules.Rule{Kind: rc.KindPackage, Name: RolePackage("16")}), nil},
		{"a rule's name pattern refuses the role", block(rules.Rule{Kind: rc.KindSection, Pattern: "role/1*"}), nil},
		{"the caller's row-level grant leaves the role out", nil, func(tg formats.Target) error {
			if tg.Package == RolePackage("16") {
				return errs.E(errs.Forbidden, errs.CodeForbidden, "not granted")
			}
			return nil
		}},
	}
	for _, c := range cases {
		t.Run("R-ANS-020 "+c.name, func(t *testing.T) {
			serve := func(path, query string) (ids []int, count int) {
				t.Helper()
				o := hostOptions()
				o.Class, o.Remote, o.Delivery, o.Allow = formats.Remote, upstream(), c.delivery, c.allow
				resp, err := formattest.NewHost(New(), o).Serve(context.Background(), http.MethodGet, path, nil, false,
					func(r *http.Request) { r.URL.RawQuery = query })
				if err != nil || resp.Code != http.StatusOK {
					t.Fatalf("%s: %v %d %s", path, err, resp.Code, resp.Body.String())
				}
				var page struct {
					Count   int `json:"count"`
					Results []struct {
						ID int `json:"id"`
					} `json:"results"`
				}
				if err := json.Unmarshal(resp.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				for _, r := range page.Results {
					ids = append(ids, r.ID)
				}
				return ids, page.Count
			}
			for _, q := range []struct{ path, query string }{
				{"v1/search/roles/", "autocomplete=tools"},
				{"v1/roles/", "owner__username=acme&name=tools"},
			} {
				if ids, count := serve(q.path, q.query); len(ids) != 1 || ids[0] != 27 || count != 1 {
					t.Errorf("%s lists %v with count %d, want role 27 alone with count 1", q.path, ids, count)
				}
			}
		})
	}
}

// fillNoting is a remote engine that records, for each document it is asked for and each query, whether the request decides the
// populate check anywhere in the repository (formats.Request.WithRepositoryFill).
type fillNoting struct {
	*formattest.MemRemote
	anywhere map[string][]bool
}

func (f *fillNoting) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	f.anywhere[p.Path] = append(f.anywhere[p.Path], rq.RepositoryFill())
	return f.MemRemote.Metadata(ctx, rq, p, variant)
}

func (f *fillNoting) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	f.anywhere[q.Path.Path] = append(f.anywhere[q.Path.Path], rq.RepositoryFill())
	return f.MemRemote.Query(ctx, rq, q)
}

// shapeOf answers the read scope's shape from shape and the rest of the scope from the kit's.
type shapeOf struct {
	noShadow
	shape formats.ReadShape
}

func (r shapeOf) ReadScope(ctx context.Context, rq *formats.Request, repos []qname.Repo) (formats.ReadScope, error) {
	s, err := r.noShadow.ReadScope(ctx, rq, repos)
	return shapeScope{ReadScope: s, shape: r.shape}, err
}

type shapeScope struct {
	formats.ReadScope
	shape formats.ReadShape
}

func (s shapeScope) Shape(qname.Repo) formats.ReadShape { return s.shape }

// TestR_ANS_056_ACallerWhoReadsSomeRolesSearchesAndLooksUpThose: a caller whose grant names role/27 alone reads the API root of a remote
// repository, and its role search and role lookup list role 27 with a count of 1 and no link to another page, though the upstream
// counts 40 hits on 4 pages; each fetch of the root, the lookup and the search asks the populate check anywhere in the repository
// (Q-ANS-168). A caller who reads nothing of the repository gets 404 for each. Unit, documents of a few hundred bytes, milliseconds.
func TestR_ANS_056_ACallerWhoReadsSomeRolesSearchesAndLooksUpThose(t *testing.T) {
	const hits = `{"count":40,"cur_page":1,"num_pages":4,"next":"/api/v1/search/roles/?page=2","next_link":"/api/v1/search/roles/?page=2",` +
		`"previous":null,"previous_link":null,"results":[` +
		`{"id":16,"url":"/api/v1/roles/16/","name":"tools","username":"acme"},` +
		`{"id":27,"url":"/api/v1/roles/27/","name":"tools","username":"acme"}]}`
	serve := func(shape formats.ReadShape, up *fillNoting, path, query string) *formattest.Response {
		t.Helper()
		o := hostOptions()
		o.Class, o.Remote, o.Resolver = formats.Remote, up, shapeOf{shape: shape}
		o.Allow = func(tg formats.Target) error {
			if tg.Package != RolePackage("27") && (tg.Package != "" || tg.Path != "") {
				return errs.E(errs.NotFound, errs.CodeNotFound, "The caller may not read the package.")
			}
			return nil
		}
		resp, err := formattest.NewHost(New(), o).Serve(context.Background(), http.MethodGet, path, nil, false,
			func(r *http.Request) { r.URL.RawQuery = query })
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	upstream := func() *fillNoting {
		return &fillNoting{anywhere: map[string][]bool{}, MemRemote: &formattest.MemRemote{
			Docs: map[string][]byte{RootDocument: []byte(`{"available_versions":{"v3":"v3/","v1":"v1/"}}`), RoleLookupDocument: []byte(hits)},
			Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{ContentType: "application/json", Body: []byte(hits)}, nil
			},
		}}
	}
	up := upstream()
	if r := serve(formats.ReadRows, up, "", ""); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"v1"`) {
		t.Fatalf("the API root: %d %s", r.Code, r.Body)
	}
	for _, q := range []struct{ path, query string }{
		{"v1/search/roles/", "autocomplete=tools"},
		{"v1/roles/", "owner__username=acme&name=tools"},
	} {
		r := serve(formats.ReadRows, up, q.path, q.query)
		var page struct {
			Count    int             `json:"count"`
			NumPages int             `json:"num_pages"`
			Next     json.RawMessage `json:"next"`
			NextLink json.RawMessage `json:"next_link"`
			Results  []struct {
				ID int `json:"id"`
			} `json:"results"`
		}
		if r.Code != http.StatusOK || json.Unmarshal(r.Body.Bytes(), &page) != nil {
			t.Fatalf("%s: %d %s", q.path, r.Code, r.Body)
		}
		if len(page.Results) != 1 || page.Results[0].ID != 27 || page.Count != 1 || page.NumPages != 1 ||
			string(page.Next) != "null" || string(page.NextLink) != "null" {
			t.Errorf("%s answers %s, want role 27 alone, count 1, one page and no next link", q.path, r.Body)
		}
	}
	for _, p := range []string{RootDocument, RoleLookupDocument, roleSearchPath} {
		if got := up.anywhere[p]; len(got) == 0 || slices.Contains(got, false) {
			t.Errorf("the fetches of %s decided the populate check anywhere: %v, want every one", p, got)
		}
	}

	// A caller who reads nothing of the repository.
	for _, q := range []struct{ path, query string }{{"", ""}, {"v1/search/roles/", "autocomplete=tools"}, {"v1/roles/", "owner__username=acme&name=tools"}} {
		if r := serve(formats.ReadNone, upstream(), q.path, q.query); r.Code != http.StatusNotFound {
			t.Errorf("%q for a caller who reads nothing: %d, want 404", q.path, r.Code)
		}
	}
}

// TestR_ANS_056_ASearchForAProtectedNameStaysHere: a role search with a word a rule of the remote blocks answers no role, not the 503 of an
// upstream that may not be asked, and sends the upstream nothing, whichever parameter carries the word; another search is sent. Unit, no
// payload.
func TestR_ANS_056_ASearchForAProtectedNameStaysHere(t *testing.T) {
	for query, asks := range map[string]bool{
		"autocomplete=acme.secret": false, "autocomplete=nginx+Acme.Secret.&page_size=1000": false, "username_autocomplete=acme.secret": false,
		"autocomplete=nginx&username_autocomplete=acme": true,
	} {
		up := &formattest.MemRemote{
			Docs: map[string][]byte{RootDocument: []byte(`{"available_versions":{"v3":"v3/","v1":"v1/"}}`)},
			Queries: func(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
				return &formats.QueryResult{ContentType: "application/json", Body: []byte(noRoles)}, nil
			},
		}
		o := hostOptions()
		o.Class, o.Remote = formats.Remote, up
		o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "acme.*", Effect: rc.Block}}}
		res, err := formattest.NewHost(New(), o).Serve(t.Context(), http.MethodGet, "v1/search/roles/", nil, false, func(r *http.Request) { r.URL.RawQuery = query })
		if err != nil {
			t.Fatal(err)
		}
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"count":0`) || !strings.Contains(res.Body.String(), `"results":[]`) {
			t.Errorf("%s: %d %s", query, res.Code, res.Body)
		}
		if asked := slices.Contains(up.Asked(), "query "+roleSearchPath); asked != asks {
			t.Errorf("%s: asked the upstream %v, want %v", query, asked, asks)
		}
	}
}
