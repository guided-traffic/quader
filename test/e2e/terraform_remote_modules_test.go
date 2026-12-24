//go:build e2e

package e2e

// The remote modules of formats/terraform.md R-TF-017 (Q-TF-12, Q-TF-60): two modules of the counting Terraform test upstream
// (test/terraformstub, deploy/dev/terraformstub.yaml) install through the remote repository e2e/terraform-remote on its bound host with the
// newest Terraform and the newest OpenTofu: acme/network/aws, whose location is git::https://github.com/<owner>/<repo>?ref=<commit>, the
// form registry.terraform.io answers, and acme/subnet/aws, whose location adds the subdirectory //modules/subnet of a monorepo whose module
// sources its sibling by "../shared" and has the file that declares its variable as a symbolic link into that sibling, so that the caller's
// argument is known only when the archive holds the linked file (Q-TF-121). Quader answers each download with its own archive address and
// the grant, the second with "//modules/subnet" before the grant; the client fetches the archive from Quader and descends into the subdirectory itself, and Quader
// fetches each archive once from codeload.github.com, which the cluster's DNS points at the stub (deploy/dev/e2e.sh, marker TF-6
// terraform-stub), and stores it without GitHub's top directory (Q-TF-61).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

const (
	// tfRemoteRepo is the remote repository deploy/dev/values-dev.yaml binds tfRemoteHost to.
	tfRemoteRepo = "terraform-remote"
	tfRemoteHost = "tf-remote.quader.localhost"
)

// TestTerraformRemoteModules: the newest Terraform and the newest OpenTofu each install acme/network/aws 1.0.0 and acme/subnet/aws 2.0.0 of
// the test upstream from the remote's bound host in one `init`: network's main.tf lies at the module's root, subnet's module directory is
// modules/subnet of the installed package and its "../shared" resolves inside it; each archive is fetched from the stub's codeload route
// once for both clients.
//
// e2e, set terraform: two `init` of two modules of about 300 and 500 bytes; a few seconds per client beyond the fixture.
func TestTerraformRemoteModules(t *testing.T) {
	fx := tfFx(t)
	stub := tfStub(t)
	fx.remoteRepo(t, tfRemoteRepo, "codeload.github.com")
	stub.send(t, http.MethodPost, "/-/stub/reset", nil)
	start := time.Now()
	const marker, subnetMarker = "acme/network/aws 1.0.0, a fixture of the Terraform test upstream", "acme/subnet/aws 2.0.0, a fixture of the Terraform test upstream"
	mainTF := fmt.Sprintf("module \"network\" {\n  source  = %q\n  version = \"1.0.0\"\n}\nmodule \"subnet\" {\n  source  = %q\n  version = \"2.0.0\"\n  %s    = \"b\"\n}\n",
		tfRemoteHost+"/acme/network/aws", tfRemoteHost+"/acme/subnet/aws", terraformstub.SubnetVariable)
	for _, img := range []tfImage{tfTerraform, tfTofu} {
		t.Run("R-TF-017 "+img.name+" installs modules whose locations are GitHub sources, one in a subdirectory, through the remote", func(t *testing.T) {
			script := "set -e\nexport TF_TOKEN_tf__remote_quader_localhost=\"$QUADER_TOKEN\"\n" +
				"printf %s " + shellQuoteWord(mainTF) + " >main.tf\n" +
				img.cli + " init -input=false -no-color\ncat .terraform/modules/network/main.tf\n" +
				"cat .terraform/modules/subnet/" + terraformstub.SubnetDir + "/main.tf\ngrep -o '\"Dir\":\"[^\"]*\"' .terraform/modules/modules.json\n"
			out := tfPlain(fx.must(t, img, script))
			if !strings.Contains(out, marker) {
				t.Errorf("%s did not install the module of the test upstream:\n%s", img.name, tailLines(out, 30))
			}
			for _, want := range []string{subnetMarker, `"Dir":".terraform/modules/subnet/modules/subnet"`, `"Dir":".terraform/modules/subnet/modules/shared"`} {
				if !strings.Contains(out, want) {
					t.Errorf("%s did not install the module of the subdirectory (Q-TF-60), missing %s:\n%s", img.name, want, tailLines(out, 30))
				}
			}
		})
	}
	var c stubkit.Counts
	if err := json.Unmarshal(stub.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	if n := c.OfKind(terraformstub.KindCodeload, http.MethodGet); n != 2 {
		t.Errorf("the stub's codeload route was asked %d times for two installs of two modules, want once per module (R-TF-017)", n)
	}
	t.Logf("terraform: the remote module cases took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}
