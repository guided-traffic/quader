// Package cistub is a double of the CI providers' REST APIs that Quader calls for a connected account (ci-federation.md R-CI-037,
// identity-and-authentication.md R-AUTH-047): the OAuth authorization, token and revocation endpoints and the user endpoint of
// GitHub, GitLab, Bitbucket and Forgejo, one path prefix per kind (/github, /gitlab, /bitbucket, /forgejo), standard library only.
// The shapes are the providers' documented ones trimmed to the fields Quader reads:
//
//   - GitHub: https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app
//     (authorize, access_token), https://docs.github.com/en/rest/users/users (GET /user), https://docs.github.com/en/rest/apps/oauth-applications
//     (DELETE /applications/{client_id}/token).
//   - GitLab: https://docs.gitlab.com/api/oauth2/ (authorize, token, revoke), https://docs.gitlab.com/api/users/ (GET /user).
//   - Bitbucket Cloud: https://support.atlassian.com/bitbucket-cloud/docs/use-oauth-on-bitbucket-cloud/, GET /2.0/user.
//   - Forgejo: GET /api/v1/user with "Authorization: token …".
//
// The authorization endpoint signs the configured user in without a page (as test/devidp does) and checks the client and, where the
// kind has it, the PKCE challenge; the token endpoint checks the client's authentication, the code (single use), the redirect URI
// and the PKCE verifier, and returns an expiring access token and a refresh token, so a test can show that Quader keeps no refresh
// token. The call log records each call's kind, path and the token it carried. A test serves it with httptest; it never enters an
// image or a chart (dev aids stay out of the product). The listing endpoints of the picker (R-CI-038) are in browse.go.
package cistub

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Kinds of provider the double serves, each under its path prefix.
const (
	GitHub    = "github"
	GitLab    = "gitlab"
	Bitbucket = "bitbucket"
	Forgejo   = "forgejo"
)

// User is the account the double signs in or a token belongs to.
type User struct {
	ID    string // a number for GitHub, GitLab and Forgejo, a {uuid} for Bitbucket
	Login string
}

// Call is one request the double answered.
type Call struct {
	Kind, Method, Path string
	// Token is the access token the request carried, "" for none.
	Token  string
	Status int
}

type grant struct {
	kind, redirect, challenge string
}

type issued struct {
	kind string
	user User
}

// Stub is the double. Its zero value is not usable; call New.
type Stub struct {
	clientID, clientSecret string

	mu        sync.Mutex
	users     map[string]User   // per kind: who signs in at authorize
	callbacks map[string]string // per kind: the registered callback, for a kind whose request names none (Bitbucket)
	codes     map[string]grant
	tokens    map[string]issued // access tokens and pasted tokens
	refresh   []string
	revoked   []string
	calls     []Call
	failNext  map[string]int // per kind: the status of the next call
	// failHeader are the headers of the next failure of a kind (FailNextWith).
	failHeader map[string]map[string]string
	corpus     []Tenant
}

// New returns a double whose apps all have the client ID and secret given.
func New(clientID, clientSecret string) *Stub {
	return &Stub{
		clientID: clientID, clientSecret: clientSecret, users: map[string]User{}, callbacks: map[string]string{},
		codes: map[string]grant{}, tokens: map[string]issued{}, failNext: map[string]int{},
		failHeader: map[string]map[string]string{}, corpus: DefaultCorpus(),
	}
}

// SignIn sets the user the authorization endpoint of kind signs in.
func (s *Stub) SignIn(kind string, u User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[kind] = u
}

// RegisterCallback sets the callback of the app of kind, used where the authorization request names none.
func (s *Stub) RegisterCallback(kind, callback string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callbacks[kind] = callback
}

// AddToken makes token a valid token of u at kind, as a token the user creates at the provider and pastes.
func (s *Stub) AddToken(kind, token string, u User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[token] = issued{kind: kind, user: u}
}

// FailNext makes the next call to kind answer status.
func (s *Stub) FailNext(kind string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext[kind] = status
}

