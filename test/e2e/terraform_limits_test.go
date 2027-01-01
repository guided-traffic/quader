//go:build e2e

package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/e2e/clientstatus"
)

// TestTerraformLimits_R_LIM_021_R_LIM_039_WhatEachClientPrintsAtARefusedDownload is the Terraform set's one case of the download limits
// (usage-and-limits.md R-LIM-039): what each client prints when a byte figure refuses the archive of a module. The figures themselves are
// the integration set's. The repository of the case, e2e/terraform-limits on its own bound host (Q-TF-37), carries a rule for every
// technical token (the publisher's token is one) of one byte an hour, which refuses the archive of an install once a document has used
// the hour up. The request figure of R-LIM-039 is not a case of the set: its rule would need a repository and so a bound host of its own
// (Q-TF-37).
//
// e2e, set terraform: one upload of about 100 bytes, one document, two rounds of the charge buffer and three refused `init`; about half a
// second per client beyond the repository and the rule.
func TestTerraformLimits_R_LIM_021_R_LIM_039_WhatEachClientPrintsAtARefusedDownload(t *testing.T) {
	fx := tfFx(t)
	fx.repo(t, tfLimitsRepo)
	m := tfModules[0]

	publish := fx.setupSnippets(t, tfLimitsRepo, tfTerraform.cli, m.published, tfModuleVersion)["terraform.publish.module"]
	const example = "upload/modules/acme/network/aws/1.2.0"
	if !strings.Contains(publish, example) {
		t.Fatalf("the publish snippet does not name the example %s:\n%s", example, publish)
	}
	fx.must(t, tfTerraform, "set -e\n"+tfSource(m)+strings.Replace(publish, example, "upload/modules/"+m.published+"/"+tfModuleVersion, 1))
	limitRule(t, fx.adm, tfLimitsRepo, "technicalToken", map[string]any{"cachedBytesPerHour": 1})
	// the versions document counts its bytes but is never refused by a byte figure (R-LIM-007): after it the hour is used up. An init's own
	// documents cannot stand in for it: the archive follows them within milliseconds, and whether a replica flushed their bytes in between
	// (R-LIM-018) decides whether the archive is admitted
	newAPI(t).withToken(fx.token).get(tfRepoPath(tfLimitsRepo)+"/v1/modules/"+m.published+"/versions").want(t, "the versions document", 200)
	awaitFlush(t)

	for _, tc := range []struct {
		img       tfImage
		configure string
	}{
		{tfTerraform15, "terraform.configure.token-env"},
		{tfTerraform, "terraform.configure.token-env"},
		{tfTofu, "tofu.configure.tofurc"},
	} {
		t.Run("R-LIM-021 cachedBytesPerHour: "+tc.img.name+" prints the 429 of the module's archive", func(t *testing.T) {
			snippets := fx.setupSnippets(t, tfLimitsRepo, tc.img.cli, m.asked, tfModuleVersion)
			module := snippets[tc.img.cli+".install.module"]
			if !strings.Contains(module, tfLimitsHost+"/"+m.asked) {
				t.Fatalf("the module snippet of %s does not name its host %s:\n%s", tfLimitsRepo, tfLimitsHost, module)
			}
			script := "set -e\n" + snippets[tc.configure] + "printf %s " + shellQuoteWord(module) + " >main.tf\n" + snippets[tc.img.cli+".install.init"]
			start := time.Now()
			raw, err := fx.sh(t, tc.img, script)
			code, d := exitOf(err), time.Since(start)
			out := tfPlain(raw)
			// go-getter fetches the archive once and names the status, not the problem's detail (measured on 2026-12-11 with all three)
			printed := clientstatus.GoGetter(429)
			noteRefusal(t, out, clientRefusal{
				Client: tc.img.cli + " init (" + tc.img.name + ")", Figure: "cachedBytesPerHour",
				Printed: strings.TrimPrefix(firstLineWith(out, "Could not download module"), "│ ") + " … " + printed,
				Exit:    code, Seconds: d.Seconds(), Retried: strings.Count(out, printed) > 1,
			})
			if code != 1 || strings.Count(out, printed) != 1 {
				t.Fatalf("%s with the hour's bytes used up exited %d, want 1 after one refused fetch:\n%s", tc.img.name, code, tailLines(out, 20))
			}
		})
	}
}
