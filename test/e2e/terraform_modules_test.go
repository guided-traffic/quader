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
	"net/url"
	"regexp"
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

// tfPublishExample is the upload path the publish snippet names as its example, which a script replaces by the module it publishes.
const tfPublishExample = "upload/modules/acme/network/aws/1.2.0"

// tfPublishScript is the publish snippet of a repository with its example replaced by the module m, after the source directory it packs.
func tfPublishScript(publish string, m tfModule) string {
	return "set -e\n" + tfSource(m) + strings.Replace(publish, tfPublishExample, "upload/modules/"+m.published+"/"+tfModuleVersion, 1)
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
		if !strings.Contains(publish, tfPublishExample) {
			t.Fatalf("the publish snippet does not name the example %s:\n%s", tfPublishExample, publish)
		}
		for _, m := range tfModules {
			fx.must(t, tfTerraform, tfPublishScript(publish, m))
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

// tfMemberRepo is the local member of the virtual repository of TestTerraformVirtualModules; the publisher's glob "terraform*" names it.
const tfMemberRepo = "terraform-member"

// tfMemberTagRE is the tag of a virtual repository's member in an answer (R-EP-018).
var tfMemberTagRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

// TestTerraformVirtualModules: acme/network/aws is published into a local repository that is the one member of a virtual repository made as
// e2e/terraform, the repository the bound host names. The virtual repository's download answer names its archive address with the tag of
// the member that answered, in the query parameter qdr_member before the grant's (Q-TF-87); an address without it answers 404 (the integration area
// terraformvirtual), so an install that succeeds shows the client kept the query. The newest Terraform and the newest OpenTofu each install
// the module through the virtual repository in one `init`.
//
// e2e, set terraform: one upload of about 200 bytes and two `init` of one module; a few seconds per client beyond the fixture.
func TestTerraformVirtualModules(t *testing.T) {
	fx := tfFx(t)
	fx.repo(t, tfMemberRepo)
	m := tfModules[0]
	publish := fx.setupSnippets(t, tfMemberRepo, tfTerraform.cli, m.published, tfModuleVersion)["terraform.publish.module"]
	if !strings.Contains(publish, tfPublishExample) {
		t.Fatalf("the publish snippet of %s does not name the example %s:\n%s", tfMemberRepo, tfPublishExample, publish)
	}
	fx.must(t, tfTerraform, tfPublishScript(publish, m))
	fx.create(t, map[string]any{"key": tfRepo, "class": "virtual", "format": "terraform", "virtual": map[string]any{"members": []string{tfMemberRepo}}})
	start := time.Now()

	d := fx.adm.get(tfRepoPath(tfRepo)+"/v1/modules/"+m.asked+"/"+tfModuleVersion+"/download").want(t, "the virtual repository's download answer", 204)
	loc, err := url.Parse(d.Header.Get("X-Terraform-Get"))
	if err != nil || !tfMemberTagRE.MatchString(loc.Query().Get("qdr_member")) {
		t.Fatalf("the virtual repository's archive address %q carries no member's tag (Q-TF-87)", tfPlain(d.Header.Get("X-Terraform-Get")))
	}

	mainTF := fmt.Sprintf("module %q {\n  source  = %q\n  version = %q\n}\n", m.call, tfBoundHost+"/"+m.asked, tfModuleVersion)
	for _, img := range []tfImage{tfTerraform, tfTofu} {
		t.Run("R-TF-020 "+img.name+" installs a module through the virtual repository, its archive's query kept", func(t *testing.T) {
			script := "set -e\nexport TF_TOKEN_tf__registry_quader_localhost=\"$QUADER_TOKEN\"\n" +
				"printf %s " + shellQuoteWord(mainTF) + " >main.tf\n" +
				img.cli + " init -input=false -no-color\ncat .terraform/modules/" + m.call + "/main.tf\n"
			if out := tfPlain(fx.must(t, img, script)); !strings.Contains(out, m.marker) {
				t.Errorf("%s did not install %s through the virtual repository:\n%s", img.name, m.asked, tailLines(out, 30))
			}
		})
	}
	t.Logf("terraform: the virtual module cases took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}
