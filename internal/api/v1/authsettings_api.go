package v1

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The runtime authentication settings (R-AUTH-040). The row has no revision
// column; its ETag number is the microsecond time of its last change, which
// every update raises (Q-AUTH-40).

func seconds(d time.Duration) int { return int(d / time.Second) }

func lifetimes(def, maxTTL time.Duration) gen.AuthSettingsLifetimes {
	return gen.AuthSettingsLifetimes{DefaultTTLSeconds: seconds(def), MaxTTLSeconds: seconds(maxTTL)}
}

// authSettings builds the representation of R-AUTH-040: the effective runtime
// values, the YAML ceilings and the read-only status.
func (s *Server) authSettings(r *http.Request, row token.Settings) (gen.AuthSettings, error) {
	cfg := s.o.Auth.Config
	eff := s.o.Auth.Settings.Resolve(row)
	out := gen.AuthSettings{
		Tokens: gen.AuthSettingsTokens{
			Pat: lifetimes(eff.PATDefaultTTL, eff.PATMaxTTL), Sat: lifetimes(eff.SATDefaultTTL, eff.SATMaxTTL), ExpiryNoticeSeconds: seconds(eff.ExpiryNotice),
		},
		Ceilings: gen.AuthSettingsCeilings{
			Tokens: gen.AuthSettingsTokens{
				Pat: lifetimes(cfg.Tokens.PAT.DefaultTTL, cfg.Tokens.PAT.MaxTTL), Sat: lifetimes(cfg.Tokens.SAT.DefaultTTL, cfg.Tokens.SAT.MaxTTL),
				ExpiryNoticeSeconds: seconds(cfg.Tokens.ExpiryNotice),
			},
		},
	}
	st := &out.Status
	st.Providers = []gen.AuthSettingsProvider{}
	if s.o.Auth.Login != nil {
		for _, p := range s.o.Auth.Login.LoginOptions(false).Providers {
			st.Providers = append(st.Providers, gen.AuthSettingsProvider{Id: p.ID, DisplayName: p.DisplayName, Available: p.Available})
		}
	}
	st.BreakGlass.Enabled, st.BreakGlass.Username = cfg.BreakGlass.Enabled, cfg.BreakGlass.Username
	pw, err := breakGlassPassword(r.Context(), cfg.BreakGlass, s.o.Auth.Login)
	if err != nil {
		return gen.AuthSettings{}, err
	}
	st.BreakGlass.PasswordStatus = gen.AuthSettingsStatusBreakGlassPasswordStatus(pw)
	if err := breakGlassKeys(&st.BreakGlass.SecurityKeys, cfg.BreakGlass); err != nil {
		return gen.AuthSettings{}, err
	}
	if s.o.Auth.Login != nil {
		st.BreakGlass.RpId = optString(s.o.Auth.Login.BreakGlassRPID())
	}
	lo := cfg.BreakGlass.Lockout
	st.BreakGlass.Lockout.Threshold, st.BreakGlass.Lockout.WindowSeconds, st.BreakGlass.Lockout.DurationSeconds = lo.Threshold, seconds(lo.Window), seconds(lo.Duration)
	if cfg.BreakGlass.Enabled && s.o.Auth.Manager != nil {
		u, err := s.o.Auth.Manager.GetUser(r.Context(), cfg.BreakGlass.Username)
		switch {
		case err == nil:
			st.BreakGlass.LockedUntil = optTime(u.LockedUntil)
		case !isNotFound(err):
			return gen.AuthSettings{}, err
		}
	}
	st.Sessions.IdleTimeoutSeconds = seconds(cfg.Sessions.IdleTimeout)
	st.Sessions.AbsoluteTimeoutSeconds = seconds(cfg.Sessions.AbsoluteTimeout)
	st.Sessions.MaxPerUser = cfg.Sessions.MaxPerUser
	st.Sessions.RecentAuthWindowSeconds = seconds(cfg.Sessions.RecentAuthWindow)
	st.Clients.BasicEnabled = cfg.Clients.Basic.Enabled
	st.Clients.NpmLegacyLogin, st.Clients.NpmLogoutRevokes = cfg.Clients.NpmLegacyLogin, cfg.Clients.NpmLogoutRevokes
	// The Bastion token's lifetime is configuration alone, so it is status: the token dialog starts with its default (Q-AUTH-691).
	st.BastionTokens = lifetimes(cfg.Tokens.BST.DefaultTTL, cfg.Tokens.BST.MaxTTL)
	cliLoginStatus(st, cfg.CLILogin, s.o.Auth.TrustedProxies)
	if st.Scim, err = s.scimStatus(r.Context()); err != nil {
		return gen.AuthSettings{}, err
	}
	return out, nil
}

