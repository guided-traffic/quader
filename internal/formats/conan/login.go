package conan

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// headerCapabilities names what the remote offers; the client refuses a remote without `revisions` (R-CONAN-007). Conan writes it
// X-Conan-Server-Capabilities, which is its canonical form.
const headerCapabilities = "X-Conan-Server-Capabilities"

// capabilities is the one capability Quader announces (Q-CONAN-4); pingTag is the validator of the answer, which changes with it alone.
const (
	capabilities = "revisions"
	pingTag      = `"` + capabilities + `"`
)

// handlePing is GET v1/ping (R-CONAN-007): 200, empty, with the capabilities. The coarse check has decided the read, so a caller who may not
// read the repository is challenged, which the client takes as a request to log in. A Bastion revalidates its copy with the tag.
func (f *Format) handlePing(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	h := w.Header()
	h.Set(headerCapabilities, capabilities)
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", pingTag)
	if known := rq.Header.Get("If-None-Match"); known == "*" || strings.Contains(known, pingTag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", mediaText)
	h.Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
	return nil
}

// handleAuthenticate is GET v2/users/authenticate (R-CONAN-008, Q-CONAN-5, Q-CONAN-3180): the token the client sent as the password of its
// Basic credentials, which it stores and sends as Bearer from then on. The authentication stage has decided that token by the endpoint's
// rules, as on every route, so a caller who is not anonymous and sent a password sent an accepted one; the user name is not read. The
// route is an identity route: the caller logs in and may hold no right on the repository, but one it does not see answers as a missing one.
func (f *Format) handleAuthenticate(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	_, password, ok := rq.BasicAuth()
	if !ok || password == "" || rq.Subject.Anonymous {
		return loginNeeded()
	}
	return writeText(w, password)
}

// handleCheckCredentials is GET v2/users/check_credentials (R-CONAN-008): the caller's name, 401 for an anonymous caller also where the
// repository is public, so that the client logs in.
func (f *Format) handleCheckCredentials(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if rq.Subject.Anonymous || rq.Subject.Name == "" {
		return loginNeeded()
	}
	return writeText(w, principalName(rq))
}

// principalName is the caller's name as R-AUTH-033 renders it for a client: a user's name, "sa:<name>" for a service account, "ci:<name>"
// for a CI identity.
func principalName(rq *formats.Request) string {
	switch s := rq.Subject; string(s.Kind) {
	case "service_account":
		return "sa:" + s.Name
	case "ci":
		return "ci:" + s.Name
	default:
		return s.Name
	}
}

// loginNeeded is the 401 of a login route without credentials it reads.
func loginNeeded() error {
	return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated,
		"Log in with any user name and a Quader access token as the password.")
}

// writeText answers a login route: the text alone, never stored.
func writeText(w http.ResponseWriter, text string) error {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", mediaText)
	h.Set("Content-Length", strconv.Itoa(len(text)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(text)) // the status is written: a client that went away ends the request
	return nil
}
