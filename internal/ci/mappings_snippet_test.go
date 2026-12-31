package ci

import (
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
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
	return renderSnippet(at("https://packages.example.com", snippetInput{
		Audience: "https://packages.example.com", Issuer: "gitlab-main", Mapping: m, Format: format,
		Formats: map[qname.Repo]string{
			{Project: "web", Key: "npm-internal"}: "npm", {Project: "web", Key: "nuget-internal"}: "nuget", {Project: "web", Key: "npm-other"}: "npm",
		},
		Roles: gitlabRoles(),
	}))
}

// at is the input of a job that reaches everything on one host.
func at(base string, in snippetInput) snippetInput {
	in.Exchange, in.API, in.Registries = base, base, map[qname.Repo]SnippetRegistry{}
	for _, k := range in.configured() {
		in.Registries[k] = SnippetRegistry{BaseURL: base}
	}
	return in
}

// bound is in with the host an endpoint binds to a repository, where the job configures it.
func (in snippetInput) bound(repo qname.Repo, host, variable string) snippetInput {
	if reg, ok := in.Registries[repo]; ok {
		reg.Host, reg.TokenVariable = host, variable
		in.Registries[repo] = reg
	}
	return in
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
		return at("https://packages.example.com", snippetInput{
			Audience: "https://packages.example.com", Issuer: "ci", Format: format, Formats: formats,
			Mapping: Mapping{Name: "publish", Grants: write, Match: match}, Roles: Issuer{Kind: kind}.Profile().Roles,
		})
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
	if !strings.Contains(bb, "oidc: true") || !strings.Contains(bb, "$BITBUCKET_STEP_OIDC_TOKEN") || !strings.Contains(bb, "    \"release\":") ||
		!strings.Contains(bb, "- \"https://packages.example.com\"") || !strings.Contains(bb, "npm publish --registry https://packages.example.com/api/npm/web/npm-internal/") {
		t.Errorf("bitbucket-pipelines:\n%s", bb)
	}
}

