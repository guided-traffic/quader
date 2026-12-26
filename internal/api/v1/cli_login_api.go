package v1

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The browser login of command-line tools (identity-and-authentication.md R-AUTH-034, R-AUTH-036): the device grant of RFC 8628, the
// authorization code grant of terraform login, and the approval API the flows share. The device and code endpoints need no credential and answer in the OAuth error shape of RFC 6749 §5.2,
// not problem details; the approval operations take a UI session only, because the token they mint belongs to the person in the
// browser, so a personal access token, a service-account token or a CI token gets 403 session_required before anything is read.

// maxDeviceBody bounds a form of the device endpoints: a tool name, a scope of at most 16 KiB and a device code.
const maxDeviceBody = 32 << 10

// deviceGrantType is the grant_type of RFC 8628 §3.4.
const deviceGrantType = "urn:ietf:params:oauth:grant-type:device_code"

// deviceErrorBody is the OAuth error body of the device endpoints with Quader's requestId.
type deviceErrorBody struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description,omitempty"`
	RequestID        string `json:"requestId"`
}

func (s *Server) cliLogins(w http.ResponseWriter, r *http.Request) (*clilogin.Service, bool) {
	if s.o.Auth.CLILogin == nil {
		httpserver.Problem(w, r, unavailable("The command-line login"))
		return nil, false
	}
	return s.o.Auth.CLILogin, true
}

// AuthorizeDevice implements POST /api/v1/auth/device/authorize (RFC 8628 §3.1).
func (s *Server) AuthorizeDevice(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	form, refusal := readDeviceForm(w, r)
	if refusal != nil {
		writeDeviceError(w, r, http.StatusBadRequest, refusal, 0)
		return
	}
	if refusal := loginNotOffered(r, "device"); refusal != nil {
		writeDeviceError(w, r, http.StatusBadRequest, refusal, 0)
		return
	}
	info := httpserver.InfoFrom(r.Context())
	grant, err := svc.AuthorizeDevice(r.Context(), clilogin.DeviceStart{
		ClientID: form.Get("client_id"), Scope: []byte(form.Get("scope")), SelfRotatable: form.Get("self_rotatable") == "true",
		UIBaseURL: info.UIBaseURL, Addr: info.Client, UserAgent: r.UserAgent(),
	})
	if err != nil {
		s.deviceFailure(w, r, err)
		return
	}
	writeDevice(w, http.StatusOK, map[string]any{
		"device_code": grant.DeviceCode, "user_code": grant.UserCode, "verification_uri": grant.VerificationURI,
		"verification_uri_complete": grant.VerificationURIComplete, "expires_in": grant.ExpiresIn, "interval": grant.Interval,
	})
}

// ExchangeDeviceCode implements POST /api/v1/auth/device/token (RFC 8628 §3.4, §3.5).
func (s *Server) ExchangeDeviceCode(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	form, refusal := readDeviceForm(w, r)
	switch {
	case refusal != nil:
		writeDeviceError(w, r, http.StatusBadRequest, refusal, 0)
		return
	case form.Get("grant_type") != deviceGrantType:
		writeDeviceError(w, r, http.StatusBadRequest, &clilogin.OAuthError{
			Code:        "unsupported_grant_type",
			Description: "grant_type is " + deviceGrantType,
		}, 0)
		return
	case form.Get("device_code") == "":
		writeDeviceError(w, r, http.StatusBadRequest, &clilogin.OAuthError{
			Code:        clilogin.ErrInvalidRequest,
			Description: "device_code is required",
		}, 0)
		return
	}
	tok, err := svc.PollDevice(r.Context(), form.Get("device_code"), httpcaller.SourceFrom(r.Context()))
	if err != nil {
		s.deviceFailure(w, r, err)
		return
	}
	w.Header().Set("Pragma", "no-cache")
	// The token response of RFC 8628 is the one place the minted token appears.
	writeDevice(w, http.StatusOK, map[string]any{"access_token": tok.AccessToken, "token_type": "Bearer", "expires_in": tok.ExpiresIn})
}

