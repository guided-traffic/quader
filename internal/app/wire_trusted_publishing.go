package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	npmformat "github.com/guided-traffic/quader/internal/formats/npm"
	vsxformat "github.com/guided-traffic/quader/internal/formats/vsx"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// registerTrustedPublishing mounts the trusted-publishing routes of the formats whose clients publish with a CI job's ID token on every
// endpoint router. npm's two (formats/npm.md R-NPM-022): the host root, which the router keeps where the endpoint serves ci_exchange
// (the role api), and the path below every registry URL, which it keeps where the configured surface holds ci_exchange and the role
// serves packages (ha-and-helm.md Q-HA-72 (b)). ovsx's one below a VS Code extension repository (formats/vsx.md Q-VSX-105), kept as
// npm's registry-relative one. They are the composition root's, not the dispatcher's, because api has no format host; where the
// dispatcher serves /api/npm/ or /api/vsx/ too, the method and the longer path make the exchange's pattern the more specific one.
// Where the router drops one, the dispatcher refuses its path as a path the endpoint does not serve.
func (a *App) registerTrustedPublishing(r *httpserver.Router) {
	tp := a.trustedPublishing()
	if f, ok := formats.Lookup(string(npmformat.ID)); ok {
		if npm, ok := f.(*npmformat.Format); ok {
			h := npm.ExchangeHandler(tp, a.cfg.NPM.TrustedPublishing)
			r.Handle(npmformat.HostRootExchangePattern, h)
			r.Handle(npmformat.RegistryExchangePattern, h)
		}
	}
	if f, ok := formats.Lookup(string(vsxformat.ID)); ok {
		if vsx, ok := f.(*vsxformat.Format); ok {
			r.Handle(vsxformat.ExchangePattern, vsx.ExchangeHandler(tp))
		}
	}
}

// trustedPublishingRoutes are the patterns of registerTrustedPublishing: routes outside every door of the read-only mode that take
// a POST, exempt like POST /api/v1/auth/oidc/token (x-quader-maintenance: allowed), because an exchange writes only the CI token and
// its issuance record, which a CI job needs in the read-only mode to read (R-OPS-024).
func trustedPublishingRoutes() []string {
	return []string{npmformat.HostRootExchangePattern, npmformat.RegistryExchangePattern, vsxformat.ExchangePattern}
}

// trustedPublishing returns the formats.TrustedPublishing of the replica: the CI exchange where this replica has it.
func (a *App) trustedPublishing() trustedPublishing {
	tp := trustedPublishing{cfg: a.cfg.CI.Exchange, baseURL: a.cfg.Server.BaseURL}
	if x := part[ciExchangeArea](a.parts).exchanger; x != nil {
		tp.x = x
	}
	return tp
}

// hostTrustedPublishing is the format host's formats.TrustedPublishing (Host.TrustedPublishing): it reads the CI exchange when a
// request asks, because the format host is built before the CI exchange's area.
type hostTrustedPublishing struct{ a *App }

var _ formats.TrustedPublishing = hostTrustedPublishing{}

// Audience implements formats.TrustedPublishing.
func (h hostTrustedPublishing) Audience() string { return h.a.trustedPublishing().Audience() }

// Admit implements formats.TrustedPublishing.
func (h hostTrustedPublishing) Admit(ctx context.Context, r *http.Request) error {
	return h.a.trustedPublishing().Admit(ctx, r)
}

// Exchange implements formats.TrustedPublishing.
func (h hostTrustedPublishing) Exchange(ctx context.Context, r *http.Request, x formats.TrustedExchange) (formats.TrustedToken, error) {
	return h.a.trustedPublishing().Exchange(ctx, r, x)
}

// trustedPublishing is the formats.TrustedPublishing of the trusted-publishing routes over the CI exchange (ci-federation.md R-CI-007):
// the same limiters, validation, identity mappings, token service and audit as POST /api/v1/auth/oidc/token, with the token bound to
// the package (ci.PackageBinding). x is nil on a replica without the exchange.
type trustedPublishing struct {
	x       ci.Exchanger
	cfg     config.CIExchange
	baseURL string
}

var _ formats.TrustedPublishing = trustedPublishing{}

// Audience implements formats.TrustedPublishing: server.base_url, the first default audience of a CI issuer (R-CI-001), while the
// exchange is switched on.
func (t trustedPublishing) Audience() string {
	if !t.cfg.Enabled {
		return ""
	}
	return t.baseURL
}

// Admit implements formats.TrustedPublishing: the limiter ci_exchange_address. With the exchange switched off or absent it admits,
// and Exchange answers.
func (t trustedPublishing) Admit(ctx context.Context, _ *http.Request) error {
	if !t.cfg.Enabled || t.x == nil {
		return nil
	}
	if err := t.x.CheckAddress(ctx, httpcaller.SourceFrom(ctx)); err != nil {
		return t.refusal(err)
	}
	return nil
}

