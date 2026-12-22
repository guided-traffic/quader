package login

import (
	"html/template"
	"net/http"

	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/webui"
)

// errorPageHTML is the page a failed login ends on (R-AUTH-006), in the
// visitor's language. It needs no script and no style sheet, and html/template
// escapes the provider's error_description, which the domain has truncated to
// 200 characters.
const errorPageHTML = `<!doctype html>
<html lang="{{.Lang}}">
<head><meta charset="utf-8"><title>{{.T.Title}} · Quader</title><meta name="robots" content="noindex"></head>
<body>
<h1>{{.T.Title}}</h1>
<p>{{.T.Failed}} <code id="reason">{{.Reason}}</code></p>
{{if .Hint}}<p id="hint">{{.Hint}}</p>{{end}}
{{if .Detail}}<p>{{.T.Provider}} <q id="detail">{{.Detail}}</q></p>{{end}}
<p><a href="/ui/login">{{.T.Again}}</a></p>
</body>
</html>
`

// pageWords are the fixed texts of the error page in one language.
type pageWords struct{ Title, Failed, Provider, Again string }

// pageLocales are the languages of the error page, the web interface's (R-UI-001); the first is the last resort. They are
// functions, not package variables, so the package holds no state (R-ARCH-032).
func pageLocales() []string { return []string{"en", "de"} }

// wordsOf are the fixed texts of the error page in lang; an unknown language reads English.
func wordsOf(lang string) pageWords {
	if lang == "de" {
		return pageWords{"Anmeldung fehlgeschlagen", "Die Anmeldung konnte nicht abgeschlossen werden. Grund:", "Der Identitätsanbieter meldete:", "Anmeldung neu starten"}
	}
	return pageWords{"Sign-in failed", "The sign-in could not be completed. Reason:", "The identity provider said:", "Start the sign-in again"}
}

// hintOf says in lang what the person can do about a reason the code alone does not explain, or "" for every other reason.
func hintOf(reason, lang string) string {
	switch reason {
	case oidc.ReasonPendingLinkUnverified:
		// Q-AUTH-671: the account of this name waits for its first sign-in, and the public issuer links it only by the address.
		if lang == "de" {
			return "Ein Konto mit diesem Namen wartet auf seine erste Anmeldung. Bei diesem Identitätsanbieter kann jeder einen Namen " +
				"wählen, deshalb wird das Konto nur mit einer Anmeldung verknüpft, deren bestätigte E-Mail-Adresse der des Kontos " +
				"gleicht. Bestätigen Sie Ihre Adresse beim Identitätsanbieter, oder bitten Sie einen Administrator, Ihr Konto zu verknüpfen."
		}
		return "An account with this name waits for its first sign-in. At this identity provider anyone can choose a name, so the " +
			"account is linked only to a sign-in whose verified email address equals the account's. Verify your address at the " +
			"identity provider, or ask an administrator to link your account."
	}
	return ""
}

// statusOf is the status of the error page of a failed login: 503 when a
// dependency of quader did not answer, 502 when the provider is at fault, 500
// when the provisioning failed, 400 for everything the browser or the user
// caused.
func statusOf(f *oidc.LoginFailure) int {
	switch {
	case f.Unavailable:
		return http.StatusServiceUnavailable
	case f.Provider:
		return http.StatusBadGateway
	case f.Reason == oidc.ReasonProvisioningFailed:
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}

// writeErrorPage renders the page with status 400, 500, 502 or 503 in the language Accept-Language asks for, else the
// installation's (installation, ui.default_locale), else English (R-UI-001). The headers keep it out of frames and caches (R-AUTH-012 clickjacking defense).
func writeErrorPage(w http.ResponseWriter, r *http.Request, f *oidc.LoginFailure, installation string) {
	locales := pageLocales()
	lang := webui.Choose(r.Header.Get("Accept-Language"), locales, installation, locales[0])
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Language", lang)
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("X-Frame-Options", "DENY")
	w.WriteHeader(statusOf(f))
	// A failed login is rare; the template is parsed where it is used, so the
	// package holds no state (R-ARCH-032).
	page := template.Must(template.New("login-error").Parse(errorPageHTML))
	_ = page.Execute(w, struct {
		Lang, Reason, Hint, Detail string
		T                          pageWords
	}{lang, f.Reason, hintOf(f.Reason, lang), f.Detail, wordsOf(lang)})
}
