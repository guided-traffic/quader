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

// member finds the principal in the project's list: its member, whether it is one, and whether the project exists. The
// list is read once per project and run; concurrent refreshes of one project wait for that one read. A failed read is
// not kept.
func (a *api) member(ctx context.Context, project, principal string, diags *diag.Diagnostics) (gen.Member, bool, bool) {
	e := a.members.entry(project)
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.loaded {
		res, err := a.ops.ListProjectMembersWithResponse(ctx, project)
		if err != nil {
			diags.AddError("The members of the project "+project+" were not read", err.Error())
			return gen.Member{}, false, false
		}
		switch {
		case res.StatusCode() == http.StatusNotFound:
			e.loaded, e.found = true, false
		case res.JSON200 != nil:
			e.loaded, e.found, e.items = true, true, res.JSON200.Items
		default:
			diagnose(diags, answerOf("read the members of the project "+project, res.HTTPResponse, res.Body), nil)
			return gen.Member{}, false, false
		}
	}
	for _, it := range e.items {
		if it.Principal == principal {
			return it, true, e.found
		}
	}
	return gen.Member{}, false, e.found
}
