package server

import (
	"context"
	"log/slog"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/tlsfiles"
)

// peerAddress finds the peer's address in the lines net/http writes about a connection ("TLS handshake error from 203.0.113.7:51234:
// …", "panic serving 203.0.113.7:51234: …").
var peerAddress = regexp.MustCompile(`\b(from|serving) \S+:`)

// handshakeError is the start of the line net/http writes for a TLS handshake that failed.
const handshakeError = "http: TLS handshake error"

// connLines writes net/http's own lines about a connection of the client listener (R-BAS-042, Q-OPS-493): a broken TLS handshake at
// DEBUG, every other line at WARN, each without the peer's address. Any internet client, a scanner or a probe of a load balancer
// breaks handshakes off; at WARN they would fill the log with addresses that no request of the log names. A client certificate that was
// presented and refused is none of that noise: its line says at WARN why.
type connLines struct{ log *slog.Logger }

func (c connLines) Write(p []byte) (int, error) {
	msg := peerAddress.ReplaceAllString(strings.TrimSpace(string(p)), "$1 a client:")
	level := slog.LevelWarn
	if strings.HasPrefix(msg, handshakeError) {
		switch httpserver.RefusedClientCertificate(string(p)) {
		case "", tlsfiles.RefusedNone:
			level = slog.LevelDebug
		}
	}
	c.log.Log(context.Background(), level, "http server", "detail", msg) // the line belongs to a connection, not to a request
	return len(p), nil
}
