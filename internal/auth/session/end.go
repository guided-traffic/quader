package session

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// LoggedOut is what logout found: the provider and the stored ID token of the
// ended session, for RP-initiated logout (R-AUTH-013), and whose session it was,
// the actor of auth.logout. Ended is false when the cookie named no live
// session; logout is idempotent.
type LoggedOut struct {
	Ended      bool
	ID         string
	Actor      audit.Actor
	ProviderID string
	IDToken    string
}

// Logout ends the session of the request's cookie with reason logout and
// records the end in the area auth in the same transaction (R-AUTH-013). The
// request must pass both CSRF checks of R-AUTH-012 when the cookie names a live
// session; a cookie of an ended or unknown session ends nothing and passes.
func (s *Store) Logout(r *http.Request) (LoggedOut, error) {
	ctx := r.Context()
	cookie := CookieValue(r, CookieSession)
	if !WellFormed(cookie) {
		return LoggedOut{}, nil
	}
	var rows []q.SessionForLogoutRow
	if err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).SessionForLogout(ctx, Hash(cookie))
		return err
	}); err != nil {
		return LoggedOut{}, err
	}
	if len(rows) == 0 || !rows[0].Live {
		return LoggedOut{}, nil
	}
	row := rows[0]
	actor := actorOf(principal.Principal{ID: row.PrincipalID, Kind: kindOf(row.IsBreakGlass), Name: row.PrincipalName})
	if err := s.checkCSRF(r, row.ID, actor, row.CsrfSha256); err != nil {
		return LoggedOut{}, err
	}
	out := LoggedOut{ID: row.ID, Actor: actor, ProviderID: row.ProviderID, IDToken: row.IDToken}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		ended, err := qs.EndSessionsByID(ctx, q.EndSessionsByIDParams{Ids: []string{row.ID}, Reason: EndLogout, Withdrawn: true})
		if err != nil {
			return err
		}
		out.Ended = len(ended) > 0
		var es []endedSession
		for _, e := range ended {
			es = append(es, endedSession{e.ID, e.SecretSha256Hex})
		}
		return notifyEnded(s.o.Changes, tx, es)
	})
	return out, err
}

// EndForPrincipal ends every session of a principal on the caller's
// transaction, with the change in the area auth, and returns the IDs of the
// sessions it ended and of those it withdrew after they had ended (Q-AUTHZ-262).
// It ends the command-line logins the principal approved and nobody collected
// (Q-AUTH-701), then takes the principal's row lock, as a sign-in and a
// re-authentication do, so no session of the principal starts or is replaced
// while it runs: call it before anything else locks that row. The caller records
// its own event. reason is one of the End constants.
func (s *Store) EndForPrincipal(ctx context.Context, tx meta.Tx, principalID, reason string) (ended, withdrawn []string, err error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, nil, err
	}
	if err := qs.CLILoginWithdraw(ctx, principalID); err != nil {
		return nil, nil, err
	}
	if _, err := qs.LockPrincipal(ctx, principalID); err != nil {
		return nil, nil, err
	}
	rows, err := qs.EndSessionsOfPrincipal(ctx, q.EndSessionsOfPrincipalParams{PrincipalID: principalID, Reason: reason})
	if err != nil {
		return nil, nil, err
	}
	ended, es := endedOf(rows)
	if withdrawn, err = qs.WithdrawEndedSessionsOfPrincipal(ctx, principalID); err != nil {
		return nil, nil, err
	}
	return ended, withdrawn, notifyEnded(s.o.Changes, tx, es)
}

// EndPrincipalSessions is EndForPrincipal in a transaction of its own, with the
// event auth.session.ended (quader admin sessions end --user, R-AUTH-015; the
// session API of wave 2). It returns the IDs of the sessions it ended and of
// those it withdrew after they had ended; the event names both, apart, and is
// written when there is either.
func (s *Store) EndPrincipalSessions(ctx context.Context, principalID string, actor audit.Actor) ([]string, error) {
	var ids []string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ended, withdrawn, err := s.EndForPrincipal(ctx, tx, principalID, EndRevoked)
		if ids = append(ended, withdrawn...); err != nil || len(ids) == 0 {
			return err
		}
		return s.o.Audit.RecordTx(ctx, tx, endedEvent(actor, EndRevoked, principalID, ended, withdrawn))
	})
	return ids, err
}

