package v1

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// The caller's UI preferences (R-API-021): the language, the scheme (the mode: light or dark), the theme (R-UI-293; empty for the
// installation's, R-UI-294), the form of a time (R-UI-250; empty for the installation's default, R-UI-251) and the single-key
// shortcuts. A user who never saved any has the
// defaults at revision 1 and no row; the first write inserts revision 2. The
// revision column user_preferences.revision is the ETag (R-API-012).

// defaultKeyboardShortcuts is the value of keyboardShortcuts for a user without a row and after a patch with null: the UI's
// single-key shortcuts are on by default (R-UI-095, Q-API-280), as the column's default is.
const defaultKeyboardShortcuts = true

type prefs struct {
	locale, scheme    string
	theme             string
	timeFormat        string
	keyboardShortcuts bool
	revision          int64
}

func (p prefs) representation() gen.Preferences {
	return gen.Preferences{
		Locale: optString(p.locale), Scheme: optString(p.scheme), Theme: optString(p.theme), TimeFormat: optString(p.timeFormat),
		KeyboardShortcuts: p.keyboardShortcuts, Revision: int(p.revision),
	}
}

// loadPreferences reads the row of the user, or the defaults at revision 1.
func loadPreferences(ctx context.Context, db q.DBTX, userID string) (prefs, error) {
	rows, err := q.New(db).PreferencesGet(ctx, userID)
	if err != nil {
		return prefs{}, err
	}
	if len(rows) == 0 {
		return prefs{keyboardShortcuts: defaultKeyboardShortcuts, revision: 1}, nil
	}
	r := rows[0]
	return prefs{
		locale: r.Locale, scheme: r.Scheme, theme: r.Theme, timeFormat: r.TimeFormat, keyboardShortcuts: r.KeyboardShortcuts,
		revision: r.Revision,
	}, nil
}

// PreferredLocale is the locale stored in the preferences of a user, "" for none.
// The redirect of the UI uses it (Q-API-184); it reads the row through the same
// function as the preferences operations, so there is one reading of the table.
func PreferredLocale(ctx context.Context, db q.DBTX, userID string) (string, error) {
	p, err := loadPreferences(ctx, db, userID)
	return p.locale, err
}

// PreferredLook is the scheme ("light", "dark" or "" for none) and the theme ("cold", "warm" or "" for the installation's) stored in
// the preferences of a user. The documentation site opens in both (R-API-054, Q-UI-1676), the UI's document in the theme (R-UI-293).
func PreferredLook(ctx context.Context, db q.DBTX, userID string) (scheme, theme string, err error) {
	p, err := loadPreferences(ctx, db, userID)
	return p.scheme, p.theme, err
}

// preferencesUser answers 403 for a caller that is not a user: a service
// account or a CI token has no preferences (R-API-021).
func preferencesUser(r *http.Request) (string, error) {
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Kind != httpcaller.KindUser && p.Kind != httpcaller.KindBreakGlass {
		return "", errs.E(errs.Forbidden, errs.CodeForbidden, "Service accounts and CI tokens have no UI preferences.")
	}
	return p.ID, nil
}

// GetPreferences implements GET /api/v1/users/me/preferences.
func (s *Server) GetPreferences(w http.ResponseWriter, r *http.Request, _ gen.GetPreferencesParams) {
	if s.o.API.Store == nil {
		httpserver.Problem(w, r, unavailable("The preferences"))
		return
	}
	uid, err := preferencesUser(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var cur prefs
	err = s.o.API.Store.Read(r.Context(), func(db q.DBTX) (e error) { cur, e = loadPreferences(r.Context(), db, uid); return })
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.preferences"))
		return
	}
	if NotModified(w, r, ETag(cur.revision, "")) {
		return
	}
	SetETag(w, cur.revision, "")
	writeJSON(w, r, http.StatusOK, cur.representation())
}

// prefsPatchBody is a merge patch of the preferences; revision is read only.
type prefsPatchBody struct {
	Locale            json.RawMessage `json:"locale"`
	Scheme            json.RawMessage `json:"scheme"`
	Theme             json.RawMessage `json:"theme"`
	TimeFormat        json.RawMessage `json:"timeFormat"`
	KeyboardShortcuts json.RawMessage `json:"keyboardShortcuts"`
	Revision          json.RawMessage `json:"revision"`
}

