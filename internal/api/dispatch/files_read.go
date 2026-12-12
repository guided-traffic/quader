package dispatch

import (
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Folder answers a file's read through /files/ that found nothing when its path names a folder the caller may list, and reports whether
// it answered; it writes nothing when it reports false.
type Folder = func(w http.ResponseWriter, r *http.Request) bool

// ServeFiles serves a file's GET or HEAD through /files/ of a remote or virtual repository whose format's protocol is /files/ itself
// (catalog.Facts.ServedAtFiles, architecture.md Q-ARCH-1172, ADR-410) with that format's route: the remote engine fills it and a
// virtual repository's tiers resolve it, as for every format. It reports false, having written nothing, for every other request: a
// folder or the root, another method, a local repository, a repository of another format, and a key that names no repository on
// this replica; the files service then answers as for every repository. Otherwise the request is decided and served as a request of
// the format's own routes (the coarse check, the lifecycle, the class, the handler), and every refusal is a problem body as on the
// rest of /files/ (R-API-009). marked is the route the raw handler marked the request as for a Bastion (files.get, R-BAS-013): the
// dispatcher does not mark it again and tells the marking its allowed decision with it. folder answers a read the route found nothing
// for whose path, asked without its trailing slash, names a folder (a member's, for a virtual repository): the 301 to its listing, as on
// a local repository (formats/generic.md R-GENERIC-029); nil answers the route's 404.
func (d *Dispatcher) ServeFiles(w http.ResponseWriter, r *http.Request, key qname.Repo, rest string, cleaned repository.Cleaned,
	marked bastionmain.RouteMatch, folder Folder,
) bool {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || cleaned.Folder || cleaned.Path == "" || len(d.files) == 0 {
		return false
	}
	repo, err := d.o.Repos.ByName(r.Context(), key)
	if err != nil || (repo.Class != repository.Remote && repo.Class != repository.Virtual) {
		return false
	}
	f := d.files[repo.Format]
	if f == nil {
		return false
	}
	f = filesShaped{Format: f, folder: folder}
	r = formats.WithRefusal(r, formats.Refusal{
		Format: f.Descriptor().ID, Name: key, BaseURL: strings.TrimSuffix(httpserver.InfoFrom(r.Context()).BaseURL, "/"),
	})
	route, params, err := f.Match(r.Method, rest)
	if err != nil {
		f.WriteError(w, r, err)
		return true
	}
	d.serveRoute(w, r, f, key, false, routed{route: route, params: params, escaped: rest, cleaned: cleaned, marked: &marked})
	return true
}