// EndOne ends one session of a principal (DELETE /users/me/sessions/{id},
// R-AUTH-010) and reports whether there was one: a live session ends, a session
// that had ended already is withdrawn (Q-AUTHZ-262), and either is found; a
// session of another principal, and one withdrawn already, matches nothing, so a
// repeated end answers found once and then not. The command-line logins the
// principal approved and nobody collected end with any of its sessions, since a
// login does not record which session approved it (Q-AUTH-701). reason is one of
// the End constants; the event auth.session.ended names the actor.
func (s *Store) EndOne(ctx context.Context, principalID, sessionID, reason string, actor audit.Actor) (bool, error) {
	found := false
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		found = false
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := qs.CLILoginWithdraw(ctx, principalID); err != nil {
			return err
		}
		if _, err := qs.LockPrincipal(ctx, principalID); err != nil {
			return err
		}
		rows, err := qs.EndSessionOfPrincipal(ctx, q.EndSessionOfPrincipalParams{ID: sessionID, PrincipalID: principalID, Reason: reason})
		if err != nil {
			return err
		}
		ended, es := endedOf(rows)
		withdrawn, err := qs.WithdrawEndedSessionOfPrincipal(ctx, q.WithdrawEndedSessionOfPrincipalParams{ID: sessionID, PrincipalID: principalID})
		if err != nil {
			return err
		}
		if len(ended)+len(withdrawn) == 0 {
			return nil
		}
		found = true
		if err := notifyEnded(s.o.Changes, tx, es); err != nil {
			return err
		}
		return s.o.Audit.RecordTx(ctx, tx, endedEvent(actor, reason, principalID, ended, withdrawn))
	})
	return found, err
}

// EndExcept ends every session of a principal but keepID (DELETE
// /users/me/sessions?keepCurrent=true), withdraws every one that had ended
// already, the sessions keepID replaced included (Q-AUTHZ-262), and returns the
// IDs of both, under the principal's row lock. The command-line logins the
// principal approved and nobody collected end too (Q-AUTH-701).
func (s *Store) EndExcept(ctx context.Context, principalID, keepID, reason string, actor audit.Actor) ([]string, error) {
	var ids []string
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ids = nil
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if err := qs.CLILoginWithdraw(ctx, principalID); err != nil {
			return err
		}
		if _, err := qs.LockPrincipal(ctx, principalID); err != nil {
			return err
		}
		rows, err := qs.EndSessionsOfPrincipalExcept(ctx, q.EndSessionsOfPrincipalExceptParams{PrincipalID: principalID, KeepID: keepID, Reason: reason})
		if err != nil {
			return err
		}
		ended, es := endedOf(rows)
		withdrawn, err := qs.WithdrawEndedSessionsOfPrincipalExcept(ctx, q.WithdrawEndedSessionsOfPrincipalExceptParams{PrincipalID: principalID, KeepID: keepID})
		if err != nil {
			return err
		}
		if ids = append(ended, withdrawn...); len(ids) == 0 {
			return nil
		}
		if err := notifyEnded(s.o.Changes, tx, es); err != nil {
			return err
		}
		return s.o.Audit.RecordTx(ctx, tx, endedEvent(actor, reason, principalID, ended, withdrawn))
	})
	return ids, err
}

// EndBreakGlass ends every open break-glass session (R-AUTH-014): a rotated
// password (password_changed), a disabled account or quader admin break-glass
// end-sessions (revoked).
func (s *Store) EndBreakGlass(ctx context.Context, reason string, actor audit.Actor) error {
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		_, err := s.EndBreakGlassTx(ctx, tx, reason, actor)
		return err
	})
}