// cliLoginStatus is the command-line login's part of the status (R-AUTH-034, R-AUTH-040): the values file's switches and the poll
// binding, with a warning when the binding is off (its poll URL is then a bearer URL, H-20) and another when it is on while
// server.trusted_proxies is empty, so that behind an edge proxy it compares the proxy's addresses.
func cliLoginStatus(st *gen.AuthSettingsStatus, c config.AuthCLILogin, trustedProxies bool) {
	out := &st.CliLogin
	out.NpmWebLogin, out.TtlSeconds, out.TokenTtlSeconds = c.NpmWebLogin, seconds(c.TTL), seconds(c.TokenTTL)
	out.Warnings = []gen.AuthSettingsStatusCliLoginWarnings{}
	b := c.PollBinding
	out.PollBinding.Mode = gen.AuthSettingsStatusCliLoginPollBindingMode(b.Mode)
	out.PollBinding.Ipv4Prefix, out.PollBinding.Ipv6Prefix = b.IPv4Prefix, b.IPv6Prefix
	out.PollBinding.EquivalentRanges = append([]string{}, b.EquivalentRanges...)
	switch {
	case b.Mode == "off":
		out.Warnings = append(out.Warnings, gen.PollBindingOff)
	case !trustedProxies:
		out.Warnings = append(out.Warnings, gen.NoTrustedProxies)
	}
}

// breakGlassKeys lists the declared security keys of the local administrator (R-AUTH-048), read-only: their names, credential IDs
// and algorithms, never more than the values file holds.
func breakGlassKeys(out *[]gen.BreakGlassSecurityKey, cfg config.AuthBreakGlass) error {
	keys, err := cfg.ParsedSecurityKeys()
	if err != nil {
		return errs.Wrap(err, "api.settings")
	}
	*out = make([]gen.BreakGlassSecurityKey, 0, len(keys))
	for _, k := range keys {
		*out = append(*out, gen.BreakGlassSecurityKey{
			Name: k.Name, CredentialId: base64.RawURLEncoding.EncodeToString(k.CredentialID), Algorithm: gen.BreakGlassSecurityKeyAlgorithm(k.Algorithm),
		})
	}
	return nil
}

// breakGlassPassword is the state of the break-glass password: the login
// service's, which knows whether the replica holds a usable one and whether
// another replica replaced it, or, on a replica without a login service, what
// the configuration alone shows.
func breakGlassPassword(ctx context.Context, cfg config.AuthBreakGlass, login LoginService) (oidc.PasswordStatus, error) {
	switch {
	case login != nil:
		return login.BreakGlassPassword(ctx)
	case !cfg.Enabled:
		return oidc.PasswordNotApplicable, nil
	case cfg.PasswordFile == "":
		return oidc.PasswordNotConfigured, nil
	}
	// A file is configured but this replica has no login service to say whether it
	// holds a usable password; "ok" would be a claim nobody checked.
	return oidc.PasswordUnusable, nil
}

// settingsETag is the entity tag of the settings document: the revision of the
// settings row and a digest of the read-only status, which changes without the row
// (a lockout, a provider's discovery, the state of the break-glass password), so a
// client that holds the tag is not told 304 about a status that moved. A write
// takes only the revision out of it ([settingsRevision]).
func settingsETag(revision int64, status gen.AuthSettingsStatus) string {
	raw, _ := json.Marshal(status)
	sum := sha256.Sum256(raw)
	return ETag(revision, hex.EncodeToString(sum[:6]))
}

