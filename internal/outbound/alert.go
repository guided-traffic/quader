package outbound

import (
	"crypto/tls"
	"errors"
	"net"
)

// RemoteAlert is the TLS alert the other side of a TCP connection sent, which ended the handshake or, with TLS 1.3 also for a client
// certificate it wants or refuses, the connection after it. crypto/tls returns one as a *net.OpError of the operation "remote error"
// around a type it does not export, so the number is read from its text, which is that of [tls.AlertError].
func RemoteAlert(err error) (tls.AlertError, bool) {
	for {
		var op *net.OpError
		if !errors.As(err, &op) {
			return 0, false
		}
		if op.Op == "remote error" && op.Err != nil {
			for n := range 256 {
				if a := tls.AlertError(n); a.Error() == op.Err.Error() {
					return a, true
				}
			}
		}
		err = op.Err
	}
}

// ProxyTLSError is a failure of the TLS connection to an https outbound proxy: the handshake Quader makes with it, or an alert the proxy
// sent after it. Its text names the proxy, which is a matter of the installation: an answer to a caller does not repeat it.
type ProxyTLSError struct {
	// Addr is the proxy's host and port.
	Addr string
	Err  error
}

func (e *ProxyTLSError) Error() string {
	return "TLS with the outbound proxy " + e.Addr + ": " + e.Err.Error()
}

func (e *ProxyTLSError) Unwrap() error { return e.Err }
