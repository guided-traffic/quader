package dispatch

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// ServeDeploy serves a PUT through /files/ into a repository whose format turns the deploy into its own publish
// (formats.RawDeployer, formats/npm.md R-NPM-036). It reports false, having written nothing, when the key names no such repository
// on this replica (none, or one of a format without the capability): the files handler then deploys or refuses as for every other
// repository. Otherwise the request is decided and prepared as a request of the format's own routes on formats.RawDeployRoute (the
// Bastion's marking, the coarse check of deploy, the read-only mode, the lifecycle, a virtual repository's deployment target and a
// remote repository's 405 with the methods /files/ serves there), and every refusal is a problem body as on the rest of /files/
// (R-API-009). answer writes, in the shape of the files API, what the format stored in the repository the request wrote to (the
// addressed one, or a virtual repository's deployment target). declared are the digests the client announced in Repr-Digest; refused,
// when set, is the answer of a deploy the files handler refuses once it is decided (a property in a matrix parameter, which only the
// files service reads).
func (d *Dispatcher) ServeDeploy(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, cleaned repository.Cleaned,
	declared formats.Digests, refused error, answer func(w http.ResponseWriter, r *http.Request, repo qname.Repo, d formats.Deployed) error,
) bool {
	repo, err := d.o.Repos.ByName(r.Context(), key)
	if err != nil {
		return false
	}
	f := d.formats[repo.Format]
	rd := formats.CapabilitiesFor(formats.ID(repo.Format)).RawDeployer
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
	d.serveRoute(w, r, filesShaped{f}, key, false, routed{route: &route, escaped: rest, cleaned: cleaned})
	return true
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
type filesShaped struct{ formats.Format }

// WriteError implements formats.Format.
func (filesShaped) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	httpserver.Problem(w, r, err)
}

// allowOn is what /files/ serves on a repository of the class (storage.md R-STOR-007): a remote repository's 405 names its reads and
// the delete of a cached file, not the format's protocol routes, whose paths are not those of /files/.
func (filesShaped) allowOn(c formats.Class) []string { return repository.FilesMethods(c) }
