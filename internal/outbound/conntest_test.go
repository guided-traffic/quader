package outbound

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// getStage is the protocol stage of the recorder's tests: one GET of u through the test's client, its body read whole.
func getStage(ct *ConnectionTest, u string) func(ctx context.Context, s *Step) error {
	return func(ctx context.Context, s *Step) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		resp, err := ct.Client().Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		_, _ = io.Copy(io.Discard, resp.Body)
		s.Fact("status", resp.Status)
		if resp.StatusCode >= 500 {
			return Failed("server_error", "the server answered "+resp.Status)
		}
		return nil
	}
}

// progressSeen keeps what a test's progress was told.
type progressSeen struct{ planned, stages []string }

func (p *progressSeen) Planned(names []string) { p.planned = names }
func (p *progressSeen) Stage(s Stage)          { p.stages = append(p.stages, s.Name) }

// runGet runs the stages of one GET of u on client and returns the result.
func runGet(t *testing.T, client *http.Client, u string, bound time.Duration, opts ...TestOption) TestResult {
	t.Helper()
	ct := NewConnectionTest(client, []string{"http"}, opts...)
	defer ct.Close()
	ct.Run(context.Background(), "http", bound, getStage(ct, u))
	return ct.Result()
}

// overOnSignal is a context whose time is over once over is closed: a stage below it ends where its bound would end it, at a moment
// the test names instead of after a span the machine may need for the steps before it.
type overOnSignal struct {
	context.Context
	over <-chan struct{}
}

func (c overOnSignal) Done() <-chan struct{} { return c.over }

func (c overOnSignal) Err() error {
	select {
	case <-c.over:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

// silentServer accepts connections and answers none. heard is closed when the first client has sent something.
func silentServer(t *testing.T) (addr string, heard <-chan struct{}) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	first := make(chan struct{})
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		t.Cleanup(func() { _ = c.Close() })
		if n, _ := c.Read(make([]byte, 1)); n == 1 {
			close(first)
		}
	}()
	return l.Addr().String(), first
}

// runGetUntil is runGet whose stage has no time left once over is closed.
func runGetUntil(t *testing.T, client *http.Client, u string, bound time.Duration, over <-chan struct{}) TestResult {
	t.Helper()
	ct := NewConnectionTest(client, []string{"http"})
	defer ct.Close()
	ct.Run(overOnSignal{context.Background(), over}, "http", bound, getStage(ct, u))
	return ct.Result()
}

// stageOf returns the stage of the name.
func stageOf(t *testing.T, r TestResult, name string) Stage {
	t.Helper()
	for _, s := range r.Stages {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no stage %s in %+v", name, r.Stages)
	return Stage{}
}

func factOf(s Stage, name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// wantStates checks the states of the stages in order.
func wantStates(t *testing.T, r TestResult, want ...StageState) {
	t.Helper()
	if len(r.Stages) != len(want) {
		t.Fatalf("%d stages, want %d: %+v", len(r.Stages), len(want), r.Stages)
	}
	for i, s := range r.Stages {
		if s.State != want[i] {
			t.Fatalf("stage %d (%s) is %s, want %s: %+v", i, s.Name, s.State, want[i], r.Stages)
		}
	}
}

// nxResolver is a resolver stub that answers every question as a name that does not exist (NXDOMAIN), over an in-process
// connection: no DNS server of the machine is asked.
func nxResolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer func() { _ = server.Close() }()
			for {
				var n uint16
				if err := binary.Read(server, binary.BigEndian, &n); err != nil {
					return
				}
				q := make([]byte, n)
				if _, err := io.ReadFull(server, q); err != nil || n < 12 {
					return
				}
				answer := append([]byte(nil), q...)
				answer[2], answer[3] = 0x81, 0x83 // a response, recursion available, NXDOMAIN
				_ = binary.Write(server, binary.BigEndian, uint16(len(answer)))
				if _, err := server.Write(answer); err != nil {
					return
				}
			}
		}()
		return client, nil
	}}
}

// loopbackResolver is a resolver stub that answers every name with 127.0.0.1 after the time a resolver takes, in process as nxResolver.
func loopbackResolver(after time.Duration) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer func() { _ = server.Close() }()
			for {
				var n uint16
				if err := binary.Read(server, binary.BigEndian, &n); err != nil {
					return
				}
				q := make([]byte, n)
				if _, err := io.ReadFull(server, q); err != nil || n < 12 {
					return
				}
				end := 12 + bytes.IndexByte(q[12:], 0) + 5 // the question: the name, its type and its class
				out := append([]byte(nil), q[:end]...)
				out[2], out[3] = 0x81, 0x80                                         // a response, recursion available
				out[6], out[7], out[8], out[9], out[10], out[11] = 0, 0, 0, 0, 0, 0 // no answer, and no additional record of the question
				if binary.BigEndian.Uint16(q[end-4:]) == 1 {                        // type A
					out[7] = 1
					out = append(out, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
				}
				time.Sleep(after)
				_ = binary.Write(server, binary.BigEndian, uint16(len(out)))
				if _, err := server.Write(out); err != nil {
					return
				}
			}
		}()
		return client, nil
	}}
}

