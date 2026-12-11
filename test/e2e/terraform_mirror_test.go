//go:build e2e

package e2e

// The mirror case of formats/terraform.md R-TF-015: a remote repository of the counting Terraform registry test upstream
// (deploy/dev/terraformstub.yaml, test/terraformstub), and the newest Terraform and the newest OpenTofu each installing hashicorp/null
// through its network mirror with the snippets of the remote's setup, unchanged: the provider_installation block with the credentials of
// the mirror's host, the requirement under the provider's origin address, and the init. The verification of the upstream's signature and
// each refusal are the integration area terraformremote's; here the clients show that they accept what the mirror serves.

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// tfMirrorRepo is the remote of the case; the publisher's policy names it by the glob terraform*.
const tfMirrorRepo = "terraform-mirror"

var (
	tfStubOnce sync.Once
	tfStubVal  *stubControl
)

// tfStubHost is the registry of the Terraform test upstream as deploy/dev/e2e.sh exports it; a missing setting is a failure, never a
// skip.
func tfStubHost(t testing.TB) string {
	t.Helper()
	host := os.Getenv("QUADER_E2E_TERRAFORMSTUB_HOST")
	if host == "" {
		t.Fatal("QUADER_E2E_TERRAFORMSTUB_HOST is not set; run `deploy/dev/e2e.sh terraform`")
	}
	return host
}

// tfStub is the control client of the Terraform test upstream.
func tfStub(t testing.TB) *stubControl {
	t.Helper()
	host := tfStubHost(t)
	tfStubOnce.Do(func() {
		tfStubVal = newStubControl(t, "svc/terraformstub", host, "quader-terraformstub", 30*time.Second)
	})
	return tfStubVal
}

// remoteRepo makes a case's remote of the test upstream again, with extraHost as its one extra host, which receives no credential: the
// release host of the providers' zips or codeload.github.com of the modules' archives. It waits until every replica lets the publisher
// read it.
func (fx *tfFixture) remoteRepo(t *testing.T, key, extraHost string) {
	t.Helper()
	deleteRepository(t, fx.adm, key)
	body := map[string]any{"key": key, "class": "remote", "format": "terraform", "remote": map[string]any{
		"url":        "https://" + tfStubHost(t) + "/",
		"extraHosts": []any{map[string]any{"pattern": extraHost, "sendCredentials": false}},
	}}
	var r reply
	waitFor(t, "the repository "+key+" to be created", time.Minute, time.Second, func() bool {
		r = fx.adm.do(http.MethodPost, reposRoute, body)
		return r.Status != 409
	})
	r.want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, fx.adm, key) })
	tfReadableOnEveryReplica(t, fx.token, key)
}

// TestTerraformMirror: the newest Terraform and the newest OpenTofu each install hashicorp/null 3.2.4 of the test upstream through the
// remote's network mirror, with the snippets of the remote's setup; the upstream serves the zip of the nodes' platform once.
//
// e2e, set terraform: two `init` of one provider of a few hundred bytes; a few seconds per client beyond the fixture.
func TestTerraformMirror(t *testing.T) {
	fx := tfFx(t)
	release := os.Getenv("QUADER_E2E_TERRAFORMSTUB_RELEASE_HOST")
	if release == "" {
		t.Fatal("QUADER_E2E_TERRAFORMSTUB_RELEASE_HOST is not set; run `deploy/dev/e2e.sh terraform`")
	}
	fx.remoteRepo(t, tfMirrorRepo, release)
	stub := tfStub(t)
	stub.send(t, http.MethodPost, "/-/stub/reset", nil)
	provider := tfStubHost(t) + "/hashicorp/null"
	start := time.Now()

	for _, img := range []tfImage{tfTerraform, tfTofu} {
		t.Run("R-TF-012 R-TF-015 "+img.name+" installs a provider of the upstream through the remote's network mirror", func(t *testing.T) {
			snippets := fx.setupSnippets(t, tfMirrorRepo, img.cli, provider, "3.2.4")
			configure, require, init := snippets[img.cli+".configure.mirror"], snippets[img.cli+".install.mirror-provider"], snippets[img.cli+".install.mirror-init"]
			for id, s := range map[string]string{"configure.mirror": configure, "install.mirror-provider": require, "install.mirror-init": init} {
				if s == "" {
					t.Fatalf("the setup of %s for %s has no snippet %s: %v", tfMirrorRepo, img.cli, id, snippets)
				}
			}
			script := "set -e\n" + configure + "printf %s " + shellQuoteWord(require) + " >versions.tf\n" + init + "cat .terraform.lock.hcl\n"
			out := tfPlain(fx.must(t, img, script))
			t.Logf("%s: %s", img.name, firstLineWith(out, "Installed "))
			for _, want := range []string{`provider "` + provider + `"`, `version     = "3.2.4"`, `"h1:`} {
				if !strings.Contains(out, want) {
					t.Errorf("the lock file of %s does not hold %s:\n%s", img.name, want, tailLines(out, 30))
				}
			}
		})
	}

	var counts stubkit.Counts
	if err := json.Unmarshal(stub.send(t, http.MethodGet, "/-/stub/counts", nil), &counts); err != nil {
		t.Fatal(err)
	}
	if n := counts.OfKind(terraformstub.KindZip, http.MethodGet); n != 1 {
		t.Errorf("the upstream served %d zips for two installs on one platform, want 1", n)
	}
	t.Logf("terraform: the mirror case took %s beyond the fixture of the set", time.Since(start).Round(100*time.Millisecond))
}
