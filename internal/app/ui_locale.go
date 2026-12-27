package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// uiPreferenceTimeout bounds what the choice of a locale may cost a request to
// /ui/: a slow database turns into the browser's language, never into a slow redirect.
const uiPreferenceTimeout = 2 * time.Second

// localeSessions resolves a session cookie (*session.Store).
type localeSessions interface {
	Check(ctx context.Context, cookie string, req session.Request) (session.Info, error)
}

// uiSession names the signed-in reader of a page below /ui/, "" for a request without a valid session. The authentication stage
// ignores the session cookie there (R-AUTH-001 item 3), so the page reads it itself, under the lookup and deadline rules of the stage
// and under its failed-credential throttle (R-AUTH-038): an ended, expired or forged cookie, and any cookie of a throttled address
// that the replica would have to look up, names nobody. It is a background request: a page must not extend the idle deadline of a
// session, end an expired one or end the break-glass sessions of a disabled account (Q-API-184), so nothing is written.
func uiSession(ctx context.Context, r *http.Request, sessions localeSessions, throttle func(*http.Request) session.Throttle) string {
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil || c.Value == "" {
		return ""
	}
	info, err := sessions.Check(ctx, c.Value, session.Request{Background: true, Throttle: throttle(r)})
	if err != nil {
		return ""
	}
	return info.Principal.ID
}

// failureThrottle is the failed-credential throttle of a request's client address, the bucket of the authentication stage.
func (a *App) failureThrottle(r *http.Request) session.Throttle {
	return auth.NewAddressThrottle(part[limitsArea](a.parts).failures, clientAddr(r), a.cfg.Auth.RateLimit.ExemptPrefixes(), "")
}

// uiLocalePreference is webui.Options.Preference (R-UI-001, R-API-021): the
// locale stored for the signed-in user, or "" for a request without a valid
// session, a user without a stored locale, and any failure, so that
// Accept-Language decides ([uiSession]). The answer of /ui/ carries Vary and
// no-store already.
func uiLocalePreference(sessions localeSessions, throttle func(*http.Request) session.Throttle, locale func(ctx context.Context, userID string) (string, error), log *slog.Logger) func(*http.Request) string {
	if sessions == nil || locale == nil {
		return nil
	}
	return func(r *http.Request) string {
		ctx, cancel := context.WithTimeout(r.Context(), uiPreferenceTimeout)
		defer cancel()
		reader := uiSession(ctx, r, sessions, throttle)
		if reader == "" {
			return ""
		}
		l, err := locale(ctx, reader)
		if err != nil {
			log.Debug("the stored locale of the user could not be read; the browser's language applies", "error", err)
			return ""
		}
		return l
	}
}

// uiPreference builds the preference function of the UI from the session store
// and the preferences table; nil on a replica without them (the shell profile),
// where nobody is signed in.
func (a *App) uiPreference() func(*http.Request) string {
	store, db := part[sessionsArea](a.parts).store, a.database()
	if store == nil || db == nil {
		return nil
	}
	read := func(ctx context.Context, userID string) (string, error) {
		var locale string
		err := db.Read(ctx, func(tx q.DBTX) error {
			var err error
			locale, err = v1.PreferredLocale(ctx, tx, userID)
			return err
		})
		return locale, err
	}
	return uiLocalePreference(store, a.failureThrottle, read, a.log.With("component", "ui"))
}
