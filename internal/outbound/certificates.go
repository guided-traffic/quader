package outbound

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
)

// NamedCertificate is a stored client certificate as a handshake presents it.
type NamedCertificate struct {
	// Certificate is the chain with its private key.
	Certificate *tls.Certificate
	// Subject is the leaf's subject, for the upstream test's answer.
	Subject string
	// Hosts are the host patterns the certificate may be presented to (path.Match syntax in lower case, the spelling of extraHosts,
	// repositories-and-proxy.md Q-REPO-593): a request to any other host goes out without it.
	Hosts []string
}

// CertificateSource holds the named client certificates of the installation: the replica's snapshot of the table
// (internal/clientcerts, repositories-and-proxy.md R-REPO-034). The client asks it at each request and handshake, so a certificate
// stored a moment ago is presented without building the client again.
type CertificateSource interface {
	// Certificate returns the certificate of the name. An error fails the handshake: the request is not sent without the
	// certificate the repository names.
	Certificate(name string) (NamedCertificate, error)
}

type certificateSourceBox struct{ CertificateSource }

// UseCertificates makes the factory's clients that name a client certificate (WithNamedClientCertificate) take it from src at every
// handshake. The composition root calls it once the snapshot is loaded; nil, or no call, fails the handshakes of such a client.
func (f *Factory) UseCertificates(src CertificateSource) {
	if src == nil {
		f.certs.Store(nil)
		return
	}
	f.certs.Store(&certificateSourceBox{src})
}

// WithNamedClientCertificate presents the named client certificate of the factory's source (a remote repository's
// remote.clientCertificate), only to the hosts the certificate names and, with a ClientCertPolicy as the hop policy, only where the
// policy allows it, as the certificate of WithClientCertificate; a name the source does not hold fails the handshake, never a
// handshake without it.
func WithNamedClientCertificate(name string) ClientOption {
	return func(s *clientSettings) { s.namedCert = name }
}

// namedCertGetter gives the named certificate at a handshake of the client's certificate pool, and only to a server that asks for a
// certificate at all (crypto/tls calls it only then). Which requests use that pool is the round tripper's decision
// (certChoice.presents); a handshake of the other pool never calls this, nor does one with an outbound proxy (dialProxyTLS).
func (f *Factory) namedCertGetter(name string) func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
	return func(info *tls.CertificateRequestInfo) (*tls.Certificate, error) {
		box := f.certs.Load()
		if box == nil {
			return nil, certificateUnavailable(name, nil)
		}
		c, err := box.Certificate(name)
		if err != nil {
			return nil, err
		}
		noteCertificate(info.Context(), c.Subject)
		return c.Certificate, nil
	}
}

// certSourceHolder is the factory's late-bound source (UseCertificates).
type certSourceHolder = atomic.Pointer[certificateSourceBox]

// certChoice decides per request whether a client with a client certificate presents it (repositories-and-proxy.md Q-REPO-594). The
// client keeps two connection pools: one whose handshakes present the certificate and one whose handshakes never do, and every
// request goes to the pool of its decision. A connection is opened by a request of its pool's decision, so no request reuses a
// connection whose handshake decided otherwise (net/http keys its idle connections by proxy, scheme and address, not by request).
type certChoice struct {
	f      *Factory
	policy ClientCertPolicy // nil: the hop policy does not scope the certificate
	named  string           // WithNamedClientCertificate; "" for the certificates of WithClientCertificate
}

// presents reports whether req, at hop, goes to the pool that presents the certificate: where the hop policy allows it, and for a
// named certificate only to a host among its hosts. A name the source cannot give goes to that pool too, whose handshake then fails
// with upstream_secret_unavailable: the request is not sent without the certificate.
func (c *certChoice) presents(req *http.Request, hop int) bool {
	if c.policy != nil && !c.policy.AllowClientCertificate(req, hop) {
		return false
	}
	if c.named == "" {
		return true
	}
	box := c.f.certs.Load()
	if box == nil {
		return true
	}
	nc, err := box.Certificate(c.named)
	return err != nil || HostIn(nc.Hosts, req.URL.Hostname())
}

// CertificateNote records the subject of the client certificate the requests of a context presented, for the upstream test's
// answer (R-REPO-034).
type CertificateNote struct {
	mu      sync.Mutex
	subject string
}

// Subject is the subject of the leaf the last handshake of the context presented; "" for none.
func (n *CertificateNote) Subject() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.subject
}

type certNoteKey struct{}

// WithCertificateNote makes the handshakes of ctx record in n the client certificate they present.
func WithCertificateNote(ctx context.Context, n *CertificateNote) context.Context {
	return context.WithValue(ctx, certNoteKey{}, n)
}

func noteCertificate(ctx context.Context, subject string) {
	if p := probeFrom(ctx); p != nil {
		p.presented(subject)
	}
	if n, ok := ctx.Value(certNoteKey{}).(*CertificateNote); ok && n != nil {
		n.mu.Lock()
		n.subject = subject
		n.mu.Unlock()
	}
}

// certificateUnavailable is the failure of a named certificate the replica cannot present: not in its snapshot, or a key that does
// not open. Like an upstream credential that cannot be read (R-REPO-033), the request is not sent.
func certificateUnavailable(name string, cause error) error {
	opts := []errs.Option{}
	if cause != nil {
		opts = append(opts, errs.WithCause(cause))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamSecretUnavailable,
		"The client certificate "+name+" cannot be used on this replica.", opts...)
}

// presentingFirstFit is the choice crypto/tls makes from tls.Config.Certificates (the first certificate the server's request accepts,
// else none), as a GetClientCertificate that also notes the certificate it presents (CertificateNote, a connection test). Only a
// target's handshake calls it, never one with an outbound proxy (dialProxyTLS).
func presentingFirstFit(certs []tls.Certificate) func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
	return func(info *tls.CertificateRequestInfo) (*tls.Certificate, error) {
		for i := range certs {
			if info.SupportsCertificate(&certs[i]) != nil {
				continue
			}
			subject := ""
			if leaf := certs[i].Leaf; leaf != nil {
				subject = leaf.Subject.String()
			} else if len(certs[i].Certificate) > 0 {
				if leaf, err := x509.ParseCertificate(certs[i].Certificate[0]); err == nil {
					subject = leaf.Subject.String()
				}
			}
			noteCertificate(info.Context(), subject)
			return &certs[i], nil
		}
		noteCertificate(info.Context(), "") // asked, and none fits: the handshake presents none
		return new(tls.Certificate), nil
	}
}
