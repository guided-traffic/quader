package httpserver

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"maps"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/tlsfiles"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// lineBuffer keeps the lines a logger writes.
type lineBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lineBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lineBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// clientListener is a listener that asks for client certificates, with its log and its metrics. Its files are read when the test calls a
// pass, never by the clock.
type clientListener struct {
	t      *testing.T
	l      *ListenerTLS
	addr   string
	reg    *prometheus.Registry
	lines  *lineBuffer
	server *tlstest.CA
}

func newClientListener(t *testing.T, b config.ServerTLS) *clientListener {
	t.Helper()
	c := &clientListener{t: t, reg: prometheus.NewRegistry(), lines: &lineBuffer{}, server: tlstest.NewCA(t, "listener ca")}
	m, err := tlsfiles.NewMetrics(c.reg)
	if err != nil {
		t.Fatal(err)
	}
	b.Certificates = pairOf(c.server.Issue(t, tlstest.Options{}).Files(t, t.TempDir(), "tls"))
	b.ReloadInterval = time.Hour
	if b.ClientAuth == "" {
		b.ClientAuth = config.ClientAuthRequire
	}
	if c.l, err = NewListenerTLS("client", b, tlsfiles.WithMetrics(m)); err != nil {
		t.Fatal(err)
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	_, c.addr = start(t, ServerConfig{Handler: h, TLS: c.l, ErrorLog: log.New(c.lines, "", 0)})
	return c
}

// client presents the leaf and the certificates after it whatever CAs the listener names; nil presents none.
func (c *clientListener) client(leaf *tlstest.Leaf, after ...*tlstest.CA) *tls.Config {
	conf := &tls.Config{RootCAs: c.server.Pool(), ServerName: "localhost", MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
	if leaf != nil {
		pair := leaf.TLS
		for _, ca := range after {
			pair.Certificate = append(pair.Certificate, ca.Cert.Raw)
		}
		conf.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &pair, nil }
	}
	return conf
}

// request sends one request on a connection of its own and reports whether the connection resumed a session.
func (c *clientListener) request(conf *tls.Config) (resumed bool, err error) {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", c.addr, conf)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"); err != nil {
		return false, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil) // TLS 1.3 tells a refusal here
	if err != nil {
		return false, err
	}
	return conn.ConnectionState().DidResume, resp.Body.Close()
}

func (c *clientListener) admitted(what string, conf *tls.Config) {
	c.t.Helper()
	if _, err := c.request(conf); err != nil {
		c.t.Errorf("%s: refused: %v\n%s", what, err, c.lines)
	}
}

// refused expects the handshake to fail and the listener to count it once, under the reason.
func (c *clientListener) refused(what, reason string, conf *tls.Config) {
	c.t.Helper()
	want := c.refusals()
	want[reason]++
	if _, err := c.request(conf); err == nil {
		c.t.Errorf("%s: admitted", what)
		return
	}
	got := c.refusals()
	for deadline := time.Now().Add(5 * time.Second); !maps.Equal(got, want) && time.Now().Before(deadline); got = c.refusals() {
		time.Sleep(time.Millisecond) // the client learns of the refusal before net/http writes its line
	}
	if !maps.Equal(got, want) {
		c.t.Errorf("%s: counted %v, want %v\n%s", what, got, want, c.lines)
	}
}

// allReasons are the values of the reason label.
func allReasons() []string {
	return []string{"none", "expired", "unknown_ca", "usage", "invalid", "name", "revoked", "revocation_list"}
}

// refusals are the counts of the listener by reason.
func (c *clientListener) refusals() map[string]float64 {
	c.t.Helper()
	families, err := c.reg.Gather()
	if err != nil {
		c.t.Fatal(err)
	}
	out := map[string]float64{}
	for _, f := range families {
		if f.GetName() != tlsfiles.FamilyClientRefused {
			continue
		}
		for _, m := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["listener"] != "client" {
				c.t.Errorf("a series of the listener %q", labels["listener"])
			}
			out[labels["reason"]] = m.GetCounter().GetValue()
		}
	}
	return out
}

