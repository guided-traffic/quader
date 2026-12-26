package clilogin

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Approval is what the approver may narrow (R-AUTH-034 step 2, R-AUTH-036): a scope, a shorter lifetime, and declining the
// self-rotation a device asked for. A nil field keeps what the login offers.
type Approval struct {
	// Scope replaces the scope the login offers: the requested one of a device, the approver's rights otherwise.
	Scope []byte
	// TTLSeconds is a lifetime of at least 60 seconds and at most the offered one.
	TTLSeconds *int64
	// SelfRotatable false declines the device's request; true keeps it, and grants nothing the device did not ask for.
	SelfRotatable *bool
}

// Verify finds the pending device login of a typed user code (R-AUTH-036) and gives it a new public ID, which the page addresses it
// by from now on. A wrong code counts against auth.device_code_failures of the user, cluster-wide; at the limit every further code
// of that user answers 429 until the window ends, the right one too.
func (s *Service) Verify(ctx context.Context, a Approver, typed string) (Record, string, error) {
	if s.o.CodeFailures != nil && s.o.CodeFailures.Exceeded(ctx, a.ID) {
		if s.o.AuthMetrics != nil {
			s.o.AuthMetrics.RateLimited("device_code_failures")
		}
		return Record{}, "", errs.E(errs.RateLimited, errs.CodeRateLimited,
			"Too many wrong user codes: wait until the window of "+s.o.Config.TTL.String()+" has passed, then type the code again.",
			errs.WithRetryAfter(s.o.Config.TTL))
	}
	code, ok := NormalizeUserCode(typed)
	pub := randomSecret(16)
	var ids []string
	if ok {
		err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			var err error
			ids, err = principal.Queries(tx).CLILoginClaimUserCode(ctx, q.CLILoginClaimUserCodeParams{UserCode: code, PublicIDSha256: hashOf(pub)})
			return err
		})
		if err != nil {
			return Record{}, "", principal.DBErr("clilogin.verify", err)
		}
	}
	if len(ids) == 0 {
		if s.o.CodeFailures != nil {
			s.o.CodeFailures.Count(ctx, a.ID)
		}
		return Record{}, "", errs.E(errs.NotFound, errs.CodeNotFound,
			"No command-line login waits for this code: check it against the terminal, or start the login again if it expired.")
	}
	rec, err := s.Record(ctx, pub)
	return rec, pub, err
}

// Approved is what an approval answers: for a Terraform login, the loopback address with the code and the client's state, which the
// approval page opens (Q-API-567); empty for the logins whose clients poll.
type Approved struct {
	RedirectURL string
}

// Approve decides a pending login for the approver (R-AUTH-034 step 2, R-AUTH-036): final, bound to the approver, who owns the token
// the next poll or exchange mints. The token's creation is checked now (scope, lifetime, the groups a personal token is restricted to),
// so a login the tool could not receive is refused here, and so is npm's login at an address that names no npm repository the
// approver can see (422 login_registry_not_found). A Terraform login gets its authorization code in the same transaction, and its
// redirect comes back (Q-AUTH-689). A login decided before answers 409, an unknown or expired one 404; the local administrator answers
// 403 break_glass_restricted.
func (s *Service) Approve(ctx context.Context, a Approver, publicID string, in Approval) (Approved, error) {
	if a.BreakGlass {
		return Approved{}, breakGlass()
	}
	rec, err := s.Record(ctx, publicID)
	if err != nil {
		return Approved{}, err
	}
	if rec.Status != StatusPending {
		return Approved{}, decided(rec.Status)
	}
	if err := registryKnown(ctx, a, rec); err != nil {
		return Approved{}, err
	}
	secs, err := chosenTTL(rec.OfferedTTL, in.TTLSeconds)
	if err != nil {
		return Approved{}, err
	}
	sc := rec.Scope
	if in.Scope != nil {
		sc = in.Scope
	}
	keep := in.SelfRotatable == nil || *in.SelfRotatable
	if err := s.o.Tokens.Precheck(ctx, token.CreateRequest{
		Caller: a.Caller, Type: token.TypePAT, OwnerID: a.ID, Scope: sc, TTL: token.TTLRequest{Seconds: &secs},
		SelfRotatable: rec.SelfRotatable && keep, Via: via(rec.Kind),
	}); err != nil {
		return Approved{}, err
	}
	var out Approved
	err = s.decide(ctx, publicID, func(tx meta.Tx, qs *q.Queries) (bool, error) {
		out = Approved{}
		rows, err := qs.CLILoginApprove(ctx, q.CLILoginApproveParams{
			DecidedBy: a.ID, TokenScope: string(in.Scope), TtlSecs: float64(secs), KeepSelfRotation: keep, PublicIDSha256: hashOf(publicID),
		})
		if err != nil || len(rows) == 0 {
			return false, err
		}
		r := rows[0]
		d := decisionDetails(r.ClientKind, r.ClientName, r.RepositoryKey, r.RequestedAddr)
		d["ttlSeconds"], d["selfRotatable"] = secs, r.TokenSelfRotatable
		if r.TokenScope != "" {
			d["scope"] = json.RawMessage(r.TokenScope)
		}
		if r.ClientKind == KindTerraform {
			if out, err = s.issueCode(ctx, qs, r.ID); err != nil {
				return false, err
			}
		}
		s.m.logins.WithLabelValues(r.ClientKind, "approved").Inc()
		return true, s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventCLILoginApproved, Outcome: audit.Success, Actor: a.Caller.Actor, Source: a.Caller.Source,
			Subject: audit.Subject{Kind: "cli_login", ID: r.ID}, Repository: r.RepositoryKey, Details: mustJSON(d),
		})
	})
	if err != nil {
		return Approved{}, err
	}
	return out, nil
}

