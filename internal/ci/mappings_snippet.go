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
	hosts, err := req.Hosts()
	if err != nil {
		return "", err
	}
	in, err := snippetInputOf(hosts, is, m, formats, req)
	if err != nil {
		return "", err
	}
	return renderKind(req.Kind, in), nil
}

// snippetInputOf is what a snippet is rendered from: the issuer's first allowed audience, the one a job asks for, and its profile's
// roles; the mapping; the formats of the repositories its grants name; and the hosts of what the job uses, an error where one has none.
func snippetInputOf(hosts SnippetHosts, is Issuer, m Mapping, formats map[qname.Repo]string, req SnippetRequest) (snippetInput, error) {
	var audience string
	if len(is.AllowedAudiences) > 0 {
		audience = is.AllowedAudiences[0]
	}
	in := snippetInput{
		Exchange: hosts.Exchange, API: hosts.API, Audience: audience, Issuer: is.Name, Mapping: m, Format: req.Format, Formats: formats,
		Roles: is.Profile().Roles, Registries: map[qname.Repo]SnippetRegistry{}, Provisioning: req.Tier == TierProvisioning,
	}
	if in.Provisioning && in.API == "" {
		return snippetInput{}, HostUnknown("the API") // the provider's endpoint, without which the job does nothing
	}
	for _, k := range in.configured() {
		ask := k
		if k == placeholderRepo {
			ask = qname.Repo{}
		}
		reg, err := hosts.Registry(ask)
		if err != nil {
			return snippetInput{}, err
		}
		in.Registries[k] = reg
	}
	return in, nil
}

// configured are the repositories the job's client configuration names: those of the mapping in the client's format, else the placeholder;
// of a Terraform job the first one, and none without one.
func (in snippetInput) configured() []qname.Repo {
	keys, _ := in.keys()
	switch {
	case in.Format == FormatTerraform:
		return keys[:min(len(keys), 1)]
	case len(keys) == 0:
		return []qname.Repo{placeholderRepo}
	}
	return keys
}

// address is the base URL of the repository's registry and its protocol path.
func (in snippetInput) address(tmpl string, r qname.Repo) string {
	return in.Registries[r].BaseURL + protocolBase(tmpl, r)
}

// authLine is the line of .npmrc that gives the token to one repository.
func (in snippetInput) authLine(r qname.Repo) string {
	base := in.Registries[r].BaseURL
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		base = u.Host + strings.TrimSuffix(u.Path, "/")
	}
	return "//" + base + protocolBase(npmBaseTemplate, r) + ":_authToken=${QUADER_TOKEN}"
}

// inShell is the base URL as the job's shell writes it: $QUADER_URL where it is the exchange's.
func (in snippetInput) inShell(base string) string {
	if base == in.Exchange {
		return "$QUADER_URL"
	}
	return base
}

