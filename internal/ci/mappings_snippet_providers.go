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

// clientScript is the shell of the client: the npm configuration and publish, or the NuGet restore, pack and push.
func clientScript(in snippetInput) []string {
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
	w("      - name: Exchange the GitHub ID token for a Quader token")
	w("        run: |")
	w(`          id_token="$(curl -sS -H "Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}" \`)
	w(`            "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=%s" | jq -er .value)"`, url.QueryEscape(in.Audience))
	block("          ", exchangeScript("$id_token"))
	w(`          echo "::add-mask::${QUADER_TOKEN}"`)
	w(`          echo "QUADER_TOKEN=${QUADER_TOKEN}" >> "$GITHUB_ENV"`)
	if in.Format == FormatNuGet {
		w("      - name: Push to Quader")
	} else {
		w("      - name: Publish to Quader")
	}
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
	if in.Format == FormatNuGet {
		image = "mcr.microsoft.com/dotnet/sdk:10.0"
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
	w("          name: Publish to Quader")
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
