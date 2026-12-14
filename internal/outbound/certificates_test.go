package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// certSource is a CertificateSource of one named certificate; nil hosts stand for the loopback address the test servers listen on.
type certSource struct {
	name  string
	cert  tls.Certificate
	hosts []string
}

func (s certSource) Certificate(name string) (NamedCertificate, error) {
	if name != s.name {
		return NamedCertificate{}, certificateUnavailable(name, errors.New("not in the snapshot"))
	}
	hosts := s.hosts
	if hosts == nil {
		hosts = []string{"127.0.0.1"}
	}
	return NamedCertificate{Certificate: &s.cert, Subject: "CN=quader-client", Hosts: hosts}, nil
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

// tlsSeen is what a TLS test server saw of each request: the client's address, which names the connection, and whether its handshake
// presented a client certificate.
type tlsSeen struct {
	conn string
	cert bool
}

// recordingServer is a TLS server that asks for a client certificate (and takes none as well) and records every request.
func recordingServer(t *testing.T) (*httptest.Server, func() []tlsSeen) {
	t.Helper()
	var mu sync.Mutex
	var seen []tlsSeen
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, tlsSeen{conn: r.RemoteAddr, cert: len(r.TLS.PeerCertificates) > 0})
		mu.Unlock()
	}))
	s.TLS = &tls.Config{ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS12}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s, func() []tlsSeen {
		mu.Lock()
		defer mu.Unlock()
		return append([]tlsSeen(nil), seen...)
	}
}

// TestR_REPO_034_ANamedClientCertificateIsPresentedOnlyToItsHosts: a client certificate goes to a host among its hosts and to no other,
// although the client and the server are the same (the server is reached as example.com and as 127.0.0.1). Unit tier, one loopback
// TLS server, empty bodies.
func TestR_REPO_034_ANamedClientCertificateIsPresentedOnlyToItsHosts(t *testing.T) {
	srv, seen := recordingServer(t)
	cfg := allowLoopback()
	cfg.TLS.CAFiles = []string{writeCert(t, srv)}
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	f := New(cfg, WithDialOverride(map[string]string{"example.com:" + port: srv.Listener.Addr().String()}))
	f.UseCertificates(certSource{name: "partner", cert: clientCert(t), hosts: []string{"example.com"}})
	c := f.Client(PurposeRemote, WithNamedClientCertificate("partner"))
	for _, u := range []string{"https://example.com:" + port + "/", srv.URL + "/"} {
		resp, err := get(t, c, u)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	if got := seen(); len(got) != 2 || !got[0].cert || got[1].cert {
		t.Fatalf("seen %+v: want the certificate at example.com and none at 127.0.0.1", got)
	}
}

// TestR_REPO_034_AConnectionIsReusedOnlyUnderItsOwnCertificateDecision: a request that must not present the certificate (a mirror's
// discovery request, outbound.WithoutCredentials) to the host a client request opened a connection to with the certificate goes on a
// connection of its own without it, and each reuses only its own (H-3589's end, Q-REPO-594). Unit tier, one loopback TLS server, four
// empty requests.
func TestR_REPO_034_AConnectionIsReusedOnlyUnderItsOwnCertificateDecision(t *testing.T) {
	srv, seen := recordingServer(t)
	cfg := allowLoopback()
	cfg.TLS.CAFiles = []string{writeCert(t, srv)}
	f := New(cfg)
	f.UseCertificates(certSource{name: "partner", cert: clientCert(t)})
	c := f.Client(PurposeRemote, WithNamedClientCertificate("partner"), WithHopPolicy(policyFor(t, srv, false)))
	for _, ctx := range []context.Context{
		context.Background(), WithoutCredentials(context.Background()), context.Background(), WithoutCredentials(context.Background()),
	} {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/", nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	got := seen()
	if len(got) != 4 || !got[0].cert || got[1].cert || !got[2].cert || got[3].cert {
		t.Fatalf("seen %+v: want the certificate on the client requests only", got)
	}
	if got[0].conn == got[1].conn || got[2].conn != got[0].conn || got[3].conn != got[1].conn {
		t.Fatalf("seen %+v: want one connection per decision, each reused by its own requests", got)
	}
}
