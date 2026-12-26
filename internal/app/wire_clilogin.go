package app

import (
	"context"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/api/dispatch"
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
		svc, err := clilogin.New(clilogin.Options{
			DB: db, Tokens: id.tokens, Audit: a.auditRecorder(), UIBaseURL: a.cfg.Server.BaseURL, Config: cfg.CLILogin, Clients: cfg.Clients,
			Scope: TokenScopeOptions(a.cfg), CodeFailures: lim.deviceCodes, AuthMetrics: id.metrics, Metrics: reg,
			Starts: takeLimiter{lim.flowStarts}, Revocations: takeLimiter{lim.tokenRevocations},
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

// StartWeb implements formats.CommandLineLogins: npm's web login at the address the request names, which nothing looks up (R-AUTH-034 step 1), on the web interface's
// origin the request's endpoint names (Q-EP-111). An endpoint that names no page of the web interface or would refuse the login's token
// (endpoints.md Q-EP-113) offers none and answers as a switched-off web login does, 404, so npm falls back to its legacy login.
func (h hostLogins) StartWeb(ctx context.Context, rq *formats.Request) (string, string, error) {
	info := httpserver.InfoFrom(ctx)
	if why := httpserver.EndpointFrom(ctx).BrowserLoginRefusal(); why != "" {
		return "", "", errs.E(errs.NotFound, errs.CodeNotFound,
			"npm's web login is not offered on this endpoint, which "+why+": log in with an access token as password.")
	}
	svc, err := h.svc()
	if err != nil {
		return "", "", err
	}
	out, err := svc.StartNpm(ctx, clilogin.NpmStart{
		Repository: rq.Addressed().String(), Host: clilogin.HostOf(info.BaseURL), UIBaseURL: info.UIBaseURL, Addr: info.Client, UserAgent: rq.UserAgent(),
	})
	return out.LoginURL, out.DoneURL, err
}

// Legacy implements formats.CommandLineLogins: npm's legacy login (R-AUTH-035). The body's password is the request's credential: the
// authentication stage decides it with every rule of the endpoint, and the dispatcher the addressed repository for its subject, as on a
// route whose header carries the token. A token of another type than a personal or a service account's is no password here.
func (h hostLogins) Legacy(ctx context.Context, rq *formats.Request, password string) (string, error) {
	svc, err := h.svc()
	if err != nil {
		return "", err
	}
	if err := svc.LegacyOffered(); err != nil {
		return "", err
	}
	authenticate, disp := h.a.legacyLogin(ctx)
	if authenticate == nil {
		return formats.NoCommandLineLogins().Legacy(ctx, rq, password)
	}
	p, err := authenticate(rq.Request, auth.PresentedToken(password))
	if err != nil {
		return "", err
	}
	if t, err := token.Check(password); err != nil || (t != token.TypePAT && t != token.TypeSAT) {
		return "", errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials, "The password is no personal or service-account token.")
	}
	if err := disp.LoginRepository(caller.WithPrincipal(ctx, p), rq.Repo.Format, rq.Addressed()); err != nil {
		return "", err
	}
	return password, nil
}

// legacyLogin returns what decides a legacy login on the endpoint of ctx: the authentication of a presented credential with that
// endpoint's rules, and the dispatcher; nil on a replica that has no authentication stage or no such endpoint.
func (a *App) legacyLogin(ctx context.Context) (func(*http.Request, auth.Presented) (caller.Principal, error), *dispatch.Dispatcher) {
	stage, ok := a.authStage().stage.(*auth.Stage)
	ep, disp := httpserver.EndpointFrom(ctx), part[formatHostArea](a.parts).disp
	if !ok || ep == nil || disp == nil {
		return nil, nil
	}
	for _, rt := range a.eps {
		if rt.cfg.Name == ep.Name() {
			return a.registryTokenAuth(rt, stage), disp
		}
	}
	return nil, nil
}

// Logout implements formats.CommandLineLogins: npm logout revokes the token in its path by value (R-AUTH-035). A failure is logged and
// never answered.
func (h hostLogins) Logout(ctx context.Context, _ *formats.Request, tok string) {
	svc := h.a.cliLoginService()
	if svc == nil {
		return
	}
	by := principal.Caller{Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx)}
	if err := svc.Logout(ctx, by, httpserver.InfoFrom(ctx).Client, tok); err != nil {
		httpserver.Logger(ctx).Warn("npm logout could not revoke its token; the client was answered 200 as always", "error", err)
	}
}

// CodeLogin implements formats.CommandLineLogins: terraform login's authorization code login (R-AUTH-036), offered where the request's
// endpoint offers it (httpserver.Endpoint.OffersCodeLogin, Q-TF-91): the replicas of the role api serve its two endpoints, whichever
// replica answers the discovery document. A Bastion's forward gets none: the Bastion's host serves no login, and a Bastion keeps the
// document for every caller (bastion.md R-BAS-003, R-BAS-013).
func (h hostLogins) CodeLogin(ctx context.Context, _ *formats.Request) (formats.CodeLogin, bool) {
	if !httpserver.EndpointFrom(ctx).OffersCodeLogin() || h.a.cliLoginService() == nil {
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
