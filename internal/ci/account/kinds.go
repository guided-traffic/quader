package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/config"
)

// What Quader calls at a provider, per kind (R-CI-037, R-AUTH-047). The shapes are the providers' documented ones, trimmed to the
// fields read here; test/cistub serves the same shapes. The scopes are fixed per kind: GitHub's are the App's own permissions
// (Metadata, Contents and Actions read), GitLab's is read_api, Bitbucket's are the consumer's read scopes, Forgejo's those of the
// token the user pasted.

// maxAnswer bounds an answer of a provider that Quader reads.
const maxAnswer = 64 << 10

// tokenAnswer is the token endpoint's answer. A refresh token the provider sends is never decoded: the struct has no field for it,
// so it exists in the answer's bytes only, which are dropped (R-AUTH-047).
type tokenAnswer struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
	Error       string `json:"error"`
}

// identity is who the token belongs to at the provider.
type identity struct {
	ID    string
	Login string
}

// kind is the behaviour of a provider kind.
type kind struct {
	// pkce: the authorization request carries an S256 challenge.
	pkce bool
	// authorizePath and the extra parameters of the authorization request, beside client_id, state and the challenge.
	authorize func(p config.CIProvider, q url.Values, redirect string) string
	// exchange trades the code for the access token.
	exchange func(ctx context.Context, c *http.Client, p config.CIProvider, secret, code, verifier, redirect string) (tokenAnswer, error)
	// header is the Authorization header of a call with a token.
	header func(token string) string
	// user reads the account behind a token.
	user func(ctx context.Context, c *http.Client, p config.CIProvider, token string) (identity, error)
	// revoke ends an access token at the provider; nil where the provider has no API for it.
	revoke func(ctx context.Context, c *http.Client, p config.CIProvider, secret, token string) error
	// page is the provider's own page where a user ends the authorization.
	page func(p config.CIProvider) string
}

func bearer(token string) string { return "Bearer " + token }

// kindTable is built per call: the package keeps no state (R-ARCH-032), and a provider is called a few times a sign-in.
func kindTable() map[string]kind {
	return map[string]kind{
		config.CIProviderGitHub: {
			pkce: true,
			authorize: func(p config.CIProvider, q url.Values, redirect string) string {
				q.Set("redirect_uri", redirect)
				return p.EffectiveWebURL() + "/login/oauth/authorize?" + q.Encode()
			},
			exchange: func(ctx context.Context, c *http.Client, p config.CIProvider, secret, code, verifier, redirect string) (tokenAnswer, error) {
				f := url.Values{"client_id": {p.ClientID}, "client_secret": {secret}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier}}
				return postToken(ctx, c, p.EffectiveWebURL()+"/login/oauth/access_token", f, nil)
			},
			header: bearer,
			user: func(ctx context.Context, c *http.Client, p config.CIProvider, token string) (identity, error) {
				var u struct {
					ID    json.Number `json:"id"`
					Login string      `json:"login"`
				}
				err := getJSON(ctx, c, p.EffectiveAPIURL()+"/user", bearer(token), &u)
				return identity{ID: u.ID.String(), Login: u.Login}, err
			},
			revoke: func(ctx context.Context, c *http.Client, p config.CIProvider, secret, token string) error {
				body, _ := json.Marshal(map[string]string{"access_token": token})
				req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
					p.EffectiveAPIURL()+"/applications/"+url.PathEscape(p.ClientID)+"/token", strings.NewReader(string(body)))
				if err != nil {
					return err
				}
				req.SetBasicAuth(p.ClientID, secret)
				req.Header.Set("Accept", "application/vnd.github+json")
				req.Header.Set("Content-Type", "application/json")
				return expectStatus(c, req, http.StatusNoContent, http.StatusNotFound)
			},
			page: func(p config.CIProvider) string { return p.EffectiveWebURL() + "/settings/apps/authorizations" },
		},
		config.CIProviderGitLab: {
			pkce: true,
			authorize: func(p config.CIProvider, q url.Values, redirect string) string {
				q.Set("redirect_uri", redirect)
				q.Set("response_type", "code")
				q.Set("scope", "read_api")
				return p.EffectiveWebURL() + "/oauth/authorize?" + q.Encode()
			},
			exchange: func(ctx context.Context, c *http.Client, p config.CIProvider, secret, code, verifier, redirect string) (tokenAnswer, error) {
				f := url.Values{
					"grant_type": {"authorization_code"}, "client_id": {p.ClientID}, "client_secret": {secret}, "code": {code},
					"redirect_uri": {redirect}, "code_verifier": {verifier},
				}
				return postToken(ctx, c, p.EffectiveWebURL()+"/oauth/token", f, nil)
			},
			header: bearer,
			user: func(ctx context.Context, c *http.Client, p config.CIProvider, token string) (identity, error) {
				var u struct {
					ID       json.Number `json:"id"`
					Username string      `json:"username"`
				}
				err := getJSON(ctx, c, p.EffectiveAPIURL()+"/user", bearer(token), &u)
				return identity{ID: u.ID.String(), Login: u.Username}, err
			},
			revoke: func(ctx context.Context, c *http.Client, p config.CIProvider, secret, token string) error {
				f := url.Values{"client_id": {p.ClientID}, "client_secret": {secret}, "token": {token}}
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.EffectiveWebURL()+"/oauth/revoke", strings.NewReader(f.Encode()))
				if err != nil {
					return err
				}
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				return expectStatus(c, req, http.StatusOK)
			},
			page: func(p config.CIProvider) string { return p.EffectiveWebURL() + "/-/user_settings/applications" },
		},
		config.CIProviderBitbucket: {
			// Bitbucket Cloud documents no PKCE; Quader is a confidential client and authenticates at the token endpoint.
			authorize: func(p config.CIProvider, q url.Values, _ string) string {
				q.Set("response_type", "code")
				return p.EffectiveWebURL() + "/site/oauth2/authorize?" + q.Encode()
			},
			exchange: func(ctx context.Context, c *http.Client, p config.CIProvider, secret, code, _, _ string) (tokenAnswer, error) {
				f := url.Values{"grant_type": {"authorization_code"}, "code": {code}}
				return postToken(ctx, c, p.EffectiveWebURL()+"/site/oauth2/access_token", f, func(r *http.Request) { r.SetBasicAuth(p.ClientID, secret) })
			},
			header: bearer,
			user: func(ctx context.Context, c *http.Client, p config.CIProvider, token string) (identity, error) {
				var u struct {
					UUID     string `json:"uuid"`
					Username string `json:"username"`
					Nickname string `json:"nickname"`
				}
				err := getJSON(ctx, c, p.EffectiveAPIURL()+"/user", bearer(token), &u)
				login := u.Username
				if login == "" {
					login = u.Nickname
				}
				return identity{ID: u.UUID, Login: login}, err
			},
			page: func(p config.CIProvider) string { return p.EffectiveWebURL() + "/account/settings/app-authorizations/" },
		},
		config.CIProviderForgejo: {
			header: func(token string) string { return "token " + token },
			user: func(ctx context.Context, c *http.Client, p config.CIProvider, token string) (identity, error) {
				var u struct {
					ID    json.Number `json:"id"`
					Login string      `json:"login"`
				}
				err := getJSON(ctx, c, p.EffectiveAPIURL()+"/user", "token "+token, &u)
				return identity{ID: u.ID.String(), Login: u.Login}, err
			},
			page: func(p config.CIProvider) string { return p.EffectiveWebURL() + "/user/settings/applications" },
		},
	}
}

