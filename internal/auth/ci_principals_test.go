package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
)

// mapPrincipals is a principal store of several principals by ID, counting its lookups.
type mapPrincipals struct {
	ps     map[string]principal.Principal
	groups map[string][]principal.GroupRef
	err    error
	asked  *int
}

func (m mapPrincipals) ByID(_ context.Context, id string) (principal.Principal, error) {
	*m.asked++
	if m.err != nil {
		return principal.Principal{}, m.err
	}
	p, ok := m.ps[id]
	if !ok {
		return principal.Principal{}, principal.ErrNotFound
	}
	return p, nil
}

func (mapPrincipals) ByName(context.Context, principal.Kind, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}

func (m mapPrincipals) Groups(_ context.Context, id string) ([]principal.GroupRef, error) {
	*m.asked++
	return m.groups[id], nil
}

// The stage reads the triggering users and service accounts a CI token's bundle names from the principal cache at every request
// (ci-federation.md R-CI-024, Q-AUTH-666): each once, with its status, external flag and groups now; one the cache does not know is
// left out, a disabled one is read without its groups, a bundle without one costs no lookup, and a cache that does not answer is a
// 503. Microseconds.
func TestR_CI_024_TheStageReadsTheBundlesUsersAndAccountsNow(t *testing.T) {
	ctx := context.Background()
	user, bot, gone := "user-1", "sa-1", "sa-gone"
	asked := 0
	store := mapPrincipals{
		ps: map[string]principal.Principal{
			user: {ID: user, Kind: principal.KindUser, Name: "alice", Status: principal.StatusActive, External: true},
			bot:  {ID: bot, Kind: principal.KindServiceAccount, Name: "deploy-bot", Status: principal.StatusDisabled},
		},
		groups: map[string][]principal.GroupRef{user: {{ID: "g-1", Name: "developers"}}, bot: {{ID: "g-2", Name: "bots"}}},
		asked:  &asked,
	}
	bundle := &claims.Frozen{Contributions: []claims.FrozenMapping{
		{Ref: "ci:gitlab/a", TriggeringUser: &user, ServiceAccounts: []string{bot, gone}},
		{Ref: "ci:gitlab/b", TriggeringUser: &user},
	}}

	got, err := ciPrincipals(ctx, store, bundle)
	if err != nil {
		t.Fatal(err)
	}
	want := []authz.CIPrincipal{
		{ID: bot, Kind: principal.KindServiceAccount, Name: "deploy-bot"},
		{ID: user, Kind: principal.KindUser, Name: "alice", Active: true, External: true, Groups: []principal.GroupRef{{ID: "g-1", Name: "developers"}}},
	}
	if len(got) != len(want) || got[0].ID != want[0].ID || got[0].Active || len(got[0].Groups) != 0 ||
		got[1].ID != user || !got[1].Active || !got[1].External || len(got[1].Groups) != 1 {
		t.Fatalf("read %+v, want %+v", got, want)
	}
	if asked != 4 {
		t.Errorf("%d lookups, want 4: each principal once, the groups of the active one", asked)
	}

	asked = 0
	if got, err := ciPrincipals(ctx, store, &claims.Frozen{Contributions: []claims.FrozenMapping{{Ref: "ci:gitlab/plain"}}}); err != nil || got != nil || asked != 0 {
		t.Errorf("a bundle without derived principals: %v, %v, %d lookups", got, err, asked)
	}
	store.err = errors.New("cache down")
	if _, err := ciPrincipals(ctx, store, bundle); errs.KindOf(err) != errs.Unavailable {
		t.Errorf("a cache that does not answer: %v, want 503", err)
	}
}
