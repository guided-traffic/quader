package rpm

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of every 401 on an RPM endpoint (R-RPM-024, R-AUTH-002): zypper sends its credentials only after a
// Basic challenge, and dnf sends the username and password of its .repo file as Basic (Q-RPM-31).
const challenge = `Basic realm="quader"`

// WriteError renders every error of the format's routes as one line "<code>: <message>" of text/plain (R-RPM-014, catalog.ShapeText):
// dnf and zypper print the status and the URL of a failed request and read no body; the line serves a person with curl, and the logs.
// The codes are the format's
//
//	404  rpm_not_found
//	409  rpm_package_exists, rpm_nevra_exists, rpm_root_full, generated_item
//	422  rpm_malformed, rpm_name_invalid, rpm_file_name, rpm_path_depth
//
// beside the platform's, whose kind fixes the status in internal/errs. A 401 offers Basic alone, whoever refused. The chain's refusals on
// the format's paths are rendered here too (Q-ARCH-214), which is why it must not call back into the chain's problem writer.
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
		// The stage's own challenge (Bearer for a browser-shaped request) is not used: an RPM endpoint offers Basic alone.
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
	// A refusal of an operation the format does not serve is the client's, however it is numbered.
	if p.Status >= 500 && e.Kind != errs.NotImplemented {
		attrs := []any{"request_id", w.Header().Get("X-Request-Id"), "status", p.Status, "code", p.Code, "kind", e.Kind.String()}
		if e.Op != "" {
			attrs = append(attrs, "op", e.Op)
		}
		if e.Err != nil {
			attrs = append(attrs, "cause", e.Err.Error())
		}
		observability.LoggerFrom(r.Context()).Error("rpm request failed", attrs...)
	}
}

// oneLine keeps a body to one line: a detail that carries a line break would end the "<code>: <message>" form.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// refusal maps what reading an upload refuses (R-RPM-003): a file the reader or the renderer refuses, or that is not read in time, is 422
// rpm_malformed naming the rule; a request that ended before its body was read is a failure to retry; anything else passes through.
func refusal(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	case untrusted.IsTimeUp(err):
		e, _ := errs.As(err)
		return errs.E(errs.Unprocessable, errs.CodeRPMMalformed, "The file is not an RPM package Quader reads: "+e.Detail+".", errs.WithCause(err))
	case errors.Is(err, rpmfile.ErrMalformed):
		return errs.E(errs.Unprocessable, errs.CodeRPMMalformed, "The file is not an RPM package Quader reads: "+err.Error()+".")
	}
	return err
}

// nameInvalid is the 422 of a package whose header names no valid package name (R-RPM-004).
func nameInvalid(name string) error {
	return errs.E(errs.Unprocessable, errs.CodeRPMNameInvalid,
		"The package names "+strconv.Quote(name)+", which is no package name: letters, digits and ._+- that start with a letter or a digit, at most 255 bytes.")
}

// fileNameMismatch is the 422 of an upload whose file name is not the one rpm gives the package (R-RPM-009, Q-RPM-42).
func fileNameMismatch(file, want string) error {
	return errs.E(errs.Unprocessable, errs.CodeRPMFileName,
		"The package is uploaded as "+want+", the name rpm gives it, not as "+file+".", errs.WithExtension("fileName", want))
}

// pathDepth is the 422 of an upload above the repository's folder depth (R-RPM-002, Q-RPM-2).
func pathDepth(depth int) error {
	return errs.E(errs.Unprocessable, errs.CodeRPMPathDepth,
		"The repository indexes its packages in the roots "+strconv.Itoa(depth)+" directories below it (rpm.depth "+strconv.Itoa(depth)+
			"); upload the package into a directory at that depth or below it.", errs.WithExtension("depth", depth))
}

// generated is the 409 of a write or a delete below a root's repodata/, which is Quader's (R-RPM-002, Q-STOR-181).
func generated(p string) error {
	return errs.E(errs.Conflict, errs.CodeGeneratedItem,
		p+" is metadata Quader builds from the repository's packages; it is never written or deleted by a client.")
}

// packageExists is the 409 of an upload to a path that holds a package with other bytes (R-RPM-010).
func packageExists(p string) error {
	return errs.E(errs.Conflict, errs.CodeRPMPackageExists,
		p+" holds a package with other bytes; a published package never changes. Publish the change as a new release.")
}

// packageTrashed is the 409 of an upload to a path whose package is in the trash (R-RPM-010).
func packageTrashed(p string) error {
	return errs.E(errs.Conflict, errs.CodeRPMPackageExists,
		p+" has a package in the trash; restore it, or delete it for good before publishing to the path again.")
}

// nevraExists is the 409 of an upload or a restore of a <NEVRA> another path of the root holds (R-RPM-010, R-RPM-013).
func nevraExists(nevra, other string) error {
	return errs.E(errs.Conflict, errs.CodeRPMNEVRAExists,
		other+" holds "+nevra+" in the same root; one root lists a package once. Delete it, or publish a new release.",
		errs.WithExtension("path", other))
}
