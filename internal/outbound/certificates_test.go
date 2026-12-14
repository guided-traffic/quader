package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// certSource is a CertificateSource of one named certificate.
type certSource struct {
	name string
	cert tls.Certificate
}

func (s certSource) Certificate(name string) (*tls.Certificate, string, error) {
	if name != s.name {
		return nil, "", certificateUnavailable(name, errors.New("not in the snapshot"))
	}
	return &s.cert, "CN=quader-client", nil
}

// TestR_REPO_034_ANamedClientCertificateIsPresentedFromTheSource: the handshake takes the certificate the repository names from the
// factory's source and records its subject; a name the source does not hold, and a factory without a source, fail the request with
// 502 upstream_secret_unavailable instead of a handshake without the certificate; the hop policy withholds it from another origin.
func TestR_REPO_034_ANamedClientCertificateIsPresentedFromTheSource(t *testing.T) {
	var mu sync.Mutex
	certs := map[string]int{}
	start := func(name string, redirectTo func() string) *httptest.Server {
		s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			certs[name] = len(r.TLS.PeerCertificates)
			mu.Unlock()
			if redirectTo != nil {
				http.Redirect(w, r, redirectTo(), http.StatusFound)
			}
		}))
		s.TLS = &tls.Config{ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS12}
		s.StartTLS()
		t.Cleanup(s.Close)
		return s
	}
	other := start("other", nil)
	origin := start("origin", func() string { return other.URL })
	cfg := allowLoopback()
	cfg.TLS.CAFiles = []string{writeCert(t, origin)}
	src := certSource{name: "partner", cert: clientCert(t)}

	t.Run("presented to the origin, withheld from another origin, subject noted", func(t *testing.T) {
		f := New(cfg)
		f.UseCertificates(src)
		c := f.Client(PurposeRemote, WithNamedClientCertificate("partner"), WithHopPolicy(policyFor(t, origin, false)))
		var note CertificateNote
		req, _ := http.NewRequestWithContext(WithCertificateNote(context.Background(), &note), http.MethodGet, origin.URL, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		mu.Lock()
		defer mu.Unlock()
		if certs["origin"] != 1 || certs["other"] != 0 || note.Subject() != "CN=quader-client" {
			t.Fatalf("certificates presented %v, subject %q", certs, note.Subject())
		}
	})

	for name, f := range map[string]func() *Factory{
		"a name the source does not hold": func() *Factory { f := New(cfg); f.UseCertificates(certSource{name: "other"}); return f },
		"no source":                       func() *Factory { return New(cfg) },
	} {
		t.Run(name+" fails the request", func(t *testing.T) {
			c := f().Client(PurposeRemote, WithNamedClientCertificate("partner"))
			err := getErr(t, c, other.URL)
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != errs.CodeUpstreamSecretUnavailable {
				t.Fatalf("got %v", err)
			}
		})
	}
}
