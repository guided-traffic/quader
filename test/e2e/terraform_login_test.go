//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestTerraformLogin: `terraform login` and `tofu login` of the bound host sign in through the approval page (formats/terraform.md
// R-TF-002, R-TF-009; identity-and-authentication.md R-AUTH-036). Each client reads login.v1 from the discovery document of the set's
// private repository, which an anonymous caller is given alone (Q-TF-92), opens the authorization endpoint (here curl in the pod stands in
// for the browser and reports the approval page), alice approves it from a browser session of her own, the pod's curl follows the
// redirect to the client's loopback, and the client exchanges the code and stores the token, which then signs alice in.
//
// e2e, set terraform: one `kubectl exec` per client of about 2 s, no data beyond the requests.
func TestTerraformLogin(t *testing.T) {
	fx := tfFx(t)
	fx.repo(t, tfRepo)
	alice := newBrowser(t)
	alice.oidcLogin("alice", secretValue(t, "quader-keycloak", "alice-password"))
	for _, img := range []tfImage{tfTerraform, tfTofu} {
		t.Run("R-AUTH-036 "+img.name+" login signs in through the approval page", func(t *testing.T) {
			out := tfLogin(t, img, func(page string) string {
				pub := page[strings.LastIndex(page, "/")+1:]
				if !strings.Contains(page, "/ui/cli-login/") || pub == "" {
					t.Fatalf("the authorization endpoint sent the browser to %q, want the approval page", page)
				}
				r := alice.do(http.MethodPost, "/api/v1/auth/cli-logins/"+pub+"/approve", nil).want(t, "approve the "+img.cli+" login", 200)
				var ok struct {
					RedirectURL string `json:"redirectUrl"`
				}
				if json.Unmarshal(r.Body, &ok) != nil || !strings.HasPrefix(ok.RedirectURL, "http://localhost:100") {
					t.Fatalf("the approval names no loopback redirect: %s", r)
				}
				return ok.RedirectURL
			})
			for _, want := range []string{"LOOPBACK 200", "LOGIN-EXIT 0", "TOKEN-PAT", "WHOAMI 200"} {
				if !strings.Contains(out, want) {
					t.Fatalf("%s login: no %q in\n%s", img.cli, want, tailLines(tfPlain(out), 40))
				}
			}
			if !strings.Contains(out, `"alice"`) {
				t.Errorf("the stored token does not sign alice in:\n%s", tailLines(tfPlain(out), 10))
			}
		})
	}
}

// tfLoginScript runs the client's login of the bound host in a clean home of the pod: it answers the client's question with yes, waits for
// the authorization URL the client prints when it cannot open a browser, asks the endpoint where it sends the browser and prints that page,
// reads the loopback redirect from its standard input and follows it as the browser would, waits for the client, and checks the token the
// client stored without printing it.
//
// Terraform writes its credentials file through a temporary file beside it and creates no directory for it: in a home where it never ran
// (the clean home, with CHECKPOINT_DISABLE=1) it gets the token and fails to save it, so the script makes ~/.terraform.d first, as
// the manual tells a person to.
const tfLoginScript = `set -u
mkdir -p "$HOME/.terraform.d"
mkfifo "$HOME/in"
{ "$CLI" login "$HOST" <"$HOME/in" >"$HOME/out" 2>&1; echo "LOGIN-EXIT $?" >>"$HOME/out"; } &
exec 3>"$HOME/in"
printf 'yes\n' >&3
i=0
until grep -q 'code/authorize' "$HOME/out"; do
  i=$((i+1)); if [ "$i" -gt 300 ]; then cat "$HOME/out"; exit 1; fi; sleep 0.1
done
url=$(grep -o 'https://[^[:space:]]*code/authorize[^[:space:]]*' "$HOME/out" | head -n 1)
echo "PAGE $(curl -sS -o /dev/null -w '%{redirect_url}' "$url")"
read -r redirect
curl -sS --ipv4 -o /dev/null -w 'LOOPBACK %{http_code}\n' "$redirect"
exec 3>&-
wait
cat "$HOME/out"
creds=$(find "$HOME" -name credentials.tfrc.json | head -n 1)
tok=$(sed -n 's/.*"token": *"\([^"]*\)".*/\1/p' "$creds")
case "$tok" in qdr_pat_*) echo TOKEN-PAT ;; *) echo TOKEN-MISSING ;; esac
curl -sS -w '\nWHOAMI %{http_code}\n' --config - <<EOF
url = "https://localhost:$EDGE/api/v1/auth/whoami"
header = "Authorization: Bearer $tok"
EOF
`

// tfLogin runs tfLoginScript in the pod of an image through `kubectl exec -i`: approve gets the approval page the script reports and returns
// the loopback redirect, which goes to the script's standard input. It returns the script's whole output.
func tfLogin(t *testing.T, img tfImage, approve func(page string) string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", "--context", cfg.kubeContext, "-n", tfClientsNamespace(t), "exec", "-i", "-c", "terraform",
		tfPod(t, img), "--", "quader-clean", "env", "CLI="+img.cli, "HOST="+tfBoundHost, "EDGE="+edgePort(t), "sh", "-c", tfLoginScript)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		line := lines.Text()
		out.WriteString(line + "\n")
		if page, ok := strings.CutPrefix(line, "PAGE "); ok {
			_, _ = io.WriteString(stdin, approve(page)+"\n")
		}
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%s login: %v\n%s", img.cli, err, tailLines(tfPlain(out.String()), 40))
	}
	return out.String()
}
