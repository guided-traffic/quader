package ci

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
)

// The snippets of GitHub Actions and Bitbucket Pipelines (R-CI-027, R-CI-025, R-CI-033): the same exchange, client
// configuration and revocation as the GitLab snippet, in the CI system's own file. The steps run one shell script each,
// so the token stays in the step that uses it; GitHub passes it to the next step through GITHUB_ENV, masked.

// exchangeScript is the shell of the exchange: the ID token from the given expression on stdin, the request's further
// parameters (exchangeParams), the answer's error members on a refusal, the Quader token in QUADER_TOKEN.
func exchangeScript(idToken string, params []string) []string {
	out := []string{
		`response="$(printf '%s' "` + idToken + `" | curl -sS --retry 3 \`,
		`  --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \`,
		`  --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \`,
		`  --data-urlencode 'subject_token@-' \`,
	}
	out = append(out, params...)
	return append(out,
		`  "$QUADER_URL/api/v1/auth/oidc/token")"`,
		`QUADER_TOKEN="$(printf '%s' "$response" | jq -er '.access_token // empty')" \`,
		`  || { printf '%s\n' "$response" | jq '{error, error_description, reason, requestId}' >&2; exit 1; }`,
	)
}

// exchangeParams are the exchange's parameters beyond the ID token: a provisioning choice's job asks for admin, which its choice
// contributes only on request (R-CI-040, Q-CI-121), and read, which the Terraform repository of the provider needs; and for the
// choice's bound of a token's lifetime where it has one, so a long apply keeps its token (R-TFP-003).
func (in snippetInput) exchangeParams() []string {
	if !in.Provisioning {
		return nil
	}
	out := []string{`  --data-urlencode 'scope=admin read' \`}
	if t := in.Mapping.MaxTTLSeconds; t != nil {
		out = append(out, fmt.Sprintf(`  --data-urlencode 'ttl=%d' \`, *t))
	}
	return out
}

// installTools installs curl and jq where the image lacks them, with the image's own package manager (Q-CI-133): apk on an Alpine
// image such as hashicorp/terraform, apt-get on a Debian one.
func installTools() []string {
	return []string{
		"if ! command -v jq >/dev/null || ! command -v curl >/dev/null; then",
		"  if command -v apk >/dev/null; then apk add -q --no-cache curl jq ca-certificates >/dev/null",
		"  else apt-get update -qq && apt-get install -y -qq --no-install-recommends curl jq ca-certificates >/dev/null; fi",
		"fi",
	}
}

// clientScript is the shell of the client: the npm configuration and publish, the NuGet restore, pack and push, or the token of
// a Terraform registry and init.
func clientScript(in snippetInput) []string {
	if in.Format == FormatTerraform {
		steps := terraformScript(in)
		if in.Provisioning {
			steps = provisioningScript(in)
		}
		var out []string
		for _, step := range steps {
			out = append(out, strings.Split(strings.TrimSuffix(step, "\n"), "\n")...)
		}
		return out
	}
	var out []string
	if in.Format == FormatNuGet {
		target, instead := in.publishes("push", "dotnet")
		out = append(out, "dotnet restore", "dotnet pack -c Release -o out --no-restore")
		if instead != "" {
			return append(out, instead)
		}
		return append(out, fmt.Sprintf(`dotnet nuget push "out/*.nupkg" --source "%s%sv3/index.json" --api-key "$QUADER_TOKEN"`,
			in.inShell(in.Registries[target].BaseURL), protocolBase(nugetBaseTemplate, target)))
	}
	target, instead := in.publishes("publish", "npm")
	out = append(out, "cat > .npmrc <<'EOF'", "registry="+in.address(npmBaseTemplate, target))
	for _, k := range in.configured() {
		out = append(out, in.authLine(k))
	}
	out = append(out, "EOF", "npm ci")
	if instead != "" {
		return append(out, instead)
	}
	return append(out, "npm publish --registry "+in.address(npmBaseTemplate, target))
}

// terraformScript is the shell of a Terraform job (formats/terraform.md R-TF-009, Q-TF-10), one step per entry: a "#" line is a
// comment, a step with line breaks a block. The token of the exchange goes to the host the registry's endpoint binds to the mapping's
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
	host, variable := in.Registries[keys[0]].Host, in.Registries[keys[0]].TokenVariable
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

// provisioningScript is the shell of a provisioning choice's job (terraform-provider.md R-TFP-012, Q-CI-140): the provider's endpoint
// in QUADER_ENDPOINT beside the exchanged QUADER_TOKEN, the registry's token of terraformScript, the state's s3 backend as the block
// the configuration holds (formats/terraform.md Q-TF-19), then init, plan and apply of one saved plan.
func provisioningScript(in snippetInput) []string {
	tf := terraformScript(in)
	out := append([]string{`export QUADER_ENDPOINT="` + in.inShell(in.API) + `"`}, tf[:len(tf)-1]...)
	out = append(out, backendBlock()...)
	return append(out, tf[len(tf)-1], "terraform plan -input=false -out=quader.tfplan", "terraform apply -input=false quader.tfplan")
}

// backendBlock is the state's backend as comment lines: it belongs in the configuration, not in the pipeline file. Its bucket and the
// object store are the reader's, its credentials masked variables of the CI system.
func backendBlock() []string {
	return []string{
		"# The state lives in an s3 bucket beside Quader. Put this block into backend.tf of the configuration, replace the two",
		"# placeholders and give the bucket's keys as AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY, masked variables of the CI system:",
		"#",
		"#   terraform {",
		`#     backend "s3" {`,
		`#       bucket                      = "<state-bucket>"`,
		`#       key                         = "quader/terraform.tfstate"`,
		`#       region                      = "us-east-1"   # example`,
		`#       endpoints                   = { s3 = "<object-store-url>" }`,
		"#       use_path_style              = true",
		"#       use_lockfile                = true",
		"#       skip_credentials_validation = true",
		"#       skip_region_validation      = true",
		"#       skip_requesting_account_id  = true",
		"#     }",
		"#   }",
	}
}

