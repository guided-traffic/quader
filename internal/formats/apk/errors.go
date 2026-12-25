package apk

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// WriteError renders every error of the format's routes as problem details (Q-APK-14, catalog.ShapeProblem): apk prints the status of
// a failed request and reads no body (R-APK-020), curl and a pipeline read the code. The codes are the format's
//
//	404  apk_not_found, apk_no_keys (a remote's -/keys/)
//	409  apk_package_exists, apk_directory_full (an upload, a restore, a virtual's Packages.adb)
//	413  payload_too_large (a bound of the readers, R-APK-003, R-APK-004)
//	422  apk_package_invalid, apk_name_mismatch, apk_arch_mismatch
//	503  shadow_check_unavailable
//
// beside the platform's, whose kind fixes the status in internal/errs; the chain's refusals on the format's paths are rendered here too
// (Q-ARCH-214).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	errs.Write(w, r, err, w.Header().Get("X-Request-Id"), observability.LoggerFrom(r.Context()))
}

// nameMismatch is the 422 of an upload whose file name is not the package's (R-APK-013).
func nameMismatch(file, name, v string) error {
	return errs.E(errs.Unprocessable, errs.CodeAPKNameMismatch,
		"The package is "+name+" "+v+"; it is uploaded as "+FileName(name, v)+", not as "+file+".",
		errs.WithExtension("fileName", FileName(name, v)))
}

// archMismatch is the 422 of an upload whose package names another architecture than its directory (R-APK-013).
func archMismatch(arch, dirArch string) error {
	return errs.E(errs.Unprocessable, errs.CodeAPKArchMismatch,
		"The package is built for "+arch+"; it goes into a directory "+arch+", not into "+dirArch+".")
}

// packageExists is the 409 of a name and version the directory holds with other bytes (Q-APK-10).
func packageExists(dir, name, v string) error {
	return errs.E(errs.Conflict, errs.CodeAPKPackageExists,
		dir+" holds "+name+" "+v+" with other bytes; a published package never changes. Publish the change as a new release (-r<n>).")
}

// packageTrashed is the 409 of a name and version whose file the directory has in the trash.
func packageTrashed(dir, name, v string) error {
	return errs.E(errs.Conflict, errs.CodeAPKPackageExists,
		dir+" has "+name+" "+v+" in the trash; restore it, or delete it for good before publishing it again.")
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
