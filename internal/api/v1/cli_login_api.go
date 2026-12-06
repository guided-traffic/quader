package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The browser login of command-line tools (identity-and-authentication.md R-AUTH-034, R-AUTH-036): the device grant of RFC 8628 and
// the approval API both flows share. The operations land with the command-line login; until then they answer 503.

// AuthorizeDevice implements POST /api/v1/auth/device/authorize (RFC 8628 §3.1).
func (s *Server) AuthorizeDevice(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("The command-line login"))
}

// ExchangeDeviceCode implements POST /api/v1/auth/device/token (RFC 8628 §3.4, §3.5).
func (s *Server) ExchangeDeviceCode(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("The command-line login"))
}

// VerifyDeviceCode implements POST /api/v1/auth/device/verify.
func (s *Server) VerifyDeviceCode(w http.ResponseWriter, r *http.Request) {
	httpserver.Problem(w, r, unavailable("The command-line login"))
}

// GetCliLogin implements GET /api/v1/auth/cli-logins/{publicId}.
func (s *Server) GetCliLogin(w http.ResponseWriter, r *http.Request, _ gen.CliLoginPublicId) {
	httpserver.Problem(w, r, unavailable("The command-line login"))
}

// ApproveCliLogin implements POST /api/v1/auth/cli-logins/{publicId}/approve.
func (s *Server) ApproveCliLogin(w http.ResponseWriter, r *http.Request, _ gen.CliLoginPublicId) {
	httpserver.Problem(w, r, unavailable("The command-line login"))
}

// DenyCliLogin implements POST /api/v1/auth/cli-logins/{publicId}/deny.
func (s *Server) DenyCliLogin(w http.ResponseWriter, r *http.Request, _ gen.CliLoginPublicId) {
	httpserver.Problem(w, r, unavailable("The command-line login"))
}
