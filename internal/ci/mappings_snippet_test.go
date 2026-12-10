package ci

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
)

func snippetFor(format string, g claims.Spec, protected bool) string {
	return snippetOf("", format, g, protected)
}

func snippetOf(project, format string, g claims.Spec, protected bool) string {
	m := Mapping{Name: "acme-publish", Project: project, Grants: g}
	if protected {
		eq := []byte(`true`)
		m.Match = claims.Node{All: []claims.Node{{Claim: "ref_protected", Equals: eq}}}
	}
	return renderSnippet(snippetInput{
		BaseURL: "https://packages.example.com", Audience: "https://packages.example.com", Issuer: "gitlab-main", Mapping: m, Format: format,
		Formats: map[qname.Repo]string{
			{Project: "web", Key: "npm-internal"}: "npm", {Project: "web", Key: "nuget-internal"}: "nuget", {Project: "web", Key: "npm-other"}: "npm",
		},
		Roles: gitlabRoles(),
	})
}

func grantOn(repo string, actions ...claims.Action) claims.InlineGrant {
	return claims.InlineGrant{Repositories: []string{repo}, Packages: &claims.PatternSet{Include: []string{"*"}}, Actions: actions}
}

// R-API-035: the snippet is a YAML document a pipeline can include, for every format and every shape of a
// mapping's grants.
func TestTheSnippetIsYAML(t *testing.T) {
	for name, tc := range map[string]struct {
		format    string
		grants    claims.Spec
		protected bool
	}{
		"npm with a writing grant":       {FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read, claims.Deploy)}}, true},
		"nuget with a writing grant":     {FormatNuGet, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/nuget-internal", claims.Read, claims.Deploy)}}, true},
		"npm with a read-only grant":     {FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read)}}, false},
		"nuget without a literal key":    {FormatNuGet, claims.Spec{Inline: []claims.InlineGrant{grantOn("@any", claims.Read)}}, false},
		"npm with policies only":         {FormatNPM, claims.Spec{Policies: []string{"ci-read"}}, false},
		"npm with two repositories":      {FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-other", claims.Read), grantOn("web/npm-internal", claims.Deploy)}}, true},
		"a template names no repository": {FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("{{ project_path | slug }}-npm", claims.Read)}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			text := snippetFor(tc.format, tc.grants, tc.protected)
			var doc map[string]any
			if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
				t.Fatalf("not YAML: %v\n%s", err, text)
			}
			quader, ok := doc[".quader"].(map[string]any)
			if !ok {
				t.Fatalf("no hidden job .quader:\n%s", text)
			}
			tokens := quader["id_tokens"].(map[string]any)["QUADER_ID_TOKEN"].(map[string]any)
			if tokens["aud"] != "https://packages.example.com" {
				t.Errorf("aud = %v", tokens["aud"])
			}
			for _, secret := range []string{"qdr_", "eyJ"} {
				if strings.Contains(text, secret) {
					t.Errorf("the snippet holds %q", secret)
				}
			}
			jobName := "publish-npm"
			if tc.format == FormatNuGet {
				jobName = "push-nuget"
			}
			job, ok := doc[jobName].(map[string]any)
			if !ok {
				t.Fatalf("no job %s:\n%s", jobName, text)
			}
			script := job["script"].([]any)
			if last := script[len(script)-1].(string); !strings.Contains(last, "DELETE") || !strings.Contains(last, "/api/v1/tokens/current") {
				t.Errorf("the last script line is %q", last)
			}
			if _, has := job["rules"]; has != tc.protected {
				t.Errorf("rules present %v, want %v (the mapping requires a protected ref: %v)", has, tc.protected, tc.protected)
			}
		})
	}
}

// R-CI-028: the failure line of the exchange prints the reason and the request ID, so an administrator finds
// the audit event of the denial (a finding of the run).
func TestTheExchangeFailurePrintsTheRequestID(t *testing.T) {
	text := snippetFor(FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read)}}, false)
	if !strings.Contains(text, "jq '{error, error_description, reason, requestId}'") {
		t.Errorf("the failure line of the exchange lacks requestId:\n%s", text)
	}
}