// TestR_TF_009_TheCISnippetOfATerraformRepository: the job of format=terraform (formats/terraform.md R-TF-009, R-TF-012, Q-TF-10)
// exports the exchanged token as TF_TOKEN_<host> of the host the registry's endpoint binds to the mapping's Terraform repository and runs
// init; a host with a port gets the credentials block the shell writes, a repository bound to no host the sentence of how one is bound. In
// all three kinds the document is YAML, holds no secret and revokes the token last.
//
// Unit: the renderers, no store; milliseconds.
func TestR_TF_009_TheCISnippetOfATerraformRepository(t *testing.T) {
	read := claims.Spec{Inline: []claims.InlineGrant{grantOn("infra/tf-local", claims.Read)}}
	in := func(kind string, grants claims.Spec, host, variable string) snippetInput {
		return at("https://quader.example.com", snippetInput{
			Audience: "https://quader.example.com", Issuer: "ci", Format: FormatTerraform,
			Formats: map[qname.Repo]string{{Project: "infra", Key: "tf-local"}: "terraform", {Project: "web", Key: "npm-internal"}: "npm"},
			Mapping: Mapping{Name: "provision", Grants: grants}, Roles: Issuer{Kind: kind}.Profile().Roles,
		}).bound(qname.Repo{Project: "infra", Key: "tf-local"}, host, variable)
	}
	const initLine = "terraform init -input=false"
	for name, tc := range map[string]struct {
		in   func(kind string) snippetInput
		want []string
	}{
		"a bound host": {
			in: func(k string) snippetInput {
				return in(k, read, "tf-registry.example.com", "TF_TOKEN_tf__registry_example_com")
			},
			want: []string{`export TF_TOKEN_tf__registry_example_com="$QUADER_TOKEN"`, initLine},
		},
		"a bound host with a port": {
			in: func(k string) snippetInput { return in(k, read, "tf.example.com:8443", "") },
			want: []string{
				"touch ~/.terraformrc && chmod 600 ~/.terraformrc", "cat >>~/.terraformrc <<EOF", `credentials "tf.example.com:8443" {`,
				`  token = "$QUADER_TOKEN"`, initLine,
			},
		},
		"a repository bound to no host": {
			in:   func(k string) snippetInput { return in(k, read, "", "") },
			want: []string{"# No host is bound to infra/tf-local here: an operator binds one in endpoints.<name>.hostRoots", initLine},
		},
		"no Terraform repository in the grants": {
			in: func(k string) snippetInput {
				return in(k, claims.Spec{Inline: []claims.InlineGrant{grantOn("web/npm-internal", claims.Read)}}, "", "")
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

// TestR_TFP_012_TheProvisioningSnippetOfEachKind: the job of a provisioning choice (terraform-provider.md R-TFP-012, Q-CI-140) in each
// CI system's file asks for the issuer's first audience, exchanges with scope "admin read" and the choice's lifetime, exports the
// provider's endpoint, the token and the registry's TF_TOKEN_<host>, shows the s3 backend with use_lockfile and the bucket as a
// placeholder, runs init, plan and apply of the saved plan, and revokes the token last; it runs in the environment the choice pins, is
// YAML and holds no secret. A tier other than provisioning, a project's provisioning and a format other than terraform are refused
// before anything is read.
//
// Unit: the renderers and the request's checks, no store; milliseconds.
func TestR_TFP_012_TheProvisioningSnippetOfEachKind(t *testing.T) {
	eq := func(claim, v string) claims.Node { return claims.Node{Claim: claim, Equals: []byte(`"` + v + `"`)} }
	protected := func(claim string) claims.Node { return claims.Node{Claim: claim, Equals: []byte(`true`)} }
	ttl := int64(5400)
	const aud, second = "https://quader.example.com", "quader-provisioning"
	for _, tc := range []struct {
		kind, snippet string
		match         claims.Node
		environment   string // the environment the job names, "" where the CI system has none
		audience      func(doc map[string]any) any
		script        func(doc map[string]any) string
	}{
		{
			kind: KindGitLab, snippet: SnippetGitLabCI, environment: "production",
			match: claims.Node{All: []claims.Node{eq("project_id", "4711"), eq("ref", "main"), eq("ref_type", "branch"), protected("ref_protected"), eq("environment", "production")}},
			audience: func(doc map[string]any) any {
				return doc[".quader"].(map[string]any)["id_tokens"].(map[string]any)["QUADER_ID_TOKEN"].(map[string]any)["aud"]
			},
			script: func(doc map[string]any) string {
				job := doc["provision-terraform"].(map[string]any)
				if job["environment"] != "production" {
					t.Errorf("gitlab-ci: the job's environment %v, want the pinned production", job["environment"])
				}
				return joined(doc[".quader"].(map[string]any)["before_script"]) + joined(job["script"])
			},
		},
		{
			kind: KindGitHub, snippet: SnippetGitHubActions, environment: "production",
			match: claims.Node{All: []claims.Node{eq("repository_id", "659921004"), eq("ref", "refs/heads/main"), protected("ref_protected"), eq("environment", "production")}},
			audience: func(doc map[string]any) any {
				// The audience is the query of the ID token's request, in the first step's script.
				steps := doc["jobs"].(map[string]any)["provision"].(map[string]any)["steps"].([]any)
				m := regexp.MustCompile(`&audience=([^"]+)"`).FindStringSubmatch(steps[2].(map[string]any)["run"].(string))
				if m == nil {
					return nil
				}
				v, _ := url.QueryUnescape(m[1])
				return v
			},
			script: func(doc map[string]any) string {
				job := doc["jobs"].(map[string]any)["provision"].(map[string]any)
				if job["environment"] != "production" {
					t.Errorf("github-actions: the job's environment %v, want the pinned production", job["environment"])
				}
				var all strings.Builder
				for _, s := range job["steps"].([]any) {
					if run, ok := s.(map[string]any)["run"].(string); ok {
						all.WriteString(run)
					}
				}
				// The state bucket's keys reach Terraform's step from the repository's secrets, by name and never by value.
				env, _ := job["steps"].([]any)[3].(map[string]any)["env"].(map[string]any)
				if env["AWS_ACCESS_KEY_ID"] != "${{ secrets.AWS_ACCESS_KEY_ID }}" || env["AWS_SECRET_ACCESS_KEY"] != "${{ secrets.AWS_SECRET_ACCESS_KEY }}" {
					t.Errorf("github-actions: Terraform's step does not take the bucket's keys from the secrets: %v", env)
				}
				return all.String()
			},
		},
		{
			kind: KindBitbucket, snippet: SnippetBitbucketPipelines,
			match: claims.Node{All: []claims.Node{eq("repositoryUuid", "{4f1c}"), eq("branchName", "main")}},
			audience: func(doc map[string]any) any {
				return doc["options"].(map[string]any)["oidc"].(map[string]any)["audiences"].([]any)[0]
			},
			script: func(doc map[string]any) string {
				step := doc["pipelines"].(map[string]any)["branches"].(map[string]any)["main"].([]any)[0].(map[string]any)["step"].(map[string]any)
				return joined(step["script"])
			},
		},
	} {
		t.Run(tc.snippet, func(t *testing.T) {
			is := Issuer{Name: "ci", Kind: tc.kind, AllowedAudiences: []string{aud, second}}
			choice := Mapping{
				Name: "platform", Tier: TierProvisioning, Issuer: "ci", Match: tc.match, MaxTTLSeconds: &ttl,
				Grants: claims.Spec{Inline: []claims.InlineGrant{grantOn("platform/tf-local", claims.Read)}},
			}
			in, err := snippetInputOf(
				SnippetHosts{Exchange: "https://quader.example.com", API: "https://quader.example.com", Registry: func(qname.Repo) (SnippetRegistry, error) {
					return SnippetRegistry{BaseURL: "https://quader.example.com", Host: "tf.example.com", TokenVariable: "TF_TOKEN_tf_example_com"}, nil
				}}, is, choice, map[qname.Repo]string{{Project: "platform", Key: "tf-local"}: FormatTerraform},
				SnippetRequest{Kind: tc.snippet, Format: FormatTerraform, Tier: TierProvisioning},
			)
			if err != nil {
				t.Fatal(err)
			}
			text := renderKind(tc.snippet, in)
			var doc map[string]any
			if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
				t.Fatalf("not YAML: %v\n%s", err, text)
			}
			if got := tc.audience(doc); got != aud {
				t.Errorf("the ID token's audience %v, want the issuer's first %s", got, aud)
			}
			script := tc.script(doc)
			// The order of the file: the exchange with its scope and lifetime, the exports, the backend block (comment lines in GitLab's
			// file, where it is no command), init, plan, apply, the revocation. Every command is a command of the job, not a comment.
			order := []string{
				"--data-urlencode 'scope=admin read'", "--data-urlencode 'ttl=5400'", "/api/v1/auth/oidc/token",
				`export QUADER_ENDPOINT="$QUADER_URL"`, `export TF_TOKEN_tf_example_com="$QUADER_TOKEN"`,
				`backend "s3" {`, `bucket                      = "<state-bucket>"`, "use_lockfile                = true",
				"terraform init -input=false", "terraform plan -input=false -out=quader.tfplan", "terraform apply -input=false quader.tfplan",
				"DELETE", "/api/v1/tokens/current",
			}
			backend := map[string]bool{order[5]: true, order[6]: true, order[7]: true}
			at := 0
			for _, want := range order {
				i := strings.Index(text[at:], want)
				if i < 0 {
					t.Fatalf("the snippet lacks %q after position %d:\n%s", want, at, text)
				}
				at += i + len(want)
				if !backend[want] && !strings.Contains(script, want) {
					t.Errorf("%q is no command of the job:\n%s", want, text)
				}
			}
			if strings.Contains(text[at:], "terraform ") {
				t.Errorf("Terraform runs after the revocation:\n%s", text)
			}
			if tc.kind != KindGitHub && !strings.Contains(script, "export QUADER_TOKEN") ||
				tc.kind == KindGitHub && !strings.Contains(script, `echo "QUADER_TOKEN=${QUADER_TOKEN}" >> "$GITHUB_ENV"`) {
				t.Errorf("the token is not handed to the job's later commands:\n%s", text)
			}
			if !strings.Contains(text, "provisioning choice \"platform\"") {
				t.Errorf("the first line does not name the choice:\n%s", text)
			}
			for _, secret := range []string{"qdr_", "eyJ"} {
				if strings.Contains(text, secret) {
					t.Errorf("the snippet holds %q", secret)
				}
			}
		})
	}

	svc := &MappingService{}
	for name, req := range map[string]SnippetRequest{
		"tier":   {Kind: SnippetGitLabCI, Mapping: "platform", Tier: "every-job"},
		"tier ":  {Kind: SnippetGitLabCI, Mapping: "platform", Tier: "delegation:0190a4c2-0000-7000-8000-000000000001", Project: "web"},
		"format": {Kind: SnippetGitLabCI, Mapping: "platform", Tier: TierProvisioning, Format: FormatNPM},
	} {
		_, err := svc.Snippet(t.Context(), "ci", req)
		e, ok := errs.As(err)
		if !ok || e.Status() != 422 || len(e.Fields) != 1 || e.Fields[0].Pointer != strings.TrimSpace(name) {
			t.Errorf("%+v: the refusal %v, want 422 naming %s", req, err, strings.TrimSpace(name))
		}
	}
}

// joined is a YAML list of script lines as one text.
func joined(v any) string {
	var b strings.Builder
	for _, l := range v.([]any) {
		b.WriteString(l.(string) + "\n")
	}
	return b.String()
}

// TestR_CI_027_AStoredValueIsOneQuotedScalarOfTheSnippet: a pinned branch, an environment and an audience whose text means something in
// YAML give the three files the keys plain values give them, and read back as they are stored.
//
// Unit: the renderers, no store; milliseconds, bytes.
func TestR_CI_027_AStoredValueIsOneQuotedScalarOfTheSnippet(t *testing.T) {
	render := func(kind, value string) (doc map[string]any) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		roles := Issuer{Kind: kind}.Profile().Roles
		match := claims.Node{All: []claims.Node{{Claim: roles.Ref.Top(), Equals: raw}}}
		if !roles.Environment.IsZero() {
			match.All = append(match.All, claims.Node{Claim: roles.Environment.Top(), Equals: raw})
		}
		text := renderKind(Issuer{Kind: kind}.Profile().Snippet, at("https://quader.example.com", snippetInput{
			Audience: value, Issuer: "ci", Format: FormatTerraform, Provisioning: true, Roles: roles,
			Mapping: Mapping{Name: "platform", Tier: TierProvisioning, Match: match},
		}))
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("%s with %q is not YAML: %v\n%s", kind, value, err, text)
		}
		return doc
	}
	at := func(doc any, path ...any) any {
		for _, p := range path {
			switch k := p.(type) {
			case string:
				m, _ := doc.(map[string]any)
				doc = m[k]
			case int:
				l, _ := doc.([]any)
				if k >= len(l) {
					return nil
				}
				doc = l[k]
			}
		}
		return doc
	}
	for _, value := range []string{"main", "a\nscript: b", "a: b", "a #b", "a, b", "a] b", `a"b\c`, "a\u007fb", "<ä>&"} {
		gl := render(KindGitLab, value)
		gh := render(KindGitHub, value)
		bb := render(KindBitbucket, value)
		for name, got := range map[string]any{
			"gitlab-ci aud":                  at(gl, ".quader", "id_tokens", "QUADER_ID_TOKEN", "aud"),
			"gitlab-ci environment":          at(gl, "provision-terraform", "environment"),
			"github-actions branch":          at(gh, "on", "push", "branches", 0),
			"github-actions environment":     at(gh, "jobs", "provision", "environment"),
			"bitbucket-pipelines audience":   at(bb, "options", "oidc", "audiences", 0),
			"bitbucket-pipelines branch key": firstKey(at(bb, "pipelines", "branches")),
		} {
			if got != value {
				t.Errorf("%s = %q, want %q", name, got, value)
			}
		}
		quote := `"`
		if strings.Contains(value, quote) {
			quote = `'`
		}
		if got, want := at(gl, "provision-terraform", "rules", 0, "if"), "$CI_COMMIT_BRANCH == "+quote+value+quote; got != want {
			t.Errorf("gitlab-ci rule = %q, want %q", got, want)
		}
		for kind, doc := range map[string]map[string]any{KindGitLab: gl, KindGitHub: gh, KindBitbucket: bb} {
			plain := render(kind, "main")
			if got, want := slices.Sorted(maps.Keys(doc)), slices.Sorted(maps.Keys(plain)); !slices.Equal(got, want) {
				t.Errorf("%s with %q has the keys %q, want %q", kind, value, got, want)
			}
		}
	}
}

// TestR_CI_027_ABranchInAGitLabConditionStandsInQuotesItsNameDoesNotHold: a string of GitLab's rules ends at the next quote of its own
// kind. A name with both kinds is left out of the condition, and a comment says so.
//
// Unit: the renderer, no store; milliseconds, bytes.
func TestR_CI_027_ABranchInAGitLabConditionStandsInQuotesItsNameDoesNotHold(t *testing.T) {
	const protected = `$CI_COMMIT_REF_PROTECTED == "true"`
	profile := Issuer{Kind: KindGitLab}.Profile()
	for _, c := range []struct {
		branch           string
		requireProtected bool
		want             string
		comment          bool
	}{
		{branch: "main", want: `$CI_COMMIT_BRANCH == "main"`},
		{branch: `a"b`, want: `$CI_COMMIT_BRANCH == 'a"b'`},
		{branch: `a'b`, want: `$CI_COMMIT_BRANCH == "a'b"`},
		{branch: `a"b'c`, comment: true},
		{branch: `a"b`, requireProtected: true, want: `$CI_COMMIT_BRANCH == 'a"b' && ` + protected},
		{branch: `a"b'c`, requireProtected: true, want: protected, comment: true},
	} {
		raw, err := json.Marshal(c.branch)
		if err != nil {
			t.Fatal(err)
		}
		match := claims.Node{All: []claims.Node{{Claim: profile.Roles.Ref.Top(), Equals: raw}}}
		if c.requireProtected {
			match.All = append(match.All, claims.Node{Claim: profile.Roles.Protection.Top(), Equals: json.RawMessage(`"true"`)})
		}
		text := renderKind(profile.Snippet, at("https://quader.example.com", snippetInput{
			Audience: "quader", Issuer: "ci", Format: FormatTerraform, Provisioning: true, Roles: profile.Roles,
			Mapping: Mapping{Name: "platform", Tier: TierProvisioning, Match: match},
		}))
		var doc struct {
			Job struct {
				Rules []struct {
					If string `yaml:"if"`
				} `yaml:"rules"`
			} `yaml:"provision-terraform"`
		}
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("%q is not YAML: %v\n%s", c.branch, err, text)
		}
		var got string
		if len(doc.Job.Rules) > 0 {
			got = doc.Job.Rules[0].If
		}
		if got != c.want {
			t.Errorf("%q, protected %t: the condition is %q, want %q", c.branch, c.requireProtected, got, c.want)
		}
		if got := strings.Contains(text, "cannot be written in a GitLab condition"); got != c.comment {
			t.Errorf("%q, protected %t: the comment stands: %t, want %t", c.branch, c.requireProtected, got, c.comment)
		}
	}
}