// EndBreakGlassTx is EndBreakGlass on the caller's transaction: the rotation
// hold ends the sessions in the transaction that opens it (Q-AUTH-14). It takes
// the break-glass principal's row lock first, as a break-glass sign-in does. The
// break-glass sessions that had ended already are withdrawn as well
// (Q-AUTHZ-262); the event names both, apart.
func (s *Store) EndBreakGlassTx(ctx context.Context, tx meta.Tx, reason string, actor audit.Actor) ([]string, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	if _, err := qs.LockBreakGlassPrincipal(ctx); err != nil {
		return nil, err
	}
	rows, err := qs.EndBreakGlassSessions(ctx, reason)
	if err != nil {
		return nil, err
	}
	ended, es := endedOf(rows)
	withdrawn, err := qs.WithdrawEndedBreakGlassSessions(ctx)
	if err != nil {
		return nil, err
	}
	ids := append(ended, withdrawn...)
	if len(ids) == 0 {
		return nil, nil
	}
	if err := notifyEnded(s.o.Changes, tx, es); err != nil {
		return nil, err
	}
	return ids, s.o.Audit.RecordTx(ctx, tx, endedEvent(actor, reason, "", ended, withdrawn))
}

// EndBreakGlassOfUndeclaredKeys ends every local administrator session the declared security keys no longer admit (R-AUTH-048):
// one opened with a key that keys does not name, and one opened with the password alone while keys is not empty. The ended sessions
// are withdrawn, and so are the ended ones of the same kind (Q-AUTHZ-262); the end takes the local administrator principal's row
// lock first, as a sign-in does, and records auth.session.ended with reason revoked. A replica runs it at start, so a key taken out
// of the values ends what it opened on the first replica of the rollout.
func (s *Store) EndBreakGlassOfUndeclaredKeys(ctx context.Context, keys []string, actor audit.Actor) error {
	if keys == nil {
		keys = []string{}
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		if _, err := qs.LockBreakGlassPrincipal(ctx); err != nil {
			return err
		}
		rows, err := qs.EndBreakGlassSessionsOfUndeclaredKeys(ctx, keys)
		if err != nil {
			return err
		}
		ended, es := endedOf(rows)
		withdrawn, err := qs.WithdrawEndedBreakGlassSessionsOfUndeclaredKeys(ctx, keys)
		if err != nil {
			return err
		}
		if len(ended)+len(withdrawn) == 0 {
			return nil
		}
		if err := notifyEnded(s.o.Changes, tx, es); err != nil {
			return err
		}
		return s.o.Audit.RecordTx(ctx, tx, endedEvent(actor, EndRevoked, "", ended, withdrawn))
	})
}

// EndRemovedProviders ends every session of a login provider that configured does not list, and withdraws the ended ones of such a
// provider, in the caller's transaction (R-AUTH-009, Q-AUTHZ-262): the step of quader migrate that applies the configuration, as a
// disabled break-glass account ends its sessions. The change of the area auth names them, so every replica drops them within the
// revocation bound; each provider gets one auth.session.ended event. It returns the number of sessions ended per provider.
func EndRemovedProviders(ctx context.Context, tx meta.Tx, n Notifier, rec audit.Recorder, actor audit.Actor, configured []string) (map[string]int, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	if configured == nil {
		configured = []string{}
	}
	rows, err := qs.EndSessionsOfRemovedProviders(ctx, configured)
	if err != nil {
		return nil, err
	}
	wrows, err := qs.WithdrawEndedSessionsOfRemovedProviders(ctx, configured)
	if err != nil {
		return nil, err
	}
	ended, withdrawn := map[string][]string{}, map[string][]string{}
	es := make([]endedSession, 0, len(rows))
	for _, r := range rows {
		ended[r.ProviderID] = append(ended[r.ProviderID], r.ID)
		es = append(es, endedSession{r.ID, r.SecretSha256Hex})
	}
	for _, r := range wrows {
		withdrawn[r.ProviderID] = append(withdrawn[r.ProviderID], r.ID)
	}
	if err := notifyEnded(n, tx, es); err != nil {
		return nil, err
	}
	providers := slices.Sorted(maps.Keys(ended))
	for _, p := range slices.Sorted(maps.Keys(withdrawn)) {
		if _, ok := ended[p]; !ok {
			providers = append(providers, p)
		}
	}
	counts := make(map[string]int, len(providers))
	for _, p := range providers {
		if err := rec.RecordTx(ctx, tx, endedEventOf(actor, EndRevoked, "", p, ended[p], withdrawn[p])); err != nil {
			return nil, err
		}
		counts[p] = len(ended[p])
	}
	return counts, nil
}

// endStatementRow is what every end statement returns of a session it ended: its ID and the hash of its secret.
type endStatementRow = struct {
	ID              string
	SecretSha256Hex string
}

