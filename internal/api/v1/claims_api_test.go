package v1

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_023_AReservationWithoutItsOwnersSaysNothingOfThem holds the two forms of a reservation (Q-API-629). Unit tier,
// milliseconds, no payload.
func TestR_REPO_023_AReservationWithoutItsOwnersSaysNothingOfThem(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	reservations := func(t *testing.T, owners bool) (string, []claimJSON) {
		t.Helper()
		b, err := json.Marshal(toClaimsRep(repository.ClaimSet{Version: 3, Claims: []repository.Claim{
			{Pattern: "@acme/*", Source: "manual", Scope: "members", CreatedAt: at, Reservation: &repository.Reservation{Owners: []repository.ClaimOwner{
				{Owner: "group:team-web", Display: "Web team", AddedAt: at, AddedBy: "user:priya"},
				{Owner: "user:olga", Display: "olga", AddedAt: at, UserID: "u-olga", DisplayName: "Olga Lind", AvatarSHA256: "abc"},
			}}},
			{Pattern: "@old/*", Source: "manual", Scope: "members", CreatedAt: at, Reservation: &repository.Reservation{}},
			{Pattern: "left-pad", Source: "auto", Scope: "members", CreatedAt: at},
		}}, owners))
		if err != nil {
			t.Fatal(err)
		}
		var out struct{ Claims []claimJSON }
		if err := json.Unmarshal(b, &out); err != nil || len(out.Claims) != 3 {
			t.Fatalf("%v: %s", err, b)
		}
		return string(b), out.Claims
	}
	t.Run("R-REPO-023 the reduced form names nobody and keeps a reservation apart from none", func(t *testing.T) {
		body, claims := reservations(t, false)
		for _, name := range []string{"team-web", "Web team", "priya", "addedBy", "addedAt", "u-olga", "Olga Lind", "avatarUrl"} {
			if strings.Contains(body, name) {
				t.Errorf("the reduced form holds %q: %s", name, body)
			}
		}
		// The closed reservation is withheld like the other: [] would tell that its last owner was deleted.
		if string(claims[0].Reservation) != `{"owners":null}` || string(claims[1].Reservation) != `{"owners":null}` || string(claims[2].Reservation) != "null" {
			t.Errorf("reservations = %s, %s, %s", claims[0].Reservation, claims[1].Reservation, claims[2].Reservation)
		}
		if claims[0].Pattern != "@acme/*" {
			t.Errorf("pattern = %q", claims[0].Pattern)
		}
	})
	t.Run("R-REPO-023 the full form holds the owners, none as []", func(t *testing.T) {
		_, claims := reservations(t, true)
		for _, want := range []string{`"owner":"group:team-web"`, `"display":"Web team"`, `"addedBy":"user:priya"`, `"avatarUrl":null`, `"id":"u-olga"`, `"displayName":"Olga Lind"`, `"avatarUrl":"/api/v1/avatars/abc"`} {
			if !strings.Contains(string(claims[0].Reservation), want) {
				t.Errorf("the full form lacks %s: %s", want, claims[0].Reservation)
			}
		}
		if string(claims[1].Reservation) != `{"owners":[]}` || string(claims[2].Reservation) != "null" {
			t.Errorf("reservations = %s, %s", claims[1].Reservation, claims[2].Reservation)
		}
	})
}

type claimJSON struct {
	Pattern     string
	Reservation json.RawMessage
}

// ownersDecider answers whether the caller holds manage as a question; a decision, which would audit a refusal, panics.
type ownersDecider struct {
	authz.Decider
	manage     bool
	begin, ask error
}

func (d ownersDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, d.begin
}

func (ownersDecider) Know(_ context.Context, idx *authz.Index, _ authz.Subject, _ qname.Repo) (*authz.Index, error) {
	return idx, nil
}

func (d ownersDecider) CheckOn(_ *authz.Index, _ authz.Subject, items []authz.CheckItem) ([]bool, error) {
	if d.ask != nil {
		return nil, d.ask
	}
	return []bool{d.manage && len(items) == 1 && items[0].Action == authz.Manage && items[0].Repository == qr("npm-local")}, nil
}

// failingHolds is an access whose capability questions fail, as while the authorization state is unavailable.
type failingHolds struct{ projectCaller }

func (failingHolds) Holds(context.Context, string) (bool, error) {
	return false, errors.New("unavailable")
}

// TestR_REPO_023_WhoReadsTheOwnersOfAReservation is the audience of a reservation's owners (Q-API-629). Unit tier, milliseconds.
func TestR_REPO_023_WhoReadsTheOwnersOfAReservation(t *testing.T) {
	down := errors.New("unavailable")
	for name, c := range map[string]struct {
		access Access
		dec    authz.Decider
		want   bool
	}{
		"manage on the repository":                    {readOnlyCaller, ownersDecider{manage: true}, true},
		"repositories:read-config":                    {readConfigCaller, ownersDecider{}, true},
		"repositories:write-config":                   {writeConfigCall, ownersDecider{}, true},
		"an Owner of the project":                     {webAdmin, ownersDecider{}, true},
		"an Owner of another project":                 {shopAdmin, ownersDecider{}, false},
		"a plain reader":                              {readOnlyCaller, ownersDecider{}, false},
		"an anonymous reader":                         {projectCaller{anonymous: true}, ownersDecider{ask: authz.Unauthenticated()}, false},
		"no authorization state":                      {readConfigCaller, ownersDecider{manage: true, begin: down}, false},
		"the question on manage fails":                {readOnlyCaller, ownersDecider{ask: down}, false},
		"the question on the configuration fails":     {failingHolds{webAdmin}, ownersDecider{}, false},
		"a manager while the configuration's fails":   {failingHolds{}, ownersDecider{manage: true}, true},
		"no decision point, a plain reader":           {readOnlyCaller, nil, false},
		"no decision point, repositories:read-config": {readConfigCaller, nil, true},
	} {
		t.Run("R-REPO-023 "+name, func(t *testing.T) {
			s := &Server{o: Options{Access: c.access, Repositories: RepositoryServices{Authz: c.dec}}}
			if got := s.readsRepositoryConfiguration(t.Context(), qr("npm-local")); got != c.want {
				t.Errorf("readsRepositoryConfiguration = %v, want %v", got, c.want)
			}
		})
	}
}
