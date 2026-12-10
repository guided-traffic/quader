package v1

import (
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform"
)

// TestR_TF_012_TheSetupOfATerraformRepository: the snippets of both clients as the API renders them (formats/terraform.md R-TF-009,
// R-TF-012): on a bound host the token in TF_TOKEN_<host> of each shell and in the credentials block a shell writes into the CLI
// configuration file, the module call on that host and the init; a host with a port only in the credentials block; an anonymous reader
// a sentence and no credential; without a bound host the sentence of how a host is bound and the publish, which needs none; a class's
// guide the sentence of where the host comes from.
//
// Unit: the templates of the format through renderSnippets, no server; milliseconds.
func TestR_TF_012_TheSetupOfATerraformRepository(t *testing.T) {
	const registry = "https://quader.example.com/api/terraform/infra/tf-local/"
	renderData := func(client, creds string, data formats.SetupData) map[string]string {
		t.Helper()
		ss, err := renderSnippets(setupInput{
			Templates: terraform.Format{}.SetupTemplates(), Client: client, Credentials: creds, TokenEnvVar: "QUADER_TOKEN", MayPublish: true,
			Package: "acme/network/aws", Version: "1.0.0", Data: data,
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
	render := func(client, creds, host string, requiresAuth bool) map[string]string {
		t.Helper()
		return renderData(client, creds, formats.SetupData{
			RegistryURL: registry, Repository: "infra/tf-local", Project: "infra", Key: "tf-local", Endpoint: "default",
			RequiresAuth: requiresAuth, BoundHost: host,
		})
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
	module := func(host string) string {
		return "module \"network\" {\n  source  = \"" + host + "/acme/network/aws\"\n  version = \"1.0.0\"\n}\n"
	}
	credentials := func(file, host string) string {
		return "touch " + file + " && chmod 600 " + file + "\ncat >>" + file + " <<EOF\ncredentials \"" + host + "\" {\n  token = \"${QUADER_TOKEN}\"\n}\nEOF\n"
	}

	want("Terraform on a bound host", render(terraform.ClientTerraform, credEnv, "tf-registry.example.com", true), map[string]string{
		"terraform.configure.token-env":            "export TF_TOKEN_tf__registry_example_com=\"${QUADER_TOKEN}\"\n",
		"terraform.configure.token-env-powershell": "$env:TF_TOKEN_tf__registry_example_com = \"$env:QUADER_TOKEN\"\n",
		"terraform.configure.token-env-cmd":        "set TF_TOKEN_tf__registry_example_com=%QUADER_TOKEN%\n",
		"terraform.configure.terraformrc":          credentials("~/.terraformrc", "tf-registry.example.com"),
		"terraform.install.module":                 module("tf-registry.example.com"),
		"terraform.install.init":                   "terraform init\n",
		"terraform.publish.module":                 publish,
	})
	want("OpenTofu on a bound host with a port: no variable names it", render(terraform.ClientTofu, credEnv, "tf.example.com:8443", true), map[string]string{
		"tofu.configure.tofurc": credentials("~/.tofurc", "tf.example.com:8443"),
		"tofu.install.module":   module("tf.example.com:8443"),
		"tofu.install.init":     "tofu init\n",
		"tofu.publish.module":   publish,
	})
	anonymous := render(terraform.ClientTerraform, credNone, "tf-registry.example.com", true)
	delete(anonymous, "terraform.publish.module") // a reader without a credential is not offered a publish by the page (MayPublish)
	want("an anonymous reader", anonymous, map[string]string{
		"terraform.configure.token-env": "# tf-registry.example.com answers anonymous readers: installing needs no credential.\n",
		"terraform.install.module":      module("tf-registry.example.com"),
		"terraform.install.init":        "terraform init\n",
	})
	want("no bound host", render(terraform.ClientTofu, credEnv, "", true), map[string]string{
		"tofu.install.unbound": "# No host is bound to this repository. Terraform and OpenTofu read a\n" +
			"# registry at the root of a host: an operator binds one to this\n" +
			"# repository in endpoints.<name>.hostRoots of the installation's values.\n" +
			"# Publishing works without one.\n",
		"tofu.publish.module": publish,
	})
	// A class's guide names no repository and so no host (formatGuide): where the host comes from, and the publish.
	want("a class's guide", renderData(terraform.ClientTerraform, credEnv, formats.SetupData{RegistryURL: registry, Endpoint: "default", RequiresAuth: true}),
		map[string]string{
			"terraform.install.unbound": "# Terraform and OpenTofu read a registry at the root of a host: a module\n" +
				"# address starts with the host an operator binds to the repository,\n" +
				"# which the repository's setup page names.\n",
			"terraform.publish.module": publish,
		})
}