// endedOf lists the IDs of the sessions an end statement returned and what the change of the area auth names of them.
func endedOf[R ~endStatementRow](rows []R) ([]string, []endedSession) {
	ids := make([]string, 0, len(rows))
	es := make([]endedSession, 0, len(rows))
	for _, r := range rows {
		row := endStatementRow(r)
		ids = append(ids, row.ID)
		es = append(es, endedSession{row.ID, row.SecretSha256Hex})
	}
	return ids, es
}

// EndAll ends every session, in batches of at most 1000 per transaction
// (quader admin sessions end --all, R-AUTH-015), and in the first one every
// approved command-line login nobody collected (Q-AUTH-701). It returns the
// number of sessions ended.
func (s *Store) EndAll(ctx context.Context, actor audit.Actor) (int, error) {
	total := 0
	for {
		n := 0
		err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			if total == 0 {
				if err := qs.CLILoginWithdrawAll(ctx); err != nil {
					return err
				}
			}
			rows, err := qs.EndAllSessions(ctx)
			if err != nil || len(rows) == 0 {
				n = 0
				return err
			}
			n = len(rows)
			ids := make([]string, 0, len(rows))
			es := make([]endedSession, 0, len(rows))
			for _, r := range rows {
				ids = append(ids, r.ID)
				es = append(es, endedSession{r.ID, r.SecretSha256Hex})
			}
			if err := notifyEnded(s.o.Changes, tx, es); err != nil {
				return err
			}
			return s.o.Audit.RecordTx(ctx, tx, endedEvent(actor, EndRevoked, "", ids, nil))
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < 1000 {
			return total, s.withdrawEnded(ctx)
		}
	}
}

// withdrawEnded withdraws the sessions that had ended before an end of every session, in batches of at most 1000 per
// transaction, so that a delete job one of them queued stops too (Q-AUTHZ-262). Nothing is cached of an ended session and no
// event names it again.
func (s *Store) withdrawEnded(ctx context.Context) error {
	for {
		var n int64
		err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			n, err = qs.WithdrawEndedSessions(ctx)
			return err
		})
		if err != nil || n < 1000 {
			return err
		}
	}
}

// LiveSession is a row of a session list (R-AUTH-010).
type LiveSession = q.ListLiveSessionsOfPrincipalRow

// List returns the live sessions of a principal, newest first.
func (s *Store) List(ctx context.Context, principalID string) ([]LiveSession, error) {
	var rows []LiveSession
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rows, err = q.New(db).ListLiveSessionsOfPrincipal(ctx, principalID)
		return err
	})
	return rows, err
}

// LiveBreakGlassSessions counts the open break-glass sessions.
func (s *Store) LiveBreakGlassSessions(ctx context.Context) (int64, error) {
	var n []int64
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		n, err = q.New(db).CountLiveBreakGlassSessions(ctx)
		return err
	})
	if err != nil || len(n) == 0 {
		return 0, err
	}
	return n[0], nil
}

// endedEvent is auth.session.ended for sessions ended by someone other than
// their user (R-AUTH-041): the sessions it ended, and apart from them the
// sessions it withdrew after they had ended (Q-AUTHZ-262). The details name at
// most 1000 session IDs of each.
func endedEvent(actor audit.Actor, reason, principalID string, ended, withdrawn []string) audit.Event {
	return endedEventOf(actor, reason, principalID, "", ended, withdrawn)
}

// endedEventOf is endedEvent with the login provider whose removal ended the sessions; "" names none.
func endedEventOf(actor audit.Actor, reason, principalID, provider string, ended, withdrawn []string) audit.Event {
	firstK := func(ids []string) []string {
		if len(ids) > 1000 {
			return ids[:1000]
		}
		return ids
	}
	d := map[string]any{"reason": reason, "session_ids": firstK(ended), "count": len(ended)}
	if len(withdrawn) > 0 {
		d["withdrawn_ids"], d["withdrawn_count"] = firstK(withdrawn), len(withdrawn)
	}
	if provider != "" {
		d["provider"] = provider
	}
	details, _ := json.Marshal(d)
	ev := audit.Event{Type: audit.EventAuthSessionEnded, Actor: actor, Outcome: audit.Success, Details: details}
	if principalID != "" {
		ev.Subject = audit.Subject{Kind: "user", ID: principalID}
	}
	return ev
}