// publishes picks the repository the job publishes to, and the comment that stands in place of the command where it cannot: the grants name
// none, or its host takes none. verb and tool name the client's act.
func (in snippetInput) publishes(verb, tool string) (target qname.Repo, instead string) {
	target, canWrite := publishTarget(in.keys())
	switch {
	case !canWrite:
		return target, "# The mapping's grants name no repository this job can " + verb + " to; add your " + tool + " commands here."
	case in.Registries[target].ReadOnly:
		return target, "# The host of " + target.String() + " serves downloads only, so this job does not " + verb + "; add your " + tool + " commands here."
	}
	return target, ""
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
	// Exchange and API are the base URLs of SnippetHosts.
	Exchange string
	API      string
	Audience string
	Issuer   string
	Mapping  Mapping
	Format   string
	// Formats is the format of each literal repository of the mapping that exists; the snippet configures the
	// repositories of the client's format only.
	Formats map[qname.Repo]string
	// Roles are the issuer profile's (R-CI-031): the protection claim the job's rules test.
	Roles claims.Roles
	// Registries is where the client reaches each repository of configured.
	Registries map[qname.Repo]SnippetRegistry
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
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	w("# Quader: CI snippet for %s %q of the CI issuer %q (%s).", in.what(), in.Mapping.Name, in.Issuer, in.Format)
	w("%s", in.secretLine("job", "step"))
	w("stages: [%s]", in.stage())
	w("")
	w("variables:")
	w("  QUADER_URL: %q", in.Exchange)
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
		writeNuGetJob(w, in)
	case FormatTerraform:
		writeTerraformJob(w, in)
	default:
		writeNPMJob(w, in)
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

// secretLine is the snippet's second line: the tokens live in the unit of the CI system and end with the revocation, its last part, where a
// host takes one.
func (in snippetInput) secretLine(unit, last string) string {
	line := "# It holds no secret. The ID token and the CI token exist only inside the " + unit
	if in.API == "" {
		return line + "."
	}
	return line + "; the CI token is revoked as its last " + last + "."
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

// provisioningRules runs the job of a provisioning choice only where its token can match: on the branch the choice pins, and
// protected where the choice requires it.
func provisioningRules(in snippetInput, w func(string, ...any)) {
	var cond []string
	if branch := pinnedBranch(in); branch != "" {
		if text, ok := gitlabString(branch); ok {
			cond = append(cond, "$CI_COMMIT_BRANCH == "+text)
		} else {
			w("  # The branch the choice pins cannot be written in a GitLab condition. A job on another branch is refused by Quader.")
		}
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

// gitlabString is a text as a string of GitLab's rules, which ends at the next quote of its own kind: in double quotes, in single ones where
// it holds a double one, and not at all where it holds both (Q-CI-201).
func gitlabString(s string) (string, bool) {
	for _, quote := range []string{`"`, `'`} {
		if !strings.Contains(s, quote) {
			return quote + s + quote, true
		}
	}
	return "", false
}

func jobRules(in snippetInput, w func(string, ...any)) {
	if in.Mapping.Match.RequiresTrue(in.Roles.Protection) {
		w("  rules:")
		w("    - if: $CI_COMMIT_REF_PROTECTED == \"true\"   # the mapping requires a protected ref")
	}
}

func writeNPMJob(w func(string, ...any), in snippetInput) {
	target, instead := in.publishes("publish", "npm")
	w("publish-npm:")
	w("  stage: publish")
	w("  image: node:24-bookworm   # example")
	w("  extends: .quader")
	jobRules(in, w)
	w("  script:")
	w("    # npm expands ${QUADER_TOKEN} at run time; the token is never written to disk.")
	w("    - |")
	w("      cat > .npmrc <<'EOF'")
	w("      registry=%s", in.address(npmBaseTemplate, target))
	for _, k := range in.configured() {
		w("      %s", in.authLine(k))
	}
	w("      EOF")
	w("    - npm ci")
	if instead == "" {
		w("    - npm publish --registry %s", in.address(npmBaseTemplate, target))
	} else {
		w("    %s", instead)
	}
	revocation(w, in)
}

func writeNuGetJob(w func(string, ...any), in snippetInput) {
	target, instead := in.publishes("push", "dotnet")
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
	w(`    #       <add key="quader" value="%sv3/index.json" />`, in.address(nugetBaseTemplate, target))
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
	if instead == "" {
		// dotnet takes the API key only as an argument (Q-UI-1336); the job's container runs nothing of anybody else.
		w("    # dotnet takes the API key only as an argument; the job's container shows it to nobody else.")
		w("    - >-")
		w("      dotnet nuget push \"out/*.nupkg\"")
		w("      --source \"%s%sv3/index.json\"", in.inShell(in.Registries[target].BaseURL), protocolBase(nugetBaseTemplate, target))
		w("      --api-key \"$QUADER_TOKEN\"")
	} else {
		w("    %s", instead)
	}
	revocation(w, in)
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
	revocation(w, in)
}

// revocation is the last line of `script`, not an after_script: after_script runs in a separate shell
// that does not see the variables exported in before_script (R-CI-028).
func revocation(w func(string, ...any), in snippetInput) {
	if in.API == "" {
		w("    %s", notRevoked)
		return
	}
	w("    # Last step: revoke the CI token, so it does not outlive the job (R-CI-017).")
	// A block scalar: a plain scalar with a colon and a space in it ("Authorization: Bearer") is a YAML mapping.
	w("    - |")
	w("      %s", in.revokeLine())
}