// R-CI-009, R-ARCH-005: the snippet addresses the repositories with their project; a system mapping names
// `<project>/<key>`, a project's mapping the bare key of its project.
func TestTheSnippetAddressesTheRepositoriesWithTheirProject(t *testing.T) {
	system := snippetFor(FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read, claims.Deploy)}}, false)
	project := snippetOf("web", FormatNPM, claims.Spec{Inline: []claims.InlineGrant{grantOn("npm-internal", claims.Read, claims.Deploy)}}, false)
	for name, text := range map[string]string{"system": system, "project": project} {
		for _, want := range []string{
			"registry=https://packages.example.com/api/npm/web/npm-internal/",
			"//packages.example.com/api/npm/web/npm-internal/:_authToken=${QUADER_TOKEN}",
			"npm publish --registry https://packages.example.com/api/npm/web/npm-internal/",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s mapping: the snippet lacks %q:\n%s", name, want, text)
			}
		}
	}
	nuget := snippetOf("web", FormatNuGet, claims.Spec{Inline: []claims.InlineGrant{grantOn("nuget-internal", claims.Read, claims.Deploy)}}, false)
	if !strings.Contains(nuget, `value="https://packages.example.com/api/nuget/web/nuget-internal/v3/index.json"`) ||
		!strings.Contains(nuget, `--source "$QUADER_URL/api/nuget/web/nuget-internal/v3/index.json"`) {
		t.Errorf("the NuGet source lacks the project:\n%s", nuget)
	}
	none := snippetFor(FormatNPM, claims.Spec{Policies: []string{"ci-read"}}, false)
	if !strings.Contains(none, "/api/npm/<project>/<repository>/") {
		t.Errorf("the placeholder names project and repository:\n%s", none)
	}
}

// R-CI-027, R-CI-025, R-CI-033: the GitHub Actions workflow and the bitbucket-pipelines.yml fragment are YAML; they request the
// ID token with the issuer's audience, exchange it, publish to the repository the mapping writes to and revoke the token last.
// A write mapping on Bitbucket pins its branch (R-CI-032), which the fragment's pipeline runs on.
func TestR_CI_027_TheGitHubAndBitbucketSnippets(t *testing.T) {
	write := claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read, claims.Deploy)}}
	formats := map[qname.Repo]string{{Project: "web", Key: "npm-internal"}: "npm", {Project: "web", Key: "nuget-internal"}: "nuget"}
	in := func(kind string, match claims.Node, format string) snippetInput {
		return snippetInput{
			BaseURL: "https://packages.example.com", Audience: "https://packages.example.com", Issuer: "ci", Format: format, Formats: formats,
			Mapping: Mapping{Name: "publish", Grants: write, Match: match}, Roles: Issuer{Kind: kind}.Profile().Roles,
		}
	}
	eq := func(claim, v string) claims.Node { return claims.Node{Claim: claim, Equals: []byte(`"` + v + `"`)} }
	gh := renderGitHubSnippet(in(KindGitHub, claims.Node{All: []claims.Node{eq("repository_id", "74"), {Claim: "ref_protected", Equals: []byte(`true`)}}}, FormatNPM))
	bb := renderBitbucketSnippet(in(KindBitbucket, claims.Node{All: []claims.Node{eq("repositoryUuid", "{r}"), eq("branchName", "release")}}, FormatNPM))
	for name, text := range map[string]string{"github-actions": gh, "bitbucket-pipelines": bb} {
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("%s is not YAML: %v\n%s", name, err, text)
		}
		for _, secret := range []string{"qdr_", "eyJ"} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
		if !strings.Contains(text, "/api/v1/auth/oidc/token") || !strings.Contains(strings.TrimSpace(text[strings.LastIndex(text, "DELETE")-60:]), "tokens/current") {
			t.Errorf("%s: no exchange or no revocation at the end:\n%s", name, text)
		}
	}
	steps := gh[strings.Index(gh, "steps:"):]
	if !strings.Contains(gh, "id-token: write") || !strings.Contains(gh, "audience=https%3A%2F%2Fpackages.example.com") ||
		!strings.Contains(gh, "if: github.ref_protected") || !strings.Contains(steps, "npm publish --registry https://packages.example.com/api/npm/web/npm-internal/") ||
		!strings.Contains(gh, "::add-mask::") {
		t.Errorf("github-actions:\n%s", gh)
	}
	if !strings.Contains(bb, "oidc: true") || !strings.Contains(bb, "$BITBUCKET_STEP_OIDC_TOKEN") || !strings.Contains(bb, "    release:") ||
		!strings.Contains(bb, "- https://packages.example.com") || !strings.Contains(bb, "npm publish --registry https://packages.example.com/api/npm/web/npm-internal/") {
		t.Errorf("bitbucket-pipelines:\n%s", bb)
	}
}

