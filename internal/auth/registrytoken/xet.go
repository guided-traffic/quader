package registrytoken

import (
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
)

// Xet tokens (formats/huggingface.md R-HF-029, Q-HF-69, ADR-486): the access token a Hugging Face client's hf_xet sends with its CAS
// requests, a registry token of the kind Xet. It has the form, the keys and the checks of every registry token and narrows the Quader
// token of the request that asked for it (or stands for the anonymous caller); its grant is one entry, the repository and the model with
// pull (a read) or push (an upload), and its readable claim x marks the kind. It lives [XetLifetime], never past the token it narrows.
// The authentication stage accepts it on a route that declares formats.Route.XetToken and nowhere else, and refuses it below /v2/; on
// such a route it accepts no other registry token.

// XetLifetime is the life of a Xet token (Q-HF-69): hf_xet asks a new one before it ends.
const XetLifetime = 900 * time.Second

// XetAccess is what a Xet token grants on its model: pull for the reads of R-HF-034, push for the upload of R-HF-030.
type XetAccess uint8

// The two accesses.
const (
	XetRead XetAccess = iota + 1
	XetWrite
)

// ErrXetAccess is the refusal of [Signer.IssueXet] for an access that is neither read nor write.
var ErrXetAccess = errors.New("registrytoken: a Xet token reads or writes")

// XetRequest is what a Xet token is issued for: the caller as the stage authenticated it, the endpoint, the repository and the model,
// the access, and the expiry of the Quader token it narrows (nil for one that does not expire).
type XetRequest struct {
	Anonymous     bool
	PrincipalKind string
	PrincipalID   string
	Binding       Binding
	Endpoint      string
	Repo          qname.Repo
	Model         string
	Access        XetAccess
	// NarrowedExpiresAt bounds the token: it never outlives the Quader token it narrows.
	NarrowedExpiresAt *time.Time
}

// IssueXet signs a Xet token (R-HF-029) issued at now: [XetLifetime], cut at the expiry of the Quader token it narrows. A Quader token
// that expires within the second gets none (ErrLifetime), as a registry token of the token service.
func (s *Signer) IssueXet(x XetRequest, now time.Time) (string, time.Time, error) {
	var actions Actions
	switch x.Access {
	case XetRead:
		actions = Pull
	case XetWrite:
		actions = Push
	default:
		return "", time.Time{}, ErrXetAccess
	}
	iat := now.Truncate(time.Second)
	exp := iat.Add(XetLifetime)
	if e := x.NarrowedExpiresAt; e != nil && e.Before(exp) {
		exp = e.Truncate(time.Second)
	}
	if !exp.After(iat) {
		return "", time.Time{}, fmt.Errorf("%w: the Quader token expires within the second", ErrLifetime)
	}
	c := Claims{
		Anonymous: x.Anonymous, Endpoint: x.Endpoint, IssuedAt: iat, ExpiresAt: exp, Xet: true,
		Grant: Grant{Entries: []Entry{{Repo: x.Repo, Name: x.Model, Actions: actions}}},
	}
	if !x.Anonymous {
		c.PrincipalKind, c.PrincipalID, c.Binding = x.PrincipalKind, x.PrincipalID, x.Binding
	}
	tok, err := s.Issue(c)
	if err != nil {
		return "", time.Time{}, err
	}
	return tok, exp, nil
}

// checkXet holds the rule both sides apply to a Xet token beyond those of every client's token: no system subject, no catalog,
// exactly one grant entry with pull or push alone, and pull alone for an anonymous one (an upload always has a writer, R-HF-030).
func (c Claims) checkXet() error {
	switch {
	case c.System != "":
		return fmt.Errorf("%w: a Xet token names no system subject", ErrMalformed)
	case c.Grant.Catalog:
		return fmt.Errorf("%w: a Xet token has no catalog", ErrMalformed)
	case len(c.Grant.Entries) != 1:
		return fmt.Errorf("%w: a Xet token has one grant entry", ErrMalformed)
	}
	switch a := c.Grant.Entries[0].Actions; {
	case a != Pull && a != Push:
		return fmt.Errorf("%w: a Xet token pulls or pushes", ErrMalformed)
	case c.Anonymous && a != Pull:
		return fmt.Errorf("%w: an anonymous Xet token pulls alone", ErrMalformed)
	}
	return nil
}