// TestR_UI_288_TheStagesOfAConnection: the recorder decides Address, DNS, TCP and TLS from what the test's own client saw, in
// process, against loopback servers and a resolver stub: each failure lands on its stage with its reason and facts, and every later
// stage is not reached. Unit tier, bytes of data, under a second (the server that never answers is bounded at 300 ms).
func TestR_UI_288_TheStagesOfAConnection(t *testing.T) {
	ca := tlstest.NewCA(t, "test ca")

	t.Run("a server that answers passes every stage, the certificate verified by the CA file", func(t *testing.T) {
		srv, _ := tlsServer(t, ca)
		cfg := allowLoopback()
		file := ca.WriteCA(t, t.TempDir(), "ca.crt")
		cfg.TLS.CAFiles = []string{file}
		seen := &progressSeen{}
		r := runGet(t, New(cfg).Client(PurposeAgentModel), srv.URL, 5*time.Second, WithProgress(seen))
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StagePassed, StagePassed)
		if !r.Passed || strings.Join(seen.planned, ",") != "address,dns,tcp,tls,http" || strings.Join(seen.stages, ",") != "address,dns,tcp,tls,http" {
			t.Fatalf("passed %v, progress %+v", r.Passed, seen)
		}
		addr, dns, tcp, tlsStage := stageOf(t, r, StageAddress), stageOf(t, r, StageDNS), stageOf(t, r, StageTCP), stageOf(t, r, StageTLS)
		if factOf(addr, "allowed") != "127.0.0.1" || factOf(addr, "proxy") != "none" || !strings.HasPrefix(factOf(addr, "url"), "https://127.0.0.1:") {
			t.Fatalf("address: %+v", addr)
		}
		if dns.Reason != ReasonIPAddress {
			t.Fatalf("dns: %+v", dns)
		}
		if factOf(tcp, "address") != strings.TrimPrefix(srv.URL, "https://") {
			t.Fatalf("tcp: %+v", tcp)
		}
		if factOf(tlsStage, "verifiedBy") != file || factOf(tlsStage, "issuer") != "test ca" || factOf(tlsStage, "version") == "" {
			t.Fatalf("tls: %+v", tlsStage)
		}
	})

	t.Run("a redirect to a server that never ends its handshake fails TLS with timeout", func(t *testing.T) {
		silent, heard := silentServer(t)
		srv, _ := tlsServer(t, ca)
		srv.Config.Handler = http.RedirectHandler("https://"+silent+"/", http.StatusFound)
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		r := runGetUntil(t, New(cfg).Client(PurposeAgentModel), srv.URL, time.Minute, heard)
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StageFailed, StageNotReached)
		if s := stageOf(t, r, StageTLS); s.Reason != ReasonTimeout || s.Detail != "no handshake within 1m0s" {
			t.Fatalf("tls: %+v", s)
		}
	})

	t.Run("a second handshake beside the answered connection changes nothing", func(t *testing.T) {
		srv, _ := tlsServer(t, ca)
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		for name, then := range map[string]func(p *probe){
			"still running": func(p *probe) { p.trace().TLSHandshakeStart() },
			"failed": func(p *probe) {
				p.trace().TLSHandshakeStart()
				p.trace().TLSHandshakeDone(tls.ConnectionState{}, errors.New("the server closed it"))
			},
		} {
			ct := NewConnectionTest(New(cfg).Client(PurposeAgentModel), []string{"http"})
			t.Cleanup(ct.Close)
			if !ct.Run(t.Context(), "http", 5*time.Second, func(ctx context.Context, s *Step) error {
				err := getStage(ct, srv.URL)(ctx, s)
				then(probeFrom(ctx))
				return err
			}) {
				t.Fatalf("%s: %+v", name, ct.Result())
			}
			if s := stageOf(t, ct.Result(), StageTLS); s.State != StagePassed || factOf(s, "version") == "" {
				t.Fatalf("%s: tls: %+v", name, s)
			}
		}
	})

	t.Run("the client certificate a server asks for is named", func(t *testing.T) {
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.TLS = &tls.Config{
			Certificates: []tls.Certificate{ca.Issue(t, tlstest.Options{}).TLS},
			ClientAuth:   tls.RequireAnyClientCert,
			MinVersion:   tls.VersionTLS12,
		}
		srv.StartTLS()
		t.Cleanup(srv.Close)
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		r := runGet(t, New(cfg).Client(PurposeRemote, WithClientCertificate(clientCert(t))), srv.URL, 5*time.Second)
		if s := stageOf(t, r, StageTLS); s.State != StagePassed || factOf(s, "clientCertificate") != "CN=quader-test" {
			t.Fatalf("tls: %+v", s)
		}
	})

	t.Run("a server that refuses the client certificate, or wants one, is certificate_rejected", func(t *testing.T) {
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		namesake := tlstest.NewCA(t, "quader-test")
		refuses := func([][]byte, [][]*x509.Certificate) error { return errors.New("not this one") }
		for _, tc := range []struct {
			name    string
			version uint16
			client  []ClientOption
			stage   string
			reason  string
		}{
			// With TLS 1.2 the refusal ends the handshake; with TLS 1.3 the client's side of it has ended by then, and the request fails.
			{"TLS 1.2, a certificate refused", tls.VersionTLS12, []ClientOption{WithClientCertificate(clientCert(t))}, StageTLS, ReasonCertificateRejected},
			{"TLS 1.3, a certificate refused", tls.VersionTLS13, []ClientOption{WithClientCertificate(clientCert(t))}, "http", ReasonCertificateRejected},
			{"TLS 1.3, no certificate", tls.VersionTLS13, nil, "http", ReasonCertificateRejected},
			// TLS 1.2 has no alert that says a certificate is wanted: the server ends the handshake with handshake_failure (RFC 5246 7.4.6).
			{"TLS 1.2, no certificate", tls.VersionTLS12, nil, StageTLS, ReasonTLSFailed},
			// The server verifies against another CA of the name the certificate's issuer has, so the client presents it (unknown_ca).
			{"TLS 1.2, a certificate of another CA", tls.VersionTLS12, []ClientOption{WithClientCertificate(clientCert(t))}, StageTLS, ReasonCertificateRejected},
			{"TLS 1.3, a certificate of another CA", tls.VersionTLS13, []ClientOption{WithClientCertificate(clientCert(t))}, "http", ReasonCertificateRejected},
		} {
			srv := httptest.NewUnstartedServer(http.NotFoundHandler())
			srv.TLS = &tls.Config{
				Certificates: []tls.Certificate{ca.Issue(t, tlstest.Options{}).TLS}, ClientAuth: tls.RequireAnyClientCert,
				VerifyPeerCertificate: refuses, MinVersion: tc.version, MaxVersion: tc.version,
			}
			if strings.HasSuffix(tc.name, "another CA") {
				srv.TLS.ClientAuth, srv.TLS.ClientCAs, srv.TLS.VerifyPeerCertificate = tls.RequireAndVerifyClientCert, x509.NewCertPool(), nil
				srv.TLS.ClientCAs.AddCert(namesake.Cert)
			}
			srv.StartTLS()
			t.Cleanup(srv.Close)
			r := runGet(t, New(cfg).Client(PurposeRemote, tc.client...), srv.URL, 5*time.Second)
			if s := stageOf(t, r, tc.stage); s.State != StageFailed || s.Reason != tc.reason {
				t.Errorf("%s: %+v, want %s in the stage %s", tc.name, r.Stages, tc.reason, tc.stage)
			}
		}
	})

	t.Run("the alerts about a certificate the client sent are certificate_rejected, another is not", func(t *testing.T) {
		rejected := []uint8{42, 43, 44, 45, 46, 48, 116}
		for _, n := range []uint8{40, 42, 43, 44, 45, 46, 48, 49, 51, 116} {
			want := ReasonTLSFailed
			if slices.Contains(rejected, n) {
				want = ReasonCertificateRejected
			}
			if got := FailureReason(&net.OpError{Op: "remote error", Err: tls.AlertError(n)}); got != want {
				t.Errorf("alert %d (%v): %s, want %s", n, tls.AlertError(n), got, want)
			}
		}
	})

	t.Run("an alert of another kind is tls_failed", func(t *testing.T) {
		// A server of TLS 1.3 alone ends the handshake of a client of TLS 1.2 with protocol_version.
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.TLS = &tls.Config{Certificates: []tls.Certificate{ca.Issue(t, tlstest.Options{}).TLS}, MinVersion: tls.VersionTLS13}
		srv.StartTLS()
		t.Cleanup(srv.Close)
		_, err := tls.Dial("tcp", srv.Listener.Addr().String(), &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12}) //nolint:noctx // loopback
		alert, ok := RemoteAlert(fmt.Errorf("the request: %w", err))
		if !ok || alert != 70 || FailureReason(err) != ReasonTLSFailed {
			t.Errorf("%v: alert %d %v, reason %s", err, alert, ok, FailureReason(err))
		}
	})

	t.Run("a refused port fails TCP with connection_refused", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		_ = l.Close()
		r := runGet(t, New(allowLoopback()).Client(PurposeAgentModel), "http://"+addr+"/", 5*time.Second)
		wantStates(t, r, StagePassed, StageSkipped, StageFailed, StageNotReached, StageNotReached)
		if s := stageOf(t, r, StageTCP); s.Reason != ReasonConnectionRefused || !strings.Contains(factOf(s, "failedFirst"), addr) {
			t.Fatalf("tcp: %+v", s)
		}
	})

	t.Run("a name that does not resolve fails DNS with name_not_found", func(t *testing.T) {
		r := runGet(t, New(allowLoopback(), WithResolver(nxResolver())).Client(PurposeAgentModel), "https://nowhere.invalid./v1", 5*time.Second)
		wantStates(t, r, StagePassed, StageFailed, StageNotReached, StageNotReached, StageNotReached)
		if s := stageOf(t, r, StageDNS); s.Reason != ReasonNameNotFound || factOf(s, "name") != "nowhere.invalid." {
			t.Fatalf("dns: %+v", s)
		}
	})

	t.Run("the address policy's refusal fails Address and names the rule", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		t.Cleanup(srv.Close)
		r := runGet(t, New(defaultCfg()).Client(PurposeAgentModel), srv.URL, 5*time.Second)
		wantStates(t, r, StageFailed, StageNotReached, StageNotReached, StageNotReached, StageNotReached)
		if s := stageOf(t, r, StageAddress); s.Reason != ReasonEgressDenied || !strings.Contains(s.Detail, "127.0.0.0/8") ||
			!strings.Contains(factOf(s, "refused"), "127.0.0.1") {
			t.Fatalf("address: %+v", s)
		}
	})

	t.Run("a certificate of an unknown CA fails TLS and names the certificate", func(t *testing.T) {
		srv, _ := tlsServer(t, ca)
		// A CA file of no chain beside the system roots, so that crypto/x509's own verifier decides on every platform: macOS's
		// verifier, which the system roots are there (Q-REPO-680), refuses an unknown CA with an error of no type.
		cfg := allowLoopback()
		other := tlstest.NewCA(t, "no chain's CA").WriteCA(t, t.TempDir(), "other.crt")
		cfg.TLS.CAFiles = []string{other}
		r := runGet(t, New(cfg).Client(PurposeAgentModel), srv.URL, 5*time.Second)
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StageFailed, StageNotReached)
		s := stageOf(t, r, StageTLS)
		if s.Reason != ReasonUnknownAuthority || factOf(s, "issuer") != "test ca" || factOf(s, "trustStore") != "system, "+other {
			t.Fatalf("tls: %+v", s)
		}
	})

	t.Run("an expired certificate fails TLS with certificate_expired", func(t *testing.T) {
		leaf := ca.Issue(t, tlstest.Options{NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(-24 * time.Hour)})
		srv := httptest.NewUnstartedServer(http.NotFoundHandler())
		srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
		srv.StartTLS()
		t.Cleanup(srv.Close)
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		r := runGet(t, New(cfg).Client(PurposeAgentModel), srv.URL, 5*time.Second)
		s := stageOf(t, r, StageTLS)
		if s.State != StageFailed || s.Reason != ReasonCertificateExpired || factOf(s, "notAfter") != leaf.Cert.NotAfter.UTC().Format(time.DateOnly) {
			t.Fatalf("tls: %+v", s)
		}
	})

	t.Run("a proxy that refuses CONNECT fails TCP with its answer", func(t *testing.T) {
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
		t.Cleanup(proxy.Close)
		pu, _ := url.Parse(proxy.URL)
		pu.User = url.UserPassword("proxy-user", "proxy-pass")
		r := runGet(t, New(allowLoopback()).Client(PurposeAgentModel, WithProxyURL(pu)), "https://127.0.0.1:1/v1", 5*time.Second,
			WithSecrets("proxy-pass"))
		wantStates(t, r, StagePassed, StageSkipped, StageFailed, StageNotReached, StageNotReached)
		addr, tcp := stageOf(t, r, StageAddress), stageOf(t, r, StageTCP)
		if factOf(addr, "proxy") != pu.Host || factOf(addr, "allowed") != "127.0.0.1" {
			t.Fatalf("address: %+v", addr)
		}
		if tcp.Reason != ReasonProxyRefused || factOf(tcp, "proxyConnect") != "403 Forbidden" || factOf(tcp, "address") != pu.Host {
			t.Fatalf("tcp: %+v", tcp)
		}
		for _, s := range r.Stages {
			for _, f := range s.Facts {
				if strings.Contains(f.Value, "proxy-pass") {
					t.Fatalf("a fact holds the proxy's password: %+v", s)
				}
			}
		}
	})

	t.Run("quader's own lookup of the target behind a proxy is the address's time alone", func(t *testing.T) {
		const lookup, answer = 120 * time.Millisecond, 60 * time.Millisecond
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { time.Sleep(answer) }))
		t.Cleanup(srv.Close)
		pu, _ := url.Parse(srv.URL)
		r := runGet(t, New(allowLoopback(), WithResolver(loopbackResolver(lookup))).Client(PurposeAgentModel, WithProxyURL(pu)), "http://upstream.example/v1", 5*time.Second)
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StageSkipped, StagePassed)
		addr, dns, asked := stageOf(t, r, StageAddress), stageOf(t, r, StageDNS), stageOf(t, r, "http")
		if factOf(addr, "allowed") != "127.0.0.1" || addr.Duration < lookup {
			t.Errorf("address: %+v", addr)
		}
		if dns.Reason != ReasonIPAddress || factOf(dns, "name") != pu.Hostname() || factOf(dns, "resolvedByProxy") != "upstream.example" || dns.Duration != 0 {
			t.Errorf("dns: %+v", dns)
		}
		if asked.Duration < answer {
			t.Errorf("the request took %s, its answer alone takes %s: %+v", asked.Duration, answer, r.Stages)
		}
	})

	t.Run("a target behind a proxy whose name does not exist fails DNS", func(t *testing.T) {
		pu, _ := url.Parse("http://127.0.0.1:1")
		r := runGet(t, New(allowLoopback(), WithResolver(nxResolver())).Client(PurposeAgentModel, WithProxyURL(pu)), "http://upstream.example/v1", 5*time.Second)
		wantStates(t, r, StagePassed, StageFailed, StageNotReached, StageNotReached, StageNotReached)
		if s := stageOf(t, r, StageDNS); s.Reason != ReasonNameNotFound || factOf(s, "name") != "upstream.example" {
			t.Errorf("dns: %+v", s)
		}
	})

	t.Run("the handshake with an https proxy is shown, and its failure is the proxy's", func(t *testing.T) {
		proxy := newTLSProxyStub(t, "corp", &tls.Config{Certificates: []tls.Certificate{ca.Issue(t, tlstest.Options{}).TLS}, MinVersion: tls.VersionTLS12})
		pu, _ := url.Parse(proxy.srv.URL)
		srv, _ := tlsServer(t, ca)
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		r := runGet(t, New(cfg).Client(PurposeAgentModel, WithProxyURL(pu)), srv.URL, 5*time.Second)
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StagePassed, StagePassed)

		cfg.TLS.CAFiles = []string{tlstest.NewCA(t, "no chain's CA").WriteCA(t, t.TempDir(), "other.crt")}
		r = runGet(t, New(cfg).Client(PurposeAgentModel, WithProxyURL(pu)), srv.URL, 5*time.Second)
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StageFailed, StageNotReached)
		if s := stageOf(t, r, StageTLS); s.Reason != ReasonProxyCertificateUntrusted || factOf(s, "issuer") != "test ca" || !strings.Contains(s.Detail, "outbound proxy "+pu.Host) {
			t.Fatalf("tls: %+v", s)
		}

		for version, v := range map[string]uint16{"TLS 1.2": tls.VersionTLS12, "TLS 1.3": tls.VersionTLS13} {
			insists := newTLSProxyStub(t, "corp", &tls.Config{ClientAuth: tls.RequireAnyClientCert, MinVersion: v, MaxVersion: v})
			pu, _ := url.Parse(insists.srv.URL)
			cfg.TLS.CAFiles = []string{writeCert(t, insists.srv)}
			r = runGet(t, New(cfg).Client(PurposeRemote, WithClientCertificate(clientCert(t)), WithProxyURL(pu)), srv.URL, 5*time.Second)
			var failed Stage
			for _, s := range r.Stages {
				if s.State == StageFailed {
					failed = s
				}
			}
			if !strings.Contains(failed.Detail, "outbound proxy "+pu.Host) || failed.Name == "http" || failed.Reason != ReasonProxyRefused {
				t.Errorf("%s: a proxy that insists on a certificate: %+v", version, r.Stages)
			}
		}
	})

	t.Run("a server that never answers fails the protocol's stage at its bound", func(t *testing.T) {
		silent, heard := silentServer(t)
		r := runGetUntil(t, New(allowLoopback()).Client(PurposeAgentModel), "http://"+silent+"/v1/models", time.Minute, heard)
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StageSkipped, StageFailed)
		s := stageOf(t, r, "http")
		if s.Reason != ReasonTimeout || s.Exchange == nil || s.Exchange.Method != http.MethodGet || s.Exchange.Status != 0 {
			t.Fatalf("http: %+v %+v", s, s.Exchange)
		}
	})

	t.Run("an answer whose head is larger than Quader reads fails HTTP with the bound", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Long", strings.Repeat("v", 300<<10))
		}))
		t.Cleanup(srv.Close)
		ct := NewConnectionTest(New(allowLoopback()).Client(PurposeRemote), []string{"http", "credential", "format"})
		defer ct.Close()
		ct.Run(t.Context(), "http", 5*time.Second, getStage(ct, srv.URL))
		r := ct.Result()
		wantStates(t, r, StagePassed, StageSkipped, StagePassed, StageSkipped, StageFailed, StageNotReached, StageNotReached)
		s := stageOf(t, r, "http")
		if s.Reason != "response_head_too_large" || s.Detail != "the head of the answer is larger than 262144 bytes, the most Quader reads of one" {
			t.Fatalf("http: %+v", s)
		}
	})

	t.Run("a failed stage carries its last exchange without a secret", func(t *testing.T) {
		const secret = "s3cr3t-value"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Set-Cookie", "session=abc")
			w.Header().Set("X-Upstream", "edge-1")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "no backend for key "+secret+" "+strings.Repeat("x", 2000))
		}))
		t.Cleanup(srv.Close)
		r := runGet(t, New(allowLoopback()).Client(PurposeAgentModel), srv.URL+"/v1/models?key="+secret, 5*time.Second, WithSecrets(secret))
		s := stageOf(t, r, "http")
		ex := s.Exchange
		if s.State != StageFailed || s.Reason != "server_error" || ex == nil || ex.Status != http.StatusBadGateway || !ex.BodyCut ||
			len(ex.Body) > ExchangeBodyLimit+len(Redacted) {
			t.Fatalf("http: %+v %+v", s, ex)
		}
		if strings.Contains(ex.URL+ex.Body, secret) || !strings.Contains(ex.Body, Redacted) {
			t.Fatalf("the exchange shows the secret: %+v", ex)
		}
		for _, h := range ex.Header {
			if h.Name == "Set-Cookie" && h.Value != Redacted || h.Name == "X-Upstream" && h.Value != "edge-1" {
				t.Fatalf("header %s: %s", h.Name, h.Value)
			}
		}
	})

	t.Run("an answer that is no text is named as binary and not handed on, one in text is", func(t *testing.T) {
		var packed bytes.Buffer
		zw := gzip.NewWriter(&packed)
		_, _ = io.WriteString(zw, "Package: a\nVersion: 1.0\n")
		_ = zw.Close()
		for name, tc := range map[string]struct {
			contentType, body, want string
			binary                  bool
		}{
			"gzip":                                {"application/gzip", packed.String(), "", true},
			"a control character":                 {"text/plain", "a\x00b", "", true},
			"bytes in no charset the head names":  {"text/plain", "caf\xe9 au lait", "", true},
			"text with tabs and line ends":        {"text/plain", "a\tb\r\nc\n", "a\tb\r\nc\n", false},
			"text cut inside a character":         {"text/plain", strings.Repeat("x", ExchangeBodyLimit-1) + "é and more", strings.Repeat("x", ExchangeBodyLimit-1), false},
			"a page in the older charset it says": {"text/html; charset=ISO-8859-1", "<h1>Zugriff verweigert f\xfcr Sie</h1>", "<h1>Zugriff verweigert für Sie</h1>", false},
			"no body":                             {"text/plain", "", "", false},
		} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, tc.body)
			}))
			ex := stageOf(t, runGet(t, New(allowLoopback()).Client(PurposeRemote), srv.URL, 5*time.Second), "http").Exchange
			srv.Close()
			if ex == nil || ex.Body != tc.want || ex.BodyBinary != tc.binary || factOf(Stage{Facts: ex.Header}, "Content-Type") != tc.contentType {
				t.Errorf("%s: %+v", name, ex)
			}
		}
	})

	t.Run("a stage's offer stands with the stage, and one that holds a secret of the test is dropped", func(t *testing.T) {
		const secret = "s3cr3t-value"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
		t.Cleanup(srv.Close)
		ct := NewConnectionTest(New(allowLoopback()).Client(PurposeRemote), []string{"http", "signature"}, WithSecrets(secret))
		defer ct.Close()
		ct.Run(context.Background(), "http", 5*time.Second, func(ctx context.Context, s *Step) error {
			if err := getStage(ct, srv.URL)(ctx, s); err != nil {
				return err
			}
			s.Offer(Offer{Setting: "/fmt/key", Value: "public", Facts: []Fact{{Name: "fingerprint", Value: "F1"}}})
			return nil
		})
		ct.Run(context.Background(), "signature", time.Second, func(_ context.Context, s *Step) error {
			s.Offer(Offer{Setting: "/fmt/key", Value: "public", Facts: []Fact{{Name: "offeredKey", Value: "echo " + secret}}})
			return Failed("keys_missing", "the upstream signs")
		})
		for name, values := range map[string][]string{"list": {"a", "b"}, "list with the secret": {"a", secret}} {
			lists := NewConnectionTest(New(allowLoopback()).Client(PurposeRemote), []string{"list"}, WithSecrets(secret))
			lists.Run(context.Background(), "list", time.Second, func(_ context.Context, s *Step) error {
				s.Offer(Offer{Setting: "/fmt/list", Values: values})
				return nil
			})
			if o := stageOf(t, lists.Result(), "list").Offer; (o == nil) != slices.Contains(values, secret) || o != nil && !slices.Equal(o.Values, values) {
				t.Errorf("%s: the offer is %+v", name, o)
			}
			lists.Close()
		}
		r := ct.Result()
		if o := stageOf(t, r, "http").Offer; o == nil || o.Value != "public" || factOf(Stage{Facts: o.Facts}, "fingerprint") != "F1" {
			t.Fatalf("the offer: %+v", o)
		}
		if s := stageOf(t, r, "signature"); s.State != StageFailed || s.Offer != nil {
			t.Fatalf("an offer with the secret: %+v", s)
		}
	})

	t.Run("the test runs on a fresh pool: a connection the client holds is not reused", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
		t.Cleanup(srv.Close)
		c := New(allowLoopback()).Client(PurposeAgentModel)
		if err := okGet(t, c, srv.URL); err != nil {
			t.Fatal(err)
		}
		r := runGet(t, c, srv.URL, 5*time.Second)
		if s := stageOf(t, r, StageTCP); s.State != StagePassed || factOf(s, "address") == "" {
			t.Fatalf("tcp: %+v", s)
		}
	})

	t.Run("a reason of the protocol for an error stands only where the error has none of its own, and the sentence is scrubbed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
		t.Cleanup(srv.Close)
		for _, tc := range []struct {
			err    error
			reason string
		}{
			{fmt.Errorf("reading https://a.example/list?sig=marker: %w", io.ErrUnexpectedEOF), "answer_broken"},
			{fmt.Errorf("reading: %w", syscall.ECONNREFUSED), ReasonConnectionRefused},
		} {
			ct := NewConnectionTest(New(allowLoopback()).Client(PurposeAgentModel), []string{"http"})
			ct.Run(context.Background(), "http", 5*time.Second, func(ctx context.Context, s *Step) error {
				if err := getStage(ct, srv.URL)(ctx, s); err != nil {
					return err
				}
				return FailedBy("answer_broken", tc.err)
			})
			ct.Close()
			if s := stageOf(t, ct.Result(), "http"); s.State != StageFailed || s.Reason != tc.reason || !strings.Contains(s.Detail, "reading") || strings.Contains(s.Detail, "marker") {
				t.Errorf("%v: %+v", tc.err, s)
			}
		}
	})

	t.Run("a protocol's own refusal of the address fails Address before any request", func(t *testing.T) {
		ct := NewConnectionTest(New(allowLoopback()).Client(PurposeAgentModel), []string{"http"})
		ct.AddressFacts(Fact{Name: "scheme", Value: "http"})
		ct.RefuseAddress("agent_endpoint_insecure", "plain http to another host")
		if ct.Run(context.Background(), "http", time.Second, func(context.Context, *Step) error { return errors.New("ran") }) {
			t.Fatal("a stage ran after the refusal")
		}
		r := ct.Result()
		wantStates(t, r, StageFailed, StageNotReached, StageNotReached, StageNotReached, StageNotReached)
		if r.Passed || r.Stages[0].Reason != "agent_endpoint_insecure" || factOf(r.Stages[0], "scheme") != "http" {
			t.Fatalf("%+v", r)
		}
	})
}

