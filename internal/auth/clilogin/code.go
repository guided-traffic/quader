package clilogin

import (
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// Terraform's login (identity-and-authentication.md R-AUTH-036, "Terraform's login"; formats/terraform.md R-TF-002, R-TF-009):
// `terraform login` and `tofu login` read the service login.v1 of a host's discovery document, open its authorization endpoint in the
// browser with a PKCE challenge (RFC 7636, S256) and a loopback redirect, wait on that loopback for the code, and exchange the code
// with the verifier at the token endpoint (both clients' command/login.go). The approval in between is the approval page every
// command-line login shares.

// The client and the loopback ports login.v1 announces (Q-TF-91). Both clients take the client ID from the document and pick a free port
// of the range for their loopback listener; HCP Terraform announces the same values.
const (
	TerraformClient  = "terraform-cli"
	TerraformPortMin = 10000
	TerraformPortMax = 10010
)

// The paths of the two endpoints login.v1 announces, on the host the client asked (Q-API-566).
const (
	CodeAuthorizePath = "/api/v1/auth/code/authorize"
	CodeTokenPath     = "/api/v1/auth/code/token" //nolint:gosec // a path of the API, not a credential
)

// The errors of the authorization code grant beyond the device grant's, the error codes of RFC 6749 §4.1.2.1 and §5.2.
const (
	ErrUnsupportedResponseType = "unsupported_response_type"
	ErrUnauthorizedClient      = "unauthorized_client"
	ErrInvalidClient           = "invalid_client"
	ErrUnsupportedGrantType    = "unsupported_grant_type"
)

// codeGrantType is the grant_type of RFC 6749 §4.1.3.
const codeGrantType = "authorization_code"

// maxState bounds the state a client sends; the redirect echoes it.
const maxState = 512

// TerraformScope is the scope of a Terraform login's token (Q-AUTH-688): read on every Terraform repository the person reads, which is
// everything the two clients do with a registry's token, on any host they log in to, the members of a virtual repository included.
func TerraformScope() []byte {
	return scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"@any:terraform"}, Actions: []string{"read"}}}}.Marshal()
}

// CodeStart is the authorization request of RFC 6749 §4.1.1 with PKCE, as terraform login opens it in the browser.
type CodeStart struct {
	ResponseType, ClientID, RedirectURI, State, CodeChallenge, ChallengeMethod string
	// Host is the host the client logs in to, as the approval page names it: the host and port of the request's base URL.
	Host string
	// BaseURL is the base URL of the request's endpoint. The approval page opens on Options.UIBaseURL, where the person's session
	// lives, and on this one only where that is empty (Q-AUTH-690).
	BaseURL string
	// UIBaseURL is the web interface's origin a further endpoint names (endpoints.md Q-EP-112); empty uses Options.UIBaseURL.
	UIBaseURL string
	Addr      netip.Addr
	UserAgent string
}

// StartCode creates the pending login of an authorization request and returns the approval page the browser is sent to. A refusal is an
// [OAuthError] (invalid_request, unauthorized_client, unsupported_response_type), which is shown in the browser and never sent to the
// loopback (Q-AUTH-689); any other error is the server's.
func (s *Service) StartCode(ctx context.Context, in CodeStart) (string, error) {
	if rf := checkCodeStart(in); rf != nil {
		return "", rf
	}
	ui := cmp.Or(in.UIBaseURL, s.o.UIBaseURL, in.BaseURL)
	base, err := httpsBase(ui)
	if err != nil {
		return "", err
	}
	if err := s.admitStart(ctx, in.Addr); err != nil {
		return "", err
	}
	// The poll secret of the row is a random value no one learns: the approval replaces its hash with the code's (Q-AUTH-689).
	pub := randomSecret(16)
	if _, err := s.insert(ctx, row{
		publicID: pub, pollSecret: randomSecret(32), kind: KindTerraform, client: TerraformClient, addr: in.Addr, userAgent: in.UserAgent,
		scope: TerraformScope(), redirectURI: in.RedirectURI, codeChallenge: in.CodeChallenge, state: in.State, host: in.Host,
	}); err != nil {
		return "", err
	}
	s.m.logins.WithLabelValues(KindTerraform, "started").Inc()
	return qname.Page(base, "cli-login/"+pub), nil
}

// checkCodeStart refuses an authorization request the login does not take (Q-AUTH-690).
func checkCodeStart(in CodeStart) *OAuthError {
	switch {
	case in.ResponseType != "code":
		return &OAuthError{Code: ErrUnsupportedResponseType, Description: "response_type is code"}
	case in.ClientID != TerraformClient:
		return &OAuthError{Code: ErrUnauthorizedClient, Description: "client_id is " + TerraformClient + ", the client login.v1 announces"}
	}
	if rf := CheckRedirect(in.RedirectURI); rf != nil {
		return rf
	}
	switch {
	case in.ChallengeMethod != "S256":
		return &OAuthError{Code: ErrInvalidRequest, Description: "PKCE with code_challenge_method S256 is required (RFC 7636)"}
	case !validChallenge(in.CodeChallenge):
		return &OAuthError{Code: ErrInvalidRequest, Description: "code_challenge is the base64url SHA-256 of the verifier: 43 characters"}
	case in.State == "" || len(in.State) > maxState || !printableASCII(in.State):
		return &OAuthError{Code: ErrInvalidRequest, Description: "state is 1 to 512 printable ASCII characters"}
	}
	return nil
}

