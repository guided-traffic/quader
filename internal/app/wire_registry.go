package app

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/registry"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/config"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	ociformat "github.com/guided-traffic/quader/internal/formats/oci"
	ollamaformat "github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
)

// The registry root of an endpoint (R-OCI-001, R-OCI-003, Q-OCI-100): one enforcement point of the registry tokens' grants, the
// token service, the version check, the catalog, and the dispatcher's handler for everything below /v2/, mounted through the
// enforcement point as the only handler there. An endpoint whose surface leaves out the packages family has none, and the
// route table then admits no pattern below /v2/ (rt.registry stays nil); a replica without a format host (the shell profile)
// serves no registry either.

// The OCI data port offers the page of image names the catalog reads (R-OCI-017).
var _ registry.CatalogStore = (*ocidata.Store)(nil)

// ociUploadStart and ollamaUploadStart are the routes that start an upload and may mount a blob (R-OCI-012, R-OLL-008);
// ociManifestByDigest and ociBlobGet are the two routes a scan token reaches (R-OCI-037).
const (
	ociUploadStart      = "oci.upload.start"
	ollamaUploadStart   = "ollama.upload.start"
	ociManifestByDigest = "oci.manifest.get.digest"
	ociBlobGet          = "oci.blob.get"
)

// registerRegistry mounts the registry root on the router of one endpoint and sets rt.registry.
func (a *App) registerRegistry(rt *endpointRuntime, router *httpserver.Router) error {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil || !rt.ep.Serves(config.SurfacePackages) {
		return nil
	}
	f := disp.RegistryFormat()
	if f == nil {
		return nil
	}
	// The binding of the host root as the match of /v2/ reads it: for a repository of the registry root's format (R-OCI-029) or of a
	// format that declares BoundRegistry (R-EP-022). On a host of the latter the catalog's bound repository is of no format it lists,
	// so it answers an empty catalog.
	bound := func(r *http.Request) (qname.Repo, bool, error) {
		repo, _, ok, err := disp.RegistryBinding(r)
		return repo, ok, err
	}
	au := a.authStage()
	stage, ok := au.stage.(*auth.Stage)
	if !ok || au.registry == nil {
		return errors.New("registry root: the authentication stage has no registry signer")
	}
	repos, decider := part[repositoryArea](a.parts).reader, part[filesArea](a.parts).decider
	metrics, err := a.registryTokenMetrics()
	if err != nil {
		return err
	}
	enforcer, err := registry.NewEnforcer(registry.EnforcerOptions{
		Matcher: disp, WriteError: f.WriteError, ValidName: ociformat.ValidName,
		Log: a.log.With("component", "registry"), Repos: repos,
		// Each route below /v2/ that takes a mount, with its format's reading of the source (Q-OCI-102).
		MountSources: map[string]registry.MountSource{ociUploadStart: ociformat.MountSource, ollamaUploadStart: ollamaformat.MountSource},
		// The two routes a scan token reaches (R-OCI-037, Q-OCI-227).
		Pinned: registry.PinnedRoutes{Manifest: ociManifestByDigest, Blob: ociBlobGet},
	})
	if err != nil {
		return err
	}
	token, err := registry.NewToken(registry.TokenOptions{
		Authenticate: a.registryTokenAuth(rt, stage), Signer: au.registry, Decider: decider, Repos: repos,
		Format: string(f.Descriptor().ID), ValidName: ociformat.ValidName, Documents: registry.NewDocuments(f), Metrics: metrics, Audit: a.auditRecorder(),
		WriteError: f.WriteError, Bound: disp.RegistryBinding, Log: a.log.With("component", "registry-token"),
		IsAdministrator: func(r *http.Request, p caller.Principal) bool {
			return a.isAdministrator(part[authzArea](a.parts))(r.WithContext(caller.WithPrincipal(r.Context(), p)))
		},
	})
	if err != nil {
		return err
	}
	store, ok := part[formatPortsArea](a.parts).bindings.Get(f.Descriptor().ID).(registry.CatalogStore)
	if !ok {
		return fmt.Errorf("registry root: the data port of %s offers no page of image names for the catalog", f.Descriptor().ID)
	}
	catalog, err := registry.NewCatalog(registry.CatalogOptions{
		Repos: repos, Decider: decider, Store: store, Format: string(f.Descriptor().ID), Documents: registry.NewDocuments(f), Bound: bound, WriteError: f.WriteError,
	})
	if err != nil {
		return err
	}
	if err := registry.Register(registry.RegisterOptions{
		Router: router, Enforcer: enforcer, Dispatcher: disp, Format: f,
		Version: registry.NewVersion(registry.VersionOptions{WriteError: f.WriteError}), Catalog: catalog, Token: token,
	}); err != nil {
		return fmt.Errorf("registry root of endpoint %s: %w", rt.cfg.Name, err)
	}
	rt.registry = enforcer
	return nil
}

// registryTokenMetrics is the one set of counters of the token service, shared by every endpoint (R-OCI-034): it registers on
// the metrics registry once.
func (a *App) registryTokenMetrics() (*registrytoken.Metrics, error) {
	if a.registryMetrics != nil {
		return a.registryMetrics, nil
	}
	m, err := registrytoken.NewMetrics(a.tele.metrics.Registry())
	if err != nil {
		return nil, err
	}
	a.registryMetrics = m
	return m, nil
}

// registryTokenAuth runs the one credential of a token request through the authentication stage with the rules of the endpoint
// (R-OCI-004 step 3, Q-OCI-51) and converts the result to the caller the chain stores, as the chain's stage does: the minimum
// epoch of the request is read into the principal (R-AUTHZ-032), and the caller is recorded for the request log, so a token
// request the service authenticated names its caller there. The chain does not authenticate this route, so the endpoint's class and
// stage 7 see the client address; the token service charges the caller this returns itself (registry.Token, R-EP-015, R-LIM-003).
func (a *App) registryTokenAuth(rt *endpointRuntime, stage *auth.Stage) func(*http.Request, auth.Presented) (caller.Principal, error) {
	rules := a.credentialRules(rt)
	return func(r *http.Request, c auth.Presented) (caller.Principal, error) {
		p, err := withMinEpoch(func(r *http.Request) (caller.Principal, error) {
			res, err := stage.AuthenticateTokenRequest(r, rules, c)
			if err != nil {
				return caller.Principal{}, err
			}
			return principalFromResult(res), nil
		})(r)
		if err == nil {
			recordPrincipal(r, p)
		}
		return p, err
	}
}

// registryScope is the stage's Options.RegistryScope: the scope entry the challenge of a request below /v2/ names, from the
// enforcement point of the endpoint the request arrived on (the dispatcher's match and the mounted route's action).
func (a *App) registryScope(r *http.Request) string {
	ep := httpserver.EndpointFrom(r.Context())
	if ep == nil {
		return ""
	}
	for _, rt := range a.eps {
		if rt.cfg.Name == ep.Name() {
			return rt.registry.Scope(r)
		}
	}
	return ""
}
