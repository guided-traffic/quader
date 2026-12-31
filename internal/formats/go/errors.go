package gomod

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/modzip"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of every 401 on a Go endpoint (R-GO-002): the go command sends the credentials of its .netrc or
// GOAUTH as Basic, any user name and a token as the password (R-AUTH-001), and retries once after a 4xx.
const challenge = `Basic realm="quader"`

// writeText writes an error as one line "<code>: <detail>" of text/plain; charset=utf-8 (Q-GO-8, catalog.ShapeText): the go command
// prints such a body as the server's response, up to 8 lines and 648 bytes. The headers of the error (Retry-After, Allow) go with it.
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
		// The stage's own challenge (Bearer for a browser-shaped request) is not used: a Go endpoint offers Basic alone.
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
		observability.LoggerFrom(r.Context()).Log(r.Context(), level, "go request failed", attrs...)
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

// invalidModule is the 400 of a publish the rules of a module path, a version, a zip or a go.mod refuse (R-GO-003 to R-GO-005).
func invalidModule(detail string) error { return errs.E(errs.Invalid, errs.CodeInvalidModule, detail) }

// refusal maps what the leaves refuse to its one line (Q-GO-8): a sentinel error of a module path, a version or a go.mod, or a zip's
// *modzip.Error naming the file and the rule, is 400 invalid_module; a bound of the reader is the same refusal, as the go command's
// zip rules refuse a zip past them; a cancelled request is a failure to retry; anything else passes through. The leaf's error stays the
// cause, so a bound of Quader's it carries is found where a remote's fill wraps the refusal again (remote-curation.md R-CUR-034).
func refusal(err error) error {
	var ze *modzip.Error
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the publish was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	case errors.As(err, &ze):
		if ze.File == "" {
			return refused("The zip is refused: "+ze.Rule+".", err)
		}
		return refused("The zip is refused: "+ze.File+": "+ze.Rule+".", err)
	case errors.Is(err, modpath.ErrInvalid), errors.Is(err, version.ErrInvalid), errors.Is(err, gomodfile.ErrInvalid):
		return refused("The module is refused: "+err.Error()+".", err)
	case untrusted.IsTooLarge(err), untrusted.IsRefused(err):
		return refused("The zip is refused: "+err.Error()+".", err)
	}
	return err
}

// refused is the 400 invalid_module of refusal, with the leaf's error as its cause.
func refused(detail string, cause error) error {
	return errs.E(errs.Invalid, errs.CodeInvalidModule, detail, errs.WithCause(cause))
}

// notFound is the 404 of a module or a version the repository does not have (Q-GO-8): a GOPROXY list with "," moves on to its next
// entry after it. It is the one not found of a missing or hidden resource (R-AUTHZ-016); the cause goes to the log.
func notFound(module, v string) error {
	if v == "" {
		return errs.NotFoundBecause("the repository holds no module " + module)
	}
	return errs.NotFoundBecause("the repository holds no version " + v + " of " + module)
}