// TestR_ARCH_035_AListenerAdmitsTheNamesItLists: client_dns_names are compared with the DNS names of the certificate, never with its
// common name; a client without a certificate stays admitted on verify_if_given. Real handshakes on the loopback, milliseconds each.
func TestR_ARCH_035_AListenerAdmitsTheNamesItLists(t *testing.T) {
	ca := tlstest.NewCA(t, "client ca")
	c := newClientListener(t, config.ServerTLS{
		ClientCAFile: ca.WriteCA(t, t.TempDir(), "ca.crt"), ClientAuth: config.ClientAuthVerifyIfGiven,
		ClientDNSNames: []string{"*.Hosts.example", "edge.example"},
	})
	leaf := func(cn string, names ...string) *tls.Config {
		return c.client(ca.Issue(t, tlstest.Options{CommonName: cn, DNSNames: append([]string{}, names...)}))
	}
	c.admitted("a name of the pattern", leaf("x", "web-1.hosts.example"))
	c.admitted("the second name, in capitals", leaf("x", "other.example", "EDGE.example"))
	c.admitted("no certificate", c.client(nil))
	c.refused("no name matches", tlsfiles.RefusedName, leaf("x", "mail.example"))
	c.refused("the common name matches", tlsfiles.RefusedName, leaf("edge.example", "mail.example"))
	c.refused("no DNS name", tlsfiles.RefusedName, leaf("edge.example"))
	c.refused("a wildcard name", tlsfiles.RefusedName, leaf("x", "*.example"))
	for _, want := range []string{`it lists "mail.example"`, `subject "CN=edge.example", serial `, `issuer "CN=client ca"`} {
		if !strings.Contains(c.lines.String(), want) {
			t.Errorf("the log lacks %s:\n%s", want, c.lines)
		}
	}
}

// TestR_ARCH_035_AListenerRefusesARevokedCertificate: from the next pass on, for the certificate and for an intermediate of its chain,
// and on a session resumed after the revocation, in both versions of TLS.
func TestR_ARCH_035_AListenerRefusesARevokedCertificate(t *testing.T) {
	root := tlstest.NewCA(t, "root")
	issuing := root.IssueCA(t, "issuing")
	leaf, other := issuing.Issue(t, tlstest.Options{}), issuing.Issue(t, tlstest.Options{})
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		t.Run("R-ARCH-035 "+tls.VersionName(version), func(t *testing.T) {
			dir := t.TempDir()
			crl := filepath.Join(dir, "ca.crl")
			c := newClientListener(t, config.ServerTLS{ClientCAFile: root.WriteCA(t, dir, "ca.crt"), ClientCRLFile: crl})
			client := func(l *tlstest.Leaf) *tls.Config {
				conf := c.client(l, issuing)
				conf.MinVersion, conf.MaxVersion = version, version
				return conf
			}
			swap := func(content ...[]byte) {
				t.Helper()
				tlstest.WriteFile(t, crl, tlstest.ListPEM(content...))
				if err := c.l.material.Reload(); err != nil {
					t.Fatal(err)
				}
			}
			if c.l.Loaded() == nil {
				t.Error("Loaded is nil without the configured list")
			}
			c.refused("a list that never loaded", tlsfiles.RefusedRevocationList, client(leaf))

			swap(issuing.Revoke(t, tlstest.List{}))
			session := client(leaf)
			session.ClientSessionCache = tls.NewLRUClientSessionCache(1)
			c.admitted("before the revocation", session)
			swap(issuing.Revoke(t, tlstest.List{Serials: []*big.Int{other.Cert.SerialNumber}}))
			if resumed, err := c.request(session); err != nil || !resumed {
				t.Fatalf("the session is not resumed across a reload: %v, %v", resumed, err)
			}
			c.refused("a revoked certificate", tlsfiles.RefusedRevoked, client(other))
			swap(issuing.Revoke(t, tlstest.List{Serials: []*big.Int{leaf.Cert.SerialNumber}}))
			c.refused("a session resumed after the revocation", tlsfiles.RefusedRevoked, session)
			c.admitted("a certificate the new list does not name", client(other))
			swap(root.Revoke(t, tlstest.List{Serials: []*big.Int{issuing.Cert.SerialNumber}}))
			c.refused("a revoked intermediate", tlsfiles.RefusedRevoked, client(other))
			if want := fmt.Sprintf(`serial %s, issuer "CN=issuing"`, leaf.Cert.SerialNumber.Text(16)); !strings.Contains(c.lines.String(), want) {
				t.Errorf("the log lacks %s:\n%s", want, c.lines)
			}
		})
	}
}

