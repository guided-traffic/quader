package cran

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of every 401 on a CRAN route (R-CRAN-006, R-AUTH-002): R, renv, remotes and pak send Basic from a
// netrc file.
const challenge = `Basic realm="quader"`

// mediaText is the media type of every refusal (R-CRAN-007).
const mediaText = "text/plain; charset=utf-8"

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214), as one line "<code>: <sentence>" of
// text/plain (R-CRAN-007, Q-CRAN-12, catalog.ShapeText): R prints the status line alone, curl prints the line with --fail-with-body, and
// the sentence names the package, the version or the path and what to do. The format's codes are
//
//	422  cran_invalid_package (R-CRAN-004), cran_wrong_path (R-CRAN-010, R-CRAN-011)
//	409  cran_version_exists (R-CRAN-012), cran_name_taken (R-CRAN-003)
//
// beside the platform's, whose kind fixes the status in internal/errs. A 401 offers Basic alone, whoever refused.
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
	h.Set("Content-Type", mediaText)
	h.Set("X-Content-Type-Options", "nosniff")
	switch e.Kind {
	case errs.Unauthenticated:
		h.Set("WWW-Authenticate", challenge)
	case errs.MethodNotAllowed:
		h.Set("Allow", strings.Join(e.Allow, ", "))
		// An upload to a virtual repository without a deployment target (R-CRAN-021, R-REPO-021).
		if rf, ok := formats.RefusalFrom(r); ok && e.Code == errs.CodeNoDeployTarget {
			text = rf.Name.Key + " has no deployment target; upload to a local repository."
		}
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((e.RetryAfter+time.Second-1)/time.Second)), 10))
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
		observability.LoggerFrom(r.Context()).Error("cran request failed", attrs...)
	}
}

// oneLine keeps a body to one line.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// short cuts an uploader's text for a sentence.
func short(s string) string {
	const most = 200
	if len(s) > most {
		return strings.ToValidUTF8(s[:most], "") + "…"
	}
	return s
}

// notServed is the 404 of a path R-CRAN-002 names that the repository answers nothing at: the one not found of a hidden item, the cause
// in the log (R-AUTHZ-016).
func notServed(path string) error {
	return errs.NotFoundBecause("the repository holds nothing at " + short(path))
}

// notAPackagePath is the 404 of an upload to a path outside R-CRAN-002's grammar.
func notAPackagePath(path string) error {
	return errs.E(errs.NotFound, errs.CodeNotFound,
		short(path)+" is no path of an R package; upload a source package to src/contrib/ and a binary below its bin/ directory.")
}

// invalidPackage is the refusal of a file pkgfile does not read (R-CRAN-004): 413 for a bound it crosses, 422 for every other rule. The
// end of the request and a failure of the spool pass through.
func invalidPackage(file string, err error) error {
	var pe *pkgfile.Error
	if !errors.As(err, &pe) {
		return ioError(err)
	}
	what := pe.Reason
	if pe.Member != "" {
		what = short(pe.Member) + ": " + pe.Reason
	}
	if pe.Rule == pkgfile.RuleBound {
		return errs.E(errs.TooLarge, errs.CodeTooLarge, short(file)+" crosses a bound of an R package ("+what+").", errs.WithCause(err))
	}
	return errs.E(errs.Unprocessable, errs.CodeCranInvalidPackage, short(file)+" is no R package Quader reads ("+what+").",
		errs.WithCause(err))
}

// wrongPath is the 422 of an upload whose path is not its file's (R-CRAN-010, R-CRAN-011): the sentence says what the file is and where
// it belongs.
func wrongPath(sentence string) error {
	return errs.E(errs.Unprocessable, errs.CodeCranWrongPath, sentence)
}

// versionExists is the 409 of a version its directory holds with other bytes (R-CRAN-012, Q-CRAN-15); held is the version as stored,
// which differs from the upload's for a version R holds equal.
func versionExists(name, v, held, repo string) error {
	if held != v {
		return errs.E(errs.Conflict, errs.CodeCranVersionExists,
			name+" "+v+" is already in "+repo+" as "+held+", which R holds equal, with other content; upload a new version.")
	}
	return errs.E(errs.Conflict, errs.CodeCranVersionExists,
		name+" "+v+" is already in "+repo+" with other content; upload a new version.")
}

// versionTrashed is the 409 of a version its directory holds in the trash.
func versionTrashed(name, v, repo string) error {
	return errs.E(errs.Conflict, errs.CodeCranVersionExists,
		name+" "+v+" is in the trash of "+repo+"; restore it, or delete it for good before uploading it again.")
}

// nameTaken is the 409 of a name the repository holds in another spelling (R-CRAN-003).
func nameTaken(name, held, repo string) error {
	return errs.E(errs.Conflict, errs.CodeCranNameTaken, name+" is in "+repo+" as "+held+"; upload it under that name.")
}

// uploaded is the sentence of a success (R-CRAN-010), with the file's path.
func uploaded(name, v, repo, path string) string {
	return name + " " + v + " is in " + repo + " at " + path + "."
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
