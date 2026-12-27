package app

import (
	"context"
	"net/http"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// installationTheme answers the installation's theme (R-UI-294): the one ui.default_theme declares, else the administrator's from
// the copy of the system state, else the factory theme. A replica without the system state, a slow database and any failure
// answer what the configuration knows, so that a page is never held back for its colours.
func (a *App) installationTheme(ctx context.Context) string {
	fallback := config.FactoryTheme
	if declared := a.cfg.UI.DefaultTheme; declared != "" {
		fallback = declared
	}
	if a.sys == nil {
		return fallback
	}
	ctx, cancel := context.WithTimeout(ctx, uiPreferenceTimeout)
	defer cancel()
	st, err := a.sys.Get(ctx)
	if err != nil {
		return fallback
	}
	return st.Theme.Theme
}

// uiThemeOf is webui.Options.Theme (R-UI-293): the theme the signed-in reader chose, else the installation's. Like the locale
// (uiLocalePreference) it reads the session cookie itself and changes nothing ([uiSession]); a request without a valid session, a reader without a choice and any failure get the installation's theme.
func uiThemeOf(sessions localeSessions, throttle func(*http.Request) session.Throttle, own func(ctx context.Context, userID string) (string, error), installation func(context.Context) string) func(*http.Request) string {
	return func(r *http.Request) string {
		if sessions != nil && own != nil {
			if t := readersTheme(r, sessions, throttle, own); t != "" {
				return t
			}
		}
		return installation(r.Context())
	}
}

// readersTheme is the theme the signed-in reader chose, "" for none.
func readersTheme(r *http.Request, sessions localeSessions, throttle func(*http.Request) session.Throttle, own func(ctx context.Context, userID string) (string, error)) string {
	ctx, cancel := context.WithTimeout(r.Context(), uiPreferenceTimeout)
	defer cancel()
	reader := uiSession(ctx, r, sessions, throttle)
	if reader == "" {
		return ""
	}
	t, err := own(ctx, reader)
	if err != nil {
		return ""
	}
	return t
}

// uiTheme builds webui.Options.Theme from the session store, the preferences table and the system state; a replica without
// sessions or a database (the shell profile) paints every page in the installation's theme.
func (a *App) uiTheme() func(*http.Request) string {
	store, db := part[sessionsArea](a.parts).store, a.database()
	var own func(ctx context.Context, userID string) (string, error)
	if db != nil {
		own = func(ctx context.Context, userID string) (string, error) {
			var theme string
			err := db.Read(ctx, func(tx q.DBTX) error {
				var err error
				_, theme, err = v1.PreferredLook(ctx, tx, userID)
				return err
			})
			return theme, err
		}
	}
	var sessions localeSessions
	if store != nil {
		sessions = store
	}
	return uiThemeOf(sessions, a.failureThrottle, own, a.installationTheme)
}