// TestR_ARCH_035_EveryRefusedClientCertificateIsCounted: the reasons Go's own verification gives, each from a real handshake in both
// versions of TLS. It pins the texts of crypto/tls and crypto/x509 that refusals reads: when a new toolchain words them otherwise, it
// fails here. The reasons of quader's own checks are counted in the two tests above.
func TestR_ARCH_035_EveryRefusedClientCertificateIsCounted(t *testing.T) {
	ca, stranger, short := tlstest.NewCA(t, "client ca"), tlstest.NewCA(t, "stranger ca"), noIntermediates(t)
	bundle := filepath.Join(t.TempDir(), "ca.crt")
	tlstest.WriteFile(t, bundle, append(bytes.Clone(ca.PEM), short.PEM...))
	c := newClientListener(t, config.ServerTLS{ClientCAFile: bundle})
	zero := map[string]float64{}
	for _, reason := range allReasons() {
		zero[reason] = 0
	}
	if got := c.refusals(); !maps.Equal(got, zero) {
		t.Errorf("before the first refusal: %v, want every reason at 0", got)
	}
	between := short.IssueCA(t, "an issuing ca")
	for _, version := range []uint16{tls.VersionTLS12, tls.VersionTLS13} {
		for _, x := range []struct {
			what, reason string
			leaf         *tlstest.Leaf
			after        []*tlstest.CA
		}{
			{"no certificate", tlsfiles.RefusedNone, nil, nil},
			{"an expired certificate", tlsfiles.RefusedExpired, ca.Issue(t, tlstest.Options{NotAfter: time.Now().Add(-time.Minute)}), nil},
			{"a certificate not valid yet", tlsfiles.RefusedExpired, ca.Issue(t, tlstest.Options{NotBefore: time.Now().Add(time.Minute)}), nil},
			{"a certificate of another CA", tlsfiles.RefusedUnknownCA, stranger.Issue(t, tlstest.Options{}), nil},
			{"a certificate for servers", tlsfiles.RefusedUsage, ca.Issue(t, tlstest.Options{ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}), nil},
			{"a chain its CA does not allow", tlsfiles.RefusedInvalid, between.Issue(t, tlstest.Options{}), []*tlstest.CA{between}},
		} {
			conf := c.client(x.leaf, x.after...)
			conf.MinVersion, conf.MaxVersion = version, version
			c.refused(tls.VersionName(version)+", "+x.what, x.reason, conf)
		}
		conf := c.client(ca.Issue(t, tlstest.Options{}))
		conf.MinVersion, conf.MaxVersion = version, version
		c.admitted(tls.VersionName(version), conf)
	}
}

// noIntermediates is a CA whose certificate allows no CA below it.
func noIntermediates(t *testing.T) *tlstest.CA {
	t.Helper()
	ca := tlstest.NewCA(t, "a ca without intermediates")
	tmpl := *ca.Cert
	tmpl.MaxPathLenZero = true
	tmpl.MaxPathLen = 0
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, ca.Key.Public(), ca.Key)
	if err != nil {
		t.Fatal(err)
	}
	if ca.Cert, err = x509.ParseCertificate(der); err != nil {
		t.Fatal(err)
	}
	ca.PEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return ca
}

// TestR_ARCH_035_OnlyARefusedClientCertificateIsCounted: the beginning of the reason decides, and another line of net/http counts nothing.
func TestR_ARCH_035_OnlyARefusedClientCertificateIsCounted(t *testing.T) {
	const from = "http: TLS handshake error from "
	for line, want := range map[string]string{
		from + "[2001:db8::7]:51234: tls: client didn't provide a certificate\n":                                                 tlsfiles.RefusedNone,
		from + "203.0.113.7:51234: tls: failed to verify certificate: x509: too many intermediates for path length constraint\n": tlsfiles.RefusedInvalid,
		from + "203.0.113.7:51234: EOF\n":                                                            "",
		from + "203.0.113.7:51234: remote error: tls: bad certificate\n":                             "",
		from + "203.0.113.7:51234: tls: unsupported SNI: tls: client didn't provide a certificate\n": "",
		"http: panic serving 203.0.113.7:51234: client certificate refused, revoked: \n":             "",
		"http: Accept error: accept tcp: too many open files; retrying in 5ms\n":                     "",
	} {
		if got := RefusedClientCertificate(line); got != want {
			t.Errorf("%q counts as %q, want %q", line, got, want)
		}
	}
	long := (&ClientCertificateRefusal{Reason: tlsfiles.RefusedName, err: errors.New(strings.Repeat("ü", 200))}).Error()
	if RefusedClientCertificate(from+"203.0.113.7:1: "+long) != tlsfiles.RefusedName || len(cutText(strings.Repeat("ü", 200))) > maxCertificateText+len("…[truncated]") {
		t.Error("a long text is not cut or not counted")
	}
}
