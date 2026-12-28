package tfprovider

import (
	"context"
	"net/http"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// memberLists holds the member list of each project read in this run. The API has no read of one member, so the refresh of
// every quader_project_member reads its project's list, once per project and run (R-TFP-006). A write of a member forgets
// its project's list, so a later read in the same run sees the write.
type memberLists struct {
	mu        sync.Mutex
	byProject map[string]*memberList
}

type memberList struct {
	mu     sync.Mutex
	loaded bool
	found  bool // false: the project answered 404
	marks  bool // the token's writes mark the project's members (R-TFP-013)
	items  []gen.Member
}

func newMemberLists() *memberLists { return &memberLists{byProject: map[string]*memberList{}} }

func (m *memberLists) entry(project string) *memberList {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.byProject[project]
	if e == nil {
		e = &memberList{}
		m.byProject[project] = e
	}
	return e
}

// forget drops the project's list.
func (m *memberLists) forget(project string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.byProject, project)
}

// membersPage is the page size with which a project's members are read; the server takes less where api.page_size_max is lower.
const membersPage = 500

// foundMember is what the project's list says of a principal.
type foundMember struct {
	gen.Member
	is      bool // the principal is a member
	project bool // the project exists
	marks   bool // the token's writes mark it
}

// member finds the principal in the project's list. The
// list is read once per project and run, page by page; concurrent refreshes of one project wait for that one read. A failed read is
// not kept.
func (a *api) member(ctx context.Context, project, principal string, diags *diag.Diagnostics) foundMember {
	e := a.members.entry(project)
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.loaded {
		var items []gen.Member
		page := gen.ListProjectMembersParams{Limit: new(membersPage)}
		for !e.loaded {
			res, err := a.ops.ListProjectMembersWithResponse(ctx, project, &page)
			if err != nil {
				diags.AddError("The members of the project "+project+" were not read", err.Error())
				return foundMember{}
			}
			switch {
			case res.StatusCode() == http.StatusNotFound:
				e.loaded, e.found = true, false
			case res.JSON200 != nil:
				items, page.Cursor = append(items, res.JSON200.Items...), res.JSON200.NextCursor
				if page.Cursor == nil {
					e.loaded, e.found, e.items, e.marks = true, true, items, marks(res.HTTPResponse)
				}
			default:
				diagnose(diags, answerOf("read the members of the project "+project, res.HTTPResponse, res.Body), nil)
				return foundMember{}
			}
		}
	}
	for _, it := range e.items {
		if it.Principal == principal {
			return foundMember{Member: it, is: true, project: e.found, marks: e.marks}
		}
	}
	return foundMember{project: e.found}
}
