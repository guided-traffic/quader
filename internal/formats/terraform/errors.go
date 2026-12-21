package terraform

import (
	"context"
	"errors"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
)

// The codes of the format's refusals (R-TF-010), registered in internal/errs.
const (
	CodeInvalidName    = errs.CodeTerraformInvalidName
	CodeInvalidVersion = errs.CodeTerraformInvalidVersion
	CodeInvalidArchive = errs.CodeTerraformInvalidArchive
	CodeVersionExists  = errs.CodeTerraformVersionExists
	CodeVersionDeleted = errs.CodeTerraformVersionDeleted
	// CodeChecksumsMismatch is the 422 of an uploaded SHA256SUMS that does not describe the uploaded files (R-TF-006).
	CodeChecksumsMismatch = errs.CodeTerraformChecksumsMismatch
	// CodeInvalidDocs is the 422 of a documentation's archive the reader refuses (R-TF-023).
	CodeInvalidDocs = errs.CodeTerraformInvalidDocs
)

// uploadOnly is the refusal of content that reaches a local repository by any other way than the upload route: a copy, a move, a raw
// write through /files/. A file no version row names would be one no document lists.
const uploadOnly = "A module enters a Terraform repository only through PUT upload/modules/<namespace>/<name>/<system>/<version>, " +
	"a provider version only through PUT upload/providers/<namespace>/<type>/<version>; they cannot be copied or moved in."

// WriteError renders every refusal as problem details (R-TF-010): the clients show the status, and a person who asks with curl reads the
// detail. There is no error shape of the format's own (catalog.ShapeProblem).
func (Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	errs.Write(w, r, err, w.Header().Get("X-Request-Id"), observability.LoggerFrom(r.Context()))
}

func asErr(err error, target **errs.Error) bool { return errors.As(err, target) }

func invalidArchive(detail string) error {
	return errs.E(errs.Unprocessable, CodeInvalidArchive, detail)
}

// docsError keeps a bound crossed (413) and turns every refusal of the documentation's reader into terraform_invalid_docs with the
// reader's rule (R-TF-023).
func docsError(err error) error {
	var e *errs.Error
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return ioError(err)
	case untrusted.IsTooLarge(err):
		return err
	case asErr(err, &e) && e.Kind == errs.Unprocessable:
		return errs.E(errs.Unprocessable, CodeInvalidDocs, "The documentation's archive is refused: "+e.Detail, errs.WithCause(err))
	case asErr(err, &e):
		return err
	}
	return errs.E(errs.Unprocessable, CodeInvalidDocs, "The documentation's archive cannot be read: "+err.Error())
}

func invalidName(detail string) error {
	return errs.E(errs.Unprocessable, CodeInvalidName, detail)
}

func invalidVersion(v string) error {
	return errs.E(errs.Unprocessable, CodeInvalidVersion,
		"The version "+quote(v)+" is not a semantic version 2.0.0 without build metadata (a leading v is dropped).")
}

func versionExists(display, ver string) error {
	return errs.E(errs.Conflict, CodeVersionExists,
		display+" "+ver+" is stored with other bytes; a version is never accepted again with other bytes. Publish the change under a new version.")
}

func versionDeleted(display, ver string) error {
	return errs.E(errs.Conflict, CodeVersionDeleted,
		display+" "+ver+" was deleted and its number is never accepted again: lock files and pipelines may pin it. Publish under a new version.")
}

func notFound(detail string) error { return errs.E(errs.NotFound, errs.CodeNotFound, detail) }

// ioError turns the end of a request during an upload into 503: the client went away or the deadline passed.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.", errs.WithCause(err))
	}
	return err
}