// TestR_TF_009_TheCISnippetOfATerraformRepository: the job of format=terraform (formats/terraform.md R-TF-009, R-TF-012, Q-TF-10)
// exports the exchanged token as TF_TOKEN_<host> of the host the request's endpoint binds to the mapping's Terraform repository and runs
// init; a host with a port gets the credentials block the shell writes, a repository bound to no host the sentence of how one is bound. In
// all three kinds the document is YAML, holds no secret and revokes the token last.
//
// Unit: the renderers, no store; milliseconds.
func TestR_TF_009_TheCISnippetOfATerraformRepository(t *testing.T) {
	read := claims.Spec{Inline: []claims.InlineGrant{grantOn("infra/tf-local", claims.Read)}}
	registry := func(host, variable string) func(qname.Repo) (string, string) {
		return func(r qname.Repo) (string, string) {
			if r != (qname.Repo{Project: "infra", Key: "tf-local"}) {
				t.Errorf("the snippet asks the host of %s, want infra/tf-local", r)
			}
			return host, variable
		}
	}
	in := func(kind string, grants claims.Spec, reg func(qname.Repo) (string, string)) snippetInput {
		return snippetInput{
			BaseURL: "https://quader.example.com", Audience: "https://quader.example.com", Issuer: "ci", Format: FormatTerraform,
			Formats: map[qname.Repo]string{{Project: "infra", Key: "tf-local"}: "terraform", {Project: "web", Key: "npm-internal"}: "npm"},
			Mapping: Mapping{Name: "provision", Grants: grants}, Roles: Issuer{Kind: kind}.Profile().Roles, Registry: reg,
		}
	}
	const initLine = "terraform init -input=false"
	for name, tc := range map[string]struct {
		in   func(kind string) snippetInput
		want []string
	}{
		"a bound host": {
			in: func(k string) snippetInput {
				return in(k, read, registry("tf-registry.example.com", "TF_TOKEN_tf__registry_example_com"))
			},
			want: []string{`export TF_TOKEN_tf__registry_example_com="$QUADER_TOKEN"`, initLine},
		},
		"a bound host with a port": {
			in: func(k string) snippetInput { return in(k, read, registry("tf.example.com:8443", "")) },
			want: []string{
				"touch ~/.terraformrc && chmod 600 ~/.terraformrc", "cat >>~/.terraformrc <<EOF", `credentials "tf.example.com:8443" {`,
				`  token = "$QUADER_TOKEN"`, initLine,
			},
		},
		"a repository bound to no host": {
			in:   func(k string) snippetInput { return in(k, read, registry("", "")) },
			want: []string{"# No host is bound to infra/tf-local here: an operator binds one in endpoints.<name>.hostRoots", initLine},
		},
		"no Terraform repository in the grants": {
			in: func(k string) snippetInput {
				return in(k, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read)}}, nil)
			},
			want: []string{"# The mapping's grants name no Terraform repository", initLine},
		},
	} {
		for kind, render := range map[string]func(snippetInput) string{
			KindGitLab: renderSnippet, KindGitHub: renderGitHubSnippet, KindBitbucket: renderBitbucketSnippet,
		} {
			t.Run(name+" in "+kind, func(t *testing.T) {
				text := render(tc.in(kind))
				var doc map[string]any
				if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
					t.Fatalf("not YAML: %v\n%s", err, text)
				}
				for _, w := range tc.want {
					if !strings.Contains(text, w) {
						t.Errorf("the snippet lacks %q:\n%s", w, text)
					}
				}
				if strings.Contains(text, "qdr_") || strings.Contains(text, "npm ") {
					t.Errorf("the snippet holds a token or the npm client:\n%s", text)
				}
				if strings.LastIndex(text, initLine) > strings.LastIndex(text, "tokens/current") {
					t.Errorf("init runs after the revocation:\n%s", text)
				}
			})
		}
	}
}
