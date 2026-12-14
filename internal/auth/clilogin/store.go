package clilogin

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// maxUserCodeDraws bounds the draws of a user code that a pending login holds already; at 20^8 codes the second draw is rare.
const maxUserCodeDraws = 5

// row is a login to insert.
type row struct {
	publicID, pollSecret, kind, client, repository string
	addr                                           netip.Addr
	userAgent                                      string
	scope                                          []byte
	selfRotatable                                  bool
	// userCode draws a user code (the device grant).
	userCode bool
	// redirectURI, codeChallenge, state and host are what a Terraform login's authorization request named.
	redirectURI, codeChallenge, state, host string
}

// insert writes a pending login and returns its user code, "" for npm. Only hashes of the public ID and the poll secret are stored.
func (s *Service) insert(ctx context.Context, r row) (string, error) {
	addr := ""
	if r.addr.IsValid() {
		addr = r.addr.Unmap().String()
	}
	for range maxUserCodeDraws {
		code := ""
		if r.userCode {
			code = newUserCode()
		}
		var n int
		err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			rows, err := principal.Queries(tx).CLILoginInsert(ctx, q.CLILoginInsertParams{
				ID: principal.NewID(), PublicIDSha256: hashOf(r.publicID), PollSecretSha256: hashOf(r.pollSecret), ClientKind: r.kind,
				ClientName: r.client, RepositoryKey: r.repository, UserCode: code, RequestedAddr: addr, RequestedUa: truncate(r.userAgent, 512),
				TokenScope: string(r.scope), SelfRotatable: r.selfRotatable, RedirectUri: r.redirectURI, CodeChallenge: r.codeChallenge,
				OauthState: r.state, LoginHost: r.host, TtlSecs: s.o.Config.TTL.Seconds(),
			})
			n = len(rows)
			return err
		})
		if err != nil {
			return "", principal.DBErr("clilogin.start", err)
		}
		if n == 1 {
			return code, nil
		}
	}
	return "", errs.E(errs.Unavailable, errs.CodeUnavailable, "No free user code was found; start the login again.",
		errs.WithRetryAfter(time.Second))
}

// truncate cuts s to at most n bytes at a rune boundary.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // maps of strings, numbers, booleans and raw JSON only
	}
	return b
}

// errsAs is the detail of an *errs.Error.
func errsAs(err error) (string, bool) {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Detail, true
	}
	return "", false
}

// metrics are the login's counters (R-AUTH-041, operations-and-observability.md R-OPS-016).
type metrics struct {
	logins      *prometheus.CounterVec
	pollRefused prometheus.Counter
}

func newMetrics(reg prometheus.Registerer) (*metrics, error) {
	m := &metrics{
		logins: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "quader_auth_cli_logins_total",
			Help: "Command-line logins by kind (npm, device, terraform) and step: started, approved, denied, issued (the token was collected).",
		}, []string{"kind", "outcome"}),
		pollRefused: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "quader_auth_cli_poll_refused_total",
			Help: "Polls of npm's web login refused by the address binding (R-AUTH-034): how often the network defeats the binding.",
		}),
	}
	if reg == nil {
		return m, nil
	}
	if err := reg.Register(m.logins); err != nil {
		var are prometheus.AlreadyRegisteredError
		if !errors.As(err, &are) {
			return nil, err
		}
		m.logins = are.ExistingCollector.(*prometheus.CounterVec) //nolint:forcetypeassert // the same name is this collector's
	}
	if err := reg.Register(m.pollRefused); err != nil {
		var are prometheus.AlreadyRegisteredError
		if !errors.As(err, &are) {
			return nil, err
		}
		m.pollRefused = are.ExistingCollector.(prometheus.Counter) //nolint:forcetypeassert // the same name is this collector's
	}
	return m, nil
}
