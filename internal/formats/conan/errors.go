package conan

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// challenge is the WWW-Authenticate of every 401 on a Conan route (R-CONAN-009, R-AUTH-002): the client logs in with Basic credentials.
const challenge = `Basic realm="quader"`

// maxRetryAfter bounds the Retry-After of a Conan route whatever wait the refusal has (R-CONAN-010): the client sleeps it before each of
// its retries and reports nothing meanwhile, and the sentence it prints at the end names the whole wait. The descriptor declares it as
// catalog.Facts.Bastion.RetryAfterMax, so a Bastion's own refusals tell the same (R-BAS-058); kit check 19 holds the two equal.
const maxRetryAfter = 30 * time.Second

// WriteError renders every error of the format's routes, the chain's refusals included (Q-ARCH-214), as one line "<code>: <sentence>" of
// text/plain (R-CONAN-010, Q-CONAN-7, Q-CONAN-43, catalog.ShapeText), which the client prints as it is. The format's codes are all 400,
// since a 400 of an upload is the one answer whose body the client shows and does not repeat:
//
//	conan_invalid_reference (R-CONAN-003)
//	conan_invalid_upload (R-CONAN-011), conan_revision_complete (R-CONAN-013)
//	conan_invalid_manifest, conan_invalid_conaninfo, conan_invalid_archive, conan_revision_mismatch (R-CONAN-012)
//
// beside the platform's, whose kind fixes the status in internal/errs. A full storage quota is 400 as well (Q-CONAN-64): its 507 is
// an upload's status the client neither explains nor ends at, since it prints the status line without the body and repeats the upload. A
// 401 offers Basic alone, whoever refused.
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	p, e := errs.ProblemFor(r, err, "")
	if e.Kind == errs.InsufficientStorage {
		p.Status = http.StatusBadRequest
	}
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
	}
	if e.RetryAfter > 0 || e.Kind == errs.RateLimited || e.Kind == errs.Unavailable {
		wait := min(e.RetryAfter, maxRetryAfter)
		h.Set("Retry-After", strconv.FormatInt(max(1, int64((wait+time.Second-1)/time.Second)), 10))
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
		observability.LoggerFrom(r.Context()).Error("conan request failed", attrs...)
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

// invalidUpload is the 400 of a file an upload sends that the revision does not take (R-CONAN-011).
func invalidUpload(detail string) error {
	return errs.E(errs.Invalid, errs.CodeConanInvalidUpload, detail)
}

// unknownFile is the refusal of a file Conan does not upload to a revision of the location's kind.
func unknownFile(l location) error {
	what := "a package revision"
	if l.isRecipe() {
		what = "a recipe revision"
	}
	return invalidUpload("Conan does not upload the file " + short(l.file) + " to " + what + ".")
}

// damaged is the refusal of a body whose SHA-1 is not the X-Checksum-Sha1 the client sent with it.
func damaged() error {
	return invalidUpload("The file arrived damaged: its SHA-1 is not the one the client sent.")
}

// noRecipe is the refusal of a binary whose recipe revision the repository does not hold (Q-CONAN-15).
func noRecipe() error {
	return invalidUpload("The recipe revision of this binary is not in the repository; upload the recipe first.")
}

// revisionComplete is the refusal of other bytes for a file of a complete revision (R-CONAN-013).
func revisionComplete(l location) error {
	return errs.E(errs.Invalid, errs.CodeConanRevisionComplete,
		"The revision "+l.revision()+" is complete; new content is a new revision.")
}

// short cuts a client's text for a sentence.
func short(s string) string {
	const most = 200
	if len(s) > most {
		return strings.ToValidUTF8(s[:most], "") + "…"
	}
	return s
}

// ioError is the answer of a request that ended before its work was done.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