// AuthorizeCode implements GET /api/v1/auth/code/authorize (RFC 6749 §4.1.1 with PKCE, R-AUTH-036): the browser terraform login and tofu
// login open. It answers 302 to the approval page; a refusal answers 400 in the OAuth shape and is never redirected to the loopback
// (Q-AUTH-689).
func (s *Server) AuthorizeCode(w http.ResponseWriter, r *http.Request, _ gen.AuthorizeCodeParams) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	for k, vs := range q {
		if len(vs) > 1 {
			writeDeviceError(w, r, http.StatusBadRequest, &clilogin.OAuthError{
				Code:        clilogin.ErrInvalidRequest,
				Description: "the parameter " + strconv.Quote(k) + " is sent more than once (RFC 6749 section 3.1)",
			}, 0)
			return
		}
	}
	if refusal := loginNotOffered(r, "authorization code"); refusal != nil {
		writeDeviceError(w, r, http.StatusBadRequest, refusal, 0)
		return
	}
	info := httpserver.InfoFrom(r.Context())
	start := clilogin.CodeStart{
		ResponseType: q.Get("response_type"), ClientID: q.Get("client_id"), RedirectURI: q.Get("redirect_uri"), State: q.Get("state"),
		CodeChallenge: q.Get("code_challenge"), ChallengeMethod: q.Get("code_challenge_method"), Host: clilogin.HostOf(info.BaseURL),
		BaseURL: info.BaseURL, Addr: info.Client, UserAgent: r.UserAgent(),
	}
	if ep := httpserver.EndpointFrom(r.Context()); ep != nil && !ep.IsDefault() {
		// A further endpoint's approval page opens on the web interface's origin it names (endpoints.md Q-EP-112).
		start.UIBaseURL = info.UIBaseURL
	}
	page, err := svc.StartCode(r.Context(), start)
	if err != nil {
		s.deviceFailure(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, page, http.StatusFound)
}

// loginNotOffered is the refusal of a login on an endpoint that offers none (endpoints.md Q-EP-113), nil where it offers it: the
// login's approval is a page of the web interface, and its token an unbound personal one the endpoint would have to take.
func loginNotOffered(r *http.Request, grant string) *clilogin.OAuthError {
	why := httpserver.EndpointFrom(r.Context()).BrowserLoginRefusal()
	if why == "" {
		return nil
	}
	return &clilogin.OAuthError{
		Code:        clilogin.ErrUnauthorizedClient,
		Description: "the " + grant + " login is not offered on this endpoint, which " + why + ": use an access token instead",
	}
}

// ExchangeAuthorizationCode implements POST /api/v1/auth/code/token (RFC 6749 §4.1.3 with PKCE, R-AUTH-036).
func (s *Server) ExchangeAuthorizationCode(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	form, refusal := readDeviceForm(w, r)
	if refusal != nil {
		writeDeviceError(w, r, http.StatusBadRequest, refusal, 0)
		return
	}
	tok, err := svc.ExchangeCode(r.Context(), clilogin.CodeExchange{
		GrantType: form.Get("grant_type"), Code: form.Get("code"), ClientID: form.Get("client_id"), RedirectURI: form.Get("redirect_uri"),
		Verifier: form.Get("code_verifier"),
	}, httpcaller.SourceFrom(r.Context()))
	if err != nil {
		s.deviceFailure(w, r, err)
		return
	}
	w.Header().Set("Pragma", "no-cache")
	// The token response is the one place the minted token appears.
	writeDevice(w, http.StatusOK, map[string]any{"access_token": tok.AccessToken, "token_type": "Bearer", "expires_in": tok.ExpiresIn})
}

// deviceFailure answers a refusal of the device grant in the OAuth shape, a rate limit as slow_down with Retry-After, and every other
// error as problem details (500, 503).
func (s *Server) deviceFailure(w http.ResponseWriter, r *http.Request, err error) {
	var oe *clilogin.OAuthError
	if errors.As(err, &oe) {
		writeDeviceError(w, r, http.StatusBadRequest, oe, 0)
		return
	}
	if e, ok := errs.As(err); ok && e.Kind == errs.RateLimited {
		writeDeviceError(w, r, http.StatusTooManyRequests, &clilogin.OAuthError{Code: clilogin.ErrSlowDown, Description: e.Detail}, e.RetryAfter)
		return
	}
	httpserver.Problem(w, r, err)
}

// readDeviceForm reads the form body of a device endpoint: application/x-www-form-urlencoded within the bound, each parameter once
// (RFC 6749 §3.2).
func readDeviceForm(w http.ResponseWriter, r *http.Request) (url.Values, *clilogin.OAuthError) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/x-www-form-urlencoded" {
		return nil, &clilogin.OAuthError{Code: clilogin.ErrInvalidRequest, Description: "the body is application/x-www-form-urlencoded"}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDeviceBody))
	if err != nil {
		return nil, &clilogin.OAuthError{
			Code:        clilogin.ErrInvalidRequest,
			Description: "the body could not be read, or is larger than " + strconv.Itoa(maxDeviceBody) + " bytes",
		}
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, &clilogin.OAuthError{Code: clilogin.ErrInvalidRequest, Description: "the body is not a valid form encoding"}
	}
	for k, vs := range form {
		if len(vs) > 1 {
			return nil, &clilogin.OAuthError{
				Code:        clilogin.ErrInvalidRequest,
				Description: "the parameter " + strconv.Quote(k) + " is sent more than once (RFC 6749 section 3.2)",
			}
		}
	}
	return form, nil
}

