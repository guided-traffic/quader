package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/ci"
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

func snippetRequest(ctx context.Context, kind, mapping string, format *string) ci.SnippetRequest {
	return ci.SnippetRequest{Kind: kind, Mapping: mapping, Format: derefStr(format), Registry: func(r qname.Repo) (string, string) {
		// the host the endpoint the snippet is read on binds to the repository, as the setup page names it (ADR-346)
		host := httpserver.BoundHost(ctx, r)
		return host, formats.HostVariable(terraformTokenPrefix, host)
	}}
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
		req := snippetRequest(r.Context(), kind, params.Mapping, format)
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
