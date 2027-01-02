// Package ci is the domain of the GitLab CI OIDC federation (docs/spec/ci-federation.md, beta
// phase 5): CI issuers and their signing keys, identity mappings, the token exchange, the issuance
// records and the revocation of CI tokens.
//
// It holds the domain types (types.go, issuance.go, exchange.go), the service interfaces (services.go), the
// typed answer of a service the replica was built without (stubs.go) and the services: the issuers and keys
// (issuers*.go, keys*.go), the mappings (mappings*.go), the exchange (exchange*.go), the revoker (revoke.go)
// and the issuance records with the retention tasks (issuances.go). See docs/developer/ci-federation.md. The pure parts live in two leaves below it:
//
//   - internal/ci/claims: the condition tree, glob, templates, the grant specification and its
//     rendering, the scope grammar of the exchange and the save-time rules of a mapping.
//   - internal/ci/subject: the validation of a subject token over the steps of R-CI-004.
//   - internal/ci/reason: the reason names of R-CI-008 and the management codes, shared by all.
//
// What a CI token carries to its use, and where the authorization evaluator reads it, is the seam of
// Q-CI-17: [claims.Frozen] is written to api_token.ci_context by the exchange's transaction and
// travels with the token cache entry to authz.Subject.CI; no use-time request queries PostgreSQL for
// it (R-AUTHZ-015).
package ci