func writeDeviceError(w http.ResponseWriter, r *http.Request, status int, oe *clilogin.OAuthError, retry time.Duration) {
	if retry > 0 {
		w.Header().Set("Retry-After", strconv.FormatInt(max(int64((retry+time.Second-1)/time.Second), 1), 10))
	}
	w.Header().Set("Pragma", "no-cache")
	writeDevice(w, status, deviceErrorBody{Error: oe.Code, ErrorDescription: oe.Description, RequestID: httpserver.RequestID(r.Context())})
}

// writeDevice writes a body of the device endpoints with Cache-Control no-store (RFC 6749 §5.1).
func writeDevice(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v) //nolint:gosec // G117: the token response itself, written once and never logged
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}

// approver is the UI session of the request as the approver of a login, or 403 session_required for any other credential.
func (s *Server) approver(r *http.Request) (clilogin.Approver, error) {
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Credential.Method != httpcaller.MethodSession || p.Credential.SessionID == "" {
		return clilogin.Approver{}, errs.E(errs.Forbidden, errs.CodeSessionRequired,
			"A command-line login is approved in a signed-in browser session: the token it mints belongs to the person in the browser.")
	}
	return clilogin.Approver{Caller: s.caller(r), ID: p.ID, BreakGlass: p.Kind == httpcaller.KindBreakGlass, Finds: s.findsNpmRegistry}, nil
}

// findsNpmRegistry says whether an address "<projectKey>/<repoKey>" names an npm repository a client can log in to and the caller of ctx
// can see (R-AUTH-034 step 2, Q-AUTH-8180): the decision point's answer for the caller first, so a repository it hides reads as one
// that does not exist, then the record. A question the approval page repeats: nothing is audited.
func (s *Server) findsNpmRegistry(ctx context.Context, registry string) (bool, error) {
	name, err := qname.ParseRepo(registry)
	if err != nil {
		return false, nil //nolint:nilerr // an address that is no name names no repository
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, name)
	switch {
	case err != nil:
		return false, err
	case acc == nil || s.o.Repositories.Reader == nil:
		return false, errNoDecisionPoint()
	case !acc.Sees(ctx, name):
		return false, nil
	}
	repo, err := s.o.Repositories.Reader.ByName(ctx, name)
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return false, nil
	}
	return err == nil && repo.Format == "npm" && !repo.Disabled && repo.Lifecycle != repository.Deleting && !repo.Upstream.Closed(), err
}

// writeCliLogin answers the record of a login for the approver a.
func (s *Server) writeCliLogin(w http.ResponseWriter, r *http.Request, a clilogin.Approver, binding clilogin.Binding, publicID string, rec clilogin.Record) {
	body := cliLoginBody(r, binding, publicID, rec)
	if rec.Kind == clilogin.KindNpm && rec.Status == clilogin.StatusPending {
		found, err := a.Finds(r.Context(), rec.Registry)
		if err != nil {
			httpserver.Problem(w, r, err)
			return
		}
		body.RegistryFound = &found
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, r, http.StatusOK, body)
}

// GetCliLogin implements GET /api/v1/auth/cli-logins/{publicId}.
func (s *Server) GetCliLogin(w http.ResponseWriter, r *http.Request, publicID gen.CliLoginPublicId) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	a, err := s.approver(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rec, err := svc.Record(r.Context(), publicID)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeCliLogin(w, r, a, svc.Binding(), publicID, rec)
}

// VerifyDeviceCode implements POST /api/v1/auth/device/verify.
func (s *Server) VerifyDeviceCode(w http.ResponseWriter, r *http.Request) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	a, err := s.approver(r)
	var in gen.DeviceVerification
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rec, pub, err := svc.Verify(r.Context(), a, in.UserCode)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeCliLogin(w, r, a, svc.Binding(), pub, rec)
}

