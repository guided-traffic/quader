package login

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// RouteCLIPoll is npm's poll of its web login (identity-and-authentication.md R-AUTH-034 step 3): the done URL the start handed out,
// a bearer URL whose last segment is the poll secret. Quader's request log shows it as /auth/cli/[REDACTED] (R-AUTH-001).
const RouteCLIPoll = "GET /auth/cli/{pollSecret}"

// HandleCLIPoll is GET /auth/cli/{pollSecret}: 202 {} with Retry-After 2 while the login waits, 200 {"token": …} once for an approved
// login, 403 {"error": "denied"} for a denied one, 404 {"error": "not_found"} for an expired, collected or unknown one and for every
// poll from outside the network that started the login. npm parses the body before the status, so every answer is JSON.
func (h *Handler) HandleCLIPoll(w http.ResponseWriter, r *http.Request) {
	svc := h.cliLogins()
	if svc == nil {
		writeCLI(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	info := httpserver.InfoFrom(r.Context())
	out, err := svc.PollNpm(r.Context(), r.PathValue("pollSecret"), info.Client, h.o.Source(r))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	switch out.State {
	case clilogin.PollPending:
		w.Header().Set("Retry-After", strconv.Itoa(int(clilogin.NpmRetryAfter.Seconds())))
		writeCLI(w, http.StatusAccepted, struct{}{})
	case clilogin.PollToken:
		writeCLI(w, http.StatusOK, map[string]string{"token": out.Token})
	case clilogin.PollDenied:
		writeCLI(w, http.StatusForbidden, map[string]string{"error": "denied"})
	default:
		writeCLI(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	}
}

// cliLogins is the command-line login of the replica, nil when it has none.
func (h *Handler) cliLogins() *clilogin.Service {
	if h.o.CLILogins == nil {
		return nil
	}
	return h.o.CLILogins()
}

// writeCLI writes an answer of the poll; it holds a token once, so it is never stored.
func writeCLI(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) //nolint:gosec // G117: the poll's answer is the one place the minted token appears
}
