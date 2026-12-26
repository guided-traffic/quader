package npm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// npm login and npm logout (R-NPM-020, R-NPM-021; identity-and-authentication.md R-AUTH-034, R-AUTH-035). The three routes are
// identity routes (ADR-334): the caller logs in and may hold no right on the repository yet, and every answer comes from the host's
// command-line login. The repository is decided with the credential the login presents (Q-ARCH-14990): the password of the legacy
// login, the approver's session of the web login (Q-AUTH-8180); the start and the logout answer every name alike. It may be of any
// class, so a login works at the virtual repository a team installs from.

// maxLoginBody bounds the body of npm's two logins: a name and a password (a token of at most a few hundred bytes), with the
// CouchDB fields npm adds.
const maxLoginBody = 16 << 10

// couchUserPrefix starts the last segment of npm's user document: org.couchdb.user:<name>.
const couchUserPrefix = "org.couchdb.user:"

// matchLegacyLogin matches "-/user/org.couchdb.user:{name}" with a name that is not empty.
func matchLegacyLogin(escaped string) (formats.Params, bool) {
	segs := segments(escaped)
	if len(segs) != 3 || !isLiteral(segs[0], "-") || !isLiteral(segs[1], "user") {
		return nil, false
	}
	doc, ok := decode(segs[2])
	name, found := strings.CutPrefix(doc, couchUserPrefix)
	if !ok || !found || name == "" {
		return nil, false
	}
	return formats.Params{"name": name}, true
}

// matchLogout matches "-/user/token/{token}".
func matchLogout(escaped string) (formats.Params, bool) {
	segs := segments(escaped)
	if len(segs) != 4 || !isLiteral(segs[0], "-") || !isLiteral(segs[1], "user") || !isLiteral(segs[2], "token") {
		return nil, false
	}
	tok, ok := decode(segs[3])
	if !ok || tok == "" {
		return nil, false
	}
	return formats.Params{"token": tok}, true
}

// handleLoginWeb is POST -/v1/login, the start of npm's web login (R-AUTH-034 step 1): 200 with the page the user opens and the
// address npm polls, whatever repository the address names. A switched-off web login answers 404, and npm falls back to its legacy login.
func (f *Format) handleLoginWeb(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	login, done, err := rq.Host.Logins().StartWeb(ctx, rq)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, map[string]string{"loginUrl": login, "doneUrl": done})
}

// legacyLogin is the part of npm's user document the legacy login reads.
type legacyLogin struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// handleLegacyLogin is PUT -/user/org.couchdb.user:{name}, npm's legacy login and Yarn's and pnpm's login (R-AUTH-035): a valid
// personal or service-account token as password answers 201 with that same token, which the client stores; anything else 401
// "use an access token as password", for every repository name. A valid token at a repository it does not see answers the 404 of a
// missing one. It never answers 409 and never creates a user; the name is not read.
func (f *Format) handleLegacyLogin(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	body, err := io.ReadAll(io.LimitReader(rq.Body, maxLoginBody+1))
	if err != nil {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The login body could not be read.")
	}
	var in legacyLogin
	if len(body) > maxLoginBody || json.Unmarshal(body, &in) != nil || in.Password == "" {
		return legacyRefused()
	}
	tok, err := rq.Host.Logins().Legacy(ctx, rq, in.Password)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Unauthenticated {
			return legacyRefused()
		}
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	id := couchUserPrefix + rq.Params["name"]
	return writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id, "token": tok})
}

// legacyRefusedText is the text of legacyRefused, which the guide quotes.
const legacyRefusedText = "use an access token as password"

// legacyRefused is the 401 of R-AUTH-035 in npm's error shape (R-NPM-005), whose text npm prints: the password must be a token.
func legacyRefused() error {
	return errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials, legacyRefusedText)
}

// handleUser is GET -/user/org.couchdb.user:{name}, the user document npm reads around its legacy login (R-NPM-021): 200 with the
// name for the caller's own rendered name, 404 for any other name and for an anonymous caller, so the route enumerates nobody.
func (f *Format) handleUser(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params["name"]
	if !authenticated(rq) || principalName(rq) != name {
		return errs.E(errs.NotFound, errs.CodeNotFound, "No such user.")
	}
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, map[string]string{"_id": couchUserPrefix + name, "name": name})
}

// handleLogout is DELETE -/user/token/{token}, npm logout (R-AUTH-035): the token in the path is revoked by its value; the
// answer is 200 {"ok": true} in every case, because npm keeps its credential on any error and the answer must say nothing about the
// token.
func (f *Format) handleLogout(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq.Host.Logins().Logout(ctx, rq, rq.Params["token"])
	w.Header().Set("Cache-Control", "no-store")
	return writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
