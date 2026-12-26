package token

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// Type is a token type, from the prefix (R-AUTH-022). The values match
// caller.TokenType.
type Type string

// The token types and their prefixes.
const (
	TypePAT Type = "pat" // qdr_pat_
	TypeSAT Type = "sat" // qdr_sat_
	TypeCIT Type = "cit" // qdr_cit_
	// TypeBST is the Bastion token (R-BAS-004): issued for a Bastion registration and accepted by the Bastion
	// interface only. Check accepts its syntax, so a scanner and the interface see one format; Service.Check
	// refuses it as unknown, before any database lookup, on every other route (R-BAS-005).
	TypeBST Type = "bst" // qdr_bst_
	// TypeLNK is the secret of a link to one stored file (storage.md R-STOR-112): it travels in the path of
	// /files/-/<link>/<name>, from which the authentication stage reads it, and nowhere else. Check accepts its syntax, so a
	// scanner and a Bastion see one format; Service.Check refuses it as unknown, before any database lookup, in a header.
	TypeLNK Type = "lnk" // qdr_lnk_
	// TypeOLK is an Ollama key (R-AUTH-049): the public key of an Ollama server that a user registered, which authenticates
	// Ollama's signed request of the registry's token service (R-AUTH-050) and nothing else. It has no secret and no prefix, so
	// Check never yields it; a registry token issued for it names it by the SHA-256 of the key's wire blob, which
	// [Service.CheckSecretHash] looks up like a token's hash.
	TypeOLK Type = principal.TokenTypeOLK
)

// Key is what an Ollama key's row holds of the server's public key (R-AUTH-049, Q-AUTH-681): the SHA-256 of its wire blob as the
// secret's hash, its fingerprint as the hint, and the line the user pasted.
type Key struct {
	Hash        [32]byte
	Fingerprint string
	Line        string
}

// Info is what a successful validation yields: the token row's facts and the
// active owner. It holds no secret, no hash and no token value.
type Info struct {
	ID    string
	Type  Type
	Scope Scope
	// Owner is the owner principal, checked active by the validator.
	Owner     principal.Principal
	ExpiresAt *time.Time
	// CI is the frozen use-time bundle of a CI token (type cit), read from api_token.ci_context into
	// the cache entry: the inline grants, groups, mappings and the project identity the
	// evaluator needs (R-AUTHZ-014, Q-CI-17). Nil for a PAT or SAT.
	CI *claims.Frozen
	// TechnicalTokenID is the technical token a service-account token is a secret of (R-AUTH-045), read with the row into
	// the cache entry; empty for every other type.
	TechnicalTokenID string
	// Issuer is the user the token reads its status by besides its owner (authorization.md Q-AUTHZ-430): a token reads as external
	// while its issuer is external. Read with the row into the cache entry.
	Issuer Issuer
}

// Rejection reasons the validator reports (R-AUTH-023 step 3); the stage maps
// every one to 401 invalid_token. The distinction exists for audit only.
var (
	ErrMalformed = errors.New("token: malformed")
	ErrUnknown   = errors.New("token: unknown")
	ErrRevoked   = errors.New("token: revoked")
	ErrExpired   = errors.New("token: expired")
	ErrOwner     = errors.New("token: owner not active")
	// ErrNotBound is the refusal of [Service.CheckID] for a grant that names the token and is not bound to its secret (R-EP-021).
	ErrNotBound = errors.New("token: the grant is not bound to the token's secret")
	// ErrOwnerDormant is ErrOwner for a user disabled for dormancy (R-AUTH-021): one sign-in re-enables it.
	ErrOwnerDormant = fmt.Errorf("%w: dormant", ErrOwner)
)

// Validator resolves a presented token (R-AUTH-023). The implementation checks
// the syntax without database access, the replica's cache, the failed-credential
// throttle, then the database.
type Validator interface {
	// Validate returns the token's facts, or one of the Err values above.
	Validate(ctx context.Context, raw string) (Info, error)
}
