//go:build e2e

package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestTerraform_R_STOR_071_ClientsCheckALink: with the switch on and minSize 0, each of the three clients installs a fresh provider
// version whose zip comes through a 307 to a link of the object store; after both zips' objects were overwritten in the bucket with
// other bytes of the same length (the time of the zip's first local header, so the zip still unpacks to the same file), each refuses
// the zip on its checksum: shasum of the download answer and its line of the signed SHA256SUMS. The links issued count each attempt, so
// the refusal is the client's, never Quader's stream. It is R-STOR-071's rule of evidence for terraform.provider.zip
// (formats/terraform.md R-TF-007), the case Q-TF-38 left to this declaration.
//
// e2e, set terraform: one upload of under 1 KB and six `init`; the zips' text carries the run's time, so their blobs are new to the
// store and the overwrite meets no zip of another case.
func TestTerraform_R_STOR_071_ClientsCheckALink(t *testing.T) {
	fx := tfFx(t)
	fx.repo(t, tfRepo)
	start := time.Now()
	publish := fx.setupSnippets(t, tfRepo, tfTerraform.cli, tfProvider, tfProviderVersion)["terraform.publish.provider"]
	fx.must(t, tfTerraform, "set -e\n"+tfProviderRelease(t, tfProviderVersion, fmt.Sprintf("links-%d", time.Now().UnixNano()))+publish)
	var blobs []string
	for _, p := range tfProviderPlatforms {
		sha := blobOf(t, tfRepo, "_"+tfProviderVersion+"_"+p+".zip")
		markClean(t, sha)
		blobs = append(blobs, sha)
	}
	linksOn(t)
	zip := tfRepoPath(tfRepo) + "/v1/providers/" + tfProvider + "/" + tfProviderVersion + "/terraform-provider-inventory_" + tfProviderVersion + "_" + tfProviderPlatforms[0] + ".zip"
	if link := waitForLink(t, fx.adm.withToken(adminToken(t)), zip); !strings.Contains(link, "X-Amz-Signature=") {
		t.Fatalf("the 307 names no signed link: %q", link)
	}

	for _, c := range tfProviderClients {
		t.Run(c.img.name+" installs the zip through a link", func(t *testing.T) {
			before := issuedLinks(t, "terraform")
			if out, err := fx.sh(t, c.img, fx.installScript(t, c, tfProviderVersion)); err != nil {
				t.Fatalf("%s init: %v\n%s", c.img.name, err, tailLines(tfPlain(out), 30))
			}
			if after := issuedLinks(t, "terraform"); after <= before {
				t.Fatalf("%s installed without a link (issued %v, before %v)", c.img.name, after, before)
			}
		})
	}
	for _, sha := range blobs {
		driver(t, "overwrite", sha)
	}
	for _, c := range tfProviderClients {
		t.Run(c.img.name+" refuses the zip's altered bytes", func(t *testing.T) {
			before := issuedLinks(t, "terraform")
			out, err := fx.sh(t, c.img, fx.installScript(t, c, tfProviderVersion))
			out = tfPlain(out)
			if after := issuedLinks(t, "terraform"); after <= before {
				t.Fatalf("%s asked for the zip without getting a link (issued %v, before %v):\n%s", c.img.name, after, before, tailLines(out, 30))
			}
			if err == nil {
				t.Fatalf("%s installed the altered zip: R-STOR-071's declaration of terraform.provider.zip does not hold for it\n%s", c.img.name, tailLines(out, 30))
			}
			if !strings.Contains(strings.ToLower(out), "checksum") {
				t.Errorf("%s failed, but not on the checksum:\n%s", c.img.name, tailLines(out, 30))
			}
		})
	}
	t.Logf("terraform: the signed links' case took %s", time.Since(start).Round(100*time.Millisecond))
}