// TestR_OPS_013_AFailedStageShowsNoValueOfAHandedAddress: an address the server handed back stands in a failed stage without the values
// of its query, in the answer's head, its body and the error's sentence, and a challenge stays as it was sent. Unit tier, bytes, a few
// milliseconds.
func TestR_OPS_013_AFailedStageShowsNoValueOfAHandedAddress(t *testing.T) {
	const signed = "/blob/a.tgz?X-Amz-Signature=s3cr3t&X-Amz-Expires=60&sas=s3cr3t"
	headOf := func(ex *Exchange, name string) string { return factOf(Stage{Facts: ex.Header}, name) }
	failed := func(t *testing.T, client *http.Client, u string) (Stage, *Exchange) {
		t.Helper()
		s := stageOf(t, runGet(t, client, u, 5*time.Second), "http")
		if s.State != StageFailed || s.Exchange == nil {
			t.Fatalf("%+v", s)
		}
		shown := s.Detail + " " + s.Exchange.URL + " " + s.Exchange.Body
		for _, h := range s.Exchange.Header {
			shown += " " + h.Value
		}
		if strings.Contains(shown, "s3cr3t") {
			t.Fatalf("the stage shows a signed value: %+v %+v", s, s.Exchange)
		}
		return s, s.Exchange
	}

	t.Run("an absolute target the client refuses", func(t *testing.T) {
		ca := tlstest.NewCA(t, "test ca")
		srv, _ := tlsServer(t, ca)
		srv.Config.Handler = http.RedirectHandler("http://store.example"+signed, http.StatusFound)
		cfg := allowLoopback()
		cfg.TLS.CAFiles = []string{ca.WriteCA(t, t.TempDir(), "ca.crt")}
		_, ex := failed(t, New(cfg).Client(PurposeRemote), srv.URL)
		want := "http://store.example/blob/a.tgz?X-Amz-Signature=[REDACTED]&X-Amz-Expires=[REDACTED]&sas=[REDACTED]"
		if got := headOf(ex, "Location"); got != want || ex.Body != "" || ex.BodyCut {
			t.Fatalf("location %q, body %q", got, ex.Body)
		}
	})

	t.Run("a relative target past the redirect limit", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", signed)
			w.WriteHeader(http.StatusFound)
			_, _ = io.WriteString(w, `<a href="`+signed+`">Found</a>`)
		}))
		t.Cleanup(srv.Close)
		s, ex := failed(t, New(allowLoopback()).Client(PurposeRemote, WithMaxRedirects(1)), srv.URL)
		if got := headOf(ex, "Location"); !strings.HasPrefix(got, "/blob/a.tgz?X-Amz-Signature=[REDACTED]") || ex.Body != "" ||
			!strings.Contains(s.Detail, "/blob/a.tgz?") {
			t.Fatalf("location %q, body %q, detail %q", got, ex.Body, s.Detail)
		}
	})

	t.Run("a target that is no address", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/%zz"+signed)
			w.WriteHeader(http.StatusFound)
		}))
		t.Cleanup(srv.Close)
		if _, ex := failed(t, New(allowLoopback()).Client(PurposeRemote), srv.URL); headOf(ex, "Location") != Redacted {
			t.Fatalf("%+v", ex)
		}
	})

	t.Run("an error answer keeps its challenge and loses the values in its text", func(t *testing.T) {
		const challenge = `Bearer realm="https://auth.example/token",service="x"`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", challenge)
			w.Header().Set("Content-Location", "%zz?sas=s3cr3t")
			w.Header().Set("Link", "<https://store.example"+signed+">; rel=next")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, "no answer from https://store.example"+signed+" in time")
		}))
		t.Cleanup(srv.Close)
		_, ex := failed(t, New(allowLoopback()).Client(PurposeRemote), srv.URL)
		if headOf(ex, "Www-Authenticate") != challenge || headOf(ex, "Content-Location") != Redacted ||
			!strings.Contains(headOf(ex, "Link"), "https://store.example/blob/a.tgz?") ||
			!strings.HasPrefix(ex.Body, "no answer from https://store.example/blob/a.tgz?") || !strings.HasSuffix(ex.Body, " in time") {
			t.Fatalf("%+v", ex)
		}
	})
}

