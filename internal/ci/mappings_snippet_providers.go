package ci

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"
)

// The snippets of GitHub Actions and Bitbucket Pipelines (R-CI-027, R-CI-025, R-CI-033): the same exchange, client
// configuration and revocation as the GitLab snippet, in the CI system's own file. The steps run one shell script each,
// so the token stays in the step that uses it; GitHub passes it to the next step through GITHUB_ENV, masked.

// exchangeScript is the shell of the exchange: the ID token from the given expression on stdin, the answer's error
// members on a refusal, the Quader token in QUADER_TOKEN.
func exchangeScript(idToken string) []string {
	return []string{
		`response="$(printf '%s' "` + idToken + `" | curl -sS --retry 3 \`,
		`  --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \`,
		`  --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \`,
		`  --data-urlencode 'subject_token@-' \`,
		`  "$QUADER_URL/api/v1/auth/oidc/token")"`,
		`QUADER_TOKEN="$(printf '%s' "$response" | jq -er '.access_token // empty')" \`,
		`  || { printf '%s\n' "$response" | jq '{error, error_description, reason, requestId}' >&2; exit 1; }`,
	}
}

// clientScript is the shell of the client: the npm configuration and publish, the NuGet restore, pack and push, or the token of
// a Terraform registry and init.
func clientScript(in snippetInput) []string {
	if in.Format == FormatTerraform {
		var out []string
		for _, step := range terraformScript(in) {
			out = append(out, strings.Split(strings.TrimSuffix(step, "\n"), "\n")...)
		}
		return out
	}
	keys, writes := in.keys()
	target, canWrite := publishTarget(keys, writes)
	var out []string
	if in.Format == FormatNuGet {
		out = append(out, "dotnet restore", "dotnet pack -c Release -o out --no-restore")
		if !canWrite {
			return append(out, "# The mapping's grants name no repository this job can push to; add your dotnet commands here.")
		}
		return append(out, fmt.Sprintf(`dotnet nuget push "out/*.nupkg" --source "$QUADER_URL%sv3/index.json" --api-key "$QUADER_TOKEN"`,
			protocolBase(nugetBaseTemplate, target)))
	}
	out = append(out, "cat > .npmrc <<'EOF'", "registry="+in.BaseURL+protocolBase(npmBaseTemplate, target))
	auth := keys
	if len(auth) == 0 {
		auth = []qname.Repo{target}
	}
	for _, k := range auth {
		out = append(out, "//"+in.host()+protocolBase(npmBaseTemplate, k)+":_authToken=${QUADER_TOKEN}")
	}
	out = append(out, "EOF", "npm ci")
	if !canWrite {
		return append(out, "# The mapping's grants name no repository this job can publish to; add your npm commands here.")
	}
	return append(out, "npm publish --registry "+in.BaseURL+protocolBase(npmBaseTemplate, target))
}

// terraformScript is the shell of a Terraform job (formats/terraform.md R-TF-009, Q-TF-10), one step per entry: a "#" line is a
// comment, a step with line breaks a block. The token of the exchange goes to the host the request's endpoint binds to the mapping's
// first Terraform repository, then init runs. TF_TOKEN_<host> has no form for a host with a port; the credentials block of the CLI
// configuration file takes it then, which the shell writes because the file expands no variable. A module address starts with the host,
// so a repository bound to none gets the sentence of how one is bound.
func terraformScript(in snippetInput) []string {
	const initLine = "terraform init -input=false"
	keys, _ := in.keys()
	if len(keys) == 0 {
		return []string{
			"# The mapping's grants name no Terraform repository: export the token as TF_TOKEN_<host> of your registry's host",
			`# (dots as "_", hyphens as "__") before init.`,
			initLine,
		}
	}
	var host, variable string
	if in.Registry != nil {
		host, variable = in.Registry(keys[0])
	}
	switch {
	case host == "":
		return []string{
			"# No host is bound to " + keys[0].String() + " here: an operator binds one in endpoints.<name>.hostRoots, and the job",
			`# exports the token as TF_TOKEN_<host> (dots as "_", hyphens as "__") before init.`,
			initLine,
		}
	case variable == "":
		return []string{
			"# TF_TOKEN_<host> has no form for a port: the shell writes the token into the credentials block of the CLI configuration.",
			"touch ~/.terraformrc && chmod 600 ~/.terraformrc\ncat >>~/.terraformrc <<EOF\ncredentials \"" + host + "\" {\n  token = \"$QUADER_TOKEN\"\n}\nEOF\n",
			initLine,
		}
	}
	return []string{"export " + variable + `="$QUADER_TOKEN"`, initLine}
}