// Revoked returns the access tokens revoked through the revocation endpoints, in order.
func (s *Stub) Revoked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.revoked...)
}

// Issued returns the access tokens and the refresh tokens the token endpoint issued.
func (s *Stub) Issued() (access, refresh []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, i := range s.tokens {
		if i.user.ID != "" && strings.Contains(t, "_at_") {
			access = append(access, t)
		}
	}
	return access, append([]string(nil), s.refresh...)
}

// Calls returns the call log.
func (s *Stub) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

func random(prefix string) string {
	var b [20]byte
	_, _ = rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

// Handler serves the four kinds under their prefixes.
func (s *Stub) Handler() http.Handler {
	mux := http.NewServeMux()
	// GitHub: the web host and, under /github/api, the REST API.
	mux.HandleFunc("GET /github/login/oauth/authorize", s.authorize(GitHub, true))
	mux.HandleFunc("POST /github/login/oauth/access_token", s.token(GitHub, true, false))
	mux.HandleFunc("GET /github/api/user", s.user(GitHub, "Bearer "))
	mux.HandleFunc("DELETE /github/api/applications/{clientID}/token", s.revokeGitHub)
	// GitLab: the web host and, under /gitlab/api/v4, the REST API.
	mux.HandleFunc("GET /gitlab/oauth/authorize", s.authorize(GitLab, true))
	mux.HandleFunc("POST /gitlab/oauth/token", s.token(GitLab, true, false))
	mux.HandleFunc("GET /gitlab/api/v4/user", s.user(GitLab, "Bearer "))
	mux.HandleFunc("POST /gitlab/oauth/revoke", s.revokeGitLab)
	// Bitbucket Cloud: the web host and, under /bitbucket/2.0, the REST API.
	mux.HandleFunc("GET /bitbucket/site/oauth2/authorize", s.authorize(Bitbucket, false))
	mux.HandleFunc("POST /bitbucket/site/oauth2/access_token", s.token(Bitbucket, false, true))
	mux.HandleFunc("GET /bitbucket/2.0/user", s.user(Bitbucket, "Bearer "))
	// Forgejo: the user endpoint of a pasted token.
	mux.HandleFunc("GET /forgejo/api/v1/user", s.user(Forgejo, "token "))
	s.browseRoutes(mux)
	return mux
}

func (s *Stub) record(kind string, r *http.Request, token string, status int) {
	s.calls = append(s.calls, Call{Kind: kind, Method: r.Method, Path: r.URL.Path, Token: token, Status: status})
}

// failed answers the status a test asked for, once.
func (s *Stub) failed(kind string, w http.ResponseWriter, r *http.Request) bool {
	st, ok := s.failNext[kind]
	if !ok {
		return false
	}
	delete(s.failNext, kind)
	for k, v := range s.failHeader[kind] {
		w.Header().Set(k, v)
	}
	delete(s.failHeader, kind)
	s.record(kind, r, "", st)
	http.Error(w, `{"message":"failure asked for by the test"}`, st)
	return true
}

func (s *Stub) authorize(kind string, pkce bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failed(kind, w, r) {
			return
		}
		q := r.URL.Query()
		redirect := q.Get("redirect_uri")
		if redirect == "" {
			redirect = s.callbacks[kind]
		}
		u, ok := s.users[kind]
		switch {
		case q.Get("client_id") != s.clientID || redirect == "" || q.Get("state") == "":
			s.record(kind, r, "", http.StatusBadRequest)
			http.Error(w, "unknown client, no redirect or no state", http.StatusBadRequest)
			return
		case pkce && (q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256"):
			s.record(kind, r, "", http.StatusBadRequest)
			http.Error(w, "PKCE S256 is required", http.StatusBadRequest)
			return
		case !ok:
			// The user declines at the provider: the error comes back to the callback.
			s.record(kind, r, "", http.StatusFound)
			http.Redirect(w, r, redirect+"?"+url.Values{"error": {"access_denied"}, "state": {q.Get("state")}}.Encode(), http.StatusFound) //nolint:gosec // G710: a test double returns to the callback the test named, as a provider does
			return
		}
		code := random("code_")
		s.codes[code] = grant{kind: kind, redirect: q.Get("redirect_uri"), challenge: q.Get("code_challenge")}
		s.tokens["pending:"+code] = issued{kind: kind, user: u}
		s.record(kind, r, "", http.StatusFound)
		http.Redirect(w, r, redirect+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusFound) //nolint:gosec // G710: as above
	}
}

func (s *Stub) token(kind string, pkce, basic bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failed(kind, w, r) {
			return
		}
		_ = r.ParseForm()
		id, secret := r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
		if basic {
			id, secret, _ = r.BasicAuth()
		}
		code := r.PostForm.Get("code")
		g, ok := s.codes[code]
		delete(s.codes, code)
		who := s.tokens["pending:"+code]
		delete(s.tokens, "pending:"+code)
		bad := func(why string) {
			s.record(kind, r, "", http.StatusBadRequest)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": why})
		}
		switch {
		case subtle.ConstantTimeCompare([]byte(id), []byte(s.clientID)) != 1 || subtle.ConstantTimeCompare([]byte(secret), []byte(s.clientSecret)) != 1:
			bad("invalid_client")
			return
		case !ok || g.kind != kind:
			bad("invalid_grant")
			return
		case g.redirect != "" && r.PostForm.Get("redirect_uri") != g.redirect:
			bad("redirect_uri_mismatch")
			return
		case pkce && challengeOf(r.PostForm.Get("code_verifier")) != g.challenge:
			bad("invalid_grant: PKCE verifier")
			return
		}
		access, refresh := random(kind+"_at_"), random(kind+"_rt_")
		s.tokens[access] = who
		s.refresh = append(s.refresh, refresh)
		s.record(kind, r, "", http.StatusOK)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": access, "token_type": "bearer", "expires_in": 7200, "refresh_token": refresh, "refresh_token_expires_in": 15897600,
		})
	}
}

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Stub) user(kind, scheme string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failed(kind, w, r) {
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), scheme)
		who, known := s.tokens[tok]
		if !ok || !known || who.kind != kind {
			s.record(kind, r, tok, http.StatusUnauthorized)
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		s.record(kind, r, tok, http.StatusOK)
		w.Header().Set("Content-Type", "application/json")
		var body map[string]any
		switch kind {
		case Bitbucket:
			body = map[string]any{"uuid": who.user.ID, "username": who.user.Login, "display_name": who.user.Login, "type": "user"}
		case GitLab:
			body = map[string]any{"id": json.Number(who.user.ID), "username": who.user.Login, "name": who.user.Login}
		default:
			body = map[string]any{"id": json.Number(who.user.ID), "login": who.user.Login}
		}
		_ = json.NewEncoder(w).Encode(body)
	}
}

func (s *Stub) revokeGitHub(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, secret, ok := r.BasicAuth()
	var body struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if !ok || id != s.clientID || secret != s.clientSecret || r.PathValue("clientID") != s.clientID {
		s.record(GitHub, r, body.AccessToken, http.StatusUnauthorized)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if s.failed(GitHub, w, r) {
		return
	}
	s.revokeLocked(GitHub, r, body.AccessToken, w, http.StatusNoContent)
}

func (s *Stub) revokeGitLab(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = r.ParseForm()
	if r.PostForm.Get("client_id") != s.clientID || r.PostForm.Get("client_secret") != s.clientSecret {
		s.record(GitLab, r, r.PostForm.Get("token"), http.StatusUnauthorized)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if s.failed(GitLab, w, r) {
		return
	}
	s.revokeLocked(GitLab, r, r.PostForm.Get("token"), w, http.StatusOK)
}

func (s *Stub) revokeLocked(kind string, r *http.Request, token string, w http.ResponseWriter, status int) {
	if _, ok := s.tokens[token]; ok {
		delete(s.tokens, token)
		s.revoked = append(s.revoked, token)
	}
	s.record(kind, r, token, status)
	w.WriteHeader(status)
}
