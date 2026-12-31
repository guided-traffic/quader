package httpserver

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/hostpattern"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// What a listener that asks for a client certificate checks after Go's verification of the chain, and how it counts each refusal
// (architecture.md R-ARCH-035).

// maxCertificateText bounds each text of a certificate in a refusal, in bytes.
const maxCertificateText = 255

// refusalPrefix begins the text of every refusal of quader's own; the reason follows it.
const refusalPrefix = "client certificate refused, "

// ClientCertificateRefusal is the error of a handshake whose client certificate Go verified and the listener does not admit.
type ClientCertificateRefusal struct {
	// Reason is tlsfiles.RefusedName, RefusedRevoked or RefusedRevocationList.
	Reason string
	// certificate is the client's own, nil when it presented none.
	certificate *x509.Certificate
	err         error
}

// Error names the reason first, which the counter reads, then the certificate.
func (e *ClientCertificateRefusal) Error() string {
	text := refusalPrefix + e.Reason + ": " + e.err.Error()
	if c := e.certificate; c != nil {
		text += fmt.Sprintf("; subject %q, serial %s, issuer %q",
			cutText(c.Subject.String()), cutText(c.SerialNumber.Text(16)), cutText(c.Issuer.String()))
	}
	return text
}

func (e *ClientCertificateRefusal) Unwrap() error { return e.err }

// errName is the refusal of a certificate without an admitted DNS name.
var errName = errors.New("no DNS name of the certificate matches client_dns_names")

// verifyConnection is tls.Config.VerifyConnection of a listener that asks for client certificates: the check of a link, the DNS names
// admitted and the revocation lists of the moment. Go calls it after its own verification, on a resumed session too.
func (l *ListenerTLS) verifyConnection(cs tls.ConnectionState) error {
	var leaf *x509.Certificate
	if len(cs.PeerCertificates) > 0 {
		leaf = cs.PeerCertificates[0]
	}
	if l.verify != nil {
		if err := l.verify(cs); err != nil {
			return &ClientCertificateRefusal{Reason: tlsfiles.RefusedName, certificate: leaf, err: err}
		}
	}
	if leaf == nil {
		return nil // verify_if_given: a client without a certificate
	}
	if len(l.names) > 0 && !admitsName(l.names, leaf.DNSNames) {
		return &ClientCertificateRefusal{
			Reason: tlsfiles.RefusedName, certificate: leaf,
			err: fmt.Errorf("%w: it lists %q", errName, cutText(strings.Join(leaf.DNSNames, ", "))),
		}
	}
	switch err := l.material.Revocation().Check(cs.VerifiedChains); {
	case err == nil:
		return nil
	case errors.Is(err, tlsfiles.ErrNoRevocationList):
		return &ClientCertificateRefusal{Reason: tlsfiles.RefusedRevocationList, certificate: leaf, err: err}
	default:
		return &ClientCertificateRefusal{Reason: tlsfiles.RefusedRevoked, certificate: leaf, err: err}
	}
}

// admitsName reports whether one of the certificate's DNS names matches one of the patterns.
func admitsName(patterns, names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		return slices.ContainsFunc(patterns, func(p string) bool { return hostpattern.Match(p, name) })
	})
}

// cutText bounds a text of a certificate at a UTF-8 boundary, with a marker after the cut.
func cutText(s string) string {
	if len(s) <= maxCertificateText {
		return s
	}
	end := maxCertificateText
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…[truncated]"
}

// refusals maps the beginning of a failed handshake's reason to the reason the counter names, the more specific one first: quader's own
// refusals, then the texts of Go's crypto/tls and crypto/x509, which TestR_ARCH_035_EveryRefusedClientCertificateIsCounted pins.
func refusals() []struct{ begins, reason string } {
	const verify = "tls: failed to verify certificate: "
	return []struct{ begins, reason string }{
		{refusalPrefix + tlsfiles.RefusedName + ": ", tlsfiles.RefusedName},
		{refusalPrefix + tlsfiles.RefusedRevoked + ": ", tlsfiles.RefusedRevoked},
		{refusalPrefix + tlsfiles.RefusedRevocationList + ": ", tlsfiles.RefusedRevocationList},
		{"tls: client didn't provide a certificate", tlsfiles.RefusedNone},
		{verify + "x509: certificate has expired or is not yet valid", tlsfiles.RefusedExpired},
		{verify + "x509: certificate signed by unknown authority", tlsfiles.RefusedUnknownCA},
		{verify + "x509: certificate specifies an incompatible key usage", tlsfiles.RefusedUsage},
		{verify, tlsfiles.RefusedInvalid},
	}
}

// RefusedClientCertificate is the reason (tlsfiles.RefusedNone and its neighbours) why the handshake of net/http's line "http: TLS
// handshake error from <address>: <text>" failed; "" when the line is another one or no client certificate was refused.
func RefusedClientCertificate(line string) string {
	rest, ok := strings.CutPrefix(line, "http: TLS handshake error from ")
	if !ok {
		return ""
	}
	_, text, _ := strings.Cut(rest, ": ")
	for _, r := range refusals() {
		if strings.HasPrefix(text, r.begins) {
			return r.reason
		}
	}
	return ""
}

// refusalCounter counts the refused client certificates in net/http's own lines and hands every line on. net/http runs the handshake
// and reports its error there only.
type refusalCounter struct {
	next  *log.Logger
	count func(reason string)
}

func (c refusalCounter) Write(p []byte) (int, error) {
	if reason := RefusedClientCertificate(string(p)); reason != "" {
		c.count(reason)
	}
	c.next.Print(string(p))
	return len(p), nil
}

// countRefusals is next with the listener's refused client certificates counted; next itself on a listener that asks for none.
func (l *ListenerTLS) countRefusals(next *log.Logger) *log.Logger {
	if l == nil || l.auth == tls.NoClientCert {
		return next
	}
	m := l.material.Metrics()
	return log.New(refusalCounter{next: next, count: func(reason string) { m.ClientRefused(l.listener, reason) }}, "", 0)
}
