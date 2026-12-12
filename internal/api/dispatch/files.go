package dispatch

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// ServeDeploy serves a PUT through /files/ whose write lands in a repository of a format that turns the deploy into its own publish
// (formats.RawDeployer, formats/npm.md R-NPM-036): the addressed repository, or a virtual repository's deployment target, of whatever
// format the virtual repository is (R-REPO-021, Q-REPO-544). It reports false, having written nothing, when the key names no such
// repository on this replica (none, one of a format without the capability, a virtual repository without a target): the files
// handler then deploys or refuses as for every other repository. Otherwise the request is decided and prepared as a request of the
// format's own routes on formats.RawDeployRoute (the Bastion's marking, the coarse check of deploy on the addressed key, the read-only
// mode, the lifecycle, a virtual repository's deployment target and a remote repository's 405 with the methods /files/ serves there),
// and every refusal is a problem body as on the rest of /files/ (R-API-009). answer writes, in the shape of the files API, what the
// format stored in the repository the request wrote to. declared are the digests the client announced in Repr-Digest; refused, when
// set, is the answer of a deploy the files handler refuses once it is decided (a property in a matrix parameter, which only the files
// service reads).
func (d *Dispatcher) ServeDeploy(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, cleaned repository.Cleaned,
	declared formats.Digests, refused error, answer func(w http.ResponseWriter, r *http.Request, repo qname.Repo, d formats.Deployed) error,
) bool {
	repo, err := d.o.Repos.ByName(r.Context(), key)
	if err != nil {
		return false
	}
	// The format of the repository the write lands in decides: a virtual repository's deploy target's, which differs from the virtual
	// repository's own where that format is served at /files/ and takes members of every format (Q-REPO-543).
	id := writeFormat(repo)
	f := d.formats[id]
	rd := formats.CapabilitiesFor(formats.ID(id)).RawDeployer
	if f == nil || rd == nil {
		return false
	}
	route := rawDeployRoute(f.Descriptor().ID)
	route.Handler = func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		if refused != nil {
			return refused
		}
		out, err := rd.RawDeploy(ctx, rq, declared)
		if err != nil {
			return err
		}
		return answer(w, rq.Request, rq.Repo.Name, out)
	}
	d.serveRoute(w, r, filesShaped{Format: f}, key, false, routed{route: &route, escaped: rest, cleaned: cleaned, toTarget: id != repo.Format})
	return true
}

// writeFormat is the format of the repository a write addressed to repo lands in: a virtual repository's deploy target's, every
// other repository's own. A virtual repository without a target has none: the files service answers its write, 405 no_deploy_target
// for a caller its gate lets through, whatever its format (R-STOR-007).
func writeFormat(repo repository.Repository) string {
	if repo.Class != repository.Virtual {
		return repo.Format
	}
	if t, ok := repo.DeployTarget(); ok {
		return t.Format
	}
	return ""
}

// rawDeployRoute is the route a deploy through /files/ into a formats.RawDeployer's repository is decided and labelled as: a PUT of the
// kind Upload with the action deploy, served by a local repository, so that a virtual repository routes it to its deployment target and
// a remote one answers 405. Its handler is ServeDeploy's.
func rawDeployRoute(id formats.ID) formats.Route {
	return formats.Route{
		Name: string(id) + ".files.deploy", Method: http.MethodPut, Template: "/{path...}", Action: authz.Deploy, Kind: formats.Upload,
		Classes: []formats.Class{formats.Local},
	}
}

// filesShaped is a format whose errors are rendered in the shape of the files API, a problem body: a deploy through /files/ is a
// request of the files family, whatever format serves it.
type filesShaped struct {
	formats.Format
	// folder answers a read the format found nothing for when its path names a folder ([Folder]); nil for a write.
	folder Folder
}

// WriteError implements formats.Format: a read's 404 whose path names a folder the caller may list is the folder's redirect.
func (f filesShaped) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	if f.folder != nil && errs.KindOf(err) == errs.NotFound && f.folder(w, r) {
		return
	}
	httpserver.Problem(w, r, err)
}

// allowOn is what /files/ serves on a repository of the class (storage.md R-STOR-007): a remote repository's 405 names its reads and
// the delete of a cached file, not the format's protocol routes, whose paths are not those of /files/.
func (filesShaped) allowOn(c formats.Class) []string { return repository.FilesMethods(c) }