// CheckRedirect accepts the loopback redirect both clients send (Q-AUTH-690): http, the host localhost, 127.0.0.1 or [::1], a port of the
// announced range and the path /login, nothing else. Any other address could carry the code away from the machine that started the
// login.
func CheckRedirect(raw string) *OAuthError {
	refuse := &OAuthError{
		Code: ErrInvalidRequest,
		Description: "redirect_uri is http://localhost:<port>/login with a port from " + strconv.Itoa(TerraformPortMin) + " to " +
			strconv.Itoa(TerraformPortMax),
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		strings.Contains(raw, "#") || u.EscapedPath() != "/login" {
		return refuse
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
	default:
		return refuse
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < TerraformPortMin || port > TerraformPortMax {
		return refuse
	}
	return nil
}

// validChallenge reports whether a challenge is an S256 digest in base64url without padding: 43 characters that decode to 32 bytes.
func validChallenge(c string) bool {
	b, err := base64.RawURLEncoding.DecodeString(c)
	return len(c) == 43 && err == nil && len(b) == sha256.Size
}

// validVerifier reports whether a verifier has the form of RFC 7636 §4.1: 43 to 128 unreserved characters.
func validVerifier(v string) bool {
	if len(v) < 43 || len(v) > 128 {
		return false
	}
	for _, c := range []byte(v) {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '.', c == '_', c == '~':
		default:
			return false
		}
	}
	return true
}

// VerifierMatches is the S256 check of RFC 7636 §4.6: the base64url SHA-256 of the verifier equals the challenge, compared in constant
// time.
func VerifierMatches(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

func printableASCII(s string) bool {
	for _, c := range []byte(s) {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// redirectWithCode is the loopback address the approval sends the browser to: the client's redirect with the code and its state.
func redirectWithCode(redirect, code, state string) string {
	return redirect + "?" + url.Values{"code": {code}, "state": {state}}.Encode()
}

// CodeExchange is the access token request of RFC 6749 §4.1.3 with the verifier of RFC 7636 §4.5.
type CodeExchange struct {
	GrantType, Code, ClientID, RedirectURI, Verifier string
}

// ExchangeCode exchanges the code of an approved Terraform login for its token, once (Q-AUTH-689). The row is locked by the code's hash;
// a wrong verifier or redirect ends the login in the same transaction, so a code someone intercepted is spent by a failed try and
// yields nothing, and a second exchange finds no code. A refusal is an [OAuthError]; any other error is the server's.
func (s *Service) ExchangeCode(ctx context.Context, in CodeExchange, src audit.Source) (DeviceToken, error) {
	switch {
	case in.GrantType != codeGrantType:
		return DeviceToken{}, &OAuthError{Code: ErrUnsupportedGrantType, Description: "grant_type is " + codeGrantType}
	case in.ClientID != TerraformClient:
		return DeviceToken{}, &OAuthError{Code: ErrInvalidClient, Description: "client_id is " + TerraformClient}
	case in.Code == "" || len(in.Code) > 64:
		return DeviceToken{}, &OAuthError{Code: ErrInvalidGrant, Description: "the code is not one this installation issued"}
	case !validVerifier(in.Verifier):
		return DeviceToken{}, &OAuthError{Code: ErrInvalidRequest, Description: "code_verifier is 43 to 128 unreserved characters (RFC 7636)"}
	}
	var out DeviceToken
	var refusal *OAuthError
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		out, refusal = DeviceToken{}, nil
		qs := principal.Queries(tx)
		rows, err := qs.CLILoginLockByCode(ctx, hashOf(in.Code))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the code is unknown, or it was exchanged already"}
			return nil
		}
		r := rows[0]
		switch {
		case r.Expired:
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the code expired: run the login again"}
			return nil
		case r.Status != StatusApproved:
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the code was exchanged already"}
			return nil
		case in.RedirectURI != r.RedirectUri || !VerifierMatches(in.Verifier, r.CodeChallenge):
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the verifier or the redirect does not match the authorization request; the code is spent"}
			if err := qs.CLILoginEnd(ctx, r.ID); err != nil {
				return err
			}
			return s.o.Audit.RecordTx(ctx, tx, audit.Event{
				Type: audit.EventCLILoginPollRefused, Outcome: audit.Warning, Reason: "code_verifier", Actor: audit.Actor{Kind: "anonymous"},
				Source: src, Subject: audit.Subject{Kind: "cli_login", ID: r.ID}, Details: mustJSON(map[string]any{"refusedAddress": src.ClientAddr}),
			})
		}
		created, ok, err := s.mint(ctx, tx, mintSpec{
			id: r.ID, kind: KindTerraform, decidedBy: r.DecidedBy, scope: scopeBytes(r.TokenScope), ttlSecs: r.TokenTtlSecs,
			selfRotatable: r.TokenSelfRotatable, source: src,
		})
		if err != nil {
			return err
		}
		if !ok {
			refusal = &OAuthError{Code: ErrInvalidGrant, Description: "the code was exchanged already"}
			return nil
		}
		out.AccessToken = created.Secret
		if exp := created.Record.ExpiresAt; exp != nil {
			out.ExpiresIn = max(int64(exp.Sub(s.o.Now())/time.Second), 0)
		}
		return nil
	})
	if err != nil {
		return DeviceToken{}, principal.DBErr("clilogin.code", err)
	}
	if refusal != nil {
		return DeviceToken{}, refusal
	}
	return out, nil
}
