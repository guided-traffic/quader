package auth

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
)

// groupByName is a principal store that knows one group by its name.
type groupByName struct {
	fakeStore
	group principal.Principal
}

func (s groupByName) ByName(_ context.Context, kind principal.Kind, name string) (principal.Principal, error) {
	if kind == s.group.Kind && name == s.group.Name {
		return s.group, nil
	}
	return principal.Principal{}, principal.ErrNotFound
}

// switches answers a group with its switch that marks its members external.
type switches map[string]bool

func (s switches) GetGroup(_ context.Context, name string) (principal.Group, error) {
	return principal.Group{Name: name, MembersExternal: s[name]}, nil
}

// TestR_AUTHZ_024_TheExplanationResolvesAGroupWithItsSwitchOfExternalMembers: the resolver answers a group external where its switch
// marks its members external (R-AUTH-044, authz Q-AUTHZ-451), so that the decision point explains the group for an external member;
// a group without the switch is answered internal. Unit tier, fakes in process, microseconds.
func TestR_AUTHZ_024_TheExplanationResolvesAGroupWithItsSwitchOfExternalMembers(t *testing.T) {
	ctx := context.Background()
	for _, external := range []bool{true, false} {
		g := principal.Principal{ID: "group-suppliers", Kind: principal.KindGroup, Name: "suppliers", Status: principal.StatusActive}
		r := NewExplainResolver(groupByName{group: g}, switches{"suppliers": external}, nil)
		w, err := r.Principal(ctx, authz.Ref{Kind: principal.KindGroup, Name: "suppliers"})
		if err != nil || w.Kind != principal.KindGroup || w.External != external {
			t.Errorf("switch %v: resolved %+v, %v", external, w, err)
		}
	}
}
