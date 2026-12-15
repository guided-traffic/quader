package app

import (
	"context"
	"net/netip"
	"slices"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// The command-line login (identity-and-authentication.md R-AUTH-034, R-AUTH-035, R-AUTH-036): one service per process, built at its
// first use over the token service of the identity area and the limiters of the limits area. The npm routes reach it through the
// format host (Host.Logins, ADR-334), the poll route /auth/cli/ through the login handler, and the device grant and the approval
// through the management API. A replica without a client listener builds none: it serves none of them.

type cliLoginState struct {
	cliLoginOnce sync.Once
	cliLoginSvc  *clilogin.Service
}

// cliLoginService returns the process's command-line login, nil on a process without the database, the token service or the limiters
// (a worker, the shell profile), which then serves none of its routes.
func (a *App) cliLoginService() *clilogin.Service {
	a.cliLoginOnce.Do(func() {
		db := a.database()
		id, lim := part[identityArea](a.parts), part[limitsArea](a.parts)
		if db == nil || id.tokens == nil || lim.set == nil {
			return
		}
		var reg prometheus.Registerer
		if a.tele != nil {
			reg = a.tele.metrics.Registry()
		}
		cfg := a.cfg.Auth
		exempt := cfg.RateLimit.ExemptPrefixes()
		svc, err := clilogin.New(clilogin.Options{
			DB: db, Tokens: id.tokens, Audit: a.auditRecorder(), UIBaseURL: a.cfg.Server.BaseURL, Config: cfg.CLILogin, Clients: cfg.Clients,
			Scope: TokenScopeOptions(a.cfg), CodeFailures: lim.deviceCodes, AuthMetrics: id.metrics, Metrics: reg,
			Starts: takeLimiter{lim.flowStarts},
			// The legacy login's password is a token: a refused one counts against the address's failed-credential budget, as one the
			// authentication stage refuses does (R-AUTH-038).
			Throttle: func(addr netip.Addr) token.Throttle { return auth.NewAddressThrottle(lim.failures, addr, exempt, "") },
		})
		if err != nil {
			a.log.Error("the command-line login could not be built; its routes answer 503", "error", err)
			return
		}
		a.cliLoginSvc = svc
	})
	return a.cliLoginSvc
}

// hostLogins is the command-line login as the format host hands it to a format's identity routes (formats.CommandLineLogins): the
// request's repository, base URL, client address and credential, read from the request the dispatcher built.
type hostLogins struct{ a *App }

var _ formats.CommandLineLogins = hostLogins{}

func (h hostLogins) svc() (*clilogin.Service, error) {
	if s := h.a.cliLoginService(); s != nil {
		return s, nil
	}
	_, _, err := formats.NoCommandLineLogins().StartWeb(context.Background(), nil)
	return nil, err
}

// StartWeb implements formats.CommandLineLogins: npm's web login at the addressed repository (R-AUTH-034 step 1), on the web interface's
// origin the request's endpoint names (Q-EP-111). An endpoint that names no page of the web interface (endpoints.md Q-EP-112) offers
// none and answers as a switched-off web login does, 404, so npm falls back to its legacy login.
func (h hostLogins) StartWeb(ctx context.Context, rq *formats.Request) (string, string, error) {
	info := httpserver.InfoFrom(ctx)
	if info.NoPageLinks {
		return "", "", errs.E(errs.NotFound, errs.CodeNotFound,
			"npm's web login is not offered on this endpoint, which names no page of the web interface: log in with an access token as password.")
	}
	svc, err := h.svc()
	if err != nil {
		return "", "", err
	}
	out, err := svc.StartNpm(ctx, clilogin.NpmStart{
		Repository: rq.Addressed().String(), UIBaseURL: info.UIBaseURL, Addr: info.Client, UserAgent: rq.UserAgent(),
	})
	return out.LoginURL, out.DoneURL, err
}

// Legacy implements formats.CommandLineLogins: npm's legacy login (R-AUTH-035).
func (h hostLogins) Legacy(ctx context.Context, _ *formats.Request, password string) (string, error) {
	svc, err := h.svc()
	if err != nil {
		return "", err
	}
	return svc.Legacy(ctx, password, httpserver.InfoFrom(ctx).Client, caller.SourceFrom(ctx))
}

// Logout implements formats.CommandLineLogins: npm logout revokes the token that authenticates the request (R-AUTH-035). A failure is
// logged and never answered.
func (h hostLogins) Logout(ctx context.Context, _ *formats.Request, tok string) {
	svc := h.a.cliLoginService()
	if svc == nil {
		return
	}
	p := caller.PrincipalFrom(ctx)
	caller := principal.Caller{Actor: edge.ActorFrom(p), Source: caller.SourceFrom(ctx)}
	if err := svc.Logout(ctx, p.Credential.TokenID, caller, tok); err != nil {
		httpserver.Logger(ctx).Warn("npm logout could not revoke its token; the client was answered 200 as always", "error", err)
	}
}

// CodeLogin implements formats.CommandLineLogins: terraform login's authorization code login (R-AUTH-036), offered where the request's
// endpoint is configured with the management API, which holds both endpoints (the replicas of the role api serve it, whichever replica
// answers the discovery document), and takes the personal access token the login mints (Q-TF-91). A Bastion's forward gets none: the
// Bastion's host serves no login, and a Bastion keeps the document for every caller (bastion.md R-BAS-005, R-BAS-013). Nor does an
// endpoint that names no page of the web interface (endpoints.md Q-EP-112): the login's approval is such a page.
func (h hostLogins) CodeLogin(ctx context.Context, _ *formats.Request) (formats.CodeLogin, bool) {
	ep := httpserver.EndpointFrom(ctx)
	if ep == nil || h.a.cliLoginService() == nil || !slices.Contains(ep.ConfiguredSurface(), "api") || !slices.Contains(ep.TokenTypes(), "pat") ||
		httpserver.InfoFrom(ctx).NoPageLinks {
		return formats.CodeLogin{}, false
	}
	if _, bastion := bastionmain.RecognitionFrom(ctx); bastion {
		return formats.CodeLogin{}, false
	}
	return formats.CodeLogin{
		Client: clilogin.TerraformClient, AuthorizationPath: clilogin.CodeAuthorizePath, TokenPath: clilogin.CodeTokenPath,
		PortMin: clilogin.TerraformPortMin, PortMax: clilogin.TerraformPortMax,
	}, true
}