func invalidValue(pointer, detail string) error {
	return errs.E(errs.Invalid, errs.CodeValidation, "A value is invalid.", errs.WithFields(errs.FieldError{Pointer: pointer, Code: "invalid_value", Detail: detail}))
}

// apply merges the patch into cur and validates the result.
func (in prefsPatchBody) apply(cur prefs) (prefs, error) {
	next := cur
	set := func(raw json.RawMessage, pointer string, dst *string, allowed ...string) error {
		v, err := patchString(raw, pointer)
		if err != nil || v == nil {
			return err
		}
		if len(allowed) > 0 && *v != "" {
			ok := false
			for _, a := range allowed {
				ok = ok || *v == a
			}
			if !ok {
				return invalidValue(pointer, "one of "+allowedList(allowed)+" or null")
			}
		}
		if len(*v) > 255 {
			return invalidValue(pointer, "at most 255 characters")
		}
		*dst = *v
		return nil
	}
	err := errorsFirst(
		func() error { return set(in.Locale, "/locale", &next.locale, "en", "de") },
		func() error { return set(in.Scheme, "/scheme", &next.scheme, "light", "dark") },
		func() error { return set(in.Theme, "/theme", &next.theme, sysstate.Themes()...) },
		func() error { return set(in.TimeFormat, "/timeFormat", &next.timeFormat, sysstate.TimeFormats()...) },
		func() error {
			if string(in.KeyboardShortcuts) == "null" {
				next.keyboardShortcuts = defaultKeyboardShortcuts
				return nil
			}
			b, err := patchBool(in.KeyboardShortcuts, "/keyboardShortcuts")
			if b != nil {
				next.keyboardShortcuts = *b
			}
			return err
		},
	)
	return next, err
}

func allowedList(a []string) string {
	out := ""
	for i, v := range a {
		if i > 0 {
			out += ", "
		}
		out += v
	}
	return out
}

// UpdatePreferences implements PATCH /api/v1/users/me/preferences.
func (s *Server) UpdatePreferences(w http.ResponseWriter, r *http.Request, _ gen.UpdatePreferencesParams) {
	if s.o.API.Store == nil {
		httpserver.Problem(w, r, unavailable("The preferences"))
		return
	}
	pre, err := ParseIfMatch(r)
	var uid string
	if err == nil {
		uid, err = preferencesUser(r)
	}
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var in prefsPatchBody
	if err == nil {
		err = StrictUnmarshal(raw, &in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rev, byRevision := pre.Revision("")
	var out prefs
	err = s.o.API.Store.InTx(r.Context(), func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errs.E(errs.Internal, errs.CodeInternal, "The request failed.")
		}
		cur, err := loadPreferences(r.Context(), ptx, uid)
		if err != nil {
			return err
		}
		if byRevision && rev != cur.revision {
			return Failed(cur.revision)
		}
		next, err := in.apply(cur)
		if err != nil {
			return err
		}
		if next == cur {
			out = cur
			return nil
		}
		rows, err := q.New(ptx).PreferencesUpsert(r.Context(), q.PreferencesUpsertParams{
			UserID: uid, Locale: next.locale, Scheme: next.scheme, Theme: next.theme, TimeFormat: next.timeFormat,
			KeyboardShortcuts: next.keyboardShortcuts, IfRevision: rev,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			latest, err := loadPreferences(r.Context(), ptx, uid)
			if err != nil {
				return err
			}
			return Failed(latest.revision)
		}
		r0 := rows[0]
		out = prefs{
			locale: r0.Locale, scheme: r0.Scheme, theme: r0.Theme, timeFormat: r0.TimeFormat, keyboardShortcuts: r0.KeyboardShortcuts,
			revision: r0.Revision,
		}
		return nil
	})
	if err != nil {
		if _, ok := errs.As(err); !ok {
			err = errs.Wrap(err, "api.preferences")
		}
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, out.revision, "")
	writeJSON(w, r, http.StatusOK, out.representation())
}