// registryKnown refuses the approval of npm's login at an address that names no npm repository the approver can see: its token would
// fail at the first install. The start could not say so, because it has no credential (Q-AUTH-8180).
func registryKnown(ctx context.Context, a Approver, rec Record) error {
	if rec.Kind != KindNpm {
		return nil
	}
	if a.Finds != nil {
		if found, err := a.Finds(ctx, rec.Registry); err != nil || found {
			return err
		}
	}
	return errs.E(errs.Unprocessable, errs.CodeLoginRegistryNotFound, "The login was started at "+rec.Registry+
		", which names no npm repository you can see: cancel it, check the registry address in the client's configuration and log in again.")
}

// issueCode gives an approved Terraform login its authorization code (Q-AUTH-689): 256 random bits whose hash takes the place of the
// poll secret, handed to the browser in the redirect and stored nowhere else.
func (s *Service) issueCode(ctx context.Context, qs *q.Queries, id string) (Approved, error) {
	code := randomSecret(32)
	rows, err := qs.CLILoginIssueCode(ctx, q.CLILoginIssueCodeParams{ID: id, CodeSha256: hashOf(code)})
	if err != nil {
		return Approved{}, err
	}
	if len(rows) == 0 {
		return Approved{}, notFound()
	}
	return Approved{RedirectURL: redirectWithCode(rows[0].RedirectUri, code, rows[0].OauthState)}, nil
}

// Deny decides a pending login as denied for the approver: final; npm's next poll answers 403 and the device's access_denied. A
// Terraform login is not redirected to its loopback (Q-AUTH-689): its client waits until the person stops it.
func (s *Service) Deny(ctx context.Context, a Approver, publicID string) error {
	if a.BreakGlass {
		return breakGlass()
	}
	return s.decide(ctx, publicID, func(tx meta.Tx, qs *q.Queries) (bool, error) {
		rows, err := qs.CLILoginDeny(ctx, q.CLILoginDenyParams{DecidedBy: a.ID, PublicIDSha256: hashOf(publicID)})
		if err != nil || len(rows) == 0 {
			return false, err
		}
		r := rows[0]
		s.m.logins.WithLabelValues(r.ClientKind, "denied").Inc()
		return true, s.o.Audit.RecordTx(ctx, tx, audit.Event{
			Type: audit.EventCLILoginDenied, Outcome: audit.Success, Actor: a.Caller.Actor, Source: a.Caller.Source,
			Subject: audit.Subject{Kind: "cli_login", ID: r.ID}, Repository: r.RepositoryKey,
			Details: mustJSON(decisionDetails(r.ClientKind, r.ClientName, r.RepositoryKey, r.RequestedAddr)),
		})
	})
}

// decide runs one conditional decision; when it changed no row, the login was decided before (409) or is gone (404).
func (s *Service) decide(ctx context.Context, publicID string, fn func(meta.Tx, *q.Queries) (bool, error)) error {
	var changed bool
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		var err error
		changed, err = fn(tx, principal.Queries(tx))
		return err
	})
	if err != nil {
		return principal.DBErr("clilogin.decide", err)
	}
	if changed {
		return nil
	}
	rec, err := s.Record(ctx, publicID)
	if err != nil {
		return err
	}
	return decided(rec.Status)
}

// chosenTTL is the lifetime in seconds: the offered one, or the approver's, which is at least 60 seconds and at most the offered one.
func chosenTTL(offered time.Duration, asked *int64) (int64, error) {
	most := int64(offered / time.Second)
	if asked == nil {
		return most, nil
	}
	switch v := *asked; {
	case v < 60:
		return 0, errs.E(errs.Unprocessable, errs.CodeInvalidTTL, "ttlSeconds must be at least 60.",
			errs.WithFields(errs.AtLeast("/ttlSeconds", 60, errs.UnitSeconds)))
	case v > most:
		return 0, errs.E(errs.Unprocessable, errs.CodeTTLExceedsMaximum, "The lifetime exceeds the "+strconv.FormatInt(most, 10)+
			" seconds a command-line login's token gets; choose a shorter one.",
			errs.WithFields(errs.AtMost("/ttlSeconds", most, errs.UnitSeconds)))
	default:
		return v, nil
	}
}

func decisionDetails(kind, client, registry, addr string) map[string]any {
	d := map[string]any{"kind": kind}
	if client != "" {
		d["client"] = client
	}
	if registry != "" {
		d["registry"] = registry
	}
	if addr != "" {
		d["requestedAddress"] = addr
	}
	return d
}

func breakGlass() error {
	return errs.E(errs.Forbidden, errs.CodeBreakGlassRestricted,
		"The local administrator holds no tokens, so it approves no command-line login: sign in with your own account.")
}

func decided(status string) error {
	return errs.E(errs.Conflict, errs.CodeConflict, "This command-line login was decided already ("+status+"); a decision is final.")
}