const revokeLine = `printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "$QUADER_URL/api/v1/tokens/current"`

// pinnedBranch is the branch the mapping pins with equals on the profile's ref claim, "" when it pins none.
func pinnedBranch(in snippetInput) string {
	for _, leaf := range in.Mapping.Match.All {
		if leaf.Equals == nil || leaf.Claim == "" || in.Roles.Ref.IsZero() || leaf.Claim != in.Roles.Ref.Top() {
			continue
		}
		var s string
		if err := json.Unmarshal(leaf.Equals, &s); err == nil {
			return strings.TrimPrefix(s, "refs/heads/")
		}
	}
	return ""
}

// stepName names the step of the client: what it does with the repository.
func (in snippetInput) stepName() string {
	switch in.Format {
	case FormatNuGet:
		return "Push to Quader"
	case FormatTerraform:
		return "Initialize Terraform with Quader's registry"
	}
	return "Publish to Quader"
}

func renderGitHubSnippet(in snippetInput) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	block := func(indent string, lines []string) {
		for _, l := range lines {
			w("%s%s", indent, l)
		}
	}
	branch := pinnedBranch(in)
	if branch == "" {
		branch = "[main]   # example"
	} else {
		branch = "[" + branch + "]"
	}
	w("# Quader: CI snippet for the mapping %q of the CI issuer %q (%s), a GitHub Actions workflow.", in.Mapping.Name, in.Issuer, in.Format)
	w("# It holds no secret. The ID token and the CI token exist only inside the job; the CI token is revoked as its last step.")
	w("name: publish")
	w("on:")
	w("  push:")
	w("    branches: %s", branch)
	w("permissions:")
	w("  id-token: write")
	w("  contents: read")
	w("env:")
	w("  QUADER_URL: %q", in.BaseURL)
	w("jobs:")
	w("  publish:")
	w("    runs-on: ubuntu-latest")
	if in.Mapping.Match.RequiresTrue(in.Roles.Protection) {
		w("    if: github.ref_protected   # the mapping requires a protected ref")
	}
	w("    steps:")
	w("      - uses: actions/checkout@v5   # example")
	if in.Format == FormatTerraform {
		w("      - uses: hashicorp/setup-terraform@v3   # example")
	}
	w("      - name: Exchange the GitHub ID token for a Quader token")
	w("        run: |")
	w(`          id_token="$(curl -sS -H "Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}" \`)
	w(`            "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=%s" | jq -er .value)"`, url.QueryEscape(in.Audience))
	block("          ", exchangeScript("$id_token"))
	w(`          echo "::add-mask::${QUADER_TOKEN}"`)
	w(`          echo "QUADER_TOKEN=${QUADER_TOKEN}" >> "$GITHUB_ENV"`)
	w("      - name: %s", in.stepName())
	w("        run: |")
	block("          ", clientScript(in))
	w("      - name: Revoke the Quader token")
	w("        if: always() && env.QUADER_TOKEN != ''")
	w("        run: |")
	w("          %s", revokeLine)
	return b.String()
}

func renderBitbucketSnippet(in snippetInput) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	block := func(indent string, lines []string) {
		for _, l := range lines {
			w("%s%s", indent, l)
		}
	}
	branch := pinnedBranch(in)
	if branch == "" {
		branch = "main:   # example"
	} else {
		branch += ":"
	}
	image := "node:24-bookworm"
	switch in.Format {
	case FormatNuGet:
		image = "mcr.microsoft.com/dotnet/sdk:10.0"
	case FormatTerraform:
		image = "hashicorp/terraform:1.17"
	}
	w("# Quader: CI snippet for the mapping %q of the CI issuer %q (%s), a bitbucket-pipelines.yml fragment.", in.Mapping.Name, in.Issuer, in.Format)
	w("# It holds no secret. The ID token and the CI token exist only inside the step; the CI token is revoked as its last command.")
	w("options:")
	w("  oidc:")
	w("    audiences:")
	w("      - %s", in.Audience)
	w("pipelines:")
	w("  branches:")
	w("    %s", branch)
	w("      - step:")
	w("          name: %s", in.stepName())
	w("          image: %s   # example", image)
	w("          oidc: true")
	w("          script:")
	w("            - export QUADER_URL=%q", in.BaseURL)
	w("            - |")
	block("              ", exchangeScript("$BITBUCKET_STEP_OIDC_TOKEN"))
	w("              export QUADER_TOKEN")
	w("            - |")
	block("              ", clientScript(in))
	w("            # Last command: revoke the CI token, so it does not outlive the step (R-CI-017).")
	w("            - |")
	w("              %s", revokeLine)
	return b.String()
}