// TestR_UI_288_EachRequestOfAStageHasItsOwnTime: RunEach holds each request to its bound and the stage to the whole time, and the failure
// says which ran out; the client has no time of its own in the stage after it. A stage before it opened the connection, so the bound of a
// request is never spent on the connection's own stages, and no case needs an answer within a span. About 0.2 s, no data.
func TestR_UI_288_EachRequestOfAStageHasItsOwnTime(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/silent" {
			<-r.Context().Done()
		}
	}))
	t.Cleanup(srv.Close)
	const bound = 50 * time.Millisecond
	for _, c := range []struct {
		name   string
		asked  string // "": the stage sends nothing and lasts as long as it may
		bound  time.Duration
		whole  time.Duration
		detail string
	}{
		{"a request without an answer", "/silent", bound, time.Minute, "no answer within 50ms"},
		{"the requests together", "", bound, 2 * bound, "the requests of the stage took longer than 100ms together"},
		{"answered in time", "/", time.Minute, 2 * time.Minute, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ct := NewConnectionTest(New(allowLoopback()).Client(PurposeAgentModel), []string{"first", "files", "next"})
			defer ct.Close()
			if !ct.Run(t.Context(), "first", time.Minute, getStage(ct, srv.URL)) {
				t.Fatalf("the stage before it: %+v", ct.Result())
			}
			passed := ct.RunEach(t.Context(), "files", c.bound, c.whole, func(ctx context.Context, s *Step) error {
				if c.asked == "" {
					<-ctx.Done()
					return ctx.Err()
				}
				return getStage(ct, srv.URL+c.asked)(ctx, s)
			})
			if s := stageOf(t, ct.Result(), "files"); passed != (c.detail == "") || s.Detail != c.detail || (!passed && s.Reason != ReasonTimeout) {
				t.Errorf("passed %v, the stage %+v, want %q", passed, s, c.detail)
			}
			if ct.Client().Timeout != 0 {
				t.Errorf("the next stage's client has a time of %s", ct.Client().Timeout)
			}
		})
	}
}