// ApproveCliLogin implements POST /api/v1/auth/cli-logins/{publicId}/approve.
func (s *Server) ApproveCliLogin(w http.ResponseWriter, r *http.Request, publicID gen.CliLoginPublicId) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	a, err := s.approver(r)
	var in gen.CliLoginApproval
	if err == nil {
		err = s.decodeOptional(w, r, &in)
	}
	var raw []byte
	if err == nil {
		raw, err = scopeBytes(in.Scope)
	}
	if err == nil {
		err = s.refusePathPatterns(r.Context(), selfOwner(httpcaller.PrincipalFrom(r.Context())), raw)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ap := clilogin.Approval{Scope: raw, SelfRotatable: in.SelfRotatable}
	if in.TtlSeconds != nil {
		v := int64(*in.TtlSeconds)
		ap.TTLSeconds = &v
	}
	out, err := svc.Approve(r.Context(), a, publicID, ap)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	// The redirect of a Terraform login carries its authorization code (Q-API-567).
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, r, http.StatusOK, gen.CliLoginApproved{RedirectUrl: optString(out.RedirectURL)})
}

// DenyCliLogin implements POST /api/v1/auth/cli-logins/{publicId}/deny.
func (s *Server) DenyCliLogin(w http.ResponseWriter, r *http.Request, publicID gen.CliLoginPublicId) {
	svc, ok := s.cliLogins(w, r)
	if !ok {
		return
	}
	a, err := s.approver(r)
	if err == nil {
		err = svc.Deny(r.Context(), a, publicID)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decodeOptional reads an optional JSON body: none (no bytes) leaves dst as it is.
func (s *Server) decodeOptional(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.ContentLength == 0 && r.Header.Get("Content-Type") == "" {
		return nil
	}
	body, err := readOptionalBody(w, r, s.bodyLimit())
	if err != nil || body == nil {
		return err
	}
	if err := requireJSON(r, MediaJSON); err != nil {
		return err
	}
	return StrictUnmarshal(body, dst)
}

// cliLoginBody is the record of R-AUTH-034 step 2 as the API answers it.
func cliLoginBody(r *http.Request, binding clilogin.Binding, publicID string, rec clilogin.Record) gen.CliLogin {
	info := httpserver.InfoFrom(r.Context())
	out := gen.CliLogin{
		PublicId: publicID, Kind: gen.CliLoginKind(rec.Kind), Status: gen.CliLoginStatus(rec.Status),
		Client: optString(rec.Client), Registry: optString(rec.Registry), RequestedAddress: optString(rec.RequestedAddr),
		RequestedUserAgent: optString(rec.RequestedUA), RequestedAt: utc(rec.CreatedAt), ExpiresAt: utc(rec.ExpiresAt),
		DecidedBy: optString(rec.DecidedBy),
	}
	if rec.UserCode != "" {
		out.UserCode = refTo(clilogin.FormatUserCode(rec.UserCode))
	}
	out.Host = optString(rec.Host)
	if rec.Registry != "" {
		out.RegistryUrl = refTo("https://" + rec.Host + "/api/npm/" + rec.Registry + "/")
		if sc, err := scope.ParseStored(clilogin.RegistryScope(rec.Registry)); err == nil {
			out.Token.RegistryScope = refTo(toScope(sc))
		}
	}
	if info.Client.IsValid() {
		viewer := info.Client.Unmap().String()
		out.ViewerAddress = &viewer
		// The started address is the one the record stores; one that does not parse is unknown and warns of nothing.
		started, _ := netip.ParseAddr(rec.RequestedAddr)
		out.AddressDiffers = binding.Elsewhere(started, info.Client)
		out.AddressFamilyDiffers = clilogin.OtherFamily(started, info.Client)
	}
	out.Token.TtlSeconds, out.Token.TtlCapped = int(rec.OfferedTTL/time.Second), rec.OfferedTTLCapped
	if rec.Status != clilogin.StatusPending && rec.TokenTTL > 0 {
		out.Token.TtlSeconds, out.Token.TtlCapped = int(rec.TokenTTL/time.Second), false
	}
	if rec.Scope != nil {
		if sc, err := scope.ParseStored(rec.Scope); err == nil {
			out.Token.Scope = refTo(toScope(sc))
		}
	}
	out.Token.SelfRotatable = rec.SelfRotatable
	out.RefusedPolls.Count = rec.RefusedPolls
	out.RefusedPolls.LastAddress = optString(rec.LastRefusedAddr)
	if rec.LastRefusedAt != nil {
		t := rec.LastRefusedAt.UTC()
		out.RefusedPolls.LastAt = &t
	}
	return out
}
