//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The client pods of the Hugging Face acceptance tests (formats/huggingface.md R-HF-017, Q-HF-14): deploy/dev/huggingface-clients.yaml
// holds the pod (the client, a forwarder on 127.0.0.1:<edge port>, the dev CA trusted through SSL_CERT_FILE),
// test/e2e/huggingfaceclients builds the two images, and deploy/dev/e2e.sh (marker HF-5 huggingface) starts the pods
// quader-e2e-huggingface-<image> in the namespace quader-e2e-huggingface. The tests run the clients through `kubectl exec`, every command in
// a clean home (quader-clean) or in a home of the test's own when a step reads the cache of the one before.

// hfImage is one of the two clients: what the image runs and how its version is read.
type hfImage struct {
	name string // the suffix of the pod and the image: hf, llamacpp
	// version is the command that prints the client's version, and want reads what it must print from tools/versions.env.
	version string
	want    func(t testing.TB) *regexp.Regexp
	// reach is a command that prints the HTTP status of a URL (its one argument follows) with the certificate verified.
	reach string
}

var (
	hfHF = hfImage{
		name:    "hf",
		version: "hf --version; python -c 'import hf_xet'",
		want: func(t testing.TB) *regexp.Regexp {
			return regexp.MustCompile(`^` + regexp.QuoteMeta(nugetPinned(t, "E2E_HUGGINGFACECLIENTS_HF_VERSION")) + `\n$`)
		},
		reach: `python -c 'import sys, urllib.error, urllib.request
try:
    print(urllib.request.urlopen(sys.argv[1], timeout=10).status)
except urllib.error.HTTPError as e:
    print(e.code)'`,
	}
	hfLlamaCpp = hfImage{
		name:    "llamacpp",
		version: "llama-cli --version 2>&1",
		want: func(t testing.TB) *regexp.Regexp {
			pin := nugetPinned(t, "E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE")
			build := regexp.MustCompile(`:light-b([0-9]+)@`).FindStringSubmatch(pin)
			if build == nil {
				t.Fatalf("E2E_HUGGINGFACECLIENTS_LLAMACPP_IMAGE %q names no build", pin)
			}
			return regexp.MustCompile(`(?m)^version: \S+ \(build ` + build[1] + `, commit [0-9a-f]+\)$`)
		},
		reach: "curl -sS -o /dev/null -w '%{http_code}'",
	}

	hfImages = []hfImage{hfHF, hfLlamaCpp}
)

// hfPod returns the name of the pod of an image; a missing setting is a failure, never a skip.
func hfPod(t testing.TB, img hfImage) string {
	t.Helper()
	prefix := os.Getenv("QUADER_E2E_HUGGINGFACE_CLIENTS_POD_PREFIX")
	if prefix == "" {
		t.Fatal("QUADER_E2E_HUGGINGFACE_CLIENTS_POD_PREFIX is not set; run `deploy/dev/e2e.sh huggingface-clients`")
	}
	return prefix + img.name
}

// hfClientsNamespace is the namespace of the client pods (Pod Security level baseline).
func hfClientsNamespace(t testing.TB) string {
	t.Helper()
	ns := os.Getenv("QUADER_E2E_HUGGINGFACE_CLIENTS_NAMESPACE")
	if ns == "" {
		t.Fatal("QUADER_E2E_HUGGINGFACE_CLIENTS_NAMESPACE is not set; run `deploy/dev/e2e.sh huggingface-clients`")
	}
	return ns
}

// hfTry runs a shell script in the pod of an image with the environment given (NAME=value) and returns its output (both streams) and
// the error of a non-zero exit. An empty home runs it in a clean home (quader-clean); a home of the test's own (hfHome) keeps what the
// script leaves there, the client's cache.
func hfTry(t testing.TB, img hfImage, home string, env []string, script string) (string, error) {
	t.Helper()
	argv := []string{"--context", cfg.kubeContext, "-n", hfClientsNamespace(t), "exec", "-c", "client", hfPod(t, img), "--"}
	if home == "" {
		argv = append(argv, "quader-clean", "env")
	} else {
		argv = append(argv, "env", "HOME="+home)
		script = `cd "$HOME" || exit 125` + "\n" + script
	}
	argv = append(argv, env...)
	argv = append(argv, "sh", "-c", script)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "kubectl", argv...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// hfMust is hfTry that fails the test on a non-zero exit, with the script and the end of the output.
func hfMust(t testing.TB, img hfImage, home string, env []string, script string) string {
	t.Helper()
	out, err := hfTry(t, img, home, env, script)
	if err != nil {
		t.Fatalf("%s: %v\n%s\n%s", img.name, err, script, tailLines(out, 40))
	}
	return out
}

// hfHome makes a home of the test's own in the pod of an image, removed when the test ends: for the steps that read the cache of the
// step before.
func hfHome(t *testing.T, img hfImage) string {
	t.Helper()
	home := strings.TrimSpace(hfMust(t, img, "", nil, "mktemp -d /tmp/quader-home.XXXXXX"))
	if !strings.HasPrefix(home, "/tmp/quader-home.") {
		t.Fatalf("%s: mktemp answered %q", img.name, home)
	}
	t.Cleanup(func() {
		if out, err := hfTry(t, img, "", nil, "rm -rf "+shellQuoteWord(home)); err != nil {
			t.Logf("%s: removing %s: %v %s", img.name, home, err, out)
		}
	})
	return home
}

// TestHuggingFaceClients: each pod runs the release its pin names (hf with hf_xet installed, llama-cli of the pinned build), reaches the
// edge on its port with the edge's certificate verified against the dev CA, and starts every command in a clean home (R-HF-017, Q-HF-14).
//
// e2e, set huggingface: six `kubectl exec` of a second or less each, no data.
func TestHuggingFaceClients(t *testing.T) {
	for _, img := range hfImages {
		t.Run("R-HF-017 "+img.name+" is the release its pin names", func(t *testing.T) {
			out := hfMust(t, img, "", nil, img.version)
			if want := img.want(t); !want.MatchString(out) {
				t.Errorf("`%s` in %s says %q, want %s", img.version, img.name, out, want)
			}
		})

		// Any HTTP status proves that the handshake passed; a failed verification is the client's error and never reaches quader.
		t.Run("R-HF-017 "+img.name+" reaches the edge's port with the edge's certificate verified", func(t *testing.T) {
			url := "https://localhost:" + edgePort(t) + "/api/v1/formats"
			out := hfMust(t, img, "", nil, img.reach+" "+shellQuoteWord(url))
			if code := strings.TrimSpace(out); len(code) != 3 || code == "000" {
				t.Errorf("%s answered %q", url, out)
			}
		})

		t.Run("R-HF-017 "+img.name+" starts every command in a clean home", func(t *testing.T) {
			out := hfMust(t, img, "", nil, `echo x >"$HOME/marker"; pwd; ls -A "$HOME"`)
			again := hfMust(t, img, "", nil, `ls -A "$HOME"`)
			if strings.TrimSpace(again) != "" {
				t.Errorf("a second command meets the state of the first: %q", again)
			}
			if !strings.Contains(out, "marker") {
				t.Errorf("the first command does not run in its home: %q", out)
			}
		})
	}
}