// Exchange implements formats.TrustedPublishing. npm's exchange names its own audit event (R-NPM-022); another format's records
// ci.exchange.succeeded with the package's format, name and repository in its details.
func (t trustedPublishing) Exchange(ctx context.Context, _ *http.Request, p formats.TrustedExchange) (formats.TrustedToken, error) {
	if !t.cfg.Enabled {
		return formats.TrustedToken{}, errs.E(errs.NotFound, errs.CodeNotFound, "The CI token exchange is switched off on this installation (ci.exchange.enabled).")
	}
	if t.x == nil {
		return formats.TrustedToken{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "The exchange is not available on this replica.", errs.WithRetryAfter(5*time.Second))
	}
	var ttl *int64
	if p.TTL > 0 {
		s := int64(p.TTL / time.Second)
		ttl = &s
	}
	binding := &ci.PackageBinding{Format: string(p.Format), Name: p.Package}
	if !p.Repository.IsZero() {
		binding.Repository = p.Repository.String()
	}
	if p.Format == npmformat.ID {
		binding.Event = audit.EventNPMTrustedExchange
	}
	res, err := t.x.Exchange(ctx, ci.ExchangeRequest{
		GrantType: ci.GrantTypeTokenExchange, SubjectToken: p.IDToken, SubjectTokenType: ci.TokenTypeIDToken, TTLSeconds: ttl,
		Package: binding, Source: httpcaller.SourceFrom(ctx),
	})
	if err != nil {
		return formats.TrustedToken{}, t.refusal(err)
	}
	return formats.TrustedToken{Token: res.AccessToken, ExpiresIn: time.Duration(res.ExpiresIn) * time.Second}, nil
}

// refusal turns a refusal of the CI exchange into the answer of R-NPM-022 and R-VSX-027: 401 for an ID token the exchange does not accept, 403
// when no mapping grants the package, 400 for a request that cannot succeed, the exchange's 429 and 503 with their Retry-After. The
// message is the exchange's description with its reason, which ci.exchange.expose_reason false leaves out as on the generic route
// (R-CI-008); the audit trail and the log keep it either way.
func (t trustedPublishing) refusal(err error) error {
	var ee *ci.ExchangeError
	if !errors.As(err, &ee) {
		return errs.E(errs.Internal, errs.CodeInternal, "The exchange failed; the request ID names it in the log.", errs.WithCause(err))
	}
	kind, code := refusalKind(ee.Reason)
	msg := "The exchange was refused; the request ID names the reason in the audit trail."
	if t.cfg.ExposeReason || kind == errs.RateLimited || kind == errs.Unavailable {
		msg = ee.Description + " (reason: " + string(ee.Reason) + ")"
	}
	var opts []errs.Option
	if ee.RetryAfter > 0 && (kind == errs.RateLimited || kind == errs.Unavailable) {
		opts = append(opts, errs.WithRetryAfter(ee.RetryAfter))
	}
	if ee.Err != nil {
		opts = append(opts, errs.WithCause(ee.Err))
	}
	return errs.E(kind, code, msg, opts...)
}

// refusalKind is the status class of a reason of the exchange in the answer of a publishing client.
func refusalKind(r reason.Reason) (errs.Kind, string) {
	switch r {
	case reason.SubjectTokenMalformed, reason.WrongSubjectTokenType, reason.AlgorithmNotAllowed, reason.TokenTypeNotAllowed,
		reason.UnknownIssuer, reason.IssuerDisabled, reason.IssuerMismatch, reason.SignatureInvalid, reason.UnknownSigningKey,
		reason.AudienceInvalid, reason.AudienceNotExclusive, reason.TokenExpired, reason.TokenNotYetValid, reason.IssuedInFuture,
		reason.RequiredClaimMissing, reason.SubjectTokenReplayed, reason.SubjectTokenPredatesRestore, reason.SubjectTokenExpiresTooSoon:
		return errs.Unauthenticated, errs.CodeUnauthenticated
	case reason.NoMatchingMapping, reason.ScopeNotGranted, reason.ForkPipelineRefused, reason.GrantRenderFailed:
		return errs.Forbidden, errs.CodeForbidden
	}
	switch status, _ := r.OAuth(); status {
	case http.StatusBadRequest:
		return errs.Invalid, errs.CodeInvalid
	case http.StatusTooManyRequests:
		return errs.RateLimited, errs.CodeRateLimited
	case http.StatusServiceUnavailable:
		return errs.Unavailable, errs.CodeUnavailable
	}
	return errs.Internal, errs.CodeInternal
}
