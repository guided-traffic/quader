package rubygems

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
)

// challenge is the WWW-Authenticate of every 401 (R-GEMS-007): gem and Bundler send Basic with the token as the password.
const challenge = `Basic realm="Quader"`

// tokensPage is the screen of a person's tokens, below the web interface's locale (R-GEMS-007, R-GEMS-014).
const tokensPage = "user-settings/tokens"

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214), as one line
// "<code>: <sentence>" of text/plain (R-GEMS-007, Q-GEMS-38): gem push, gem yank and gem signin print the body as it came, and the
// sentence says what to do. A 401 offers Basic alone and names the token page where the repository is known. The codes of the format
// are
//
//	409  rubygems_name_taken (R-GEMS-003), rubygems_version_exists (R-GEMS-010)
//	422  rubygems_invalid_name, rubygems_invalid_version, rubygems_invalid_requirement, rubygems_invalid_platform,
//	     rubygems_invalid_gem (R-GEMS-003, R-GEMS-004), rubygems_invalid_push (R-GEMS-009), rubygems_deploy_path (R-GEMS-011),
//	     rubygems_yank_platform (R-GEMS-012)
//
// beside the platform's, whose kind fixes the status in internal/errs.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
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
		// The stage's own challenge (Bearer for a browser-shaped request) is not used: gem and Bundler answer Basic alone.
		h.Set("WWW-Authenticate", challenge)
		if rf, ok := formats.RefusalFrom(r); ok && rf.BaseURL != "" {
			text = strings.TrimSuffix(text, ".") + ". Create a token at " + qname.Page(rf.BaseURL, tokensPage) + "."
		}
	case errs.MethodNotAllowed:
		if len(e.Allow) > 0 {
			h.Set("Allow", strings.Join(e.Allow, ", "))
		}
		// A push or a yank to a virtual repository without a deployment target, refused by the decision point (R-GEMS-021).
		if rf, ok := formats.RefusalFrom(r); ok && e.Code == errs.CodeNoDeployTarget {
			text = rf.Name.String() + " has no deployment target; push to a local repository."
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		h.Set("Retry-After", strconv.FormatInt(max(int64((e.RetryAfter+time.Second-1)/time.Second), 1), 10))
	}
	body := oneLine(p.Code + ": " + text)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(p.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
	// A refusal of an operation the format does not serve is the client's, however it is numbered.
	if p.Status >= 500 && e.Kind != errs.NotImplemented {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Error("rubygems request failed", attrs...)
	}
}

// oneLine keeps a body to one line: a detail that carries a line break would end the "<code>: <sentence>" form.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// versionExists is the 409 of a file published with other bytes, or of a version equal in order to a held one (R-GEMS-010, Q-GEMS-8):
// for every caller, the holder of overwrite included.
func versionExists(name, full string) error {
	return errs.E(errs.Conflict, errs.CodeRubyGemsVersionExists,
		"This version of "+name+" ("+full+") is already published with other content. Publish a new version.")
}

// versionEqual is the 409 of a version written otherwise than an equal one the repository holds: Bundler would resolve them as one.
func versionEqual(name, version, held string) error {
	return errs.E(errs.Conflict, errs.CodeRubyGemsVersionExists,
		"The version "+version+" of "+name+" equals the published version "+held+" in RubyGems' order. Publish a new version.")
}

// versionTrashed is the 409 of a file whose row is in the trash (R-GEMS-010).
func versionTrashed(name, full string) error {
	return errs.E(errs.Conflict, errs.CodeRubyGemsVersionExists,
		"This version of "+name+" ("+full+") is in the trash. Restore it, or publish a new version.")
}

// nameTaken is the 409 of a push whose name differs from a held gem's only by case (R-GEMS-003, Q-GEMS-6).
func nameTaken(name, held string) error {
	return errs.E(errs.Conflict, errs.CodeRubyGemsNameTaken,
		"The repository holds the gem "+held+", whose name differs from "+name+" only by case. Publish it as "+held+".")
}

// mayNotDeploy rewrites the refusal of a push's or a yank's deploy check, which names the action, into the sentence of R-GEMS-007: what
// the token may not do and whom to ask. The refusals of an owned or reserved name and a read-only endpoint keep their own sentence.
func mayNotDeploy(err error, repo qname.Repo) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Forbidden || e.Code != errs.CodeForbidden {
		return err
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "This token may not publish to "+repo.String()+
		". Ask a manager of the repository for the role Developer.", errs.WithCause(err))
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the push was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}

// invalidPush is the 422 of a push whose form Quader does not read (R-GEMS-009).
func invalidPush(detail string) error {
	return errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidPush, detail)
}
