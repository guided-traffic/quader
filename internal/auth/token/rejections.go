package token

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/meta"
)

const (
	rejectionCacheName = "auth_token_rejections" //nolint:gosec // G101: a cache name, not a credential
	// maxRejections bounds the memory of rejections; the entry unused longest goes first.
	maxRejections = 4096
	// rejectionWindow is how long a rejection answers for its token: the window of the failed-credential limiter (R-AUTH-038), so a
	// token counts once in it.
	rejectionWindow = time.Minute
)

// lookupKey names a lookup: the hash of the secret and the type the caller presents it as, which must equal the row's.
type lookupKey struct {
	hash [32]byte
	typ  Type
}

// rejected is an entry of the memory of rejections: [ErrUnknown], [ErrRevoked] or [ErrExpired].
type rejected struct{ err error }

// errNotRejected ends the fill of the memory for a lookup that accepted the token: no acceptance is ever stored there.
var errNotRejected = errors.New("token: not rejected")

// newRejections registers the memory of rejections (R-AUTH-038): the tokens a lookup found unknown, revoked or expired, with that
// error. It follows the area auth, since a key registered or a declared token stored makes a rejected hash valid.
func newRejections(o ServiceOptions, areas []string) *cache.Cache[lookupKey, rejected] {
	return cache.Register(o.Cache, rejectionCacheName, cache.Options[lookupKey, rejected]{
		MaxEntries: maxRejections,
		SafetyTTL:  rejectionWindow,
		Areas:      areas,
		OnChange:   forgetRejections,
		Now:        o.Now,
	})
}

// forgetRejections ends the rejections of the tokens a change names. No other change of the area makes a rejected token valid; a
// payload that is not understood, or that names everything, ends them all.
func forgetRejections(c *cache.Cache[lookupKey, rejected], _ string, _ int, payload json.RawMessage) {
	ch, ok := principal.Decode(payload)
	if !ok {
		c.Flush(cache.ReasonChange)
		return
	}
	switch ch.Kind {
	case principal.ChangeToken:
		for _, ref := range ch.Tokens {
			b, err := hex.DecodeString(ref.Hash)
			if err != nil || len(b) != 32 {
				c.Flush(cache.ReasonChange)
				return
			}
			for _, typ := range []Type{TypePAT, TypeSAT, TypeCIT, TypeOLK, TypeBST} {
				c.Invalidate(lookupKey{hash: [32]byte(b), typ: typ})
			}
		}
	case principal.ChangePrincipal, principal.ChangeMembership, principal.ChangeGroup, principal.ChangeSettings, principal.ChangeSession:
	default: // all, and kinds this build does not know
		c.Flush(cache.ReasonChange)
	}
}

// notifyValid tells every replica, with the commit of tx, that a secret somebody else made is a token from now on: an Ollama key, or a
// token the configuration declares. Its holder may have presented it before, and that rejection must not outlive the registration.
func (s *Service) notifyValid(tx meta.Tx, id string, hash [32]byte) error {
	return principal.NotifyTokens(s.o.Notifier, tx, principal.TokenRef{ID: id, Hash: hex.EncodeToString(hash[:])})
}

// lookup reads the token with load for every concurrent caller of the key together, and remembers a rejection. The lookup that rejects
// counts on the throttle of the request that started it and records token.rejected, whether or not that request still waits; the
// callers that shared it and those the memory answers count nothing (R-AUTH-038). With the gate open an acceptance is cached under the
// fill rule; with it closed none is read from the cache nor stored (R-AUTH-023).
func (s *Service) lookup(ctx context.Context, k lookupKey, req Request, gateOpen bool, load func(context.Context) (cachedToken, error)) (cachedToken, error) {
	flights := &s.flights
	if gateOpen {
		flights = &s.openFlights
	}
	return flights.Do(ctx, k, s.o.Gate.Bound, func(ctx context.Context) (cachedToken, error) {
		var ct cachedToken
		r, err := s.rejections.Load(ctx, k, func(ctx context.Context) (rejected, error) {
			var err error
			if gateOpen {
				ct, err = s.tokens.Load(ctx, k.hash, load)
			} else {
				ct, err = load(ctx)
			}
			switch {
			case err == nil:
				return rejected{}, errNotRejected
			case !isRejection(err):
				return rejected{}, err
			}
			if _, again := s.rejections.Get(k); !again { // a lookup slower than the bound has a second one beside it
				s.countRejection(ctx, req)
			}
			var rej *rejection
			if errors.As(err, &rej) {
				if rej.due {
					s.logRejection(ctx, rej, req.Source)
				}
				err = rej.err
			}
			return rejected{err: err}, nil
		})
		switch {
		case errors.Is(err, errNotRejected):
			return ct, nil
		case err != nil:
			return cachedToken{}, err
		case r.err == nil: // an entry without a rejection, which nothing writes, is never an acceptance
			return cachedToken{}, ErrUnknown
		}
		return cachedToken{}, r.err
	})
}

// isRejection reports whether a lookup's error is a rejection of the token itself; a disabled owner and a store that did not answer
// are none.
func isRejection(err error) bool {
	return errors.Is(err, ErrUnknown) || errors.Is(err, ErrRevoked) || errors.Is(err, ErrExpired)
}

func (s *Service) countRejection(ctx context.Context, req Request) {
	if req.Throttle != nil {
		req.Throttle.Count(ctx)
	}
}
