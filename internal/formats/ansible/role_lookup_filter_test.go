package ansible

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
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
