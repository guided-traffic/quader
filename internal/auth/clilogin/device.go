package clilogin

import (
	"context"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The errors of the device grant, the error codes of RFC 8628 §3.5 and RFC 6749 §5.2.
const (
	ErrAuthorizationPending = "authorization_pending"
	ErrSlowDown             = "slow_down"
	ErrAccessDenied         = "access_denied"
	ErrExpiredToken         = "expired_token"
	ErrInvalidGrant         = "invalid_grant"
	ErrInvalidRequest       = "invalid_request"
	ErrInvalidScope         = "invalid_scope"
)

// OAuthError is a refusal of the device grant in the shape of RFC 6749 §5.2: the code and a sentence that names no secret.
type OAuthError struct {
	Code        string
	Description string
}

func (e *OAuthError) Error() string { return e.Code + ": " + e.Description }

// DeviceStart is the device authorization request of RFC 8628 §3.1 (R-AUTH-036).
type DeviceStart struct {
	// ClientID is the tool's name, free text the approval page shows.
	ClientID string
	// Scope is the scope the tool asks for (R-AUTH-024), empty for the approver's rights.
	Scope []byte
	// SelfRotatable asks for a token that may rotate itself (R-AUTH-030); the approver may decline it.
	SelfRotatable bool
	// UIBaseURL is the origin of the web interface for the request (httpserver.RequestInfo.UIBaseURL, endpoints.md Q-EP-111): the
	// verification page opens there.
	UIBaseURL string
	Addr      netip.Addr
	UserAgent string
}

// DeviceGrant is the device authorization response of RFC 8628 §3.2. DeviceCode is the poll secret, which exists nowhere else.
type DeviceGrant struct {
	DeviceCode              string
	UserCode                string
	VerificationURI         string
	VerificationURIComplete string
	ExpiresIn               int64
	Interval                int64
}

// AuthorizeDevice creates the pending login of a device (RFC 8628 §3.1, R-AUTH-036). A refusal is an [OAuthError]
// (invalid_request, invalid_scope); any other error is the server's.
func (s *Service) AuthorizeDevice(ctx context.Context, in DeviceStart) (DeviceGrant, error) {
	name := strings.TrimSpace(in.ClientID)
	if name == "" || len(name) > maxClientName || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return DeviceGrant{}, &OAuthError{
			Code:        ErrInvalidRequest,
			Description: "client_id names the tool: 1 to 256 characters of UTF-8 without control characters",
		}
	}
	var sc []byte
	if len(in.Scope) > 0 {
		parsed, err := scope.Parse(in.Scope, s.o.Scope)
		if err != nil {
			return DeviceGrant{}, &OAuthError{Code: ErrInvalidScope, Description: "scope is a token scope of R-AUTH-024 as JSON: " + errDetail(err)}
		}
		sc = parsed.Marshal()
	}
	base, err := httpsBase(in.UIBaseURL)
	if err != nil {
		return DeviceGrant{}, err
	}
	if err := s.admitStart(ctx, in.Addr); err != nil {
		return DeviceGrant{}, err
	}
	pub, poll := randomSecret(16), randomSecret(32)
	code, err := s.insert(ctx, row{
		publicID: pub, pollSecret: poll, kind: KindDevice, client: name, addr: in.Addr, userAgent: in.UserAgent,
		scope: sc, selfRotatable: in.SelfRotatable, userCode: true,
	})
	if err != nil {
		return DeviceGrant{}, err
	}
	s.m.logins.WithLabelValues(KindDevice, "started").Inc()
	shown := FormatUserCode(code)
	return DeviceGrant{
		DeviceCode: poll, UserCode: shown, VerificationURI: qname.Page(base, "device"), VerificationURIComplete: qname.Page(base, "device?code="+shown),
		ExpiresIn: int64(s.o.Config.TTL / time.Second), Interval: int64(Interval / time.Second),
	}, nil
}

// DeviceToken is the token response of RFC 8628 §3.5: a personal access token, never a refresh token (Q-AUTH-3).
type DeviceToken struct {
	AccessToken string
	ExpiresIn   int64
}

// PollDevice is one device access token request (RFC 8628 §3.4, R-AUTH-036). The poll reads and sets the row's last poll in one
// statement under its lock, so a poll that follows the previous one by less than [Interval] answers slow_down on whichever replica
// it arrives, and an approved login is consumed in the transaction that mints its token. A refusal is an [OAuthError]; any other
// error is the server's.
func (s *Service) PollDevice(ctx context.Context, deviceCode string, src audit.Source) (DeviceToken, error) {
	if deviceCode == "" || len(deviceCode) > 64 {
		return DeviceToken{}, &OAuthError{Code: ErrInvalidGrant, Description: "the device code is not one this installation issued"}
	}
	var out DeviceToken
	var refusal *OAuthError
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out, refusal = DeviceToken{}, nil
		rows, err := principal.Queries(tx).CLILoginDevicePoll(ctx, hashOf(deviceCode))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the device code is unknown, or its token was collected already"}
			return nil
		}
		r := rows[0]
		if rf, refused := deviceRefusal(r); refused {
			refusal = &rf
			return nil
		}
		created, ok, err := s.mint(ctx, tx, mintSpec{
			id: r.ID, kind: KindDevice, decidedBy: r.DecidedBy, scope: scopeBytes(r.TokenScope), ttlSecs: r.TokenTtlSecs,
			selfRotatable: r.TokenSelfRotatable, source: src,
		})
		if err != nil {
			return err
		}
		if !ok {
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the token of this device code was collected already"}
			return nil
		}
		out.AccessToken = created.Secret
		if exp := created.Record.ExpiresAt; exp != nil {
			out.ExpiresIn = max(int64(exp.Sub(s.o.Now())/time.Second), 0)
		}
		return nil
	})
	if err != nil {
		return DeviceToken{}, principal.DBErr("clilogin.device", err)
	}
	if refusal != nil {
		return DeviceToken{}, refusal
	}
	return out, nil
}

// deviceRefusal is the answer of a poll whose login holds no token to hand out; refused is false for an approved one.
func deviceRefusal(r q.CLILoginDevicePollRow) (rf OAuthError, refused bool) {
	switch {
	case r.Expired:
		return OAuthError{Code: ErrExpiredToken, Description: "the login expired: start it again"}, true
	case r.Status == StatusConsumed:
		return OAuthError{Code: ErrInvalidGrant, Description: "the token of this device code was collected already"}, true
	case r.Status == StatusDenied:
		return OAuthError{Code: ErrAccessDenied, Description: "the login was denied in the browser"}, true
	case r.Status == StatusPending && SlowDown(r.SinceMs):
		return OAuthError{Code: ErrSlowDown, Description: "polls of one device code follow each other by the interval at least"}, true
	case r.Status == StatusPending:
		return OAuthError{Code: ErrAuthorizationPending, Description: "the login waits for its approval in the browser"}, true
	}
	return OAuthError{}, false
}

// SlowDown decides the pace of R-AUTH-036: a poll that follows the previous poll of its device code by less than [Interval] is too
// fast; sinceMs is -1 for the first poll.
func SlowDown(sinceMs int64) bool {
	return sinceMs >= 0 && sinceMs < Interval.Milliseconds()
}

// errDetail is the detail of an error of this repository's kind, or its text.
func errDetail(err error) string {
	if e, ok := errsAs(err); ok {
		return e
	}
	return err.Error()
}
