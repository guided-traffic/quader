//go:build e2e

package e2e

// The module journey of formats/terraform.md R-TF-014, run by the setup snippets the API renders for the set's repository (R-TF-012),
// unchanged but for the examples a reader replaces: the publish snippet uploads two tiny modules with curl, and each client installs both
// with `init` on the bound host, Terraform 1.5.7 and the newest Terraform with the token in TF_TOKEN_<host>, the newest OpenTofu with the
// credentials block of its CLI configuration file. The second module is the escaping case: published as Acme_Corp/Net-Work_2/aws and
// asked for as ACME_corp/net-WORK_2/aws, so the path each client writes for an address with upper case, "_" and "-" is folded by the
// registry (R-TF-003). The archive each client fetches is the one X-Terraform-Get names, through the download grant (R-EP-021).

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// tfModule is a module the tests publish: its address as published, the address a client asks for, and the marker its main.tf outputs.
type tfModule struct {
	call      string // the name of the module call in main.tf, the directory below .terraform/modules
	published string
	asked     string
	marker    string
}

var tfModules = []tfModule{
	{"network", "acme/network/aws", "acme/network/aws", "network-of-the-e2e-set"},
	{"escaping", "Acme_Corp/Net-Work_2/aws", "ACME_corp/net-WORK_2/aws", "escaping-of-the-e2e-set"},
}

const tfModuleVersion = "1.0.0"

// tfSource is the directory the publish snippet packs (its example ./network), with a main.tf that outputs the module's marker: about
// a hundred bytes.
func tfSource(m tfModule) string {
	return "mkdir network && printf %s " + shellQuoteWord(fmt.Sprintf("output \"marker\" {\n  value = %q\n}\n", m.marker)) + " >network/main.tf\n"
}

// tfMainTF is the configuration a client installs: the module call of the install snippet and the call of the escaping module, written
// the way the snippet writes one.
func tfMainTF(moduleSnippet string) string {
	m := tfModules[1]
	return moduleSnippet + fmt.Sprintf("module %q {\n  source  = %q\n  version = %q\n}\n", m.call, tfBoundHost+"/"+m.asked, tfModuleVersion)
}

// TestTerraformModules: the publish snippet uploads both modules; each client installs both from the bound host with the snippets of its
// own setup.
//
// e2e, set terraform: two uploads of about 200 bytes and three `init` of two modules each; a few seconds per client beyond the fixture.
func TestTerraformModules(t *testing.T) {
	fx := tfFx(t)
	fx.repo(t, tfRepo)
	start := time.Now()

	t.Run("R-TF-012 the publish snippet uploads a module with curl", func(t *testing.T) {
		snippets := fx.setupSnippets(t, tfRepo, tfTerraform.cli, tfModules[0].published, tfModuleVersion)
		publish := snippets["terraform.publish.module"]
		const example = "upload/modules/acme/network/aws/1.2.0"
		if !strings.Contains(publish, example) {
			t.Fatalf("the publish snippet does not name the example %s:\n%s", example, publish)
		}
		for _, m := range tfModules {
			script := "set -e\n" + tfSource(m) + strings.Replace(publish, example, "upload/modules/"+m.published+"/"+tfModuleVersion, 1)
			fx.must(t, tfTerraform, script)
		}
	})
	if t.Failed() {
		return
	}

	for _, tc := range []struct {
		img       tfImage
		configure string // the id of the configure snippet the client is set up with
	}{
		{tfTerraform15, "terraform.configure.token-env"},
		{tfTerraform, "terraform.configure.token-env"},
		{tfTofu, "tofu.configure.tofurc"},
	} {
		t.Run("R-TF-009 R-TF-014 "+tc.img.name+" installs both modules from the bound host with "+tc.configure, func(t *testing.T) {
			caseStart := time.Now()
			snippets := fx.setupSnippets(t, tfRepo, tc.img.cli, tfModules[0].asked, tfModuleVersion)
			configure, module, init := snippets[tc.configure], snippets[tc.img.cli+".install.module"], snippets[tc.img.cli+".install.init"]
			for id, s := range map[string]string{tc.configure: configure, "install.module": module, "install.init": init} {
				if s == "" {
					t.Fatalf("the setup of %s for %s has no snippet %s: %v", tfRepo, tc.img.cli, id, snippets)
				}
			}
			// the snippet names the bound host as the dev values bind it: in the variable's name or in the credentials block
			if want := map[string]string{"terraform": "TF_TOKEN_tf__registry_quader_localhost=", "tofu": `credentials "` + tfBoundHost + `"`}[tc.img.cli]; !strings.Contains(configure, want) {
				t.Errorf("snippet %s does not hold %s:\n%s", tc.configure, want, configure)
			}
			script := "set -e\n" + configure + "printf %s " + shellQuoteWord(tfMainTF(module)) + " >main.tf\n" + init
			for _, m := range tfModules {
				script += "cat .terraform/modules/" + m.call + "/main.tf\n"
			}
			out := tfPlain(fx.must(t, tc.img, script))
			for _, m := range tfModules {
				if !strings.Contains(out, m.marker) {
					t.Errorf("%s did not install %s as %s:\n%s", tc.img.name, m.published, m.asked, tailLines(out, 30))
				}
			}
			t.Logf("%s: the case took %s", tc.img.name, time.Since(caseStart).Round(100*time.Millisecond))
		})
	}
	t.Logf("terraform: the module cases took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}
