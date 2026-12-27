package terraform

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.RefusalReader = remoteAdapter{}

// errSourceDenied marks the refusal of ReadRefusal, a module's source that answered 401 or 403, among the refusals of the same code: the
// archive's request asks the upstream for the location again after it (movedLocation, Q-TF-15410).
var errSourceDenied = errors.New("terraform: the module's source answered 401 or 403")

// ReadRefusal reads a 401 or 403 of a module's source, the host a version's download answer named (R-TF-017, R-REPO-078 rule 3): the
// source refused the request, which names why a private source or a Mercurial server without archives is not served
// (terraform_module_source_refused, Q-TF-110); the source's own words reach no client. Every other 401 or 403 is the registry's, the
// engine's 502 upstream_auth_failed.
func (remoteAdapter) ReadRefusal(p formats.Path, status int, _ http.Header) formats.UpstreamRefusal {
	if !isRemoteModuleArchive(p) && !isModuleRefs(p) {
		return formats.UpstreamRefusal{}
	}
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	return formats.UpstreamRefusal{Err: errs.E(errs.UpstreamFailed, errs.CodeTerraformModuleSourceRefused,
		"The source of "+m.Display()+" "+s.Version+" answered "+strconv.Itoa(status)+": it is private to the remote's credentials for its "+
			"host (an extra host with sendCredentials, or the remote's SSH, S3 or GCS access in its advanced settings), or a Mercurial "+
			"server that offers no archive of the revision (its web.allow-archive lists no gz).", errs.WithCause(errSourceDenied))}
}