// revokeLine is the revocation of the job's token at the API's host.
func (in snippetInput) revokeLine() string {
	return `printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- "` + in.inShell(in.API) + `/api/v1/tokens/current"`
}

// notRevoked stands in place of the revocation where no host takes one (SnippetHosts.API).
const notRevoked = "# No host that can be named here takes the revocation of the CI token; it ends with its lifetime."

// pinnedBranch is the branch the mapping pins with equals on the profile's ref claim, "" when it pins none.
func pinnedBranch(in snippetInput) string {
	return strings.TrimPrefix(pinned(in, in.Roles.Ref), "refs/heads/")
}

// pinnedEnvironment is the environment the mapping pins with equals on the profile's environment claim, "" when it pins none or the
// CI system names none.
func pinnedEnvironment(in snippetInput) string { return pinned(in, in.Roles.Environment) }

// pinned is the string a top-level equals leaf of the mapping's condition gives the claim, "" when it has none.
func pinned(in snippetInput, claim claims.ClaimRef) string {
	for _, leaf := range in.Mapping.Match.All {
		if leaf.Equals == nil || leaf.Claim == "" || claim.IsZero() || leaf.Claim != claim.Top() {
			continue
		}
		var s string
		if err := json.Unmarshal(leaf.Equals, &s); err == nil {
			return s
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
		if in.Provisioning {
			return "Provision Quader with Terraform"
		}
		return "Initialize Terraform with Quader's registry"
	}
	return "Publish to Quader"
}

// workflow is the name of the GitHub workflow and of its job: a provisioning choice's job provisions.
func (in snippetInput) workflow() string {
	if in.Provisioning {
		return "provision"
	}
	return "publish"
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
		branch = "[" + yamlString("main") + "]   # example"
	} else {
		branch = "[" + yamlString(branch) + "]"
	}
	w("# Quader: CI snippet for %s %q of the CI issuer %q (%s), a GitHub Actions workflow.", in.what(), in.Mapping.Name, in.Issuer, in.Format)
	w("%s", in.secretLine("job", "step"))
	w("name: %s", in.workflow())
	w("on:")
	w("  push:")
	w("    branches: %s", branch)
	w("permissions:")
	w("  id-token: write")
	w("  contents: read")
	w("env:")
	w("  QUADER_URL: %q", in.Exchange)
	w("jobs:")
	w("  %s:", in.workflow())
	w("    runs-on: ubuntu-latest")
	if env := pinnedEnvironment(in); env != "" && in.Provisioning {
		w("    environment: %s   # the choice pins it; the ID token names it", yamlString(env))
	}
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
	block("          ", exchangeScript("$id_token", in.exchangeParams()))
	w(`          echo "::add-mask::${QUADER_TOKEN}"`)
	w(`          echo "QUADER_TOKEN=${QUADER_TOKEN}" >> "$GITHUB_ENV"`)
	w("      - name: %s", in.stepName())
	if in.Provisioning {
		// A secret reaches a step only by its env (GitLab's and Bitbucket's variables are in every job's environment).
		w("        env:   # the state bucket's keys, secrets of these names")
		w("          AWS_ACCESS_KEY_ID: ${{ secrets.AWS_ACCESS_KEY_ID }}")
		w("          AWS_SECRET_ACCESS_KEY: ${{ secrets.AWS_SECRET_ACCESS_KEY }}")
	}
	w("        run: |")
	block("          ", clientScript(in))
	if in.API == "" {
		w("      %s", notRevoked)
		return b.String()
	}
	w("      - name: Revoke the Quader token")
	w("        if: always() && env.QUADER_TOKEN != ''")
	w("        run: |")
	w("          %s", in.revokeLine())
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
		branch = yamlString("main") + ":   # example"
	} else {
		branch = yamlString(branch) + ":"
	}
	image := "node:24-bookworm"
	switch in.Format {
	case FormatNuGet:
		image = "mcr.microsoft.com/dotnet/sdk:10.0"
	case FormatTerraform:
		image = "hashicorp/terraform:1.17"
	}
	w("# Quader: CI snippet for %s %q of the CI issuer %q (%s), a bitbucket-pipelines.yml fragment.", in.what(), in.Mapping.Name, in.Issuer, in.Format)
	w("%s", in.secretLine("step", "command"))
	w("options:")
	w("  oidc:")
	w("    audiences:")
	w("      - %s", yamlString(in.Audience))
	w("pipelines:")
	w("  branches:")
	w("    %s", branch)
	w("      - step:")
	w("          name: %s", in.stepName())
	w("          image: %s   # example", image)
	w("          oidc: true")
	w("          script:")
	w("            - export QUADER_URL=%q", in.Exchange)
	w("            - |")
	block("              ", installTools())
	w("            - |")
	block("              ", exchangeScript("$BITBUCKET_STEP_OIDC_TOKEN", in.exchangeParams()))
	w("              export QUADER_TOKEN")
	w("            - |")
	block("              ", clientScript(in))
	if in.API == "" {
		w("            %s", notRevoked)
		return b.String()
	}
	w("            # Last command: revoke the CI token, so it does not outlive the step (R-CI-017).")
	w("            - |")
	w("              %s", in.revokeLine())
	return b.String()
}
