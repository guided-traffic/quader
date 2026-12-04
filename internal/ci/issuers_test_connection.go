package ci

import (
	"context"
)

// Test checks an issuer that is not saved yet (R-CI-002, `POST /api/v1/ci/issuers:test`): the rules of a create, then
// the discovery document and the key set fetched as a create with validate fetches them, outside any transaction and
// with the issuer's own trust and proxy settings. It stores, counts and records nothing (CLAUDE.md: a remote is tested
// where it is entered). A failure is the 422 of a create, with its code (discovery_unreachable, issuer_mismatch,
// no_usable_keys, algorithms_not_offered).
func (s *Service) Test(ctx context.Context, in IssuerInput) (KeyStatus, error) {
	is, fields := buildIssuer(in, s.limits())
	if err := validationError(fields); err != nil {
		return KeyStatus{}, err
	}
	res, err := s.fetcher.fetch(ctx, is)
	if err != nil {
		return KeyStatus{}, fetchFailure(ctx, err)
	}
	at := res.FetchedAt.UTC()
	return KeyStatus{Issuer: is.Name, JWKSURI: res.JWKSURI, Keys: res.Set.Infos, FetchedAt: &at}, nil
}
