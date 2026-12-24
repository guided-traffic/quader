package principal

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// claimPendingLink completes the pending link of the provider that the user of the login's name holds, when the login may claim
// it (R-AUTH-007 "Pending link", Q-AUTH-667), and returns that user's ID; "" when there is none or the login may not claim it,
// and also when a concurrent login completed it first. unclaimable reports a link the login may not claim: the sign-in then fails
// with pending_link_unverified, not username_taken, so the person the account waits for learns what to do (Q-AUTH-671).
func claimPendingLink(ctx context.Context, qs *q.Queries, c LoginClaims) (id string, unclaimable bool, err error) {
	rows, err := qs.IdentityPendingLinkByName(ctx, q.IdentityPendingLinkByNameParams{
		ProviderID: c.Provider, Username: c.Username, SkipScim: c.SCIMByClaim,
	})
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	if !pendingClaimable(c, rows[0].Email) {
		return "", true, nil
	}
	claimed, err := qs.IdentityClaimPendingLink(ctx, q.IdentityClaimPendingLinkParams{ID: rows[0].ID, Subject: c.Subject, Issuer: c.Issuer})
	return first(claimed), false, err
}

// pendingClaimable says whether a first login may complete a pending link whose user stores the address stored. At a private
// issuer the provider's administrators assign the names, so the name suffices. At a public issuer anyone chooses a name, so the
// login must carry email_verified true and an address equal to the stored one: a stranger needs the mailbox (Q-AUTH-667). The
// administrator who knows the subject links it at the creation instead, and no pending link is left to claim.
func pendingClaimable(c LoginClaims, stored string) bool {
	if !c.PublicIssuer {
		return true
	}
	return c.EmailVerified && SameAddress(stored, c.Email)
}

// SameAddress says whether two e-mail addresses name one mailbox: equal local parts and domains equal but for the case of their
// ASCII letters, the case rule of DNS. Every other character of a domain is compared as written (Q-AUTH-900): a Unicode case fold
// joins letters that belong to two different domains, such as the two forms of the small sigma. A local part may be case-sensitive
// (RFC 5321 §2.4), so it is compared exactly. An empty address or one without a local part or a domain equals nothing.
func SameAddress(a, b string) bool {
	al, ad, ok := splitAddress(a)
	if !ok {
		return false
	}
	bl, bd, ok := splitAddress(b)
	return ok && al == bl && lowerASCII(ad) == lowerASCII(bd)
}

// lowerASCII lowers the letters A to Z and leaves every other byte.
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func splitAddress(s string) (local, domain string, ok bool) {
	at := strings.LastIndexByte(s, '@')
	if at <= 0 || at == len(s)-1 {
		return "", "", false
	}
	return s[:at], s[at+1:], true
}
