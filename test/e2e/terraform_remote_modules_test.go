//go:build e2e

package e2e

// The remote modules of formats/terraform.md R-TF-017 (Q-TF-12): a module of the counting Terraform test upstream (test/terraformstub,
// deploy/dev/terraformstub.yaml) whose location is git::https://github.com/<owner>/<repo>?ref=<commit>, the form registry.terraform.io
// answers, installs through the remote repository e2e/terraform-remote on its bound host with the newest Terraform and the newest OpenTofu.
// Quader answers the download with its own archive address and the grant; the client fetches it from Quader, and Quader fetches the
// archive once from codeload.github.com, which the cluster's DNS points at the stub (deploy/dev/e2e.sh, marker TF-6 terraform-stub), and stores it
// without GitHub's top directory (Q-TF-61): main.tf lies at the module's root of the client's .terraform/modules.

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

// TestTerraformRemoteModules: the newest Terraform and the newest OpenTofu each install acme/network/aws 1.0.0 of the test upstream from
// the remote's bound host; the archive is fetched from the stub's codeload route once for both.
//
// e2e, set terraform: two `init` of one module of about 300 bytes; a few seconds per client beyond the fixture.
func TestTerraformRemoteModules(t *testing.T) {
	fx := tfFx(t)
	stub := tfStub(t)
	fx.remoteRepo(t, tfRemoteRepo, "codeload.github.com")
	stub.send(t, http.MethodPost, "/-/stub/reset", nil)
	start := time.Now()
	const marker = "acme/network/aws 1.0.0, a fixture of the Terraform test upstream"
	mainTF := fmt.Sprintf("module \"network\" {\n  source  = %q\n  version = \"1.0.0\"\n}\n", tfRemoteHost+"/acme/network/aws")
	for _, img := range []tfImage{tfTerraform, tfTofu} {
		t.Run("R-TF-017 "+img.name+" installs a module whose location is a GitHub source through the remote", func(t *testing.T) {
			script := "set -e\nexport TF_TOKEN_tf__remote_quader_localhost=\"$QUADER_TOKEN\"\n" +
				"printf %s " + shellQuoteWord(mainTF) + " >main.tf\n" +
				img.cli + " init -input=false -no-color\ncat .terraform/modules/network/main.tf\n"
			out := tfPlain(fx.must(t, img, script))
			if !strings.Contains(out, marker) {
				t.Errorf("%s did not install the module of the test upstream:\n%s", img.name, tailLines(out, 30))
			}
		})
	}
	var c stubkit.Counts
	if err := json.Unmarshal(stub.send(t, http.MethodGet, "/-/stub/counts", nil), &c); err != nil {
		t.Fatal(err)
	}
	if n := c.OfKind(terraformstub.KindCodeload, http.MethodGet); n != 1 {
		t.Errorf("the stub's codeload route was asked %d times for two installs, want once (R-TF-017)", n)
	}
	t.Logf("terraform: the remote module cases took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}
