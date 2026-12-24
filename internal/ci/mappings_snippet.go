package ci

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The CI snippet (R-API-035, R-UI-035, R-CI-027): for one mapping a `.gitlab-ci.yml` fragment (built from the
// reference pipeline of R-CI-028), a GitHub Actions workflow or a `bitbucket-pipelines.yml` fragment: the request of
// the ID token with the issuer's first allowed audience, the exchange, the client configuration for npm, NuGet or
// Terraform for the repositories the mapping's grants name, and the revocation as the last step. Each kind is offered for the issuers
// of its profile only; a recipe's job side is a manual page. It holds no secret: a token never appears in it, only the
// variables of the job.

// Snippet kinds and formats.
const (
	SnippetGitLabCI           = "gitlab-ci"
	SnippetGitHubActions      = "github-actions"
	SnippetBitbucketPipelines = "bitbucket-pipelines"
	FormatNPM                 = "npm"
	FormatNuGet               = "nuget"
	FormatTerraform           = "terraform"
)

// SnippetKinds are the snippet kinds of R-CI-027.
func SnippetKinds() []string {
	return []string{SnippetGitLabCI, SnippetGitHubActions, SnippetBitbucketPipelines}
}

// The protocol addresses of a repository carry its project (R-ARCH-005): /api/<format>/<project>/<key>/.
const (
	npmBaseTemplate   = "/api/npm/{project}/{key}/"
	nugetBaseTemplate = "/api/nuget/{project}/{key}/"
)

// placeholderRepo stands for the repository the administrator names when the mapping's grants name none.
var placeholderRepo = qname.Repo{Project: "<project>", Key: "<repository>"}

// protocolBase is the base path of the repository in the template; the placeholder is written as it is.
func protocolBase(tmpl string, r qname.Repo) string {
	if r == placeholderRepo {
		return strings.NewReplacer("{project}", r.Project, "{key}", r.Key).Replace(tmpl)
	}
	return qname.ProtocolBase(tmpl, r)
}

// Snippet renders the CI snippet of a mapping as text/plain. The mapping must exist on the issuer, in the
// tier of req.Project (the system tier when it is empty) or, with req.Tier, among the provisioning choices of the issuer or of
// req.Project, or in a delegation's tier.
func (s *MappingService) Snippet(ctx context.Context, issuer string, req SnippetRequest) (string, error) {
	provisioning := req.Tier == TierProvisioning
	delegation := delegationOf(req.Tier)
	format := req.Format
	switch {
	case format == "" && provisioning:
		format = FormatTerraform
	case format == "":
		format = FormatNPM
	}
	var bad []errs.FieldError
	switch {
	case req.Tier != "" && !provisioning && delegation == "":
		bad = append(bad, errs.InvalidValue("tier", errs.ReasonSyntax, "A snippet names the tier provisioning or delegation:<id>; without it the snippet is of the system tier's mapping."))
	case delegation != "" && req.Project != "":
		bad = append(bad, errs.InvalidValue("tier", errs.ReasonNotForKind, "A project's snippet names no delegation."))
	case provisioning && format != FormatTerraform:
		// Q-CI-140: a provisioning choice's job runs Terraform or OpenTofu with Quader's provider.
		bad = append(bad, errs.InvalidValue("format", errs.ReasonNeedsOther, "The job of a provisioning choice runs Terraform: format=terraform."))
	}
	if !slices.Contains(SnippetKinds(), req.Kind) {
		bad = append(bad, errs.NotOneOf("kind", SnippetKinds()...))
	}
	if format != FormatNPM && format != FormatNuGet && format != FormatTerraform {
		bad = append(bad, errs.NotOneOf("format", FormatNPM, FormatNuGet, FormatTerraform))
	}
	if req.Mapping == "" {
		bad = append(bad, errs.Required("mapping", "Name the mapping the snippet is for."))
	}
	if err := mappingViolation(bad); err != nil {
		return "", err
	}
	tier := TierSystem
	switch {
	case req.Project != "":
		tier = ProjectTier(req.Project)
	case provisioning:
		tier = TierProvisioning
	case delegation != "":
		tier = req.Tier
	}
	m, err := s.getAt(ctx, issuer, tier, req.Mapping, provisioning && req.Project != "")
	if err != nil {
		return "", err
	}
	var is Issuer
	var formats map[qname.Repo]string
	err = s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.CiIssuerByName(ctx, issuer)
		if err != nil {
			return err
		}
		keys, _ := literalRepositories(m)
		names := make([]string, len(keys))
		for i, k := range keys {
			names[i] = k.String()
		}
		frows, err := qs.CiRepositoryFormats(ctx, names)
		if err != nil {
			return err
		}
		formats = map[qname.Repo]string{}
		for _, r := range frows {
			repo, err := qname.ParseRepo(r.Name)
			if err != nil {
				return err
			}
			formats[repo] = r.Format
		}
		if len(rows) == 0 {
			return notFound(issuer)
		}
		is = toIssuer(q.CiIssuerByIDRow(rows[0]))
		if is.Profile().Snippet != req.Kind {
			return mappingViolation([]errs.FieldError{field("/kind", errs.ReasonNotForKind, "The snippet "+req.Kind+" is not offered for this issuer: each CI system has its own, and a generic issuer's job side is a page of the manual.")})
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	req.Format = format
	return renderKind(req.Kind, snippetInputOf(s.o.BaseURL, is, m, formats, req)), nil
}

// snippetInputOf is what a snippet is rendered from: the issuer's first allowed audience, the one a job asks for, and its profile's
// roles; the mapping; the formats of the repositories its grants name.
func snippetInputOf(baseURL string, is Issuer, m Mapping, formats map[qname.Repo]string, req SnippetRequest) snippetInput {
	var audience string
	if len(is.AllowedAudiences) > 0 {
		audience = is.AllowedAudiences[0]
	}
	return snippetInput{
		BaseURL: strings.TrimRight(baseURL, "/"), Audience: audience, Issuer: is.Name, Mapping: m, Format: req.Format, Formats: formats,
		Roles: is.Profile().Roles, Registry: req.Registry, Provisioning: req.Tier == TierProvisioning,
	}
}

// renderKind renders the snippet of the kind: GitLab's, GitHub's or Bitbucket's file.
func renderKind(kind string, in snippetInput) string {
	switch kind {
	case SnippetGitHubActions:
		return renderGitHubSnippet(in)
	case SnippetBitbucketPipelines:
		return renderBitbucketSnippet(in)
	}
	return renderSnippet(in)
}

// yamlString is a stored value, or a text that holds one, as a double-quoted YAML scalar, so that no text of an audience, a branch or an
// environment is read as YAML (Q-CI-201). Go's quoted form is one: every escape it writes is an escape of YAML too.
func yamlString(s string) string { return strconv.Quote(s) }

type snippetInput struct {
	BaseURL  string
	Audience string
	Issuer   string
	Mapping  Mapping
	Format   string
	// Formats is the format of each literal repository of the mapping that exists; the snippet configures the
	// repositories of the client's format only.
	Formats map[qname.Repo]string
	// Roles are the issuer profile's (R-CI-031): the protection claim the job's rules test.
	Roles claims.Roles
	// Registry is SnippetRequest.Registry: the bound host of a Terraform repository and its token variable.
	Registry func(qname.Repo) (host, tokenVariable string)
	// Provisioning is the job of a provisioning choice (terraform-provider.md R-TFP-012, Q-CI-140): the exchange asks for
	// admin read and the choice's lifetime, the job exports the provider's endpoint and runs init, plan and apply.
	Provisioning bool
}

// literalRepositories are the repositories the mapping's inline grants name literally, in the order of the
// grants, each once, with whether any grant of that repository writes. A grant of a system mapping names
// `<project>/<key>`, one of a project's mapping the bare key of its project. A pattern, a class or a template
// names no repository the snippet could configure.
func literalRepositories(m Mapping) (keys []qname.Repo, writes map[qname.Repo]bool) {
	writes = map[qname.Repo]bool{}
	in := qname.Context{Project: m.Project}
	for _, ig := range m.Grants.Inline {
		for _, r := range ig.Repositories {
			if strings.Contains(r, "{{") {
				continue
			}
			sel, err := qname.ParseSelector(r, in)
			if err != nil || sel.Kind != qname.SelectorKey {
				continue
			}
			repo := qname.Repo{Project: sel.Project, Key: sel.Key}
			if _, seen := writes[repo]; !seen {
				keys = append(keys, repo)
				writes[repo] = false
			}
			writes[repo] = writes[repo] || ig.Writes()
		}
	}
	return keys, writes
}

func renderSnippet(in snippetInput) string {
	host := in.host()
	keys, writes := in.keys()
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w("# Quader: CI snippet for %s %q of the CI issuer %q (%s).", in.what(), in.Mapping.Name, in.Issuer, in.Format)
	w("# It holds no secret. The ID token and the CI token exist only inside the job; the CI token is revoked as its last step.")
	w("stages: [%s]", in.stage())
	w("")
	w("variables:")
	w("  QUADER_URL: %q", in.BaseURL)
	w("")
	w("# Hidden job: requests the ID token and exchanges it in before_script.")
	w(".quader:")
	w("  id_tokens:")
	w("    QUADER_ID_TOKEN:")
	w("      aud: %s", yamlString(in.Audience))
	w("  before_script:")
	w("    - |")
	lines(&b, "      ", installTools())
	w("    - |")
	lines(&b, "      ", exchangeScript("$QUADER_ID_TOKEN", in.exchangeParams()))
	w("      export QUADER_TOKEN")
	w("      unset response QUADER_ID_TOKEN")
	w("")
	switch in.Format {
	case FormatNuGet:
		writeNuGetJob(w, in, host, keys, writes)
	case FormatTerraform:
		writeTerraformJob(w, in)
	default:
		writeNPMJob(w, in, host, keys, writes)
	}
	return b.String()
}

// stage is the one stage of the GitLab snippet: a package client publishes, a Terraform job provisions.
func (in snippetInput) stage() string {
	if in.Format == FormatTerraform {
		return "provision"
	}
	return "publish"
}

// what names the mapping in the snippet's first line: a provisioning choice is called so on its screen (R-CI-040).
func (in snippetInput) what() string {
	if in.Provisioning {
		return "the provisioning choice"
	}
	return "the mapping"
}

// lines writes each line with the indent, unformatted: a line of the shell may hold a %.
func lines(b *strings.Builder, indent string, ls []string) {
	for _, l := range ls {
		b.WriteString(indent + l + "\n")
	}
}

// publishTarget is the repository the job publishes to: the first literal repository a grant writes to,
// else the first literal repository, else a placeholder the administrator names.
func publishTarget(keys []qname.Repo, writes map[qname.Repo]bool) (qname.Repo, bool) {
	for _, k := range keys {
		if writes[k] {
			return k, true
		}
	}
	if len(keys) > 0 {
		return keys[0], false
	}
	return placeholderRepo, false
}

// keys are the literal repositories of the mapping in the client's format, and which of them a grant writes to.
func (in snippetInput) keys() ([]qname.Repo, map[qname.Repo]bool) {
	all, writes := literalRepositories(in.Mapping)
	var keys []qname.Repo
	for _, k := range all {
		if in.Formats[k] == in.Format {
			keys = append(keys, k)
		}
	}
	return keys, writes
}

// host is the host of the base URL, as the npm auth lines name it.
func (in snippetInput) host() string {
	if u, err := url.Parse(in.BaseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return in.BaseURL
}

// provisioningRules runs the job of a provisioning choice only where its token can match: on the branch the choice pins, and
// protected where the choice requires it.
func provisioningRules(in snippetInput, w func(string, ...any)) {
	var cond []string
	if branch := pinnedBranch(in); branch != "" {
		cond = append(cond, fmt.Sprintf("$CI_COMMIT_BRANCH == %q", branch))
	}
	if in.Mapping.Match.RequiresTrue(in.Roles.Protection) {
		cond = append(cond, `$CI_COMMIT_REF_PROTECTED == "true"`)
	}
	if len(cond) == 0 {
		return
	}
	w("  rules:")
	w("    - if: %s   # the choice's pins", yamlString(strings.Join(cond, " && ")))
}

func jobRules(in snippetInput, w func(string, ...any)) {
	if in.Mapping.Match.RequiresTrue(in.Roles.Protection) {
		w("  rules:")
		w("    - if: $CI_COMMIT_REF_PROTECTED == \"true\"   # the mapping requires a protected ref")
	}
}

func writeNPMJob(w func(string, ...any), in snippetInput, host string, keys []qname.Repo, writes map[qname.Repo]bool) {
	target, canWrite := publishTarget(keys, writes)
	w("publish-npm:")
	w("  stage: publish")
	w("  image: node:24-bookworm   # example")
	w("  extends: .quader")
	jobRules(in, w)
	w("  script:")
	w("    # npm expands ${QUADER_TOKEN} at run time; the token is never written to disk.")
	w("    - |")
	w("      cat > .npmrc <<'EOF'")
	w("      registry=%s%s", in.BaseURL, protocolBase(npmBaseTemplate, target))
	for _, k := range keys {
		w("      //%s%s:_authToken=${QUADER_TOKEN}", host, protocolBase(npmBaseTemplate, k))
	}
	if len(keys) == 0 {
		w("      //%s%s:_authToken=${QUADER_TOKEN}", host, protocolBase(npmBaseTemplate, target))
	}
	w("      EOF")
	w("    - npm ci")
	if canWrite {
		w("    - npm publish --registry %s%s", in.BaseURL, protocolBase(npmBaseTemplate, target))
	} else {
		w("    # The mapping's grants name no repository this job can publish to; add your npm commands here.")
	}
	revocation(w)
}

func writeNuGetJob(w func(string, ...any), in snippetInput, host string, keys []qname.Repo, writes map[qname.Repo]bool) {
	_ = host
	target, canWrite := publishTarget(keys, writes)
	w("push-nuget:")
	w("  stage: publish")
	w("  image: mcr.microsoft.com/dotnet/sdk:10.0   # example")
	w("  extends: .quader")
	jobRules(in, w)
	w("  script:")
	w("    # nuget.config reads %%QUADER_TOKEN%% for restores; put this file in the repository root (developers use their personal access token in QUADER_TOKEN):")
	w("    #")
	w(`    #   <?xml version="1.0" encoding="utf-8"?>`)
	w("    #   <configuration>")
	w("    #     <packageSources>")
	w("    #       <clear />")
	w(`    #       <add key="quader" value="%s%sv3/index.json" />`, in.BaseURL, protocolBase(nugetBaseTemplate, target))
	w("    #     </packageSources>")
	w("    #     <packageSourceCredentials>")
	w("    #       <quader>")
	w(`    #         <add key="Username" value="ci" />`)
	w(`    #         <add key="ClearTextPassword" value="%%QUADER_TOKEN%%" />`)
	w("    #       </quader>")
	w("    #     </packageSourceCredentials>")
	w("    #   </configuration>")
	w("    - dotnet restore")
	w("    - dotnet pack -c Release -o out --no-restore -p:PackageVersion=\"${CI_COMMIT_TAG#v}\"")
	if canWrite {
		// dotnet takes the API key only as an argument (Q-UI-1336); the job's container runs nothing of anybody else.
		w("    # dotnet takes the API key only as an argument; the job's container shows it to nobody else.")
		w("    - >-")
		w("      dotnet nuget push \"out/*.nupkg\"")
		w("      --source \"$QUADER_URL%sv3/index.json\"", protocolBase(nugetBaseTemplate, target))
		w("      --api-key \"$QUADER_TOKEN\"")
	} else {
		w("    # The mapping's grants name no repository this job can push to; add your dotnet commands here.")
	}
	revocation(w)
}

// writeTerraformJob is the job of a Terraform configuration (formats/terraform.md R-TF-009, R-TF-012, Q-TF-10): the token of the
// exchange for the bound host, then init; a provisioning choice's job (terraform-provider.md R-TFP-012) runs plan and apply after it,
// in the environment and on the branch the choice pins. The image's entrypoint is terraform, so the job clears it for the shell.
func writeTerraformJob(w func(string, ...any), in snippetInput) {
	w("provision-terraform:")
	w("  stage: provision")
	w("  image:")
	w("    name: hashicorp/terraform:1.17   # example")
	w("    entrypoint: [\"\"]")
	w("  extends: .quader")
	script := terraformScript(in)
	if in.Provisioning {
		if env := pinnedEnvironment(in); env != "" {
			w("  environment: %s   # the choice pins it; the ID token names it", yamlString(env))
		}
		provisioningRules(in, w)
		script = provisioningScript(in)
	} else {
		jobRules(in, w)
	}
	w("  script:")
	for _, step := range script {
		switch {
		case strings.HasPrefix(step, "#"):
			w("    %s", step)
		case strings.Contains(step, "\n"):
			w("    - |")
			for _, l := range strings.Split(strings.TrimSuffix(step, "\n"), "\n") {
				w("      %s", l)
			}
		default:
			w("    - %s", step)
		}
	}
	revocation(w)
}

// revocation is the last line of `script`, not an after_script: after_script runs in a separate shell
// that does not see the variables exported in before_script (R-CI-028).
func revocation(w func(string, ...any)) {
	w("    # Last step: revoke the CI token, so it does not outlive the job (R-CI-017).")
	// A block scalar: a plain scalar with a colon and a space in it ("Authorization: Bearer") is a YAML mapping.
	w("    - |")
	w(`      printf 'Authorization: Bearer %%s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"`)
}
