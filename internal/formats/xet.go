package formats

import (
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// XetTokens issues the Xet access token of formats/huggingface.md R-HF-029 (Q-HF-69, ADR-486): a registry token of the kind Xet that
// narrows the credential of the request that asked for it to one package of the request's repository, which hf_xet then sends with its
// CAS requests to the routes that declare [Route.XetToken]. Host.XetTokens returns it.
type XetTokens interface {
	// Issue returns a Xet token for rq's caller on the package pkg of rq.Repo, with pull, or with push when write is set, and its
	// expiry. An anonymous caller gets an anonymous token; a caller authenticated by a Quader token (a PAT, a SAT or a CI token) gets
	// one bound to that token, which ends no later than it. Every other credential (a session, a client certificate, a download
	// grant, a registry token) gets none: 403.
	Issue(rq *Request, pkg string, write bool) (token string, expires time.Time, err error)
}

// NoXetTokens returns the Xet tokens of a host that has not wired them: every request is refused as unavailable.
func NoXetTokens() XetTokens { return noXetTokens{} }

type noXetTokens struct{}

var _ XetTokens = noXetTokens{}

// Issue implements [XetTokens]: 503, the replica issues none.
func (noXetTokens) Issue(*Request, string, bool) (string, time.Time, error) {
	return "", time.Time{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "This replica issues no Xet token.")
}