// settingsRevision reads the revision out of an If-Match that carries the tag of
// [settingsETag]; the status digest is not a precondition of a write.
func settingsRevision(p Precondition) int64 {
	if !p.Present || p.Any {
		return errs.AnyRevision
	}
	num, _, _ := strings.Cut(p.Tag[1:len(p.Tag)-1], "-")
	if n, err := strconv.ParseInt(num, 10, 64); err == nil && n >= 1 {
		return n
	}
	return 0 // a tag the server never issued matches nothing
}

// GetAuthSettings implements GET /api/v1/settings/auth. It reads PostgreSQL, not
// the replica's cache, so the answer shows a change another replica committed
// (R-API-052).
func (s *Server) GetAuthSettings(w http.ResponseWriter, r *http.Request, _ gen.GetAuthSettingsParams) {
	if s.o.Auth.Settings == nil {
		httpserver.Problem(w, r, unavailable("The authentication settings"))
		return
	}
	row, err := s.o.Auth.Settings.Read(r.Context())
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	out, err := s.authSettings(r, row)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	tag := settingsETag(row.Revision, out.Status)
	if NotModified(w, r, tag) {
		return
	}
	w.Header().Set("ETag", tag)
	writeJSON(w, r, http.StatusOK, out)
}

// settingsPatchBody is a merge patch of the runtime settings; ceilings and status
// are the read-only groups of the representation and are ignored.
type settingsPatchBody struct {
	Tokens *struct {
		PAT                 *lifetimePatch `json:"pat"`
		SAT                 *lifetimePatch `json:"sat"`
		ExpiryNoticeSeconds *int           `json:"expiryNoticeSeconds"`
	} `json:"tokens"`
	Ceilings json.RawMessage `json:"ceilings"`
	Status   json.RawMessage `json:"status"`
}

type lifetimePatch struct {
	DefaultTTLSeconds *int `json:"defaultTTLSeconds"`
	MaxTTLSeconds     *int `json:"maxTTLSeconds"`
}

// duration is a member's number of seconds, cut to 0 and to one second above the longest lifetime before the product, which would wrap
// into the bounds; the store refuses both ends (Q-AUTH-813).
func duration(n *int) *time.Duration {
	if n == nil {
		return nil
	}
	const above = int64(config.MaxTokenLifetime/time.Second) + 1
	d := time.Duration(min(max(int64(*n), 0), above)) * time.Second
	return &d
}

// UpdateAuthSettings implements PATCH /api/v1/settings/auth (R-AUTH-040).
func (s *Server) UpdateAuthSettings(w http.ResponseWriter, r *http.Request, _ gen.UpdateAuthSettingsParams) {
	if s.o.Auth.Settings == nil {
		httpserver.Problem(w, r, unavailable("The authentication settings"))
		return
	}
	pre, err := ParseIfMatch(r)
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var in settingsPatchBody
	if err == nil {
		err = StrictUnmarshal(raw, &in)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	var p token.SettingsPatch
	if t := in.Tokens; t != nil {
		p.ExpiryNotice = duration(t.ExpiryNoticeSeconds)
		if t.PAT != nil {
			p.PATDefaultTTL, p.PATMaxTTL = duration(t.PAT.DefaultTTLSeconds), duration(t.PAT.MaxTTLSeconds)
		}
		if t.SAT != nil {
			p.SATDefaultTTL, p.SATMaxTTL = duration(t.SAT.DefaultTTLSeconds), duration(t.SAT.MaxTTLSeconds)
		}
	}
	p.Expected = settingsRevision(pre)
	row, err := s.o.Auth.Settings.Update(r.Context(), s.caller(r), p)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	out, err := s.authSettings(r, row)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	w.Header().Set("ETag", settingsETag(row.Revision, out.Status))
	writeJSON(w, r, http.StatusOK, out)
}
