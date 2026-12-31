package v1

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// The CI snippet operation (R-API-035, R-UI-035; R-CI-027 is the broader P1 requirement), work package W3. The
// answer is text/plain (writeSnippet) and holds no secret; the format parameter is npm, nuget or terraform, and tier=provisioning
// names a provisioning choice, whose job runs Terraform (R-TFP-012). A project administrator reads the snippet of a mapping of its
// own tier through the project route (Q-CI-26).

// terraformTokenPrefix is the prefix of the variable Terraform and OpenTofu read a host's token from (formats/terraform.md
// R-TF-009): the protocol's name, which the format's setup templates write as well.
const terraformTokenPrefix = "TF_TOKEN_" //nolint:gosec // the prefix of an environment variable's name, not a credential

func (s *Server) snippetRequest(ctx context.Context, kind, mapping string, format *string) ci.SnippetRequest {
	return ci.SnippetRequest{Kind: kind, Mapping: mapping, Format: derefStr(format), Hosts: func() (ci.SnippetHosts, error) {
		return s.snippetHosts(ctx)
	}}
}

// snippetHosts picks the hosts a CI snippet names, by the choice and the rule for who is told of the client setup (clientsHost): the
// exchange, the API and the registry each on an endpoint that serves the family and takes a CI token (Q-EP-65420). The API is asked on
// the exchange's host where that one serves it, so a job reaches as few hosts as it can.
func (s *Server) snippetHosts(ctx context.Context) (ci.SnippetHosts, error) {
	const what = "The CI snippet"
	exchange := s.hostOf(ctx, config.SurfaceCIExchange, qname.Repo{}, takesCIToken)
	if exchange.none {
		return ci.SnippetHosts{}, ci.HostUnknown("the token exchange")
	}
	base, err := exchange.base(ctx, what)
	if err != nil {
		return ci.SnippetHosts{}, err
	}
	out := ci.SnippetHosts{Exchange: strings.TrimSuffix(base, "/")}
	api := exchange
	if exchange.other != nil && !exchange.other.Serves(config.SurfaceAPI) {
		api = s.hostOf(ctx, config.SurfaceAPI, qname.Repo{}, takesCIToken)
	}
	if !api.none {
		if base, err = api.base(ctx, what); err != nil {
			return ci.SnippetHosts{}, err
		}
		out.API = strings.TrimSuffix(base, "/")
	}
	out.Registry = func(repo qname.Repo) (ci.SnippetRegistry, error) {
		h := s.hostOf(ctx, config.SurfacePackages, repo, takesCIToken)
		if h.none {
			if repo.IsZero() {
				return ci.SnippetRegistry{}, ci.HostUnknown("packages")
			}
			return ci.SnippetRegistry{}, ci.HostUnknown("the packages of " + repo.String())
		}
		base, err := h.base(ctx, what)
		if err != nil {
			return ci.SnippetRegistry{}, err
		}
		reg := ci.SnippetRegistry{BaseURL: strings.TrimSuffix(base, "/")}
		_, reg.ReadOnly = h.endpoint(ctx)
		if !repo.IsZero() {
			// The host the endpoint binds to the repository, as the setup page names it (ADR-346).
			reg.Host = s.boundHost(ctx, h, repo)
			reg.TokenVariable = formats.HostVariable(terraformTokenPrefix, reg.Host)
		}
		return reg, nil
	}
	return out, nil
}

// writeSnippet answers the text of a snippet. It is plain text that nothing interprets: the content type is
// text/plain with nosniff. The text is made of the base URL, names that match the patterns of mappings, issuers
// and repositories, and three stored values of free text, the issuer's audience and the branch and the environment
// a mapping pins, each written as a quoted YAML scalar (ci.Snippet); never of a request body.
func writeSnippet(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(text)) //nolint:gosec // G705: text/plain with nosniff; the text is made of validated names, configuration and quoted stored values
}

// GetCiSnippet implements GET /api/v1/ci/issuers/{issuer}/snippets/{kind}.
func (s *Server) GetCiSnippet(w http.ResponseWriter, r *http.Request, issuer, kind string, params gen.GetCiSnippetParams) {
	svc, err := s.ciMappingService()
	var text string
	if err == nil {
		var format *string
		if params.Format != nil {
			f := string(*params.Format)
			format = &f
		}
		req := s.snippetRequest(r.Context(), kind, params.Mapping, format)
		if params.Tier != nil {
			req.Tier = *params.Tier
		}
		text, err = svc.Snippet(r.Context(), issuer, req)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeSnippet(w, text)
}