// kindOf is the behaviour of a connection's kind; config validation admits the four kinds only.
func kindOf(name string) kind { return kindTable()[name] }

// ProviderError is a call to a provider that failed: the status it answered, or none when the call did not reach it. Its text
// carries no token and no answer body.
type ProviderError struct {
	Call   string
	Status int
	Err    error
}

func (e *ProviderError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("the provider answered %s with %d", e.Call, e.Status)
	}
	if e.Err != nil {
		return fmt.Sprintf("the provider's %s failed: %v", e.Call, e.Err)
	}
	return "the provider's " + e.Call + " failed"
}

func (e *ProviderError) Unwrap() error { return e.Err }

func postToken(ctx context.Context, c *http.Client, endpoint string, form url.Values, auth func(*http.Request)) (tokenAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if auth != nil {
		auth(req)
	}
	var out tokenAnswer
	resp, err := c.Do(req)
	if err != nil {
		return out, &ProviderError{Call: "token request", Err: errors.Unwrap(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return out, &ProviderError{Call: "token request", Status: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&out); err != nil {
		return out, &ProviderError{Call: "token request", Err: errors.New("the answer is not JSON")}
	}
	if out.Error != "" || out.AccessToken == "" {
		return out, &ProviderError{Call: "token request", Err: fmt.Errorf("no access token (%s)", strconv.Quote(truncate(out.Error, 64)))}
	}
	return out, nil
}

func getJSON(ctx context.Context, c *http.Client, endpoint, authorization string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return &ProviderError{Call: "user request", Err: errors.Unwrap(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &ProviderError{Call: "user request", Status: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(out); err != nil {
		return &ProviderError{Call: "user request", Err: errors.New("the answer is not JSON")}
	}
	return nil
}

func expectStatus(c *http.Client, req *http.Request, ok ...int) error {
	resp, err := c.Do(req)
	if err != nil {
		return &ProviderError{Call: "revocation", Err: errors.Unwrap(err)}
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAnswer))
	for _, s := range ok {
		if resp.StatusCode == s {
			return nil
		}
	}
	return &ProviderError{Call: "revocation", Status: resp.StatusCode}
}

// expiry is when an access token of the answer ends: its expires_in, or, for a token without one, a day; the session's own end bounds
// it in any case (CiAccountTokenPut).
func expiry(now time.Time, expiresIn int64) time.Time {
	if expiresIn <= 0 {
		return now.Add(24 * time.Hour)
	}
	return now.Add(time.Duration(expiresIn) * time.Second)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
