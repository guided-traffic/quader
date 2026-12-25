package app

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// TestR_AGENT_020_TheDocsSearchCAIsTrustedByTheConfiguredAddressAlone: agent.docs_search_ca_file verifies agent.docs_search_url and
// nothing else, and that client trusts nothing else; the model's client, the administrator's docs address and every other purpose
// keep the factory's trust (the system roots and proxy.outbound.tls.ca_files, the chart's trustedCA).
func TestR_AGENT_020_TheDocsSearchCAIsTrustedByTheConfiguredAddressAlone(t *testing.T) {
	podCA, trustedCA := tlstest.NewCA(t, "docs-search pod"), tlstest.NewCA(t, "trustedCA")
	pod, elsewhere := agentTLSServer(t, podCA), agentTLSServer(t, trustedCA)
	dir := t.TempDir()
	out := outbound.New(config.Outbound{
		TLS:           config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2", CAFiles: []string{trustedCA.WriteCA(t, dir, "trusted.crt")}},
		AddressPolicy: config.OutboundAddressPolicy{AllowCIDRs: []string{"127.0.0.0/8", "::1/128"}},
	})
	cfg := config.Agent{DocsSearchURL: pod.URL + "/mcp", DocsSearchCAFile: podCA.WriteCA(t, dir, "docs-search-ca.crt")}
	model, docs, err := agentClients(out, cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("the client of the declared address trusts the bundle", func(t *testing.T) {
		if err := agentGet(docs.ClientFor(cfg.DocsSearchURL), cfg.DocsSearchURL); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("it refuses a certificate another CA signed, trustedCA's included", func(t *testing.T) {
		if err := agentGet(docs.Declared, elsewhere.URL+"/mcp"); !unknownAuthority(err) {
			t.Fatalf("err = %v, want an unknown authority", err)
		}
	})
	t.Run("the administrator's docs address keeps the factory's trust", func(t *testing.T) {
		if err := agentGet(docs.ClientFor(pod.URL+"/other"), pod.URL+"/other"); !unknownAuthority(err) {
			t.Fatalf("another address on the pod's host: err = %v, want an unknown authority", err)
		}
		if err := agentGet(docs.ClientFor(elsewhere.URL+"/mcp"), elsewhere.URL+"/mcp"); err != nil {
			t.Fatalf("an address under trustedCA: %v", err)
		}
	})
	t.Run("no other client trusts the bundle", func(t *testing.T) {
		if err := agentGet(model, pod.URL); !unknownAuthority(err) {
			t.Errorf("the model's client: err = %v, want an unknown authority", err)
		}
		for _, p := range []string{
			outbound.PurposeRemote, outbound.PurposeWebhook, outbound.PurposeOIDCDiscovery, outbound.PurposeJWKS, outbound.PurposeObjectStore,
			outbound.PurposeSignatureTrustRoot, outbound.PurposeCIProvider, outbound.PurposeAgentModel, outbound.PurposeDocsSearch,
			outbound.PurposeReleaseCheck,
		} {
			if err := agentGet(out.Client(p), pod.URL); !unknownAuthority(err) {
				t.Errorf("purpose %s: err = %v, want an unknown authority", p, err)
			}
		}
	})
	t.Run("without the bundle the docs search has no client of its own", func(t *testing.T) {
		_, plain, err := agentClients(out, config.Agent{DocsSearchURL: cfg.DocsSearchURL})
		if err != nil || plain.Declared != nil || plain.ClientFor(cfg.DocsSearchURL) != plain.Client {
			t.Fatalf("err %v, declared %v", err, plain.Declared)
		}
	})
	t.Run("a bundle that does not load refuses the start", func(t *testing.T) {
		notPEM := filepath.Join(dir, "not-pem.crt")
		if err := os.WriteFile(notPEM, []byte("not a certificate\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{notPEM, filepath.Join(dir, "missing.crt")} {
			_, _, err := agentClients(out, config.Agent{DocsSearchURL: cfg.DocsSearchURL, DocsSearchCAFile: f})
			if err == nil || !strings.Contains(err.Error(), "agent.docs_search_ca_file") {
				t.Errorf("%s: err = %v", filepath.Base(f), err)
			}
		}
	})
}

func agentTLSServer(t *testing.T, ca *tlstest.CA) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{ca.Issue(t, tlstest.Options{}).TLS}, MinVersion: tls.VersionTLS12}
	srv.Config.ErrorLog = log.New(io.Discard, "", 0) // the refused handshakes are what the test expects
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func agentGet(c *http.Client, u string) error {
	resp, err := c.Get(u)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

func unknownAuthority(err error) bool {
	var ua x509.UnknownAuthorityError
	return errors.As(err, &ua)
}