// firstKey is the key of a mapping of one entry, nil for any other.
func firstKey(v any) any {
	if m, _ := v.(map[string]any); len(m) == 1 {
		for k := range m {
			return k
		}
	}
	return nil
}

// TestR_CI_027_TheSnippetNamesAHostForEachThingTheJobAsks: the exchange, the registry and the API each on its own host
// (endpoints.md R-EP-005, Q-EP-65420). QUADER_URL is the exchange's, each repository's line of .npmrc its registry's, and the
// revocation asks the API's; where no host takes the revocation the snippet says so in its place, a registry that takes no publish gets a
// comment in place of the command, and a repository without a host is the answer's error. In all three kinds the document is YAML.
//
// Unit: the renderers, no store; milliseconds.
func TestR_CI_027_TheSnippetNamesAHostForEachThingTheJobAsks(t *testing.T) {
	const exchange, api, registry, downloads = "https://sts.example.com", "https://quader.example.com", "https://clients.example.com:8443", "https://mirror.example.com"
	repo := func(key string) qname.Repo { return qname.Repo{Project: "web", Key: key} }
	formats := map[qname.Repo]string{repo("npm-a"): FormatNPM, repo("npm-b"): FormatNPM, repo("nuget-a"): FormatNuGet, repo("tf-a"): FormatTerraform}
	hosts := SnippetHosts{Exchange: exchange, API: api, Registry: func(r qname.Repo) (SnippetRegistry, error) {
		switch r.Key {
		case "npm-b":
			return SnippetRegistry{BaseURL: downloads, ReadOnly: true}, nil
		case "gone":
			return SnippetRegistry{}, HostUnknown("the packages of " + r.String())
		}
		return SnippetRegistry{BaseURL: registry, Host: "tf.example.com", TokenVariable: "TF_TOKEN_tf_example_com"}, nil
	}}
	silent := hosts
	silent.API = ""
	write := func(keys ...string) claims.Spec {
		var out claims.Spec
		for _, k := range keys {
			out.Inline = append(out.Inline, grantOn("web/"+k, claims.Read, claims.Deploy))
		}
		return out
	}
	for name, tc := range map[string]struct {
		hosts        SnippetHosts
		format, tier string
		grants       claims.Spec
		want, absent []string
	}{
		"npm": {
			hosts, FormatNPM, "", write("npm-a", "npm-b"),
			[]string{
				"registry=" + registry + "/api/npm/web/npm-a/", "//clients.example.com:8443/api/npm/web/npm-a/:_authToken=${QUADER_TOKEN}",
				"//mirror.example.com/api/npm/web/npm-b/:_authToken=${QUADER_TOKEN}", "npm publish --registry " + registry + "/api/npm/web/npm-a/",
				`-H @- "` + api + `/api/v1/tokens/current"`,
			},
			[]string{"registry=" + exchange, `"$QUADER_URL/api/v1/tokens/current"`},
		},
		"npm without a repository in the grants": {
			hosts, FormatNPM, "",
			claims.Spec{Policies: []string{"ci-read"}},
			[]string{"registry=" + registry + "/api/npm/<project>/<repository>/", "add your npm commands here."},
			nil,
		},
		"npm on a host that takes no publish": {
			hosts, FormatNPM, "", write("npm-b"),
			[]string{"registry=" + downloads + "/api/npm/web/npm-b/", "# The host of web/npm-b serves downloads only, so this job does not publish"},
			[]string{"npm publish --registry"},
		},
		"nuget": {
			hosts, FormatNuGet, "", write("nuget-a"),
			[]string{registry + `/api/nuget/web/nuget-a/v3/index.json"`},
			[]string{`"$QUADER_URL/api/nuget/`},
		},
		"terraform": {
			hosts, FormatTerraform, TierProvisioning, write("tf-a"),
			[]string{`export QUADER_ENDPOINT="` + api + `"`, `export TF_TOKEN_tf_example_com="$QUADER_TOKEN"`},
			[]string{`"$QUADER_URL"`},
		},
		"no host for the revocation": {
			silent, FormatNPM, "", write("npm-a"),
			[]string{"# No host that can be named here takes the revocation of the CI token; it ends with its lifetime."},
			[]string{"tokens/current", "is revoked"},
		},
	} {
		for _, kind := range []string{KindGitLab, KindGitHub, KindBitbucket} {
			t.Run(name+" in "+kind, func(t *testing.T) {
				is := Issuer{Name: "ci", Kind: kind, AllowedAudiences: []string{exchange}}
				m := Mapping{Name: "publish", Tier: tc.tier, Grants: tc.grants}
				in, err := snippetInputOf(tc.hosts, is, m, formats, SnippetRequest{Format: tc.format, Tier: tc.tier})
				if err != nil {
					t.Fatal(err)
				}
				text := renderKind(is.Profile().Snippet, in)
				var doc map[string]any
				if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
					t.Fatalf("not YAML: %v\n%s", err, text)
				}
				for _, want := range append([]string{exchange, `"$QUADER_URL/api/v1/auth/oidc/token"`}, tc.want...) {
					if !strings.Contains(text, want) {
						t.Errorf("the snippet lacks %q:\n%s", want, text)
					}
				}
				for _, absent := range tc.absent {
					if strings.Contains(text, absent) {
						t.Errorf("the snippet holds %q:\n%s", absent, text)
					}
				}
			})
		}
	}
	formats[repo("gone")] = FormatNPM
	for name, tc := range map[string]struct {
		hosts  SnippetHosts
		req    SnippetRequest
		grants claims.Spec
	}{
		"a repository without a host":               {hosts, SnippetRequest{Format: FormatNPM}, write("npm-a", "gone")},
		"a provisioning job without the API's host": {silent, SnippetRequest{Format: FormatTerraform, Tier: TierProvisioning}, write("tf-a")},
	} {
		_, err := snippetInputOf(tc.hosts, Issuer{Kind: KindGitLab}, Mapping{Grants: tc.grants}, formats, tc.req)
		if e, ok := errs.As(err); !ok || e.Status() != 409 || e.Code != errs.CodeCIHostUnknown {
			t.Errorf("%s: %v, want 409 %s", name, err, errs.CodeCIHostUnknown)
		}
	}
}
