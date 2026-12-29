package conda

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/observability"
)

// WriteError renders every error of the format's routes as problem details (R-CONDA-002, catalog.ShapeProblem): conda, mamba and pixi
// print the status and a line of their own and read no body, curl and a pipeline read the code. The codes are the format's
//
//	400  conda_invalid_package (a file Quader does not read, or whose index.json contradicts its path, R-CONDA-004)
//	409  conda_file_exists     (a path that holds other bytes or has its file in the trash, Q-CONDA-6)
//	409  conda_name_full       (a name whose shard would pass what Quader reads of one, Q-CONDA-1591)
//	503  shadow_check_unavailable
//
// beside the platform's, whose kind fixes the status in internal/errs; the chain's refusals on the format's paths are rendered here too
// (Q-ARCH-214).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	errs.Write(w, r, err, w.Header().Get("X-Request-Id"), observability.LoggerFrom(r.Context()))
}

// fileExists is the 409 of a path the channel holds with other bytes (R-CONDA-009, Q-CONDA-6).
func fileExists(path string) error {
	return errs.E(errs.Conflict, errs.CodeCondaFileExists,
		"The channel holds this file with other bytes: "+path+". A published file never changes; publish the change with a new build number.")
}

// fileTrashed is the 409 of a path whose file the channel has in the trash.
func fileTrashed(path string) error {
	return errs.E(errs.Conflict, errs.CodeCondaFileExists,
		"The channel has "+path+" in the trash; restore it, or delete it for good before publishing it again.")
}

// nameFull is the 409 of an upload, a copy or a restore that would take the shard of name in subdir past what Quader reads of one (R-CONDA-008,
// R-CONDA-011, Q-CONDA-1591).
func nameFull(name, subdir string, full *repodata.ShardFull) error {
	limit := strconv.FormatInt(full.Limit, 10) + " bytes"
	switch {
	case full.Values:
		limit = strconv.FormatInt(full.Limit, 10) + " values"
	case full.Limit%(1<<20) == 0:
		limit = strconv.FormatInt(full.Limit>>20, 10) + " MiB"
	}
	return errs.E(errs.Conflict, errs.CodeCondaNameFull,
		name+" in "+subdir+" of this repository is full: its shard would pass what Quader reads of one shard ("+limit+"). The limit is "+
			"Quader's own; no setting raises it. Nothing was stored. Delete builds of the package that are no longer needed, for example by a "+
			"cleanup rule.",
		errs.WithExtension("name", name), errs.WithExtension("subdir", subdir), errs.WithExtension("limit", full.Limit))
}

// ioError is the answer of a request that ended before its body was read.
func ioError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the upload was complete.",
			errs.WithCause(err), errs.WithRetryAfter(time.Second))
	}
	return err
}
