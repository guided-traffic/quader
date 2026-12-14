package auth

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// A credential reads as external while the user who issued it is external now (authorization.md R-AUTHZ-030, Q-AUTHZ-430): the stage,
// a job's standing, the commit-time re-check of a write and the explanation each ask the principal cache for the issuer's status with
// the token's own reads, so the user's flag, a group's mark and their removal reach every technical token the user issued, whichever
// path changed them. An administrator's tokens and a user's own token read as before. Microseconds, no data.
func TestR_AUTHZ_030_ATechnicalTokenReadsAsExternalWhileItsIssuerIs(t *testing.T) {
	ctx := context.Background()
	const wanda, adam, bot = "user-wanda", "user-adam", "sa-bot"
	partners := principal.GroupRef{ID: "g-partners", Name: "partners"}
	asked := 0
	store := mapPrincipals{
		ps: map[string]principal.Principal{
			wanda: {ID: wanda, Kind: principal.KindUser, Name: "wanda", Status: principal.StatusActive},
			adam:  {ID: adam, Kind: principal.KindUser, Name: "adam", Status: principal.StatusActive},
			bot:   {ID: bot, Kind: principal.KindServiceAccount, Name: "web/bot", Status: principal.StatusActive},
		},
		groups: map[string][]principal.GroupRef{},
		asked:  &asked,
	}
	// The principal cache's entry of wanda as each change leaves it: the status is derived there from her own flag and the groups that
	// mark their members external (R-AUTH-044); every group passed here is one.
	mark := func(flag bool, marked ...principal.GroupRef) {
		p := store.ps[wanda]
		p.External = flag || len(marked) > 0
		store.ps[wanda] = p
		store.groups[wanda] = marked
	}
	owner := store.ps[bot]
	byWanda, byAdam, unrecorded := newToken(t, token.TypeSAT), newToken(t, token.TypeSAT), newToken(t, token.TypeSAT)
	wandaPAT := newToken(t, token.TypePAT)
	infos := map[string]token.Info{
		byWanda:    {ID: "t-wanda", Type: token.TypeSAT, Owner: owner, Issuer: token.Issuer{ID: wanda}},
		byAdam:     {ID: "t-adam", Type: token.TypeSAT, Owner: owner, Issuer: token.Issuer{ID: adam}},
		unrecorded: {ID: "t-config", Type: token.TypeSAT, Owner: owner},
		wandaPAT:   {ID: "t-pat", Type: token.TypePAT, Owner: store.ps[wanda], Issuer: token.Issuer{ID: wanda}},
	}
	s := newStage(&fakeTokens{known: infos}, Options{Principals: store})
	external := func(raw string) bool {
		t.Helper()
		res, err := s.Authenticate(req("GET", "/api/v1/auth/whoami", "Authorization", "Bearer "+raw), defaultRules())
		if err != nil {
			t.Fatal(err)
		}
		return res.Principal.External
	}
	want := func(step string, wandas, others bool) {
		t.Helper()
		if got := external(byWanda); got != wandas {
			t.Errorf("%s: the token wanda issued reads external=%v, want %v", step, got, wandas)
		}
		if got := external(wandaPAT); got != wandas {
			t.Errorf("%s: wanda's own token reads external=%v, want %v", step, got, wandas)
		}
		if external(byAdam) != others || external(unrecorded) != others {
			t.Errorf("%s: a token of another issuer or of none changed with wanda", step)
		}
	}

	want("an internal issuer", false, false)
	mark(true)
	want("her own flag", true, false)
	mark(false, partners)
	want("a group that marks its members", true, false)
	mark(false)
	want("unmarked again", false, false)

	t.Run("a user's own token asks nothing more, a token of another issuer one lookup", func(t *testing.T) {
		asked = 0
		external(wandaPAT)
		own := asked
		asked = 0
		external(byWanda)
		if own != 2 || asked != 3 {
			t.Errorf("%d and %d lookups, want 2 (the owner and its groups) and 3 (and the issuer)", own, asked)
		}
	})
	t.Run("an issuer deleted while external, or one the cache no longer knows, reads external for good", func(t *testing.T) {
		gone := newToken(t, token.TypeSAT)
		infos[gone] = token.Info{ID: "t-gone", Type: token.TypeSAT, Owner: owner, Issuer: token.Issuer{WasExternal: true}}
		vanished := newToken(t, token.TypeSAT)
		infos[vanished] = token.Info{ID: "t-vanished", Type: token.TypeSAT, Owner: owner, Issuer: token.Issuer{ID: "user-deleted"}}
		if !external(gone) || !external(vanished) {
			t.Error("a token whose issuer is gone reads internal")
		}
	})
	t.Run("a job's standing, the re-check of a write and the explanation read it as the stage does", func(t *testing.T) {
		mark(true)
		defer mark(false)
		info := infos[byWanda]
		js := NewJobStanding(store, standingTokens{info: info}, nil)
		st, err := js.Standing(ctx, authz.JobSubject{Kind: principal.KindServiceAccount, ID: bot, TokenID: info.ID})
		if err != nil || !st.External {
			t.Errorf("standing external=%v, %v", st.External, err)
		}
		sub, err := js.Reauthenticate(ctx, authz.Subject{Kind: principal.KindServiceAccount, ID: bot, TokenID: info.ID})
		if err != nil || !sub.External || sub.Internal() {
			t.Errorf("re-check external=%v internal=%v, %v", sub.External, sub.Internal(), err)
		}
		who, err := NewExplainResolver(store, nil, explainedTokens{info: info}).Token(ctx, info.ID)
		if err != nil || !who.External {
			t.Errorf("explanation external=%v, %v", who.External, err)
		}
	})
	t.Run("a CI token's bundle names each mapping's writer to the stage, with its status now", func(t *testing.T) {
		mark(true)
		defer mark(false)
		ps, err := ciPrincipals(ctx, store, &claims.Frozen{Contributions: []claims.FrozenMapping{
			{Ref: "ci:gitlab/a", Writer: wanda}, {Ref: "ci:gitlab/b", Writer: adam}, {Ref: "ci:gitlab/c"},
		}})
		if err != nil || len(ps) != 2 || ps[0].ID != wanda || !ps[0].External || ps[1].ID != adam || ps[1].External {
			t.Errorf("read %+v, %v; want wanda external and adam internal", ps, err)
		}
	})
}

// explainedTokens answers the explanation's read of one token.
type explainedTokens struct{ info token.Info }

func (e explainedTokens) Explained(context.Context, string) (token.Info, bool, error) {
	return e.info, false, nil
}
