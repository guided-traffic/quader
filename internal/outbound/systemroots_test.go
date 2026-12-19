package outbound

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// systemRootsChild makes the test binary print whether the factory's trust store verifies the captured chain: a process reads the
// system roots once, so every environment of the test runs in a process of its own.
const systemRootsChild = "QUADER_TEST_SYSTEM_ROOTS_CHILD"

const verdictPrefix = "system roots: "

// R-REPO-035, Q-REPO-680: the system roots are the platform's trust store. registry.gitlab.com sends its root R46 cross-signed by AAA
// Certificate Services; a stock bundle holds R46 itself. On Linux the system roots are what SSL_CERT_FILE and SSL_CERT_DIR name (else the
// distribution's bundle and certificate directories), so R46 there verifies the chain and a bundle without it does not. On macOS and
// Windows they are the platform's own verifier, which the variables do not replace: a bundle without R46 in them changes nothing.
// Data: the captured chain (three certificates, 6.5 KiB) and the root (2 KiB); one process of the test binary per case, no request.
func TestR_REPO_035_TheSystemRootsAreThePlatformsTrustStore(t *testing.T) {
	if os.Getenv(systemRootsChild) == "1" {
		fmt.Println(verdictPrefix + chainVerdict(t))
		return
	}
	dir := t.TempDir()
	others := tlstest.NewCA(t, "a root of no public chain").WriteCA(t, dir, "others.crt")
	noDir := t.TempDir() // SSL_CERT_DIR: no certificate directory beside the file
	stock, err := filepath.Abs(filepath.Join("testdata", "sectigo-r46-root.pem"))
	if err != nil {
		t.Fatal(err)
	}
	switch runtime.GOOS {
	case "darwin", "windows":
		if got := verdictWith(t, others, noDir); got != "verified" {
			t.Errorf("SSL_CERT_FILE and SSL_CERT_DIR without the chain's root replaced the platform's trust store: %s", got)
		}
	default:
		if got := verdictWith(t, stock, noDir); got != "verified" {
			t.Errorf("the stock root R46 in SSL_CERT_FILE: %s", got)
		}
		if got := verdictWith(t, others, noDir); !strings.Contains(got, "unknown authority") {
			t.Errorf("a bundle without R46 in SSL_CERT_FILE: %s, want unknown authority (the variables name the system roots)", got)
		}
	}
}

// verdictWith runs the test binary with SSL_CERT_FILE and SSL_CERT_DIR set and the module's own GODEBUG defaults, and returns its
// verdict.
func verdictWith(t *testing.T, bundle, certDir string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestR_REPO_035_TheSystemRootsAreThePlatformsTrustStore$") //nolint:gosec // G204: the test binary itself
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); name != "GODEBUG" && name != "SSL_CERT_FILE" && name != "SSL_CERT_DIR" {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, systemRootsChild+"=1", "SSL_CERT_FILE="+bundle, "SSL_CERT_DIR="+certDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child: %v\n%s", err, out)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, verdictPrefix); ok {
			return v
		}
	}
	t.Fatalf("the child printed no verdict:\n%s", out)
	return ""
}

// chainVerdict verifies the captured chain against the trust store of a factory with the system roots, with the options crypto/tls
// uses for a server's chain, at a time within the certificate's validity.
func chainVerdict(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "registry.gitlab.com-chain.pem"))
	if err != nil {
		t.Fatal(err)
	}
	var chain []*x509.Certificate
	for b, rest := pem.Decode(data); b != nil; b, rest = pem.Decode(rest) {
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		chain = append(chain, c)
	}
	f := New(config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}})
	if err := f.Err(); err != nil {
		return err.Error()
	}
	sent := x509.NewCertPool()
	for _, c := range chain[1:] {
		sent.AddCert(c)
	}
	_, err = chain[0].Verify(x509.VerifyOptions{
		Roots: f.trust.Pool(), DNSName: "registry.gitlab.com", Intermediates: sent,
		CurrentTime: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		return err.Error()
	}
	return "verified"
}
