package authz

import (
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// The token of a public CI issuer is not internal (R-AUTHZ-030, Q-AUTHZ-268 as the owner changed it on 2026-12-10): it reads what is
// public and what its mappings grant, never a repository by the level internal. A private issuer's token reads internal as before.
// The explanation says why the level skips. The fixture is derivedFixture: npm-inside is internal, npm-public public, and the
// mapping's inline grant reads npm-loose; a second mapping grants npm-inside itself. Unit tier, milliseconds, no data beyond the
// snapshot.
func TestR_AUTHZ_030_TheTokenOfAPublicCIIssuerReadsOnlyWhatIsPublicAndWhatItsMappingsGrant(t *testing.T) {
	e := newTestEngine(t, derivedFixture(), nil)
	idx, err := e.Begin(t.Context(), aliceSub)
	if err != nil {
		t.Fatal(err)
	}
	loose := systemTier("gitlab-com/a", nil, inline([]string{"it/npm-loose"}, nil, claims.OwnershipNone, claims.Read))
	inside := systemTier("gitlab-com/b", nil, inline([]string{"it/npm-inside"}, nil, claims.OwnershipNone, claims.Read))
	token := func(public bool, ms ...claims.FrozenMapping) Subject {
		f := frozenOf("101", ms...)
		f.PublicIssuer = public
		return ciSubject(f)
	}
	for _, c := range []struct {
		name             string
		sub              Subject
		granted          string
		internal, inside bool
	}{
		{"a private issuer's token reads internal without a grant", token(false, loose), "npm-loose", true, true},
		{"a public issuer's token does not", token(true, loose), "npm-loose", false, false},
		{"a public issuer's token reads internal once its mapping grants it", token(true, inside), "npm-inside", false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			internal, in := c.sub.Internal(), ciAllows(e, idx, c.sub, npmRead("npm-inside", "x"))
			granted, public := ciAllows(e, idx, c.sub, npmRead(c.granted, "x")), ciAllows(e, idx, c.sub, npmRead("npm-public", "x"))
			if internal != c.internal || in != c.inside || !granted || !public {
				t.Errorf("internal %v, npm-inside %v, the grant %v, npm-public %v; want %v, %v, true, true", internal, in, granted, public, c.internal, c.inside)
			}
		})
	}
	t.Run("the explanation names the public issuer", func(t *testing.T) {
		const want = "The level internal reads for internal subjects only, and the token of a public CI issuer is not one."
		if got := levelSkipped(LevelInternal, token(true, loose)); got != want {
			t.Errorf("levelSkipped = %q", got)
		}
		if got := e.subjectOn(idx, token(true, loose), nil); got.Internal {
			t.Error("the explanation's subject of a public issuer's token is internal")
		}
	})
}
