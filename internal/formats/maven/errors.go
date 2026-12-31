package maven

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/maven/pom"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of every 401 on a Maven endpoint (R-MVN-018): Maven and Gradle send their credentials on a read
// only after a Basic challenge, any user name and a token as the password (R-AUTH-001).
const challenge = `Basic realm="Quader"`

// writeText writes an error as one line "<code>: <detail>" of text/plain; charset=utf-8 (Q-MVN-22, catalog.ShapeText): Maven prints
// the status line, curl and a browser the text. The headers of the error (Retry-After, Allow) go with it.
func writeText(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	text := p.Detail
	if text == "" {
		text = p.Title
	}
	h := w.Header()
	for k, v := range e.Headers {
		h.Set(k, v)
	}
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		// The stage's own challenge (Bearer for a browser-shaped request) is not used: Maven answers a Basic challenge alone.
		h.Set("WWW-Authenticate", challenge)
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
	}
	if e.RetryAfter > 0 {
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((e.RetryAfter+time.Second-1)/time.Second)), 10))
	}
	body := oneLine(p.Code + ": " + text)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
	if level, failed := errs.FailureLevel(r, p.Status, e); failed {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Log(r.Context(), level, "maven request failed", attrs...)
	}
}

// oneLine keeps a body to one line: a detail that carries a line break would end the "<code>: <detail>" form.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// refusal maps what the leaves refuse to its one line (Q-MVN-22): a path outside the layout is 400 invalid_path, and one whose package
// name is over the bound says that alone, without the path (Q-MVN-64); a version folder that is no version is 400 invalid_version
// (R-MVN-003, R-MVN-004), a POM the reader refuses or one past untrusted's bounds 400 invalid_pom (R-MVN-007); a cancelled request is a
// failure to retry; anything else passes through.
func refusal(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the deploy was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	case untrusted.NoRoom(err):
		e, _ := errs.As(err)
		return e // below what the POM's reader says of any failure
	case errors.Is(err, layout.ErrPackageTooLong):
		return errs.E(errs.Invalid, errs.CodeInvalidPath, "The package name groupId:artifactId is longer than "+strconv.Itoa(layout.MaxPackageBytes)+" bytes.")
	case errors.Is(err, layout.ErrInvalidPath):
		return errs.E(errs.Invalid, errs.CodeInvalidPath, "The path is outside the Maven 2 layout: "+after(err, layout.ErrInvalidPath)+".")
	case errors.Is(err, version.ErrInvalid):
		return errs.E(errs.Invalid, errs.CodeInvalidVersion, "The version folder is no Maven version: "+after(err, version.ErrInvalid)+".")
	case errors.Is(err, pom.ErrInvalid), untrusted.IsTooLarge(err), untrusted.IsRefused(err):
		return errs.E(errs.Invalid, errs.CodeInvalidPOM, "The POM is refused: "+after(err, pom.ErrInvalid)+".", errs.WithCause(err))
	}
	return err
}

// after is what a leaf's error says after its sentinel's words, which the sentence around it says already; the detail alone of an error
// that carries an answer of its own.
func after(err, sentinel error) string {
	if e, ok := errs.As(err); ok {
		return e.Detail
	}
	return strings.TrimPrefix(err.Error(), sentinel.Error()+": ")
}

// notFound is the 404 of a path the repository holds nothing at, in the decision point's sentence (authz.NotFound): a file or a document
// the caller may not read, or an endpoint's exposure rules hide, answers the same bytes as a missing one (R-AUTHZ-016, R-EP-013,
// R-MVN-024).
func notFound() error { return errs.E(errs.NotFound, errs.CodeNotFound, errs.DetailNotFound) }
