//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The client pods of the Terraform acceptance tests (formats/terraform.md R-TF-014, Q-TF-4): deploy/dev/terraform-clients.yaml holds the
// pod (a real terraform or tofu of the pinned release on Debian 13 slim, curl, two forwarders on 127.0.0.1:443 and 127.0.0.1:<edge port>,
// the bound hosts tf-registry.quader.localhost and tf-limits.quader.localhost at the loopback through hostAliases, the dev CA trusted through
// SSL_CERT_FILE), test/e2e/terraformclients builds the three images, and deploy/dev/e2e.sh (marker TF-5 terraform) starts the pods
// quader-e2e-terraform-<image> in the namespace quader-e2e-terraform. The tests run the clients through `kubectl exec`, every command in a
// clean home (quader-clean), so that no CLI configuration, .terraform directory or lock file of an earlier scenario reaches it.

// tfImage is one of the three clients: the pin in tools/versions.env that names its release and what the image runs.
type tfImage struct {
	name       string // the suffix of the pod and the image: terraform15, terraform, tofu
	cli        string // the command: terraform or tofu
	product    string // the first word of `<cli> version`: Terraform or OpenTofu
	versionPin string // the key of the release in tools/versions.env, v<major>.<minor>.<patch>
}

var (
	tfTerraform15 = tfImage{"terraform15", "terraform", "Terraform", "E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION"}
	tfTerraform   = tfImage{"terraform", "terraform", "Terraform", "TERRAFORM_VERSION"}
	tfTofu        = tfImage{"tofu", "tofu", "OpenTofu", "TOFU_VERSION"}

	tfImages = []tfImage{tfTerraform15, tfTerraform, tfTofu}
)

// tfBoundHost is the host deploy/dev/values-dev.yaml binds to the set's repository (endpoints.default.hostRoots, on 443 through
// config.server.additional_base_urls); the client pods reach it on their loopback (hostAliases and the forwarder on 443).
const tfBoundHost = "tf-registry.quader.localhost"

// tfLimitsHost is the host the dev values bind to the repository of the case of the download limits, e2e/terraform-limits, reached the same
// way.
const tfLimitsHost = "tf-limits.quader.localhost"

// tfPod returns the name of the pod of an image; a missing setting is a failure, never a skip.
func tfPod(t testing.TB, img tfImage) string {
	t.Helper()
	prefix := os.Getenv("QUADER_E2E_TERRAFORM_CLIENTS_POD_PREFIX")
	if prefix == "" {
		t.Fatal("QUADER_E2E_TERRAFORM_CLIENTS_POD_PREFIX is not set; run `deploy/dev/e2e.sh terraform-clients`")
	}
	return prefix + img.name
}

// tfClientsNamespace is the namespace of the client pods (Pod Security level baseline).
func tfClientsNamespace(t testing.TB) string {
	t.Helper()
	ns := os.Getenv("QUADER_E2E_TERRAFORM_CLIENTS_NAMESPACE")
	if ns == "" {
		t.Fatal("QUADER_E2E_TERRAFORM_CLIENTS_NAMESPACE is not set; run `deploy/dev/e2e.sh terraform-clients`")
	}
	return ns
}

// tfTry runs a shell script in a clean home in the pod of an image, with the environment given (NAME=value), and returns its output (both
// streams) and the error of a non-zero exit.
func tfTry(t testing.TB, img tfImage, env []string, script string) (string, error) {
	t.Helper()
	argv := []string{"--context", cfg.kubeContext, "-n", tfClientsNamespace(t), "exec", "-c", "terraform", tfPod(t, img), "--", "quader-clean", "env"}
	argv = append(argv, env...)
	argv = append(argv, "sh", "-c", script)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", argv...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// tfMust is tfTry that fails the test on a non-zero exit, with the script and the end of the output.
func tfMust(t testing.TB, img tfImage, env []string, script string) string {
	t.Helper()
	out, err := tfTry(t, img, env, script)
	if err != nil {
		t.Fatalf("%s: %v\n%s\n%s", img.name, err, script, tailLines(tfPlain(out), 40))
	}
	return out
}

// TestTerraformClients: each pod runs the release its pin names, reaches the edge on the bound host's port 443 and on the edge's port with
// the edge's certificate verified against the dev CA, and starts every command in a clean home (R-TF-014, Q-TF-4).
//
// e2e, set terraform: nine `kubectl exec` of a second or less each, no data.
func TestTerraformClients(t *testing.T) {
	for _, img := range tfImages {
		t.Run("R-TF-014 "+img.name+" is the release its pin names", func(t *testing.T) {
			want := nugetPinned(t, img.versionPin)
			out := tfMust(t, img, nil, img.cli+" version")
			if got := firstLine(out); got != img.product+" "+want {
				t.Errorf("`%s version` of %s says %q, tools/versions.env pins %s", img.cli, img.name, got, want)
			}
		})

		// The bound host on 443 is the address of a module and of the token variable, which have no port (R-TF-009); the edge's port is the
		// address of the publish and the API. Any HTTP status proves that the handshake passed; a failed verification is curl's error 60 and
		// never reaches quader.
		t.Run("R-TF-014 "+img.name+" reaches the bound host on 443 and the edge's port, with the edge's certificate verified", func(t *testing.T) {
			for _, url := range []string{"https://" + tfBoundHost + "/.well-known/terraform.json", "https://localhost:" + edgePort(t) + "/api/v1/formats"} {
				out := tfMust(t, img, nil, "curl -sS -o /dev/null -w '%{http_code}' "+shellQuoteWord(url))
				if code := strings.TrimSpace(out); len(code) != 3 || code == "000" {
					t.Errorf("%s answered %q", url, out)
				}
			}
		})

		t.Run("R-TF-014 "+img.name+" starts every command in a clean home", func(t *testing.T) {
			out := tfMust(t, img, nil, `echo x >"$HOME/marker"; pwd; ls -A "$HOME"`)
			again := tfMust(t, img, nil, `ls -A "$HOME"`)
			if strings.TrimSpace(again) != "" {
				t.Errorf("a second command meets the state of the first: %q", again)
			}
			if !strings.Contains(out, "marker") {
				t.Errorf("the first command does not run in its home: %q", out)
			}
		})
	}
}
