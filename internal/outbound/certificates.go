package outbound

import (
	"context"
	"crypto/tls"
	"sync"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
)

// CertificateSource holds the named client certificates of the installation: the replica's snapshot of the table
// (internal/clientcerts, repositories-and-proxy.md R-REPO-034). The handshake asks it each time, so a certificate stored a moment
// ago is presented without building the client again.
type CertificateSource interface {
	// Certificate returns the certificate of the name with its private key, and its leaf's subject. An error fails the handshake:
	// the request is not sent without the certificate the repository names.
	Certificate(name string) (*tls.Certificate, string, error)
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
// remote.clientCertificate). With a ClientCertPolicy as the hop policy it is presented only where the policy allows it, as the
// certificate of WithClientCertificate; a name the source does not hold fails the handshake, never a handshake without it.
func WithNamedClientCertificate(name string) ClientOption {
	return func(s *clientSettings) { s.namedCert = name }
}

// namedCertGetter picks the named certificate at a handshake: none where the hop policy withholds it, an error where the source
// cannot give it, and only to a server that asks for a certificate at all (crypto/tls calls it only then).
func (f *Factory) namedCertGetter(name string) func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
	return func(info *tls.CertificateRequestInfo) (*tls.Certificate, error) {
		ctx := info.Context()
		if allowed, ok := ctx.Value(certKey{}).(bool); ok && !allowed {
			return &tls.Certificate{}, nil
		}
		box := f.certs.Load()
		if box == nil {
			return nil, certificateUnavailable(name, nil)
		}
		c, subject, err := box.Certificate(name)
		if err != nil {
			return nil, err
		}
		noteCertificate(ctx, subject)
		return c, nil
	}
}

// certSourceHolder is the factory's late-bound source (UseCertificates).
type certSourceHolder = atomic.Pointer[certificateSourceBox]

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
