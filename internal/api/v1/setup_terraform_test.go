package v1

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform"
)

// TestR_TF_012_TheSetupOfATerraformRepository: the snippets of both clients as the API renders them (formats/terraform.md R-TF-009,
// R-TF-012): on a bound host the token in TF_TOKEN_<host> of each shell and in the credentials block a shell writes into the CLI
// configuration file, the module call and the provider requirement on that host and the init, and the publish of a module and of a
// provider; a host with a port only in the credentials block; an anonymous reader a sentence and no credential; without a bound host the
// sentence of how a host is bound and the publish, which needs none; a class's guide the sentence of where the host comes from. A module
// version's install command is the module call; a provider version's, asked for by its kind, the requirement with the provider's type as
// its local name. A remote repository: the provider_installation block of its network mirror with the credentials block of the mirror's
// host and port, a provider's requirement under its origin address and the init; no publish and no bound host's token.
//
// Unit: the templates of the format through renderSnippets, no server; milliseconds.
func TestR_TF_012_TheSetupOfATerraformRepository(t *testing.T) {
	const registry = "https://quader.example.com/api/terraform/infra/tf-local/"
	templates := formats.SetupTemplatesOf(terraform.Format{}, formats.Local)
	renderData := func(client, creds string, data formats.SetupData) map[string]string {
		t.Helper()
		ss, err := renderSnippets(setupInput{
			Templates: templates, Client: client, Credentials: creds, TokenEnvVar: "QUADER_TOKEN", MayPublish: true, Data: data,
		})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, s := range ss {
			out[s.ID] = s.Content
		}
		return out
	}
	repoData := func(host string) formats.SetupData {
		return formats.SetupData{
			RegistryURL: registry, Repository: "infra/tf-local", Project: "infra", Key: "tf-local", Endpoint: "default", RequiresAuth: true,
			BoundHost: host, CodeLogin: true,
		}
	}
	// render is the setup page of a repository: no package, the examples in place.
	render := func(client, creds, host string) map[string]string {
		t.Helper()
		return renderData(client, creds, repoData(host))
	}
	want := func(what string, got map[string]string, exp map[string]string) {
		t.Helper()
		if !maps.Equal(got, exp) {
			ids := slices.Sorted(maps.Keys(got))
			t.Errorf("%s: snippets %v", what, ids)
			for _, id := range slices.Sorted(maps.Keys(exp)) {
				if got[id] != exp[id] {
					t.Errorf("%s: %s =\n%s\nwant\n%s", what, id, got[id], exp[id])
				}
			}
		}
	}
	publish := "tar -czf network.tar.gz -C ./network .\ncurl -fsS --config - -T network.tar.gz \"" + registry +
		"upload/modules/acme/network/aws/1.2.0\" <<EOF\nheader = \"Authorization: Bearer ${QUADER_TOKEN}\"\nEOF\n"
	publishProvider := "set --\nfor f in dist/*.zip dist/*_manifest.json dist/*_SHA256SUMS dist/*_SHA256SUMS.sig dist/*_docs.tar.gz; do\n" +
		"  if [ -e \"$f\" ]; then set -- \"$@\" -F \"file=@$f\"; fi\ndone\n" +
		"curl -fsS --config - -X PUT \"$@\" \"" + registry + "upload/providers/acme/inventory/0.3.0\" <<EOF\n" +
		"header = \"Authorization: Bearer ${QUADER_TOKEN}\"\nEOF\n"
	module := func(host, version string) string {
		return "module \"network\" {\n  source  = \"" + host + "/acme/network/aws\"\n  version = \"" + version + "\"\n}\n"
	}
	provider := func(host, name, address, version string) string {
		return "terraform {\n  required_providers {\n    " + name + " = {\n      source  = \"" + host + "/" + address + "\"\n      version = \"" +
			version + "\"\n    }\n  }\n}\n"
	}
	credentials := func(file, host string) string {
		return "touch " + file + " && chmod 600 " + file + "\ncat >>" + file + " <<EOF\ncredentials \"" + host + "\" {\n  token = \"${QUADER_TOKEN}\"\n}\nEOF\n"
	}
	unbound := "# No host is bound to this repository. Terraform and OpenTofu read a\n" +
		"# registry at the root of a host: an operator binds one to this\n" +
		"# repository in endpoints.<name>.hostRoots of the installation's values.\n" +
		"# Publishing works without one.\n"

	want("Terraform on a bound host", render(terraform.ClientTerraform, credEnv, "tf-registry.example.com"), map[string]string{
		"terraform.configure.token-env":            "export TF_TOKEN_tf__registry_example_com=\"${QUADER_TOKEN}\"\n",
		"terraform.configure.token-env-powershell": "$env:TF_TOKEN_tf__registry_example_com = \"$env:QUADER_TOKEN\"\n",
		"terraform.configure.token-env-cmd":        "set TF_TOKEN_tf__registry_example_com=%QUADER_TOKEN%\n",
		"terraform.configure.login":                "terraform login tf-registry.example.com\n",
		"terraform.configure.terraformrc":          credentials("~/.terraformrc", "tf-registry.example.com"),
		"terraform.install.module":                 module("tf-registry.example.com", "<version>"),
		"terraform.install.provider":               provider("tf-registry.example.com", "inventory", "acme/inventory", "<version>"),
		"terraform.install.init":                   "terraform init\n",
		"terraform.publish.module":                 publish,
		"terraform.publish.provider":               publishProvider,
	})
	want("OpenTofu on a bound host with a port: no variable names it", render(terraform.ClientTofu, credEnv, "tf.example.com:8443"), map[string]string{
		"tofu.configure.login":  "tofu login tf.example.com:8443\n",
		"tofu.configure.tofurc": credentials("~/.tofurc", "tf.example.com:8443"),
		"tofu.install.module":   module("tf.example.com:8443", "<version>"),
		"tofu.install.provider": provider("tf.example.com:8443", "inventory", "acme/inventory", "<version>"),
		"tofu.install.init":     "tofu init\n",
		"tofu.publish.module":   publish,
		"tofu.publish.provider": publishProvider,
	})
	// A host whose endpoint does not offer the client's own login (Q-TF-35560): every other way to the token, and no login to run.
	offered := render(terraform.ClientTerraform, credEnv, "tf-registry.example.com")
	delete(offered, "terraform.configure.login")
	noLogin := repoData("tf-registry.example.com")
	noLogin.CodeLogin = false
	want("a bound host without the login", renderData(terraform.ClientTerraform, credEnv, noLogin), offered)

	anonymous := render(terraform.ClientTerraform, credNone, "tf-registry.example.com")
	// a reader without a credential is not offered a publish by the page (MayPublish)
	delete(anonymous, "terraform.publish.module")
	delete(anonymous, "terraform.publish.provider")
	want("an anonymous reader", anonymous, map[string]string{
		"terraform.configure.token-env": "# tf-registry.example.com answers anonymous readers: installing needs no credential.\n",
		"terraform.install.module":      module("tf-registry.example.com", "<version>"),
		"terraform.install.provider":    provider("tf-registry.example.com", "inventory", "acme/inventory", "<version>"),
		"terraform.install.init":        "terraform init\n",
	})
	want("no bound host", render(terraform.ClientTofu, credEnv, ""), map[string]string{
		"tofu.install.unbound":  unbound,
		"tofu.publish.module":   publish,
		"tofu.publish.provider": publishProvider,
	})
	// A class's guide names no repository and so no host (formatGuide): where the host comes from, and the publish.
	want("a class's guide", renderData(terraform.ClientTerraform, credEnv, formats.SetupData{RegistryURL: registry, Endpoint: "default", RequiresAuth: true}),
		map[string]string{
			"terraform.install.unbound": "# Terraform and OpenTofu read a registry at the root of a host: a module\n" +
				"# address starts with the host an operator binds to the repository,\n" +
				"# which the repository's setup page names.\n",
			"terraform.publish.module":   publish,
			"terraform.publish.provider": publishProvider,
		})

	// The install command of a version's page: the first install snippet of the kind the version's details name (client-command.ts).
	first := func(pkg, kind, host string) (string, string) {
		t.Helper()
		ss, err := renderSnippets(setupInput{
			Templates: templates, Client: terraform.ClientTerraform, Credentials: credEnv, TokenEnvVar: "QUADER_TOKEN",
			Package: pkg, Version: "1.0.0", Kind: setupKind(templates, kind), Data: repoData(host),
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range ss {
			if s.Tab == "install" {
				return s.ID, s.Content
			}
		}
		return "", ""
	}
	for _, tc := range []struct{ what, pkg, kind, host, wantID, want string }{
		{"a module version", "acme/network/aws", "module", "tf-registry.example.com", "terraform.install.module", module("tf-registry.example.com", "1.0.0")},
		{
			"a provider version", "acme/inventory", "provider", "tf-registry.example.com", "terraform.install.required-providers",
			provider("tf-registry.example.com", "inventory", "acme/inventory", "1.0.0"),
		},
		{"a provider version on no host", "acme/inventory", "provider", "", "terraform.install.provider-unbound", unbound},
	} {
		if id, got := first(tc.pkg, tc.kind, tc.host); id != tc.wantID || got != tc.want {
			t.Errorf("%s: the install command is %s:\n%s\nwant %s:\n%s", tc.what, id, got, tc.wantID, tc.want)
		}
	}

	const remoteURL = "https://quader.example.com:8443/api/terraform/infra/tf-hashicorp/"
	ss, err := renderSnippets(setupInput{
		Templates: formats.SetupTemplatesOf(terraform.Format{}, formats.Remote), Client: terraform.ClientTofu, Credentials: credEnv,
		TokenEnvVar: "QUADER_TOKEN", MayPublish: true, Package: "registry.terraform.io/hashicorp/null", Version: "3.2.4",
		Data: formats.SetupData{
			RegistryURL: remoteURL, Repository: "infra/tf-hashicorp", Project: "infra", Key: "tf-hashicorp", Endpoint: "default",
			RequiresAuth: true, BoundHost: "tf-registry.example.com",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range ss {
		got[s.ID] = s.Content
	}
	want("OpenTofu on a remote", got, map[string]string{
		"tofu.configure.mirror": "touch ~/.tofurc && chmod 600 ~/.tofurc\ncat >>~/.tofurc <<EOF\nprovider_installation {\n  network_mirror {\n" +
			"    url = \"" + remoteURL + "mirror/v1/\"\n  }\n}\ncredentials \"quader.example.com:8443\" {\n  token = \"${QUADER_TOKEN}\"\n}\nEOF\n",
		"tofu.install.mirror-provider": "terraform {\n  required_providers {\n    null = {\n      source  = \"registry.terraform.io/hashicorp/null\"\n" +
			"      version = \"3.2.4\"\n    }\n  }\n}\n",
		"tofu.install.mirror-init": "tofu init\n",
	})
}

// TestR_TF_012_TheGuideNamesTheLoginWhereTheHostOffersIt: the guide of both clients names the client's own login, as a way to the token
// and as what to do when the token ran out, only where the endpoint offers it (formats/terraform.md Q-TF-35560); a list stays a list and a
// table a table without it. Unit: the guide's sections executed, no server; microseconds.
func TestR_TF_012_TheGuideNamesTheLoginWhereTheHostOffersIt(t *testing.T) {
	for _, client := range []string{terraform.ClientTerraform, terraform.ClientTofu} {
		for _, offered := range []bool{true, false} {
			data := formats.GuideData{
				SetupData: formats.SetupData{
					RegistryURL: "https://quader.example.com/api/terraform/infra/tf-local/", Repository: "infra/tf-local", Project: "infra",
					Key: "tf-local", RequiresAuth: true, BoundHost: "tf.example.com", CodeLogin: offered,
				},
				Class: formats.Local, Client: client,
			}
			for _, sec := range (terraform.Format{}).Guide() {
				if !slices.Contains(sec.Classes, formats.Local) || len(sec.Clients) > 0 && !slices.Contains(sec.Clients, client) {
					continue
				}
				text, err := formats.ExecuteGuide(sec, data)
				if err != nil {
					t.Fatal(err)
				}
				names := sec.Topic == formats.GuideAuthenticate || sec.Topic == formats.GuideTroubleshooting
				if got := strings.Contains(text, "terraform login"); got != (offered && names) {
					t.Errorf("%s, login offered %v: %s names the login: %v\n%s", client, offered, sec.ID, got, text)
				}
				if items := strings.Count(text, "\n- "); sec.Topic == formats.GuideAuthenticate && items != map[bool]int{true: 3, false: 2}[offered] {
					t.Errorf("%s, login offered %v: %d ways to the token\n%s", client, offered, items, text)
				}
				if sec.Topic == formats.GuideAuthenticate && !strings.Contains(text, ".\n\nUse a token") || strings.Contains(text, "|\n\n|") {
					t.Errorf("%s, login offered %v: the blocks of %s run together or fall apart\n%s", client, offered, sec.ID, text)
				}
			}
		}
	}
}
