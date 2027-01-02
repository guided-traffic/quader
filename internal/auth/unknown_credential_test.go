package auth

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
)

// TestR_BAS_9350_TheStageTellsACredentialItDoesNotKnow: only a token in quader's form that the store holds nothing of is unknown, of every
// type a caller holds. One that was issued is not, however it ended, and neither is a registry token, which this installation signed, also
// when the token behind it is gone. Every one of them gets the same 401.
func TestR_BAS_9350_TheStageTellsACredentialItDoesNotKnow(t *testing.T) {
	f := newRegistryFixture(t)
	ended := func(err error) string {
		raw := newToken(t, token.TypeSAT)
		if f.ft.errFor == nil {
			f.ft.errFor = map[string]error{}
		}
		f.ft.errFor[raw] = err
		return raw
	}
	lasting := f.issue(t, false)
	orphan := f.issue(t, false, func(c *registrytoken.Claims) { c.Binding.SecretSHA256 = token.Hash(newToken(t, token.TypePAT)) })
	short := f.issue(t, false, func(c *registrytoken.Claims) { c.ExpiresAt = regNow.Add(time.Second) })
	f.now = regNow.Add(time.Minute)
	const packages, registry = "/api/bastion-check", "/v2/bastion-check"
	for name, c := range map[string]struct {
		path, raw string
		accepted  bool
		unknown   bool
	}{
		"a personal token nobody issued":             {path: packages, raw: newToken(t, token.TypePAT), unknown: true},
		"a service account's token nobody issued":    {path: packages, raw: newToken(t, token.TypeSAT), unknown: true},
		"a job's token nobody issued":                {path: packages, raw: newToken(t, token.TypeCIT), unknown: true},
		"a token that was revoked":                   {path: packages, raw: ended(token.ErrRevoked)},
		"a token that has expired":                   {path: packages, raw: ended(token.ErrExpired)},
		"a token of a disabled owner":                {path: packages, raw: ended(token.ErrOwner)},
		"a token of an owner who was away long":      {path: packages, raw: ended(token.ErrOwnerDormant)},
		"a value that is no token":                   {path: packages, raw: "qdr_pat_nothing"},
		"a Bastion's token":                          {path: packages, raw: newToken(t, token.TypeBST)},
		"a link's secret":                            {path: packages, raw: newToken(t, token.TypeLNK)},
		"a token that is valid":                      {path: packages, raw: f.pat, accepted: true},
		"a registry token that is valid":             {path: registry, raw: lasting, accepted: true},
		"a registry token past its end":              {path: registry, raw: short},
		"a registry token whose token is gone":       {path: registry, raw: orphan},
		"a registry token this installation has not": {path: registry, raw: lasting[:len(lasting)-4] + "AAAA"},
	} {
		told := 0
		r := req(http.MethodGet, c.path, "Authorization", "Bearer "+c.raw)
		_, err := f.stage.Authenticate(r, EndpointRules{Name: "default", Anonymous: true, Unknown: func(*http.Request) { told++ }})
		if (err == nil) != c.accepted || (told == 1) != c.unknown || told > 1 {
			t.Errorf("%s: told %d times, %v; want unknown %v", name, told, err, c.unknown)
		}
	}
}
